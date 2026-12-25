//go:build darwin

package macos

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

@interface AeraMenuBarController : NSObject
@property (nonatomic, strong) NSStatusItem *statusItem;
@property (nonatomic, strong) NSPopover *popover;
@property (nonatomic, strong) NSTextField *headerScoreLabel;
@property (nonatomic, strong) NSTextField *cpuValueLabel;
@property (nonatomic, strong) NSTextField *memValueLabel;
@property (nonatomic, strong) NSTextField *diskValueLabel;
@property (nonatomic, strong) NSTextField *netValueLabel;
@property (nonatomic, strong) NSTextField *powerValueLabel;
@property (nonatomic, assign) BOOL enabled;
@end

@implementation AeraMenuBarController

+ (instancetype)shared {
    static AeraMenuBarController *inst = nil;
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        inst = [[AeraMenuBarController alloc] init];
    });
    return inst;
}

- (NSTextField *)makeLabel:(NSString *)text font:(NSFont *)font color:(NSColor *)color align:(NSTextAlignment)align {
    NSTextField *tf = [NSTextField labelWithString:text];
    tf.font = font;
    tf.textColor = color;
    tf.alignment = align;
    tf.lineBreakMode = NSLineBreakByTruncatingTail;
    return tf;
}

- (void)ensurePopover {
    if (self.popover != nil) return;

    NSViewController *vc = [[NSViewController alloc] init];
    NSRect frame = NSMakeRect(0, 0, 276, 232);
    NSVisualEffectView *root = [[NSVisualEffectView alloc] initWithFrame:frame];
    root.blendingMode = NSVisualEffectBlendingModeBehindWindow;
    root.state = NSVisualEffectStateActive;
    if (@available(macOS 10.14, *)) {
        root.material = NSVisualEffectMaterialHUDWindow;
        root.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    }

    NSColor *snow = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *muted = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.62];
    NSColor *pine = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];

    NSTextField *title = [self makeLabel:@"☽ Aera" font:[NSFont systemFontOfSize:13 weight:NSFontWeightSemibold] color:snow align:NSTextAlignmentLeft];
    title.frame = NSMakeRect(16, 198, 120, 20);
    [root addSubview:title];

    self.headerScoreLabel = [self makeLabel:@"—/100" font:[NSFont monospacedDigitSystemFontOfSize:12 weight:NSFontWeightSemibold] color:pine align:NSTextAlignmentRight];
    self.headerScoreLabel.frame = NSMakeRect(150, 198, 110, 20);
    [root addSubview:self.headerScoreLabel];

    NSBox *sepTop = [[NSBox alloc] initWithFrame:NSMakeRect(16, 190, 244, 1)];
    sepTop.boxType = NSBoxSeparator;
    [root addSubview:sepTop];

    NSArray<NSString *> *keys = @[@"处理器", @"内存", @"可用空间", @"网络", @"电池与功耗"];
    NSMutableArray<NSTextField *> *valFields = [NSMutableArray array];
    for (NSUInteger i = 0; i < keys.count; i++) {
        CGFloat y = 160 - (CGFloat)i * 25;
        NSTextField *kLabel = [self makeLabel:keys[i] font:[NSFont systemFontOfSize:12 weight:NSFontWeightRegular] color:muted align:NSTextAlignmentLeft];
        kLabel.frame = NSMakeRect(16, y, 86, 18);
        [root addSubview:kLabel];

        NSTextField *vLabel = [self makeLabel:@"—" font:[NSFont monospacedDigitSystemFontOfSize:12 weight:NSFontWeightMedium] color:snow align:NSTextAlignmentRight];
        vLabel.frame = NSMakeRect(104, y, 156, 18);
        [root addSubview:vLabel];
        [valFields addObject:vLabel];
    }
    self.cpuValueLabel = valFields[0];
    self.memValueLabel = valFields[1];
    self.diskValueLabel = valFields[2];
    self.netValueLabel = valFields[3];
    self.powerValueLabel = valFields[4];

    NSBox *sepBot = [[NSBox alloc] initWithFrame:NSMakeRect(16, 48, 244, 1)];
    sepBot.boxType = NSBoxSeparator;
    [root addSubview:sepBot];

    NSButton *openBtn = [NSButton buttonWithTitle:@"打开主窗口" target:self action:@selector(openMainWindow:)];
    openBtn.bezelStyle = NSBezelStyleRounded;
    openBtn.frame = NSMakeRect(14, 12, 148, 28);
    [root addSubview:openBtn];

    NSButton *quitBtn = [NSButton buttonWithTitle:@"退出" target:self action:@selector(quitApp:)];
    quitBtn.bezelStyle = NSBezelStyleRounded;
    quitBtn.frame = NSMakeRect(172, 12, 90, 28);
    [root addSubview:quitBtn];

    vc.view = root;

    NSPopover *pop = [[NSPopover alloc] init];
    pop.contentSize = frame.size;
    pop.behavior = NSPopoverBehaviorTransient;
    pop.animates = YES;
    pop.contentViewController = vc;
    if (@available(macOS 10.14, *)) {
        pop.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    }
    self.popover = pop;
}

- (void)setEnabledState:(BOOL)on {
    if (on == self.enabled) return;
    self.enabled = on;
    if (on) {
        self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
        if (self.statusItem.button != nil) {
            self.statusItem.button.font = [NSFont monospacedDigitSystemFontOfSize:11.5 weight:NSFontWeightMedium];
            self.statusItem.button.title = @"☽ Aera";
            self.statusItem.button.target = self;
            self.statusItem.button.action = @selector(togglePopover:);
        }
        [self ensurePopover];
    } else {
        if (self.popover != nil && self.popover.isShown) {
            [self.popover close];
        }
        if (self.statusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:self.statusItem];
            self.statusItem = nil;
        }
    }
}

- (void)togglePopover:(id)sender {
    if (self.popover == nil || self.statusItem.button == nil) return;
    if (self.popover.isShown) {
        [self.popover performClose:sender];
    } else {
        [self.popover showRelativeToRect:self.statusItem.button.bounds
                                  ofView:self.statusItem.button
                           preferredEdge:NSRectEdgeMinY];
        [[NSApplication sharedApplication] activateIgnoringOtherApps:YES];
    }
}

- (void)openMainWindow:(id)sender {
    if (self.popover.isShown) {
        [self.popover performClose:sender];
    }
    NSApplication *app = [NSApplication sharedApplication];
    [app activateIgnoringOtherApps:YES];
    for (NSWindow *win in app.windows) {
        if ([win canBecomeMainWindow]) {
            [win makeKeyAndOrderFront:nil];
        }
    }
}

- (void)quitApp:(id)sender {
    if (self.popover.isShown) {
        [self.popover performClose:sender];
    }
    [[NSApplication sharedApplication] terminate:nil];
}

- (void)updateTitle:(NSString *)title
              score:(NSString *)score
                cpu:(NSString *)cpu
                mem:(NSString *)mem
               disk:(NSString *)disk
                net:(NSString *)net
              power:(NSString *)power {
    if (!self.enabled || self.statusItem == nil) return;
    if (self.statusItem.button != nil) {
        self.statusItem.button.title = title;
    }
    if (self.headerScoreLabel != nil) self.headerScoreLabel.stringValue = score;
    if (self.cpuValueLabel != nil) self.cpuValueLabel.stringValue = cpu;
    if (self.memValueLabel != nil) self.memValueLabel.stringValue = mem;
    if (self.diskValueLabel != nil) self.diskValueLabel.stringValue = disk;
    if (self.netValueLabel != nil) self.netValueLabel.stringValue = net;
    if (self.powerValueLabel != nil) self.powerValueLabel.stringValue = power;
}

@end

static void aeraSetMenuBarEnabled(int on) {
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            [[AeraMenuBarController shared] setEnabledState:(on != 0)];
        }
    });
}

static void aeraUpdateMenuBar(
    const char *titleC,
    const char *scoreC,
    const char *cpuC,
    const char *memC,
    const char *diskC,
    const char *netC,
    const char *powerC
) {
    NSString *title = titleC ? [NSString stringWithUTF8String:titleC] : @"☽ Aera";
    NSString *score = scoreC ? [NSString stringWithUTF8String:scoreC] : @"—";
    NSString *cpu = cpuC ? [NSString stringWithUTF8String:cpuC] : @"—";
    NSString *mem = memC ? [NSString stringWithUTF8String:memC] : @"—";
    NSString *disk = diskC ? [NSString stringWithUTF8String:diskC] : @"—";
    NSString *net = netC ? [NSString stringWithUTF8String:netC] : @"—";
    NSString *power = powerC ? [NSString stringWithUTF8String:powerC] : @"—";

    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            [[AeraMenuBarController shared] updateTitle:title
                                                  score:score
                                                    cpu:cpu
                                                    mem:mem
                                                   disk:disk
                                                    net:net
                                                  power:power];
        }
    });
}
*/
import "C"
import (
	"sync/atomic"
	"unsafe"
)

var menuBarActive atomic.Bool

// SetMenuBarEnabled toggles Aera's opt-in macOS top menu bar monitor & frosted popover (off by default).
func SetMenuBarEnabled(enabled bool) {
	menuBarActive.Store(enabled)
	if enabled {
		C.aeraSetMenuBarEnabled(1)
	} else {
		C.aeraSetMenuBarEnabled(0)
	}
}

// UpdateMenuBarMetrics pushes live telemetry text to the active NSStatusItem & NSPopover.
func UpdateMenuBarMetrics(title, score, cpu, mem, disk, net, power string) {
	if !menuBarActive.Load() {
		return
	}
	ct := C.CString(title)
	cs := C.CString(score)
	cc := C.CString(cpu)
	cm := C.CString(mem)
	cd := C.CString(disk)
	cn := C.CString(net)
	cp := C.CString(power)
	defer func() {
		C.free(unsafe.Pointer(ct))
		C.free(unsafe.Pointer(cs))
		C.free(unsafe.Pointer(cc))
		C.free(unsafe.Pointer(cm))
		C.free(unsafe.Pointer(cd))
		C.free(unsafe.Pointer(cn))
		C.free(unsafe.Pointer(cp))
	}()
	C.aeraUpdateMenuBar(ct, cs, cc, cm, cd, cn, cp)
}
