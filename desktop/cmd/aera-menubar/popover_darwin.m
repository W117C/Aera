#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import "bridge_darwin.h"

// ==================== AERA ORIGINAL CELESTIAL OBSERVATORY VIEWS ====================

// Signature Aera Celestial Orb: live lunar phase + tilted astrolabe orbital ring + luminous star node
@interface AeraCelestialOrbView : NSView
@property (nonatomic, assign) NSInteger healthScore;
@end

@implementation AeraCelestialOrbView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    CGFloat w = self.bounds.size.width;
    CGFloat h = self.bounds.size.height;
    NSPoint c = NSMakePoint(w / 2.0, h / 2.0);
    CGFloat r = MIN(w, h) * 0.28;

    NSColor *accent = (self.healthScore < 60)
        ? [NSColor colorWithSRGBRed:0.941 green:0.541 blue:0.541 alpha:1.0]  // Blush
        : ((self.healthScore < 80)
            ? [NSColor colorWithSRGBRed:0.914 green:0.635 blue:0.231 alpha:1.0]  // Amber
            : [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0]); // Pine

    // Soft outer corona halo
    NSGradient *halo = [[NSGradient alloc] initWithStartingColor:[accent colorWithAlphaComponent:0.26]
                                                     endingColor:[accent colorWithAlphaComponent:0.0]];
    [halo drawFromCenter:c radius:r * 0.6 toCenter:c radius:MIN(w, h) * 0.49 options:0];

    // Tilted celestial astrolabe orbit ring
    NSGraphicsContext *gc = [NSGraphicsContext currentContext];
    [gc saveGraphicsState];
    NSAffineTransform *xf = [NSAffineTransform transform];
    [xf translateXBy:c.x yBy:c.y];
    [xf rotateByDegrees:-22.0];
    [xf concat];

    NSBezierPath *orbit = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(-r * 1.65, -r * 0.62, r * 3.30, r * 1.24)];
    orbit.lineWidth = 1.15;
    [[accent colorWithAlphaComponent:0.62] setStroke];
    [orbit stroke];

    // Orbiting luminous star dot
    NSBezierPath *star = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(r * 1.25, -r * 0.56, 3.6, 3.6)];
    [[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.96] setFill];
    [star fill];
    [gc restoreGraphicsState];

    // Dark side of lunar sphere
    NSBezierPath *moonBg = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(c.x - r, c.y - r, r * 2, r * 2)];
    [[NSColor colorWithSRGBRed:0.12 green:0.16 blue:0.26 alpha:1.0] setFill];
    [moonBg fill];

    // Lit lunar phase (crescent -> gibbous driven by healthScore 0..100)
    [gc saveGraphicsState];
    [moonBg addClip];
    double phase = MAX(0.18, MIN(0.96, (double)self.healthScore / 100.0));
    CGFloat offsetX = (1.0 - phase) * r * 1.55;
    NSBezierPath *lit = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(c.x - r + offsetX * 0.35, c.y - r, r * 2, r * 2)];
    [[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.95] setFill];
    [lit fill];

    // Soft lunar terminator shadow carve on left
    if (phase < 0.92) {
        NSBezierPath *cut = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(c.x - r * 2.0 + (1.0 - phase) * r * 1.65, c.y - r * 1.1, r * 2.0, r * 2.2)];
        [[NSColor colorWithSRGBRed:0.10 green:0.14 blue:0.24 alpha:0.92] setFill];
        [cut fill];
    }
    [gc restoreGraphicsState];

    // Crisp lunar rim highlight
    moonBg.lineWidth = 0.85;
    [[accent colorWithAlphaComponent:0.55] setStroke];
    [moonBg stroke];
}
@end

@interface AeraPanelCard : NSView
@property (nonatomic, copy) NSString *tapTag;
@property (nonatomic, weak) id tapTarget;
@property (nonatomic, assign) SEL tapAction;
@end

@implementation AeraPanelCard
- (instancetype)initWithFrame:(NSRect)frame {
    self = [super initWithFrame:frame];
    if (self) {
        self.wantsLayer = YES;
        self.layer.cornerRadius = 14.0;
        self.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.055].CGColor;
        self.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.11].CGColor;
        self.layer.borderWidth = 0.75;
    }
    return self;
}

- (void)mouseDown:(NSEvent *)event {
    if (self.tapTag.length > 0 && self.tapTarget && self.tapAction) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Warc-performSelector-leaks"
        [self.tapTarget performSelector:self.tapAction withObject:self.tapTag];
#pragma clang diagnostic pop
        return;
    }
    [super mouseDown:event];
}
@end

@interface AeraFlippedView : NSView
@end
@implementation AeraFlippedView
- (BOOL)isFlipped { return YES; }
@end

@interface AeraCopyButton : NSButton
@property (nonatomic, copy) NSString *payloadText;
@end
@implementation AeraCopyButton
@end

@interface AeraCoreBarsView : NSView
@property (nonatomic, copy) NSArray<NSNumber *> *values;
@property (nonatomic, assign) NSInteger pCoreCount;
@end

@implementation AeraCoreBarsView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    NSArray<NSNumber *> *vals = self.values;
    if (vals.count == 0) return;

    CGFloat w = self.bounds.size.width;
    CGFloat h = self.bounds.size.height;
    CGFloat gap = 3.0;
    CGFloat barW = MAX(4.0, (w - gap * (vals.count - 1)) / (CGFloat)vals.count);

    NSColor *bgCol  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.09];
    NSColor *pCol   = [NSColor colorWithSRGBRed:0.424 green:0.659 blue:0.973 alpha:0.95];
    NSColor *eCol   = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:0.95];
    NSColor *hotCol = [NSColor colorWithSRGBRed:0.941 green:0.541 blue:0.541 alpha:0.98];

    for (NSUInteger i = 0; i < vals.count; i++) {
        CGFloat x = i * (barW + gap);
        NSBezierPath *track = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(x, 0, barW, h) xRadius:2.0 yRadius:2.0];
        [bgCol setFill];
        [track fill];

        double pct = MAX(8.0, MIN(100.0, vals[i].doubleValue));
        CGFloat fh = MAX(2.5, h * (pct / 100.0));
        NSColor *fill = (pct >= 85.0) ? hotCol : ((self.pCoreCount > 0 && (NSInteger)i < self.pCoreCount) ? pCol : eCol);
        NSBezierPath *bar = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(x, 0, barW, fh) xRadius:2.0 yRadius:2.0];
        [fill setFill];
        [bar fill];
    }
}
@end

@interface AeraSparklineView : NSView
@property (nonatomic, copy) NSArray<NSNumber *> *values;
@property (nonatomic, assign) double maxScale;
@property (nonatomic, strong) NSColor *strokeColor;
@end

@implementation AeraSparklineView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    NSArray<NSNumber *> *vals = self.values;
    if (vals.count < 2) return;

    CGFloat w = self.bounds.size.width;
    CGFloat h = self.bounds.size.height;
    double ceilVal = self.maxScale > 0 ? self.maxScale : 0.1;
    if (self.maxScale <= 0) {
        for (NSNumber *n in vals) {
            if (n.doubleValue > ceilVal) ceilVal = n.doubleValue;
        }
        ceilVal *= 1.2;
    }

    NSColor *stroke = self.strokeColor ?: [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSBezierPath *line = [NSBezierPath bezierPath];
    NSBezierPath *area = [NSBezierPath bezierPath];

    CGFloat step = w / (CGFloat)(vals.count - 1);
    for (NSUInteger i = 0; i < vals.count; i++) {
        double ratio = MAX(0.0, MIN(1.0, vals[i].doubleValue / ceilVal));
        CGFloat x = i * step;
        CGFloat y = 2.0 + ratio * (h - 4.0);
        if (i == 0) {
            [line moveToPoint:NSMakePoint(x, y)];
            [area moveToPoint:NSMakePoint(x, 0)];
            [area lineToPoint:NSMakePoint(x, y)];
        } else {
            [line lineToPoint:NSMakePoint(x, y)];
            [area lineToPoint:NSMakePoint(x, y)];
        }
    }
    [area lineToPoint:NSMakePoint(w, 0)];
    [area closePath];

    [[stroke colorWithAlphaComponent:0.18] setFill];
    [area fill];

    [stroke setStroke];
    line.lineWidth = 1.6;
    line.lineJoinStyle = NSLineJoinStyleRound;
    [line stroke];
}
@end

@interface AeraProgressBarView : NSView
@property (nonatomic, assign) double ratio;
@property (nonatomic, strong) NSColor *fillColor;
@end

@implementation AeraProgressBarView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    CGFloat w = self.bounds.size.width;
    CGFloat h = self.bounds.size.height;
    NSBezierPath *track = [NSBezierPath bezierPathWithRoundedRect:self.bounds xRadius:h/2.0 yRadius:h/2.0];
    [[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10] setFill];
    [track fill];

    double clamped = MAX(0.02, MIN(1.0, self.ratio));
    NSBezierPath *fill = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(0, 0, w * clamped, h) xRadius:h/2.0 yRadius:h/2.0];
    [(self.fillColor ?: [NSColor colorWithSRGBRed:0.424 green:0.659 blue:0.973 alpha:1.0]) setFill];
    [fill fill];
}
@end

@interface AeraMiniRingView : NSView
@property (nonatomic, assign) double ratio;
@property (nonatomic, strong) NSColor *ringColor;
@end

@implementation AeraMiniRingView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    CGFloat s = MIN(self.bounds.size.width, self.bounds.size.height);
    NSPoint center = NSMakePoint(self.bounds.size.width / 2.0, self.bounds.size.height / 2.0);
    CGFloat radius = s / 2.0 - 2.2;

    NSBezierPath *track = [NSBezierPath bezierPath];
    [track appendBezierPathWithArcWithCenter:center radius:radius startAngle:0 endAngle:360 clockwise:NO];
    track.lineWidth = 2.4;
    [[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.13] setStroke];
    [track stroke];

    double clamped = MAX(0.0, MIN(1.0, self.ratio));
    if (clamped > 0.01) {
        NSBezierPath *arc = [NSBezierPath bezierPath];
        [arc appendBezierPathWithArcWithCenter:center
                                        radius:radius
                                    startAngle:90
                                      endAngle:90 - 360.0 * clamped
                                     clockwise:YES];
        arc.lineWidth = 2.4;
        arc.lineCapStyle = NSLineCapStyleRound;
        [(self.ringColor ?: [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0]) setStroke];
        [arc stroke];
    }
}
@end

// ==================== MAIN CELESTIAL OBSERVATORY CONTROLLER ====================

@interface AeraStandaloneMenuController : NSObject <NSApplicationDelegate, NSPopoverDelegate>
@property (nonatomic, strong) NSStatusItem *statusItem;
@property (nonatomic, strong) NSPopover *popover;
@property (nonatomic, assign) BOOL showMetrics;
@property (nonatomic, assign) BOOL caffActive;
@property (nonatomic, assign) NSInteger activeTab; // 0=Overview, 1=Sensors, 2=Processes
@property (nonatomic, copy) NSDictionary *lastSnapshot;

// Header
@property (nonatomic, strong) AeraCelestialOrbView *orbView;
@property (nonatomic, strong) NSTextField *scoreLabel;
@property (nonatomic, strong) NSTextField *scoreDescLabel;
@property (nonatomic, strong) NSTextField *hwSummaryLabel;

// Tab switcher
@property (nonatomic, strong) NSArray<NSButton *> *tabButtons;
@property (nonatomic, strong) NSView *overviewPane;
@property (nonatomic, strong) NSScrollView *sensorsScroll;
@property (nonatomic, strong) AeraFlippedView *sensorsDocView;
@property (nonatomic, strong) NSView *procsPane;

// Tab 0: Overview Band 1 (Compute CPU + GPU)
@property (nonatomic, strong) NSTextField *cpuTag;
@property (nonatomic, strong) NSTextField *cpuPct;
@property (nonatomic, strong) AeraCoreBarsView *cpuBars;
@property (nonatomic, strong) NSTextField *cpuFooter;
@property (nonatomic, strong) NSTextField *gpuTag;
@property (nonatomic, strong) NSTextField *gpuPct;
@property (nonatomic, strong) AeraSparklineView *gpuSpark;
@property (nonatomic, strong) NSTextField *gpuFooter;

// Tab 0: Overview Band 2 (Memory + Storage dual track)
@property (nonatomic, strong) NSTextField *memPct;
@property (nonatomic, strong) NSTextField *memSub;
@property (nonatomic, strong) NSTextField *memTag;
@property (nonatomic, strong) AeraProgressBarView *memBar;
@property (nonatomic, strong) NSTextField *diskFree;
@property (nonatomic, strong) NSTextField *diskMeta;
@property (nonatomic, strong) AeraProgressBarView *diskBar;
@property (nonatomic, strong) NSTextField *diskIOFooter;

// Tab 0: Overview Band 3 (3 Pods: Net / Thermal / Battery)
@property (nonatomic, strong) NSTextField *netPrimary;
@property (nonatomic, strong) NSTextField *netSub;
@property (nonatomic, strong) NSTextField *fanPrimary;
@property (nonatomic, strong) NSTextField *fanSub;
@property (nonatomic, strong) NSTextField *batPrimary;
@property (nonatomic, strong) NSTextField *batSub;
@property (nonatomic, strong) AeraMiniRingView *batRing;

// Tab 0: Overview Top 3 preview
@property (nonatomic, strong) NSMutableArray<NSTextField *> *miniProcNames;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *miniProcMems;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *miniProcCpus;

// Tab 2: Dedicated Top 10 Processes
@property (nonatomic, strong) NSButton *procSortBtn;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *fullProcNames;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *fullProcMems;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *fullProcCpus;

// Bottom Dock
@property (nonatomic, strong) NSButton *caffeinateBtn;
@end

static AeraStandaloneMenuController *gMenuCtrl = nil;

@implementation AeraStandaloneMenuController

- (NSImage *)makeCrescentIcon {
    NSSize size = NSMakeSize(17, 17);
    NSImage *img = [NSImage imageWithSize:size flipped:NO drawingHandler:^BOOL(NSRect dst) {
        NSBezierPath *outer = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(2.5, 2.5, 12.0, 12.0)];
        NSBezierPath *cut   = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(6.2, 4.2, 10.5, 10.5)];
        [outer appendBezierPath:cut];
        [outer setWindingRule:NSWindingRuleEvenOdd];
        [[NSColor blackColor] setFill];
        [outer fill];

        NSBezierPath *star = [NSBezierPath bezierPathWithOvalInRect:NSMakeRect(12.2, 11.4, 2.1, 2.1)];
        [star fill];
        return YES;
    }];
    [img setTemplate:YES];
    return img;
}

- (NSTextField *)label:(NSString *)text size:(CGFloat)sz weight:(NSFontWeight)w color:(NSColor *)col align:(NSTextAlignment)al mono:(BOOL)mono {
    NSTextField *tf = [NSTextField labelWithString:text ?: @""];
    tf.font = mono ? [NSFont monospacedDigitSystemFontOfSize:sz weight:w] : [NSFont systemFontOfSize:sz weight:w];
    tf.textColor = col;
    tf.alignment = al;
    tf.lineBreakMode = NSLineBreakByTruncatingTail;
    tf.maximumNumberOfLines = 1;
    return tf;
}

- (NSTextField *)pillBadge:(NSString *)text frame:(NSRect)frame {
    NSTextField *tf = [self label:text size:9.8 weight:NSFontWeightMedium
                            color:[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.82]
                            align:NSTextAlignmentCenter mono:YES];
    tf.frame = frame;
    tf.wantsLayer = YES;
    tf.layer.cornerRadius = 6.0;
    tf.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.09].CGColor;
    return tf;
}

- (NSButton *)pillButton:(NSString *)title frame:(NSRect)frame action:(SEL)sel primary:(BOOL)primary {
    NSButton *btn = [[NSButton alloc] initWithFrame:frame];
    btn.bordered = NO;
    btn.wantsLayer = YES;
    btn.layer.cornerRadius = frame.size.height / 2.0;
    if (primary) {
        btn.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.94].CGColor;
    } else {
        btn.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.085].CGColor;
        btn.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.13].CGColor;
        btn.layer.borderWidth = 0.75;
    }
    btn.attributedTitle = [[NSAttributedString alloc] initWithString:title attributes:@{
        NSForegroundColorAttributeName: primary
            ? [NSColor colorWithSRGBRed:0.075 green:0.102 blue:0.169 alpha:1.0]
            : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.90],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:primary ? NSFontWeightSemibold : NSFontWeightMedium]
    }];
    btn.target = self;
    btn.action = sel;
    return btn;
}

- (void)buildPopover {
    const CGFloat W = 372.0;
    const CGFloat H = 556.0;
    const CGFloat pad = 14.0;
    const CGFloat innerW = W - pad * 2;

    NSColor *snow  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *sec   = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.68];
    NSColor *muted = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.46];
    NSColor *pine  = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSColor *amber = [NSColor colorWithSRGBRed:0.914 green:0.635 blue:0.231 alpha:1.0];

    NSViewController *vc = [[NSViewController alloc] init];
    NSVisualEffectView *root = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0, 0, W, H)];
    root.material = NSVisualEffectMaterialHUDWindow;
    root.blendingMode = NSVisualEffectBlendingModeBehindWindow;
    root.state = NSVisualEffectStateActive;
    root.wantsLayer = YES;
    // Signature Aera Deep Midnight Velvet tint: readable over ANY light/dark wallpaper!
    root.layer.backgroundColor = [NSColor colorWithSRGBRed:0.055 green:0.078 blue:0.137 alpha:0.86].CGColor;

    // ---- 1. CELESTIAL HERO HEADER (top 68pt) ----
    self.orbView = [[AeraCelestialOrbView alloc] initWithFrame:NSMakeRect(pad - 2, H - 58, 46, 46)];
    self.orbView.healthScore = 90;
    [root addSubview:self.orbView];

    self.scoreLabel = [self label:@"--" size:25 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.scoreLabel.frame = NSMakeRect(pad + 48, H - 40, 46, 28);
    [root addSubview:self.scoreLabel];

    self.scoreDescLabel = [self label:@"星轨平稳" size:12 weight:NSFontWeightSemibold color:pine align:NSTextAlignmentLeft mono:NO];
    self.scoreDescLabel.frame = NSMakeRect(pad + 94, H - 35, 86, 18);
    [root addSubview:self.scoreDescLabel];

    self.hwSummaryLabel = [self label:@"正在读取硬件状态…" size:10.5 weight:NSFontWeightRegular color:sec align:NSTextAlignmentLeft mono:NO];
    self.hwSummaryLabel.frame = NSMakeRect(pad + 48, H - 56, innerW - 134, 14);
    [root addSubview:self.hwSummaryLabel];

    NSButton *openMainBtn = [self pillButton:@"主界面 ↗" frame:NSMakeRect(W - pad - 76, H - 40, 76, 24) action:@selector(onOpenMain:) primary:YES];
    [root addSubview:openMainBtn];

    // ---- 2. SEGMENTED 3-TAB OBSERVATORY BAR (y = H - 96, h = 28) ----
    CGFloat tabY = H - 96.0;
    NSView *tabBar = [[NSView alloc] initWithFrame:NSMakeRect(pad, tabY, innerW, 28)];
    tabBar.wantsLayer = YES;
    tabBar.layer.cornerRadius = 14.0;
    tabBar.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.06].CGColor;
    tabBar.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
    tabBar.layer.borderWidth = 0.75;

    NSArray<NSString *> *tabTitles = @[@"星轨总览", @"全部传感器", @"高耗进程"];
    NSMutableArray<NSButton *> *tBtns = [NSMutableArray array];
    CGFloat tw = (innerW - 6.0) / 3.0;
    for (NSInteger i = 0; i < 3; i++) {
        NSButton *tb = [[NSButton alloc] initWithFrame:NSMakeRect(3.0 + i * tw, 3.0, tw, 22.0)];
        tb.bordered = NO;
        tb.wantsLayer = YES;
        tb.layer.cornerRadius = 11.0;
        tb.tag = i;
        tb.target = self;
        tb.action = @selector(onSwitchTab:);
        tb.title = tabTitles[i];
        [tabBar addSubview:tb];
        [tBtns addObject:tb];
    }
    self.tabButtons = tBtns;
    [root addSubview:tabBar];

    // ---- 3. CONTENT PANE AREA (y = 62 .. tabY - 10, height = 388) ----
    CGFloat contentY = 62.0;
    CGFloat contentH = tabY - 10.0 - contentY;
    NSRect contentFrame = NSMakeRect(pad, contentY, innerW, contentH);

    // === TAB 0: OVERVIEW PANORAMIC BANDS ===
    NSView *ov = [[NSView alloc] initWithFrame:contentFrame];
    self.overviewPane = ov;

    // Band 1: Compute Panoramic Strip (CPU | GPU) — top 98pt
    CGFloat b1H = 98.0;
    CGFloat b1Y = contentH - b1H;
    AeraPanelCard *compCard = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(0, b1Y, innerW, b1H)];
    compCard.tapTag = @"sensors";
    compCard.tapTarget = self;
    compCard.tapAction = @selector(onJumpFromCard:);
    compCard.toolTip = @"点击切换到「全部传感器」查看 CPU 频率/峰值温度与 GPU 详情";
    CGFloat halfW = innerW / 2.0;

    // Left: CPU
    NSTextField *cLbl = [self label:@"处理器 CPU" size:10.5 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    cLbl.frame = NSMakeRect(12, b1H - 22, 76, 14);
    [compCard addSubview:cLbl];
    self.cpuTag = [self pillBadge:@"--" frame:NSMakeRect(halfW - 52, b1H - 23, 42, 16)];
    [compCard addSubview:self.cpuTag];
    self.cpuPct = [self label:@"--%" size:22 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.cpuPct.frame = NSMakeRect(12, b1H - 50, halfW - 22, 26);
    [compCard addSubview:self.cpuPct];
    self.cpuBars = [[AeraCoreBarsView alloc] initWithFrame:NSMakeRect(12, 25, halfW - 24, 14)];
    [compCard addSubview:self.cpuBars];
    self.cpuFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.cpuFooter.frame = NSMakeRect(12, 8, halfW - 22, 13);
    [compCard addSubview:self.cpuFooter];

    // Soft center divider
    NSView *vDiv = [[NSView alloc] initWithFrame:NSMakeRect(halfW, 12, 0.75, b1H - 24)];
    vDiv.wantsLayer = YES;
    vDiv.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
    [compCard addSubview:vDiv];

    // Right: GPU
    NSTextField *gLbl = [self label:@"图形 GPU" size:10.5 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    gLbl.frame = NSMakeRect(halfW + 12, b1H - 22, 68, 14);
    [compCard addSubview:gLbl];
    self.gpuTag = [self pillBadge:@"--" frame:NSMakeRect(innerW - 52, b1H - 23, 40, 16)];
    [compCard addSubview:self.gpuTag];
    self.gpuPct = [self label:@"--%" size:22 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.gpuPct.frame = NSMakeRect(halfW + 12, b1H - 50, halfW - 22, 26);
    [compCard addSubview:self.gpuPct];
    self.gpuSpark = [[AeraSparklineView alloc] initWithFrame:NSMakeRect(halfW + 12, 24, halfW - 24, 17)];
    self.gpuSpark.maxScale = 100.0;
    self.gpuSpark.strokeColor = amber;
    [compCard addSubview:self.gpuSpark];
    self.gpuFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.gpuFooter.frame = NSMakeRect(halfW + 12, 8, halfW - 22, 13);
    [compCard addSubview:self.gpuFooter];
    [ov addSubview:compCard];

    // Band 2: Memory & Storage Dual-Track Card — height 112pt
    CGFloat b2H = 112.0;
    CGFloat b2Y = b1Y - b2H - 9.0;
    AeraPanelCard *msCard = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(0, b2Y, innerW, b2H)];
    msCard.tapTag = @"sensors";
    msCard.tapTarget = self;
    msCard.tapAction = @selector(onJumpFromCard:);
    msCard.toolTip = @"点击查看内存明细、硬盘健康度与累计写入";

    // Top track: Memory
    NSTextField *mTitle = [self label:@"内存" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    mTitle.frame = NSMakeRect(12, b2H - 23, 36, 15);
    [msCard addSubview:mTitle];
    self.memPct = [self label:@"--%" size:13.5 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.memPct.frame = NSMakeRect(48, b2H - 24, 44, 17);
    [msCard addSubview:self.memPct];
    self.memSub = [self label:@"—" size:10.5 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.memSub.frame = NSMakeRect(92, b2H - 23, 150, 15);
    [msCard addSubview:self.memSub];
    self.memTag = [self pillBadge:@"压力正常" frame:NSMakeRect(innerW - 70, b2H - 24, 58, 16)];
    [msCard addSubview:self.memTag];

    self.memBar = [[AeraProgressBarView alloc] initWithFrame:NSMakeRect(12, b2H - 39, innerW - 24, 6.5)];
    self.memBar.fillColor = amber;
    [msCard addSubview:self.memBar];

    // Hairline
    NSView *hDiv = [[NSView alloc] initWithFrame:NSMakeRect(12, b2H - 53, innerW - 24, 0.75)];
    hDiv.wantsLayer = YES;
    hDiv.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.09].CGColor;
    [msCard addSubview:hDiv];

    // Bottom track: Storage (generous width, ZERO truncation!)
    NSTextField *dTitle = [self label:@"可用空间" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    dTitle.frame = NSMakeRect(12, 37, 54, 15);
    [msCard addSubview:dTitle];
    self.diskFree = [self label:@"--" size:13.5 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.diskFree.frame = NSMakeRect(68, 36, 86, 17);
    [msCard addSubview:self.diskFree];
    self.diskMeta = [self label:@"—" size:10.5 weight:NSFontWeightMedium color:pine align:NSTextAlignmentRight mono:YES];
    self.diskMeta.frame = NSMakeRect(156, 37, innerW - 168, 15);
    [msCard addSubview:self.diskMeta];

    self.diskBar = [[AeraProgressBarView alloc] initWithFrame:NSMakeRect(12, 24, innerW - 24, 6.5)];
    [msCard addSubview:self.diskBar];

    self.diskIOFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.diskIOFooter.frame = NSMakeRect(12, 7, innerW - 24, 13);
    [msCard addSubview:self.diskIOFooter];
    [ov addSubview:msCard];

    // Band 3: 3-Pod Strip (Network · Thermal · Power) — height 72pt
    CGFloat b3H = 72.0;
    CGFloat b3Y = b2Y - b3H - 9.0;
    CGFloat podGap = 8.0;
    CGFloat podW = (innerW - podGap * 2) / 3.0;

    // Pod 1: Network
    AeraPanelCard *pNet = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(0, b3Y, podW, b3H)];
    pNet.tapTag = @"sensors"; pNet.tapTarget = self; pNet.tapAction = @selector(onJumpFromCard:);
    NSTextField *pnT = [self label:@"网络" size:10 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    pnT.frame = NSMakeRect(10, b3H - 20, podW - 20, 14);
    [pNet addSubview:pnT];
    self.netPrimary = [self label:@"—" size:13 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.netPrimary.frame = NSMakeRect(10, 27, podW - 18, 18);
    [pNet addSubview:self.netPrimary];
    self.netSub = [self label:@"—" size:9.5 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.netSub.frame = NSMakeRect(10, 9, podW - 18, 13);
    [pNet addSubview:self.netSub];
    [ov addSubview:pNet];

    // Pod 2: Thermal / Fan
    AeraPanelCard *pFan = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(podW + podGap, b3Y, podW, b3H)];
    pFan.tapTag = @"sensors"; pFan.tapTarget = self; pFan.tapAction = @selector(onJumpFromCard:);
    NSTextField *pfT = [self label:@"散热" size:10 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    pfT.frame = NSMakeRect(10, b3H - 20, podW - 20, 14);
    [pFan addSubview:pfT];
    self.fanPrimary = [self label:@"0 RPM" size:13 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.fanPrimary.frame = NSMakeRect(10, 27, podW - 18, 18);
    [pFan addSubview:self.fanPrimary];
    self.fanSub = [self label:@"—" size:9.5 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.fanSub.frame = NSMakeRect(10, 9, podW - 18, 13);
    [pFan addSubview:self.fanSub];
    [ov addSubview:pFan];

    // Pod 3: Battery & Power
    AeraPanelCard *pBat = [[AeraPanelCard alloc] initWithFrame:NSMakeRect((podW + podGap) * 2, b3Y, podW, b3H)];
    pBat.tapTag = @"sensors"; pBat.tapTarget = self; pBat.tapAction = @selector(onJumpFromCard:);
    NSTextField *pbT = [self label:@"电源" size:10 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    pbT.frame = NSMakeRect(10, b3H - 20, 44, 14);
    [pBat addSubview:pbT];
    self.batRing = [[AeraMiniRingView alloc] initWithFrame:NSMakeRect(podW - 28, b3H - 24, 18, 18)];
    self.batRing.ringColor = pine;
    [pBat addSubview:self.batRing];
    self.batPrimary = [self label:@"--%" size:13 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.batPrimary.frame = NSMakeRect(10, 27, podW - 18, 18);
    [pBat addSubview:self.batPrimary];
    self.batSub = [self label:@"—" size:9.5 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.batSub.frame = NSMakeRect(10, 9, podW - 18, 13);
    [pBat addSubview:self.batSub];
    [ov addSubview:pBat];

    // Band 4: Compact Top 3 Hot Processes Preview — remaining ~88pt
    CGFloat b4H = MAX(78.0, b3Y - 9.0);
    AeraPanelCard *miniProcCard = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(0, 0, innerW, b4H)];
    miniProcCard.tapTag = @"procs";
    miniProcCard.tapTarget = self;
    miniProcCard.tapAction = @selector(onJumpFromCard:);

    NSTextField *mpT = [self label:@"热点进程" size:10.5 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    mpT.frame = NSMakeRect(12, b4H - 21, 80, 14);
    [miniProcCard addSubview:mpT];

    NSTextField *mpAll = [self label:@"全部 10 项 →" size:10 weight:NSFontWeightMedium color:muted align:NSTextAlignmentRight mono:NO];
    mpAll.frame = NSMakeRect(innerW - 92, b4H - 21, 80, 14);
    [miniProcCard addSubview:mpAll];

    self.miniProcNames = [NSMutableArray array];
    self.miniProcMems  = [NSMutableArray array];
    self.miniProcCpus  = [NSMutableArray array];
    for (int i = 0; i < 3; i++) {
        CGFloat py = b4H - 41 - i * 18.0;
        NSTextField *nf = [self label:@"—" size:11 weight:NSFontWeightMedium color:snow align:NSTextAlignmentLeft mono:NO];
        nf.frame = NSMakeRect(12, py, innerW - 144, 15);
        [miniProcCard addSubview:nf];
        NSTextField *mf = [self label:@"" size:10.5 weight:NSFontWeightRegular color:sec align:NSTextAlignmentRight mono:YES];
        mf.frame = NSMakeRect(innerW - 126, py, 60, 15);
        [miniProcCard addSubview:mf];
        NSTextField *cf = [self label:@"" size:10.5 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentRight mono:YES];
        cf.frame = NSMakeRect(innerW - 62, py, 50, 15);
        [miniProcCard addSubview:cf];
        [self.miniProcNames addObject:nf];
        [self.miniProcMems addObject:mf];
        [self.miniProcCpus addObject:cf];
    }
    [ov addSubview:miniProcCard];
    [root addSubview:ov];

    // === TAB 1: FULL SCROLLABLE SENSOR SHEET ===
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:contentFrame];
    scroll.drawsBackground = NO;
    scroll.hasVerticalScroller = YES;
    scroll.autohidesScrollers = YES;
    scroll.borderType = NSNoBorder;
    AeraFlippedView *docView = [[AeraFlippedView alloc] initWithFrame:NSMakeRect(0, 0, innerW, contentH)];
    scroll.documentView = docView;
    scroll.hidden = YES;
    self.sensorsScroll = scroll;
    self.sensorsDocView = docView;
    [root addSubview:scroll];

    // === TAB 2: DEDICATED TOP 10 PROCESSES ===
    AeraPanelCard *pp = [[AeraPanelCard alloc] initWithFrame:contentFrame];
    pp.hidden = YES;
    self.procsPane = pp;

    NSTextField *fpT = [self label:@"高占用进程 · Top 10" size:11.5 weight:NSFontWeightSemibold color:snow align:NSTextAlignmentLeft mono:NO];
    fpT.frame = NSMakeRect(14, contentH - 27, 130, 16);
    [pp addSubview:fpT];

    self.procSortBtn = [self pillButton:@"按内存 ▾" frame:NSMakeRect(innerW - 82, contentH - 28, 70, 20) action:@selector(onToggleProcSort:) primary:NO];
    [pp addSubview:self.procSortBtn];

    NSTextField *hMem = [self label:@"常驻内存" size:10 weight:NSFontWeightMedium color:muted align:NSTextAlignmentRight mono:NO];
    hMem.frame = NSMakeRect(innerW - 132, contentH - 48, 62, 14);
    [pp addSubview:hMem];
    NSTextField *hCpu = [self label:@"% CPU" size:10 weight:NSFontWeightMedium color:muted align:NSTextAlignmentRight mono:NO];
    hCpu.frame = NSMakeRect(innerW - 64, contentH - 48, 50, 14);
    [pp addSubview:hCpu];

    self.fullProcNames = [NSMutableArray array];
    self.fullProcMems  = [NSMutableArray array];
    self.fullProcCpus  = [NSMutableArray array];
    for (int i = 0; i < 10; i++) {
        CGFloat py = contentH - 74 - i * 31.0;
        NSTextField *nf = [self label:@"—" size:11.5 weight:NSFontWeightMedium color:snow align:NSTextAlignmentLeft mono:NO];
        nf.frame = NSMakeRect(14, py, innerW - 152, 16);
        [pp addSubview:nf];
        NSTextField *mf = [self label:@"" size:11 weight:NSFontWeightRegular color:sec align:NSTextAlignmentRight mono:YES];
        mf.frame = NSMakeRect(innerW - 132, py, 62, 16);
        [pp addSubview:mf];
        NSTextField *cf = [self label:@"" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentRight mono:YES];
        cf.frame = NSMakeRect(innerW - 64, py, 50, 16);
        [pp addSubview:cf];

        if (i < 9) {
            NSView *sep = [[NSView alloc] initWithFrame:NSMakeRect(14, py - 8, innerW - 28, 0.5)];
            sep.wantsLayer = YES;
            sep.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.06].CGColor;
            [pp addSubview:sep];
        }
        [self.fullProcNames addObject:nf];
        [self.fullProcMems addObject:mf];
        [self.fullProcCpus addObject:cf];
    }
    [root addSubview:pp];

    // ---- 4. MINIMAL AERA ACTION DOCK (bottom y = 12, h = 40) ----
    AeraPanelCard *dock = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(pad, 12, innerW, 40)];
    NSButton *cleanBtn = [self pillButton:@"✦ 安全清理" frame:NSMakeRect(8, 8, 96, 24) action:@selector(onOpenClean:) primary:NO];
    [dock addSubview:cleanBtn];
    NSButton *spaceBtn = [self pillButton:@"◎ 空间透镜" frame:NSMakeRect(110, 8, 96, 24) action:@selector(onOpenSpace:) primary:NO];
    [dock addSubview:spaceBtn];
    self.caffeinateBtn = [self pillButton:@"☕ 常亮" frame:NSMakeRect(212, 8, 82, 24) action:@selector(onToggleCaffeinate:) primary:NO];
    [dock addSubview:self.caffeinateBtn];
    NSButton *quitBtn = [self pillButton:@"×" frame:NSMakeRect(innerW - 32, 9, 22, 22) action:@selector(onQuitMenu:) primary:NO];
    quitBtn.toolTip = @"关闭顶部菜单栏图标";
    [dock addSubview:quitBtn];
    [root addSubview:dock];

    [self applyTabVisuals];

    vc.view = root;

    NSPopover *pop = [[NSPopover alloc] init];
    pop.contentSize = NSMakeSize(W, H);
    pop.behavior = NSPopoverBehaviorTransient;
    pop.animates = YES;
    pop.delegate = self;
    pop.contentViewController = vc;
    if (@available(macOS 10.14, *)) {
        pop.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    }
    self.popover = pop;
}

- (void)applyTabVisuals {
    NSColor *snow = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *sec  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.60];
    NSArray<NSString *> *titles = @[@"星轨总览", @"全部传感器", @"高耗进程"];
    for (NSInteger i = 0; i < (NSInteger)self.tabButtons.count; i++) {
        NSButton *b = self.tabButtons[i];
        BOOL active = (i == self.activeTab);
        b.layer.backgroundColor = active
            ? [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.15].CGColor
            : [NSColor clearColor].CGColor;
        b.attributedTitle = [[NSAttributedString alloc] initWithString:titles[i] attributes:@{
            NSForegroundColorAttributeName: active ? snow : sec,
            NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:active ? NSFontWeightSemibold : NSFontWeightMedium]
        }];
    }
    self.overviewPane.hidden  = (self.activeTab != 0);
    self.sensorsScroll.hidden = (self.activeTab != 1);
    self.procsPane.hidden     = (self.activeTab != 2);

    if (self.activeTab == 1 && self.lastSnapshot != nil) {
        [self rebuildSensorSheet:self.lastSnapshot[@"sensor_sections"]];
    }
}

- (void)onSwitchTab:(NSButton *)sender {
    self.activeTab = sender.tag;
    [self applyTabVisuals];
}

- (void)onJumpFromCard:(NSString *)tag {
    if ([tag isEqualToString:@"procs"]) {
        self.activeTab = 2;
    } else {
        self.activeTab = 1;
    }
    [self applyTabVisuals];
}

- (void)onCopySensorRow:(AeraCopyButton *)sender {
    if (sender.payloadText.length == 0) return;
    NSPasteboard *pb = [NSPasteboard generalPasteboard];
    [pb clearContents];
    [pb setString:sender.payloadText forType:NSPasteboardTypeString];

    sender.attributedTitle = [[NSAttributedString alloc] initWithString:@"✓" attributes:@{
        NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightBold]
    }];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(1.2 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        if (sender.superview != nil) {
            sender.attributedTitle = [[NSAttributedString alloc] initWithString:@"⧉" attributes:@{
                NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.62],
                NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightRegular]
            }];
        }
    });
}

- (void)rebuildSensorSheet:(NSArray *)sections {
    if (!self.sensorsDocView || ![sections isKindOfClass:[NSArray class]]) return;
    // Preserve scroll position across live 1s refreshes
    NSPoint savedOrigin = self.sensorsScroll.contentView.bounds.origin;

    for (NSView *sub in [self.sensorsDocView.subviews copy]) {
        [sub removeFromSuperview];
    }

    CGFloat w = self.sensorsScroll.bounds.size.width - 4.0;
    NSColor *snow  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *sec   = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.62];
    NSColor *pine  = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:0.92];

    CGFloat y = 0.0;
    for (NSDictionary *sect in sections) {
        if (![sect isKindOfClass:[NSDictionary class]]) continue;
        NSString *title = sect[@"title"] ?: @"";
        NSArray *rows = [sect[@"rows"] isKindOfClass:[NSArray class]] ? sect[@"rows"] : @[];
        if (rows.count == 0) continue;

        CGFloat rowH = 24.0;
        CGFloat cardH = 30.0 + rows.count * rowH + 6.0;
        AeraPanelCard *card = [[AeraPanelCard alloc] initWithFrame:NSMakeRect(0, y, w, cardH)];

        NSTextField *tl = [self label:title size:10.5 weight:NSFontWeightSemibold color:pine align:NSTextAlignmentLeft mono:NO];
        tl.frame = NSMakeRect(12, cardH - 22, w - 24, 14);
        [card addSubview:tl];

        for (NSUInteger i = 0; i < rows.count; i++) {
            NSDictionary *r = rows[i];
            if (![r isKindOfClass:[NSDictionary class]]) continue;
            NSString *k = r[@"key"] ?: @"";
            NSString *v = r[@"value"] ?: @"—";
            NSString *cp = r[@"copy"];
            BOOL hasCopy = ([cp isKindOfClass:[NSString class]] && cp.length > 0);

            CGFloat ry = cardH - 30.0 - (i + 1) * rowH + 5.0;
            NSTextField *kl = [self label:k size:11.0 weight:NSFontWeightRegular color:sec align:NSTextAlignmentLeft mono:NO];
            kl.frame = NSMakeRect(12, ry, 106, 15);
            [card addSubview:kl];

            CGFloat rPad = hasCopy ? 34.0 : 12.0;
            NSTextField *vl = [self label:v size:11.0 weight:NSFontWeightSemibold color:snow align:NSTextAlignmentRight mono:YES];
            vl.frame = NSMakeRect(118, ry, w - 118 - rPad, 15);
            [card addSubview:vl];

            if (hasCopy) {
                AeraCopyButton *cb = [[AeraCopyButton alloc] initWithFrame:NSMakeRect(w - 30, ry - 2, 20, 19)];
                cb.payloadText = cp;
                cb.bordered = NO;
                cb.toolTip = @"点击复制";
                cb.target = self;
                cb.action = @selector(onCopySensorRow:);
                cb.attributedTitle = [[NSAttributedString alloc] initWithString:@"⧉" attributes:@{
                    NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.62],
                    NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightRegular]
                }];
                [card addSubview:cb];
            }
        }

        [self.sensorsDocView addSubview:card];
        y += cardH + 8.0;
    }

    CGFloat minH = self.sensorsScroll.bounds.size.height;
    self.sensorsDocView.frame = NSMakeRect(0, 0, w, MAX(minH, y));
    [self.sensorsScroll.contentView scrollToPoint:savedOrigin];
    [self.sensorsScroll reflectScrolledClipView:self.sensorsScroll.contentView];
}

// ==================== LIFECYCLE & LAZY TEARDOWN (~14 MB IDLE) ====================

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    [[NSApplication sharedApplication] setActivationPolicy:NSApplicationActivationPolicyAccessory];

    self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    if (self.statusItem.button != nil) {
        self.statusItem.button.image = [self makeCrescentIcon];
        self.statusItem.button.imagePosition = NSImageLeft;
        self.statusItem.button.font = [NSFont monospacedDigitSystemFontOfSize:11.5 weight:NSFontWeightMedium];
        self.statusItem.button.title = @"";
        self.statusItem.button.toolTip = @"Aera 星轨监控";
        self.statusItem.button.target = self;
        self.statusItem.button.action = @selector(togglePopover:);
    }
}

- (void)teardownPopover {
    self.popover = nil;
    self.orbView = nil;
    self.scoreLabel = nil;
    self.scoreDescLabel = nil;
    self.hwSummaryLabel = nil;
    self.tabButtons = nil;
    self.overviewPane = nil;
    self.sensorsScroll = nil;
    self.sensorsDocView = nil;
    self.procsPane = nil;
    self.cpuTag = nil;
    self.cpuPct = nil;
    self.cpuBars = nil;
    self.cpuFooter = nil;
    self.gpuTag = nil;
    self.gpuPct = nil;
    self.gpuSpark = nil;
    self.gpuFooter = nil;
    self.memPct = nil;
    self.memSub = nil;
    self.memTag = nil;
    self.memBar = nil;
    self.diskFree = nil;
    self.diskMeta = nil;
    self.diskBar = nil;
    self.diskIOFooter = nil;
    self.netPrimary = nil;
    self.netSub = nil;
    self.fanPrimary = nil;
    self.fanSub = nil;
    self.batPrimary = nil;
    self.batSub = nil;
    self.batRing = nil;
    self.miniProcNames = nil;
    self.miniProcMems = nil;
    self.miniProcCpus = nil;
    self.procSortBtn = nil;
    self.fullProcNames = nil;
    self.fullProcMems = nil;
    self.fullProcCpus = nil;
    self.caffeinateBtn = nil;
}

- (void)togglePopover:(id)sender {
    if (self.statusItem.button == nil) return;
    if (self.popover != nil && self.popover.isShown) {
        [self.popover performClose:sender];
    } else {
        if (self.popover == nil) {
            [self buildPopover];
            [self setCaffeinateVisual:self.caffActive];
            if (self.lastSnapshot != nil) {
                [self applySnapshot:self.lastSnapshot];
            }
        }
        [self.popover showRelativeToRect:self.statusItem.button.bounds
                                  ofView:self.statusItem.button
                           preferredEdge:NSRectEdgeMinY];
        [[NSApplication sharedApplication] activateIgnoringOtherApps:YES];
        goOnPopoverVisibilityChanged(1);
    }
}

- (void)popoverDidClose:(NSNotification *)notification {
    goOnPopoverVisibilityChanged(0);
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.25 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        if (self.popover != nil && !self.popover.isShown) {
            [self teardownPopover];
        }
    });
}

- (void)onOpenMain:(id)sender {
    [self.popover performClose:sender];
    goOnAction((char *)"open_main");
}

- (void)onOpenClean:(id)sender {
    [self.popover performClose:sender];
    goOnAction((char *)"open_clean");
}

- (void)onOpenSpace:(id)sender {
    [self.popover performClose:sender];
    goOnAction((char *)"open_space");
}

- (void)onToggleCaffeinate:(id)sender {
    goOnAction((char *)"toggle_caffeinate");
}

- (void)onToggleProcSort:(id)sender {
    goOnAction((char *)"toggle_proc_sort");
}

- (void)onQuitMenu:(id)sender {
    [self.popover performClose:sender];
    goOnAction((char *)"quit");
}

- (void)applySnapshot:(NSDictionary *)d {
    if (![d isKindOfClass:[NSDictionary class]]) return;
    self.lastSnapshot = d;
    if (self.popover == nil) return;

    NSColor *pine  = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSColor *amber = [NSColor colorWithSRGBRed:0.914 green:0.635 blue:0.231 alpha:1.0];
    NSColor *rose  = [NSColor colorWithSRGBRed:0.941 green:0.541 blue:0.541 alpha:1.0];
    NSColor *snow  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *ice   = [NSColor colorWithSRGBRed:0.424 green:0.659 blue:0.973 alpha:1.0];

    NSInteger score = [d[@"health_score"] integerValue];
    self.orbView.healthScore = score;
    [self.orbView setNeedsDisplay:YES];
    self.scoreLabel.stringValue = [NSString stringWithFormat:@"%ld", (long)score];
    self.scoreDescLabel.stringValue = d[@"health_label"] ?: @"星轨平稳";
    self.scoreDescLabel.textColor = (score < 60) ? rose : (score < 80 ? amber : pine);
    self.hwSummaryLabel.stringValue = d[@"hw_summary"] ?: @"";

    // Band 1: Compute
    self.cpuTag.stringValue    = d[@"cpu_tag"] ?: @"";
    self.cpuPct.stringValue    = d[@"cpu_pct"] ?: @"--%";
    self.cpuFooter.stringValue = d[@"cpu_footer"] ?: @"";
    self.cpuBars.pCoreCount    = [d[@"p_core_count"] integerValue];
    self.cpuBars.values        = [d[@"per_core"] isKindOfClass:[NSArray class]] ? d[@"per_core"] : @[];
    [self.cpuBars setNeedsDisplay:YES];

    self.gpuTag.stringValue    = d[@"gpu_tag"] ?: @"";
    self.gpuPct.stringValue    = d[@"gpu_pct"] ?: @"--%";
    self.gpuFooter.stringValue = d[@"gpu_footer"] ?: @"";
    self.gpuSpark.values       = [d[@"gpu_history"] isKindOfClass:[NSArray class]] ? d[@"gpu_history"] : @[];
    [self.gpuSpark setNeedsDisplay:YES];

    // Band 2: Memory & Storage
    NSString *press = d[@"mem_pressure"] ?: @"normal";
    NSColor *mCol = [press isEqualToString:@"critical"] ? rose : ([press isEqualToString:@"warn"] ? amber : pine);
    self.memPct.stringValue = d[@"mem_pct"] ?: @"--%";
    self.memSub.stringValue = d[@"mem_sub"] ?: @"";
    self.memTag.stringValue = d[@"mem_tag"] ?: @"压力正常";
    self.memTag.textColor   = mCol;
    self.memBar.ratio       = [d[@"mem_ratio"] doubleValue];
    self.memBar.fillColor   = mCol;
    [self.memBar setNeedsDisplay:YES];

    double dr = [d[@"disk_ratio"] doubleValue];
    self.diskFree.stringValue     = d[@"disk_free"] ?: @"--";
    self.diskMeta.stringValue     = d[@"disk_meta"] ?: @"";
    self.diskIOFooter.stringValue = d[@"disk_io_footer"] ?: @"";
    self.diskBar.ratio            = dr;
    self.diskBar.fillColor        = (dr >= 0.90) ? rose : (dr >= 0.80 ? amber : ice);
    [self.diskBar setNeedsDisplay:YES];

    // Band 3: 3-Pod Strip
    self.netPrimary.stringValue = d[@"net_primary"] ?: @"—";
    self.netSub.stringValue     = d[@"net_sub"] ?: @"—";
    self.fanPrimary.stringValue = d[@"fan_primary"] ?: @"0 RPM";
    self.fanSub.stringValue     = d[@"fan_sub"] ?: @"—";
    self.batPrimary.stringValue = d[@"bat_primary"] ?: @"--%";
    self.batSub.stringValue     = d[@"bat_sub"] ?: @"—";
    double br = [d[@"bat_ratio"] doubleValue];
    self.batRing.ratio     = br;
    self.batRing.ringColor = (br <= 0.20) ? rose : (br <= 0.35 ? amber : pine);
    [self.batRing setNeedsDisplay:YES];

    // Processes (Overview Top 3 + Tab 2 Top 10)
    NSString *sortLbl = d[@"proc_sort_label"] ?: @"按内存 ▾";
    self.procSortBtn.attributedTitle = [[NSAttributedString alloc] initWithString:sortLbl attributes:@{
        NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.88],
        NSFontAttributeName: [NSFont systemFontOfSize:10.5 weight:NSFontWeightMedium]
    }];

    NSArray *procs = [d[@"procs"] isKindOfClass:[NSArray class]] ? d[@"procs"] : @[];
    for (int i = 0; i < 3; i++) {
        if (i < (int)procs.count && [procs[i] isKindOfClass:[NSDictionary class]]) {
            NSDictionary *p = procs[i];
            self.miniProcNames[i].stringValue = p[@"name"] ?: @"";
            self.miniProcMems[i].stringValue  = p[@"mem"] ?: @"";
            self.miniProcCpus[i].stringValue  = [NSString stringWithFormat:@"%@%%", p[@"cpu"] ?: @"0"];
            double cv = [p[@"cpu_num"] doubleValue];
            self.miniProcCpus[i].textColor = (cv >= 60.0) ? rose : (cv >= 30.0 ? amber : snow);
        } else {
            self.miniProcNames[i].stringValue = @"";
            self.miniProcMems[i].stringValue  = @"";
            self.miniProcCpus[i].stringValue  = @"";
        }
    }
    for (int i = 0; i < 10; i++) {
        if (i < (int)procs.count && [procs[i] isKindOfClass:[NSDictionary class]]) {
            NSDictionary *p = procs[i];
            self.fullProcNames[i].stringValue = p[@"name"] ?: @"";
            self.fullProcMems[i].stringValue  = p[@"mem"] ?: @"";
            self.fullProcCpus[i].stringValue  = [NSString stringWithFormat:@"%@%%", p[@"cpu"] ?: @"0"];
            double cv = [p[@"cpu_num"] doubleValue];
            self.fullProcCpus[i].textColor = (cv >= 60.0) ? rose : (cv >= 30.0 ? amber : snow);
        } else {
            self.fullProcNames[i].stringValue = @"";
            self.fullProcMems[i].stringValue  = @"";
            self.fullProcCpus[i].stringValue  = @"";
        }
    }

    // Tab 1: Live refresh full sensor sheet when visible
    if (self.activeTab == 1) {
        [self rebuildSensorSheet:d[@"sensor_sections"]];
    }
}

- (void)setCaffeinateVisual:(BOOL)active {
    self.caffActive = active;
    if (self.caffeinateBtn == nil) return;
    NSColor *pine = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSString *title = active ? @"☕ 常亮中" : @"☕ 常亮";
    self.caffeinateBtn.layer.backgroundColor = active
        ? [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:0.22].CGColor
        : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.085].CGColor;
    self.caffeinateBtn.layer.borderColor = active
        ? pine.CGColor
        : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.13].CGColor;
    self.caffeinateBtn.attributedTitle = [[NSAttributedString alloc] initWithString:title attributes:@{
        NSForegroundColorAttributeName: active ? pine : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.90],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightMedium]
    }];
}

@end

// ==================== C EXPORTS FOR GO ====================

void aeraMenuRunLoop(int showMetrics) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        gMenuCtrl = [[AeraStandaloneMenuController alloc] init];
        gMenuCtrl.showMetrics = (showMetrics != 0);
        app.delegate = gMenuCtrl;
        [app run];
    }
}

void aeraMenuSetShowMetrics(int showMetrics) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!gMenuCtrl) return;
        gMenuCtrl.showMetrics = (showMetrics != 0);
        if (!gMenuCtrl.showMetrics && gMenuCtrl.statusItem.button) {
            gMenuCtrl.statusItem.button.title = @"";
        }
    });
}

void aeraMenuUpdateBarTitle(const char *titleUTF8) {
    NSString *s = titleUTF8 ? [NSString stringWithUTF8String:titleUTF8] : @"";
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gMenuCtrl && gMenuCtrl.statusItem.button) {
            gMenuCtrl.statusItem.button.title = s;
        }
    });
}

void aeraMenuApplySnapshotJSON(const char *jsonUTF8) {
    if (!jsonUTF8) return;
    NSData *data = [NSData dataWithBytes:jsonUTF8 length:strlen(jsonUTF8)];
    NSError *err = nil;
    id obj = [NSJSONSerialization JSONObjectWithData:data options:0 error:&err];
    if (err || ![obj isKindOfClass:[NSDictionary class]]) return;
    NSDictionary *dict = (NSDictionary *)obj;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gMenuCtrl) {
            [gMenuCtrl applySnapshot:dict];
        }
    });
}

void aeraMenuSetCaffeinateState(int active) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gMenuCtrl) {
            [gMenuCtrl setCaffeinateVisual:(active != 0)];
        }
    });
}
