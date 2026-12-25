#import <Foundation/Foundation.h>
#import <IOKit/IOKitLib.h>
#import <IOKit/IOCFPlugIn.h>
#import <IOKit/storage/NVMe/NVMeSMARTLibExternal.h>
#import <CoreWLAN/CoreWLAN.h>
#include <dlfcn.h>
#include <math.h>
#include <string.h>
#include <unistd.h>
#include "native_darwin.h"

// ==================== 1. APPLE SMC (DYNAMIC KEY DISCOVERY + CACHED READ) ====================

typedef struct {
    uint32_t key;
    uint8_t  vers[6];
    uint8_t  pLimitData[16];
    uint32_t dataSize;
    uint32_t dataType;
    uint8_t  dataAttributes;
    uint8_t  pad[3];
    uint8_t  result;
    uint8_t  status;
    uint8_t  data8;
    uint8_t  pad2;
    uint32_t data32;
    uint8_t  bytes[32];
} SMCParam;

typedef struct {
    uint32_t key;
    uint32_t dataType;
    uint32_t dataSize;
} SMCKeySpec;

static inline uint32_t smcFourCC(const char *s) {
    return ((uint32_t)(uint8_t)s[0] << 24) |
           ((uint32_t)(uint8_t)s[1] << 16) |
           ((uint32_t)(uint8_t)s[2] << 8)  |
           (uint32_t)(uint8_t)s[3];
}

static BOOL smcGetKeyInfo(io_connect_t conn, uint32_t key, uint32_t *outType, uint32_t *outSize) {
    SMCParam in = {0}, out = {0};
    size_t sz = sizeof(out);
    in.key = key;
    in.data8 = 9; // kSMCGetKeyInfo
    if (IOConnectCallStructMethod(conn, 2, &in, sizeof(in), &out, &sz) != kIOReturnSuccess || out.result != 0)
        return NO;
    *outType = out.dataType;
    *outSize = out.dataSize;
    return YES;
}

static BOOL smcDecodeValue(uint32_t dtype, uint32_t dsize, const uint8_t *bytes, double *outVal) {
    if (dtype == smcFourCC("flt ") && dsize == 4) {
        float f = 0;
        memcpy(&f, bytes, 4);
        if (isnan(f) || isinf(f)) return NO;
        *outVal = (double)f;
        return YES;
    }
    if (dtype == smcFourCC("sp78") && dsize == 2) {
        int16_t raw = (int16_t)((bytes[0] << 8) | bytes[1]);
        *outVal = (double)raw / 256.0;
        return YES;
    }
    if (dtype == smcFourCC("fpe2") && dsize == 2) {
        uint16_t raw = (uint16_t)((bytes[0] << 8) | bytes[1]);
        *outVal = (double)raw / 4.0;
        return YES;
    }
    if (dtype == smcFourCC("ui8 ") && dsize == 1) {
        *outVal = (double)bytes[0];
        return YES;
    }
    if (dtype == smcFourCC("ui16") && dsize == 2) {
        *outVal = (double)((bytes[0] << 8) | bytes[1]);
        return YES;
    }
    return NO;
}

static BOOL smcReadSpec(io_connect_t conn, SMCKeySpec spec, double *outVal) {
    if (spec.key == 0 || spec.dataSize == 0) return NO;
    SMCParam in = {0}, out = {0};
    size_t sz = sizeof(out);
    in.key = spec.key;
    in.dataSize = spec.dataSize;
    in.data8 = 5; // kSMCReadKey
    if (IOConnectCallStructMethod(conn, 2, &in, sizeof(in), &out, &sz) != kIOReturnSuccess || out.result != 0)
        return NO;
    return smcDecodeValue(spec.dataType, spec.dataSize, out.bytes, outVal);
}

static BOOL smcReadByName(io_connect_t conn, const char *name, double *outVal) {
    uint32_t k = smcFourCC(name);
    uint32_t dtype = 0, dsize = 0;
    if (!smcGetKeyInfo(conn, k, &dtype, &dsize)) return NO;
    SMCKeySpec sp = { k, dtype, dsize };
    return smcReadSpec(conn, sp, outVal);
}

#define MAX_GROUP_KEYS 32

typedef struct {
    BOOL         initialized;
    io_connect_t conn;
    int          cpuCount;
    SMCKeySpec   cpuKeys[MAX_GROUP_KEYS];
    int          gpuCount;
    SMCKeySpec   gpuKeys[MAX_GROUP_KEYS];
    int          storageCount;
    SMCKeySpec   storageKeys[8];
    int          wifiCount;
    SMCKeySpec   wifiKeys[8];
    int          batCount;
    SMCKeySpec   batKeys[6];
    SMCKeySpec   pstrKey;
    SMCKeySpec   pdtrKey;
    SMCKeySpec   vd0rKey;
    SMCKeySpec   id0rKey;
    int          fanCount;
    SMCKeySpec   fanAct[AERA_MAX_FANS];
    SMCKeySpec   fanMin[AERA_MAX_FANS];
    SMCKeySpec   fanMax[AERA_MAX_FANS];
} SMCCache;

static SMCCache gSMC = {0};

static void smcTryAdd(io_connect_t conn, const char *name, SMCKeySpec *arr, int *cnt, int maxN, double lo, double hi) {
    if (*cnt >= maxN) return;
    uint32_t k = smcFourCC(name);
    uint32_t dtype = 0, dsize = 0;
    if (!smcGetKeyInfo(conn, k, &dtype, &dsize)) return;
    SMCKeySpec sp = { k, dtype, dsize };
    double v = 0;
    if (smcReadSpec(conn, sp, &v) && v >= lo && v <= hi) {
        arr[(*cnt)++] = sp;
    }
}

static void smcInitOnce(void) {
    if (gSMC.initialized) return;
    gSMC.initialized = YES;

    io_service_t svc = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("AppleSMC"));
    if (!svc) return;
    io_connect_t conn = 0;
    if (IOServiceOpen(svc, mach_task_self(), 0, &conn) != kIOReturnSuccess) {
        IOObjectRelease(svc);
        return;
    }
    IOObjectRelease(svc);
    gSMC.conn = conn;

    // Fans
    double fnum = 0;
    if (smcReadByName(conn, "FNum", &fnum) && fnum >= 1) {
        int n = (int)fnum;
        if (n > AERA_MAX_FANS) n = AERA_MAX_FANS;
        gSMC.fanCount = n;
        for (int i = 0; i < n; i++) {
            char kAc[5] = {'F', (char)('0' + i), 'A', 'c', 0};
            char kMn[5] = {'F', (char)('0' + i), 'M', 'n', 0};
            char kMx[5] = {'F', (char)('0' + i), 'M', 'x', 0};
            uint32_t dt = 0, ds = 0;
            if (smcGetKeyInfo(conn, smcFourCC(kAc), &dt, &ds)) gSMC.fanAct[i] = (SMCKeySpec){smcFourCC(kAc), dt, ds};
            if (smcGetKeyInfo(conn, smcFourCC(kMn), &dt, &ds)) gSMC.fanMin[i] = (SMCKeySpec){smcFourCC(kMn), dt, ds};
            if (smcGetKeyInfo(conn, smcFourCC(kMx), &dt, &ds)) gSMC.fanMax[i] = (SMCKeySpec){smcFourCC(kMx), dt, ds};
        }
    }

    // Power keys
    uint32_t dt = 0, ds = 0;
    if (smcGetKeyInfo(conn, smcFourCC("PSTR"), &dt, &ds)) gSMC.pstrKey = (SMCKeySpec){smcFourCC("PSTR"), dt, ds};
    if (smcGetKeyInfo(conn, smcFourCC("PDTR"), &dt, &ds)) gSMC.pdtrKey = (SMCKeySpec){smcFourCC("PDTR"), dt, ds};
    if (smcGetKeyInfo(conn, smcFourCC("VD0R"), &dt, &ds)) gSMC.vd0rKey = (SMCKeySpec){smcFourCC("VD0R"), dt, ds};
    if (smcGetKeyInfo(conn, smcFourCC("ID0R"), &dt, &ds)) gSMC.id0rKey = (SMCKeySpec){smcFourCC("ID0R"), dt, ds};

    // Known Apple Silicon (M1/M2/M3/M4/M5) & Intel thermal candidates
    const char *cpuCands[] = {
        // M1/M2/M3/M4/M5 P-core & E-core die sensors
        "Tp01", "Tp05", "Tp09", "Tp0D", "Tp0H", "Tp0L", "Tp0P", "Tp0T", "Tp0X", "Tp0b", "Tp0f", "Tp0j",
        "Te05", "Te0L", "Te0P", "Te0S", "Te09", "Te0H",
        "Tp02", "Tp06", "Tp0A", "Tp0E", "Tp1h", "Tp1t", "Tp1p", "Tp1l",
        // Intel fallback
        "TC0P", "TC0E", "TC0F", "TC0D", NULL
    };
    for (int i = 0; cpuCands[i]; i++) {
        smcTryAdd(conn, cpuCands[i], gSMC.cpuKeys, &gSMC.cpuCount, MAX_GROUP_KEYS, 15.0, 115.0);
    }

    const char *gpuCands[] = {
        "Tg05", "Tg0D", "Tg0L", "Tg0T", "Tg0f", "Tg0j", "Tg0n", "Tg0r", "Tg0v", "Tg0z", "Tg1b", "Tg1f", "Tg1j",
        "TG0D", "TG0P", NULL
    };
    for (int i = 0; gpuCands[i]; i++) {
        smcTryAdd(conn, gpuCands[i], gSMC.gpuKeys, &gSMC.gpuCount, MAX_GROUP_KEYS, 15.0, 115.0);
    }

    const char *storageCands[] = { "TH0a", "TH0b", "TH0x", "TH0A", "TH0B", "TN0D", "TN0H", "TN0P", NULL };
    for (int i = 0; storageCands[i]; i++) {
        smcTryAdd(conn, storageCands[i], gSMC.storageKeys, &gSMC.storageCount, 8, 10.0, 95.0);
    }

    const char *wifiCands[] = { "TW0P", "Tw0P", "TW0p", NULL };
    for (int i = 0; wifiCands[i]; i++) {
        smcTryAdd(conn, wifiCands[i], gSMC.wifiKeys, &gSMC.wifiCount, 8, 10.0, 95.0);
    }

    const char *batCands[] = { "TB0T", "TB1T", "TB2T", NULL };
    for (int i = 0; batCands[i]; i++) {
        smcTryAdd(conn, batCands[i], gSMC.batKeys, &gSMC.batCount, 6, 5.0, 80.0);
    }
}

static double smcAvgGroup(io_connect_t conn, SMCKeySpec *arr, int cnt, double lo, double hi) {
    double sum = 0;
    int valid = 0;
    for (int i = 0; i < cnt; i++) {
        double v = 0;
        if (smcReadSpec(conn, arr[i], &v) && v >= lo && v <= hi) {
            sum += v;
            valid++;
        }
    }
    return valid > 0 ? sum / (double)valid : 0.0;
}

static void readSMCInto(AeraFastSampleC *out) {
    smcInitOnce();
    if (!gSMC.conn) return;

    out->cpu_temp_c     = smcAvgGroup(gSMC.conn, gSMC.cpuKeys, gSMC.cpuCount, 15.0, 115.0);
    out->gpu_temp_c     = smcAvgGroup(gSMC.conn, gSMC.gpuKeys, gSMC.gpuCount, 15.0, 115.0);
    out->storage_temp_c = smcAvgGroup(gSMC.conn, gSMC.storageKeys, gSMC.storageCount, 10.0, 95.0);
    out->wifi_temp_c    = smcAvgGroup(gSMC.conn, gSMC.wifiKeys, gSMC.wifiCount, 10.0, 95.0);
    out->battery_temp_c = smcAvgGroup(gSMC.conn, gSMC.batKeys, gSMC.batCount, 5.0, 80.0);

    double v = 0;
    if (smcReadSpec(gSMC.conn, gSMC.pstrKey, &v) && v > 0 && v < 1000) out->smc_sys_power_w = v;
    if (smcReadSpec(gSMC.conn, gSMC.pdtrKey, &v) && v > 0 && v < 1000) out->smc_dcin_power_w = v;
    if (smcReadSpec(gSMC.conn, gSMC.vd0rKey, &v) && v > 0 && v < 100)  out->smc_dcin_volts = v;
    if (smcReadSpec(gSMC.conn, gSMC.id0rKey, &v) && v > 0 && v < 30)   out->smc_dcin_amps = v;

    out->fan_count = gSMC.fanCount;
    for (int i = 0; i < gSMC.fanCount; i++) {
        double ac = 0, mn = 0, mx = 0;
        smcReadSpec(gSMC.conn, gSMC.fanAct[i], &ac);
        smcReadSpec(gSMC.conn, gSMC.fanMin[i], &mn);
        smcReadSpec(gSMC.conn, gSMC.fanMax[i], &mx);
        if (ac < 0) ac = 0;
        double pct = 0;
        if (ac > 10 && mx > 0) {
            pct = (ac / mx) * 100.0;
            if (pct > 100.0) pct = 100.0;
        }
        out->fans[i].index = i + 1;
        out->fans[i].rpm = ac;
        out->fans[i].min_rpm = mn;
        out->fans[i].max_rpm = mx;
        out->fans[i].speed_pct = pct;
    }
}

// ==================== 2. IOREPORT + PMGR DVFS (P/E-CORE GHZ, GPU %, GPU W) ====================

typedef CFDictionaryRef (*IOReportCopyChannelsInGroupFn)(CFStringRef, CFStringRef, uint64_t, uint64_t, uint64_t);
typedef void (*IOReportMergeChannelsFn)(CFDictionaryRef, CFDictionaryRef, CFTypeRef);
typedef CFTypeRef (*IOReportCreateSubscriptionFn)(void *, CFMutableDictionaryRef, CFMutableDictionaryRef *, uint64_t, CFTypeRef);
typedef CFDictionaryRef (*IOReportCreateSamplesFn)(CFTypeRef, CFMutableDictionaryRef, CFTypeRef);
typedef CFDictionaryRef (*IOReportCreateSamplesDeltaFn)(CFDictionaryRef, CFDictionaryRef, CFTypeRef);
typedef int (*IOReportIterateFn)(CFDictionaryRef, int (^)(CFDictionaryRef));
typedef CFStringRef (*IOReportChannelGetGroupFn)(CFDictionaryRef);
typedef CFStringRef (*IOReportChannelGetChannelNameFn)(CFDictionaryRef);
typedef CFStringRef (*IOReportChannelGetUnitLabelFn)(CFDictionaryRef);
typedef int64_t (*IOReportSimpleGetIntegerValueFn)(CFDictionaryRef, int32_t);
typedef int32_t (*IOReportStateGetCountFn)(CFDictionaryRef);
typedef CFStringRef (*IOReportStateGetNameForIndexFn)(CFDictionaryRef, int32_t);
typedef int64_t (*IOReportStateGetResidencyFn)(CFDictionaryRef, int32_t);

#define MAX_DVFS_STATES 64

typedef struct {
    BOOL   initialized;
    BOOL   available;
    IOReportCreateSamplesFn      createSamples;
    IOReportCreateSamplesDeltaFn createDelta;
    IOReportIterateFn            iterate;
    IOReportChannelGetGroupFn    getGroup;
    IOReportChannelGetChannelNameFn getName;
    IOReportChannelGetUnitLabelFn   getUnit;
    IOReportSimpleGetIntegerValueFn getInt;
    IOReportStateGetCountFn         stateCount;
    IOReportStateGetNameForIndexFn  stateName;
    IOReportStateGetResidencyFn     stateRes;

    CFTypeRef              sub;
    CFMutableDictionaryRef subbed;
    CFDictionaryRef        prevSample;
    CFAbsoluteTime         prevTime;

    int    eFreqCount;
    double eFreqsMHz[MAX_DVFS_STATES];
    int    pFreqCount;
    double pFreqsMHz[MAX_DVFS_STATES];
    int    gFreqCount;
    double gFreqsMHz[MAX_DVFS_STATES];
} IOReportCtx;

static IOReportCtx gIOR = {0};

static int parsePMGRTable(NSData *data, double *outMHz, int maxN, BOOL skipZero) {
    if (!data || data.length < 8) return 0;
    const uint8_t *buf = (const uint8_t *)data.bytes;
    NSUInteger len = data.length;
    int n = 0;
    for (NSUInteger off = 0; off + 8 <= len && n < maxN; off += 8) {
        uint32_t hz = 0;
        memcpy(&hz, buf + off, 4);
        double mhz = (double)hz / 1e6;
        if (skipZero && mhz <= 0.1) continue;
        outMHz[n++] = mhz;
    }
    return n;
}

static void loadPMGRFreqs(void) {
    io_iterator_t iter = 0;
    if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("AppleARMIODevice"), &iter) != kIOReturnSuccess)
        return;
    io_service_t svc;
    while ((svc = IOIteratorNext(iter)) != 0) {
        io_name_t name = {0};
        if (IORegistryEntryGetName(svc, name) == kIOReturnSuccess && strcmp(name, "pmgr") == 0) {
            CFMutableDictionaryRef props = NULL;
            if (IORegistryEntryCreateCFProperties(svc, &props, kCFAllocatorDefault, 0) == kIOReturnSuccess && props) {
                NSDictionary *dict = (__bridge NSDictionary *)props;
                NSData *eData = dict[@"voltage-states1-sram"];
                NSData *pData = dict[@"voltage-states5-sram"];
                NSData *gData = dict[@"voltage-states9"];
                gIOR.eFreqCount = parsePMGRTable(eData, gIOR.eFreqsMHz, MAX_DVFS_STATES, YES);
                gIOR.pFreqCount = parsePMGRTable(pData, gIOR.pFreqsMHz, MAX_DVFS_STATES, YES);
                gIOR.gFreqCount = parsePMGRTable(gData, gIOR.gFreqsMHz, MAX_DVFS_STATES, YES);
                CFRelease(props);
            }
            IOObjectRelease(svc);
            break;
        }
        IOObjectRelease(svc);
    }
    IOObjectRelease(iter);
}

static void ioReportInitOnce(void) {
    if (gIOR.initialized) return;
    gIOR.initialized = YES;

    loadPMGRFreqs();

    void *h = dlopen("/usr/lib/libIOReport.dylib", RTLD_NOW);
    if (!h) return;

    IOReportCopyChannelsInGroupFn copyCh = dlsym(h, "IOReportCopyChannelsInGroup");
    IOReportMergeChannelsFn mergeCh      = dlsym(h, "IOReportMergeChannels");
    IOReportCreateSubscriptionFn createSub = dlsym(h, "IOReportCreateSubscription");
    gIOR.createSamples = dlsym(h, "IOReportCreateSamples");
    gIOR.createDelta   = dlsym(h, "IOReportCreateSamplesDelta");
    gIOR.iterate       = dlsym(h, "IOReportIterate");
    gIOR.getGroup      = dlsym(h, "IOReportChannelGetGroup");
    gIOR.getName       = dlsym(h, "IOReportChannelGetChannelName");
    gIOR.getUnit       = dlsym(h, "IOReportChannelGetUnitLabel");
    gIOR.getInt        = dlsym(h, "IOReportSimpleGetIntegerValue");
    gIOR.stateCount    = dlsym(h, "IOReportStateGetCount");
    gIOR.stateName     = dlsym(h, "IOReportStateGetNameForIndex");
    gIOR.stateRes      = dlsym(h, "IOReportStateGetResidency");

    if (!copyCh || !mergeCh || !createSub || !gIOR.createSamples || !gIOR.createDelta ||
        !gIOR.iterate || !gIOR.getGroup || !gIOR.getName || !gIOR.stateCount ||
        !gIOR.stateName || !gIOR.stateRes) {
        return;
    }

    CFDictionaryRef chEnergy = copyCh(CFSTR("Energy Model"), NULL, 0, 0, 0);
    CFDictionaryRef chCPU    = copyCh(CFSTR("CPU Stats"), CFSTR("CPU Core Performance States"), 0, 0, 0);
    CFDictionaryRef chGPU    = copyCh(CFSTR("GPU Stats"), CFSTR("GPU Performance States"), 0, 0, 0);

    CFMutableDictionaryRef merged = NULL;
    if (chEnergy) {
        merged = CFDictionaryCreateMutableCopy(kCFAllocatorDefault, 0, chEnergy);
        CFRelease(chEnergy);
    } else if (chCPU) {
        merged = CFDictionaryCreateMutableCopy(kCFAllocatorDefault, 0, chCPU);
        CFRelease(chCPU);
        chCPU = NULL;
    }
    if (!merged) {
        if (chCPU) CFRelease(chCPU);
        if (chGPU) CFRelease(chGPU);
        return;
    }
    if (chCPU) { mergeCh(merged, chCPU, NULL); CFRelease(chCPU); }
    if (chGPU) { mergeCh(merged, chGPU, NULL); CFRelease(chGPU); }

    CFMutableDictionaryRef subbed = NULL;
    CFTypeRef sub = createSub(NULL, merged, &subbed, 0, NULL);
    CFRelease(merged);
    if (!sub || !subbed) {
        if (sub) CFRelease(sub);
        if (subbed) CFRelease(subbed);
        return;
    }

    gIOR.sub = sub;
    gIOR.subbed = subbed;
    gIOR.available = YES;
}

static double energyToJoules(int64_t val, NSString *unit) {
    if (val <= 0) return 0.0;
    if (!unit) return (double)val / 1e3;
    NSString *u = [unit stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];
    if ([u isEqualToString:@"nJ"]) return (double)val / 1e9;
    if ([u isEqualToString:@"uJ"] || [u isEqualToString:@"µJ"]) return (double)val / 1e6;
    if ([u isEqualToString:@"mJ"]) return (double)val / 1e3;
    if ([u isEqualToString:@"J"])  return (double)val;
    return (double)val / 1e3;
}

static BOOL isIdleStateName(NSString *sn) {
    if (!sn) return YES;
    return [sn isEqualToString:@"IDLE"] || [sn isEqualToString:@"OFF"] || [sn isEqualToString:@"DOWN"];
}

static void readIOReportInto(AeraFastSampleC *out) {
    ioReportInitOnce();
    if (!gIOR.available) return;

    if (gIOR.pFreqCount > 0) out->p_core_max_ghz = gIOR.pFreqsMHz[gIOR.pFreqCount - 1] / 1000.0;
    if (gIOR.eFreqCount > 0) out->e_core_max_ghz = gIOR.eFreqsMHz[gIOR.eFreqCount - 1] / 1000.0;
    if (gIOR.gFreqCount > 0) out->gpu_max_freq_mhz = gIOR.gFreqsMHz[gIOR.gFreqCount - 1];

    CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
    if (gIOR.prevSample == NULL) {
        gIOR.prevSample = gIOR.createSamples(gIOR.sub, gIOR.subbed, NULL);
        gIOR.prevTime = now;
        usleep(120000); // One-time 120ms cold baseline so first frame already has real freq/W
        now = CFAbsoluteTimeGetCurrent();
    }

    double dt = now - gIOR.prevTime;
    if (dt < 0.05) {
        usleep(60000);
        now = CFAbsoluteTimeGetCurrent();
        dt = now - gIOR.prevTime;
    }

    CFDictionaryRef cur = gIOR.createSamples(gIOR.sub, gIOR.subbed, NULL);
    if (!cur) return;

    CFDictionaryRef delta = gIOR.createDelta(gIOR.prevSample, cur, NULL);
    CFRelease(gIOR.prevSample);
    gIOR.prevSample = cur;
    gIOR.prevTime = now;

    if (!delta) return;

    __block double pFreqSum = 0, pFreqWeight = 0;
    __block double eFreqSum = 0, eFreqWeight = 0;
    __block double gpuActivePct = 0, gpuFreqMHz = 0;
    __block double gpuJoules = 0, cpuJoules = 0;

    gIOR.iterate(delta, ^int(CFDictionaryRef ch) {
        NSString *grp  = (__bridge NSString *)gIOR.getGroup(ch);
        NSString *name = (__bridge NSString *)gIOR.getName(ch);
        if (!grp || !name) return 0;

        if ([grp isEqualToString:@"Energy Model"]) {
            NSString *unit = gIOR.getUnit ? (__bridge NSString *)gIOR.getUnit(ch) : @"mJ";
            int64_t val = gIOR.getInt ? gIOR.getInt(ch, 0) : 0;
            if ([name isEqualToString:@"GPU Energy"] || [name isEqualToString:@"GPU"]) {
                double j = energyToJoules(val, unit);
                if (j > gpuJoules) gpuJoules = j;
            } else if ([name isEqualToString:@"CPU Energy"]) {
                double j = energyToJoules(val, unit);
                if (j > cpuJoules) cpuJoules = j;
            }
            return 0;
        }

        if ([grp isEqualToString:@"GPU Stats"] && [name isEqualToString:@"GPUPH"]) {
            int32_t n = gIOR.stateCount(ch);
            double total = 0, active = 0, weightedFreq = 0;
            int activeIdx = 0;
            for (int32_t i = 0; i < n; i++) {
                NSString *sn = (__bridge NSString *)gIOR.stateName(ch, i);
                int64_t r = gIOR.stateRes(ch, i);
                if (r < 0) r = 0;
                total += (double)r;
                if (!isIdleStateName(sn)) {
                    active += (double)r;
                    if (activeIdx < gIOR.gFreqCount) {
                        weightedFreq += (double)r * gIOR.gFreqsMHz[activeIdx];
                    }
                    activeIdx++;
                }
            }
            if (total > 0) {
                gpuActivePct = (active / total) * 100.0;
                if (active > 0 && weightedFreq > 0) {
                    gpuFreqMHz = weightedFreq / active;
                }
            }
            return 0;
        }

        if ([grp isEqualToString:@"CPU Stats"]) {
            BOOL isE = [name hasPrefix:@"ECPU"];
            BOOL isP = [name hasPrefix:@"PCPU"];
            if (!isE && !isP) return 0;
            // Skip cluster-level duplicates if core-numbered channels exist (e.g., ECPU0..3 vs ECPU)
            if (name.length <= 4) return 0;

            double *table = isE ? gIOR.eFreqsMHz : gIOR.pFreqsMHz;
            int tableLen  = isE ? gIOR.eFreqCount : gIOR.pFreqCount;
            if (tableLen <= 0) return 0;

            int32_t n = gIOR.stateCount(ch);
            double activeSum = 0, freqAccum = 0;
            int activeIdx = 0;
            for (int32_t i = 0; i < n; i++) {
                NSString *sn = (__bridge NSString *)gIOR.stateName(ch, i);
                int64_t r = gIOR.stateRes(ch, i);
                if (r < 0) r = 0;
                if (!isIdleStateName(sn)) {
                    if (activeIdx < tableLen) {
                        freqAccum += (double)r * table[activeIdx];
                        activeSum += (double)r;
                    }
                    activeIdx++;
                }
            }
            if (activeSum > 0) {
                if (isE) {
                    eFreqSum += freqAccum;
                    eFreqWeight += activeSum;
                } else {
                    pFreqSum += freqAccum;
                    pFreqWeight += activeSum;
                }
            }
        }
        return 0;
    });

    CFRelease(delta);

    if (pFreqWeight > 0) out->p_core_freq_ghz = (pFreqSum / pFreqWeight) / 1000.0;
    if (eFreqWeight > 0) out->e_core_freq_ghz = (eFreqSum / eFreqWeight) / 1000.0;
    out->gpu_usage_pct = fmin(100.0, fmax(0.0, gpuActivePct));
    out->gpu_freq_mhz  = gpuFreqMHz;
    if (dt > 0) {
        if (gpuJoules > 0) out->gpu_power_w = gpuJoules / dt;
        if (cpuJoules > 0) out->cpu_power_w = cpuJoules / dt;
    }
}

// ==================== 3. APPLE SMART BATTERY + POWER TELEMETRY ====================

static int64_t numToSignedInt64(id obj) {
    if (![obj isKindOfClass:[NSNumber class]]) return 0;
    // IOKit stores negative 64-bit numbers as unsigned 64-bit two's complement
    uint64_t u = [(NSNumber *)obj unsignedLongLongValue];
    return (int64_t)u;
}

static void readBatteryInto(AeraFastSampleC *out) {
    io_service_t svc = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("AppleSmartBattery"));
    if (!svc) return;

    CFMutableDictionaryRef props = NULL;
    if (IORegistryEntryCreateCFProperties(svc, &props, kCFAllocatorDefault, 0) != kIOReturnSuccess || !props) {
        IOObjectRelease(svc);
        return;
    }
    IOObjectRelease(svc);

    NSDictionary *d = (__bridge NSDictionary *)props;
    BOOL installed = [d[@"BatteryInstalled"] boolValue];
    out->bat_present = installed ? 1 : 0;
    out->bat_cycle_count = [d[@"CycleCount"] intValue];
    out->external_connected = [d[@"ExternalConnected"] boolValue] ? 1 : 0;
    out->is_charging = [d[@"IsCharging"] boolValue] ? 1 : 0;
    out->fully_charged = [d[@"FullyCharged"] boolValue] ? 1 : 0;

    // Temperature
    double rawTemp = [d[@"Temperature"] doubleValue];
    if (rawTemp > 2000.0 && rawTemp < 4000.0) {
        out->bat_temp_c = (rawTemp / 10.0) - 273.15;
    } else if (rawTemp > 100.0 && rawTemp < 1000.0) {
        out->bat_temp_c = rawTemp / 10.0;
    }

    // BatteryData (FullChargeCapacity / DesignCapacity in mAh)
    NSDictionary *bdata = [d[@"BatteryData"] isKindOfClass:[NSDictionary class]] ? d[@"BatteryData"] : nil;
    int maxCap = [bdata[@"FullChargeCapacity"] intValue];
    if (maxCap <= 0) maxCap = [bdata[@"AppleRawMaxCapacity"] intValue];
    if (maxCap <= 0) maxCap = [d[@"AppleRawMaxCapacity"] intValue];
    int designCap = [bdata[@"DesignCapacity"] intValue];
    if (designCap <= 0) designCap = [d[@"DesignCapacity"] intValue];
    int nominalCap = [bdata[@"NominalChargeCapacity"] intValue];
    if (nominalCap <= 0) nominalCap = [d[@"NominalChargeCapacity"] intValue];
    out->bat_max_cap_mah = maxCap;
    out->bat_design_cap_mah = designCap;
    int healthNum = nominalCap > maxCap ? nominalCap : maxCap;
    if (healthNum > 0 && designCap > 0) {
        double pct = ((double)healthNum / (double)designCap) * 100.0;
        if (pct > 100.0) pct = 100.0;
        out->bat_health_pct = pct;
    }

    // PowerTelemetryData (exact Apple Silicon mV / mA / mW rails)
    NSDictionary *pt = [d[@"PowerTelemetryData"] isKindOfClass:[NSDictionary class]] ? d[@"PowerTelemetryData"] : nil;
    if (pt) {
        double vInMV = [pt[@"SystemVoltageIn"] doubleValue];
        double iInMA = [pt[@"SystemCurrentIn"] doubleValue];
        double pInMW = [pt[@"SystemPowerIn"] doubleValue];
        double loadMW = [pt[@"SystemLoad"] doubleValue];
        int64_t batPMW = numToSignedInt64(pt[@"BatteryPower"]);

        if (vInMV > 0 && vInMV < 100000) out->adapter_volts = vInMV / 1000.0;
        if (iInMA >= 0 && iInMA < 30000) out->adapter_amps = iInMA / 1000.0;
        if (pInMW > 0 && pInMW < 500000) out->adapter_power_in_w = pInMW / 1000.0;
        if (loadMW > 0 && loadMW < 500000) out->sys_load_w = loadMW / 1000.0;
        if (llabs(batPMW) < 250000) out->bat_power_w = (double)batPMW / 1000.0;
    }

    // Fallback battery power from Voltage (mV) * InstantAmperage (mA)
    if (fabs(out->bat_power_w) < 0.001) {
        double mv = [d[@"Voltage"] doubleValue];
        int64_t ma = numToSignedInt64(d[@"InstantAmperage"]);
        if (ma == 0) ma = numToSignedInt64(d[@"Amperage"]);
        if (mv > 0 && ma != 0) {
            out->bat_power_w = (mv * (double)ma) / 1e6;
        }
    }

    // AdapterDetails (Rated Watts + Name)
    NSDictionary *ad = [d[@"AdapterDetails"] isKindOfClass:[NSDictionary class]] ? d[@"AdapterDetails"] : nil;
    if (ad) {
        out->adapter_rated_w = [ad[@"Watts"] intValue];
        NSString *name = [ad[@"Name"] isKindOfClass:[NSString class]] ? ad[@"Name"] : nil;
        if (name.length > 0) {
            NSString *trimmed = [name stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
            strncpy(out->adapter_name, trimmed.UTF8String, sizeof(out->adapter_name) - 1);
        }
    }

    CFRelease(props);
}

// ==================== 4. COREWLAN (WI-FI SIGNAL, PHY, BAND, TX RATE) ====================

static void readWiFiInto(AeraFastSampleC *out) {
    CWInterface *iface = [CWWiFiClient sharedWiFiClient].interface;
    if (!iface || !iface.powerOn) return;

    NSInteger rssi = iface.rssiValue;
    double txRate = iface.transmitRate;
    if (rssi == 0 && txRate <= 0) return;

    out->wifi_connected = 1;
    out->wifi_rssi = (int)rssi;
    out->wifi_noise = (int)iface.noiseMeasurement;
    out->wifi_tx_rate_mbps = txRate;

    if (iface.interfaceName.length > 0) {
        strncpy(out->wifi_iface, iface.interfaceName.UTF8String, sizeof(out->wifi_iface) - 1);
    }

    const char *phy = "Wi-Fi";
    switch ((NSInteger)iface.activePHYMode) {
        case 1: phy = "802.11a"; break;
        case 2: phy = "802.11b"; break;
        case 3: phy = "802.11g"; break;
        case 4: phy = "Wi-Fi 4"; break;
        case 5: phy = "Wi-Fi 5"; break;
        case 6: phy = "Wi-Fi 6"; break;
        case 7: phy = "Wi-Fi 7"; break;
        default: break;
    }
    strncpy(out->wifi_phy_mode, phy, sizeof(out->wifi_phy_mode) - 1);

    CWChannel *ch = iface.wlanChannel;
    if (ch) {
        out->wifi_channel = (int)ch.channelNumber;
        const char *band = "";
        switch ((NSInteger)ch.channelBand) {
            case 1: band = "2.4 GHz"; break;
            case 2: band = "5 GHz"; break;
            case 3: band = "6 GHz"; break;
            default: break;
        }
        strncpy(out->wifi_band, band, sizeof(out->wifi_band) - 1);

        int width = 0;
        switch ((NSInteger)ch.channelWidth) {
            case 1: width = 20; break;
            case 2: width = 40; break;
            case 3: width = 80; break;
            case 4: width = 160; break;
            default: break;
        }
        out->wifi_width_mhz = width;
    }
}

// ==================== 5. NVME S.M.A.R.T. (HEALTH %, TBW, TBR, TEMP) ====================

void aeraHWReadNVMe(AeraNVMeSmartC *out) {
    if (!out) return;
    memset(out, 0, sizeof(*out));
    @autoreleasepool {
        // Read SSD model from AppleANS3 / IONVMeController
        const char *ctrlClasses[] = { "AppleANS3CGv2Controller", "AppleANS3NVMeController", "IONVMeController", NULL };
        for (int c = 0; ctrlClasses[c] && out->model[0] == 0; c++) {
            io_service_t ctrl = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching(ctrlClasses[c]));
            if (ctrl) {
                CFTypeRef m = IORegistryEntryCreateCFProperty(ctrl, CFSTR("Model Number"), kCFAllocatorDefault, 0);
                if (m && CFGetTypeID(m) == CFStringGetTypeID()) {
                    NSString *ms = [(__bridge NSString *)m stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
                    strncpy(out->model, ms.UTF8String, sizeof(out->model) - 1);
                }
                if (m) CFRelease(m);
                IOObjectRelease(ctrl);
            }
        }

        const char *devClasses[] = { "IOEmbeddedNVMeBlockDevice", "IONVMeBlockStorageDevice", NULL };
        for (int c = 0; devClasses[c] && !out->available; c++) {
            io_iterator_t iter = 0;
            if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching(devClasses[c]), &iter) != kIOReturnSuccess)
                continue;
            io_service_t svc;
            while ((svc = IOIteratorNext(iter)) != 0) {
                IOCFPlugInInterface **plugIn = NULL;
                SInt32 score = 0;
                kern_return_t kr = IOCreatePlugInInterfaceForService(svc, kIONVMeSMARTUserClientTypeID, kIOCFPlugInInterfaceID, &plugIn, &score);
                if (kr == kIOReturnSuccess && plugIn) {
                    IONVMeSMARTInterface **smart = NULL;
                    HRESULT hr = (*plugIn)->QueryInterface(plugIn, CFUUIDGetUUIDBytes(kIONVMeSMARTInterfaceID), (LPVOID *)&smart);
                    if (hr == S_OK && smart) {
                        NVMeSMARTData data = {0};
                        if ((*smart)->SMARTReadData(smart, &data) == kIOReturnSuccess) {
                            int health = 100 - (int)data.PERCENTAGE_USED;
                            if (health < 0) health = 0;
                            if (health > 100) health = 100;
                            uint64_t writtenLo = 0, readLo = 0, pohLo = 0;
                            memcpy(&writtenLo, data.DATA_UNITS_WRITTEN, 8);
                            memcpy(&readLo, data.DATA_UNITS_READ, 8);
                            memcpy(&pohLo, data.POWER_ON_HOURS, 8);
                            out->available = 1;
                            out->health_pct = health;
                            out->written_tb = (double)writtenLo * 512000.0 / 1e12;
                            out->read_tb    = (double)readLo * 512000.0 / 1e12;
                            out->temp_c     = (double)data.TEMPERATURE - 273.15;
                            out->spare_pct  = (int)data.AVAILABLE_SPARE;
                            out->power_on_hours = pohLo;
                        }
                        (*smart)->Release(smart);
                    }
                    IODestroyPlugInInterface(plugIn);
                }
                IOObjectRelease(svc);
                if (out->available) break;
            }
            IOObjectRelease(iter);
        }
    }
}

void aeraHWReadFast(AeraFastSampleC *out) {
    if (!out) return;
    memset(out, 0, sizeof(*out));
    @autoreleasepool {
        readSMCInto(out);
        readIOReportInto(out);
        readBatteryInto(out);
        readWiFiInto(out);
    }
}
