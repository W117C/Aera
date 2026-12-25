#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import "bridge_darwin.h"

// ==================== CUSTOM COREGRAPHICS INSTRUMENT VIEWS ====================

@interface AeraGlassCard : NSView
@property (nonatomic, copy) NSString *cardKey;
@property (nonatomic, weak) id clickTarget;
@property (nonatomic, assign) SEL clickAction;
@end

@implementation AeraGlassCard
- (instancetype)initWithFrame:(NSRect)frame {
    self = [super initWithFrame:frame];
    if (self) {
        self.wantsLayer = YES;
        self.layer.cornerRadius = 13.0;
        self.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.065].CGColor;
        self.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
        self.layer.borderWidth = 0.75;
    }
    return self;
}

- (void)mouseDown:(NSEvent *)event {
    if (self.cardKey.length > 0 && self.clickTarget && self.clickAction) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Warc-performSelector-leaks"
        [self.clickTarget performSelector:self.clickAction withObject:self.cardKey];
#pragma clang diagnostic pop
        return;
    }
    [super mouseDown:event];
}
@end

@interface AeraScrimView : NSView
@property (nonatomic, weak) id dismissTarget;
@property (nonatomic, assign) SEL dismissAction;
@end

@implementation AeraScrimView
- (void)mouseDown:(NSEvent *)event {
    NSPoint pt = [self convertPoint:event.locationInWindow fromView:nil];
    for (NSView *sub in self.subviews) {
        if (NSPointInRect(pt, sub.frame)) {
            [super mouseDown:event];
            return;
        }
    }
    if (self.dismissTarget && self.dismissAction) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Warc-performSelector-leaks"
        [self.dismissTarget performSelector:self.dismissAction withObject:nil];
#pragma clang diagnostic pop
    }
}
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
    NSColor *pCol   = [NSColor colorWithSRGBRed:0.404 green:0.655 blue:0.961 alpha:0.95];
    NSColor *eCol   = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:0.95];
    NSColor *hotCol = [NSColor colorWithSRGBRed:0.941 green:0.541 blue:0.541 alpha:0.98];

    for (NSUInteger i = 0; i < vals.count; i++) {
        CGFloat x = i * (barW + gap);
        NSBezierPath *track = [NSBezierPath bezierPathWithRoundedRect:NSMakeRect(x, 0, barW, h) xRadius:2.0 yRadius:2.0];
        [bgCol setFill];
        [track fill];

        double pct = MAX(6.0, MIN(100.0, vals[i].doubleValue));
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
    [(self.fillColor ?: [NSColor colorWithSRGBRed:0.404 green:0.655 blue:0.961 alpha:1.0]) setFill];
    [fill fill];
}
@end

@interface AeraRingView : NSView
@property (nonatomic, assign) double ratio;
@property (nonatomic, copy) NSString *centerGlyph;
@property (nonatomic, strong) NSColor *ringColor;
@end

@implementation AeraRingView
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    CGFloat s = MIN(self.bounds.size.width, self.bounds.size.height);
    NSPoint center = NSMakePoint(self.bounds.size.width / 2.0, self.bounds.size.height / 2.0);
    CGFloat radius = s / 2.0 - 3.0;

    NSBezierPath *track = [NSBezierPath bezierPath];
    [track appendBezierPathWithArcWithCenter:center radius:radius startAngle:0 endAngle:360 clockwise:NO];
    track.lineWidth = 3.2;
    [[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.12] setStroke];
    [track stroke];

    double clamped = MAX(0.0, MIN(1.0, self.ratio));
    if (clamped > 0.01) {
        NSBezierPath *arc = [NSBezierPath bezierPath];
        [arc appendBezierPathWithArcWithCenter:center
                                        radius:radius
                                    startAngle:90
                                      endAngle:90 - 360.0 * clamped
                                     clockwise:YES];
        arc.lineWidth = 3.2;
        arc.lineCapStyle = NSLineCapStyleRound;
        [(self.ringColor ?: [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0]) setStroke];
        [arc stroke];
    }

    if (self.centerGlyph.length > 0) {
        NSDictionary *attrs = @{
            NSFontAttributeName: [NSFont systemFontOfSize:10.5 weight:NSFontWeightMedium],
            NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.88]
        };
        NSSize ts = [self.centerGlyph sizeWithAttributes:attrs];
        [self.centerGlyph drawAtPoint:NSMakePoint(center.x - ts.width/2.0, center.y - ts.height/2.0) withAttributes:attrs];
    }
}
@end

// ==================== MAIN MENUBAR & POPOVER CONTROLLER ====================

@interface AeraStandaloneMenuController : NSObject <NSApplicationDelegate, NSPopoverDelegate>
@property (nonatomic, strong) NSStatusItem *statusItem;
@property (nonatomic, strong) NSPopover *popover;
@property (nonatomic, strong) NSVisualEffectView *rootGlass;
@property (nonatomic, assign) BOOL showMetrics;
@property (nonatomic, assign) BOOL caffActive;
@property (nonatomic, copy) NSDictionary *lastSnapshot;
@property (nonatomic, copy) NSString *activeDetailKey;
@property (nonatomic, strong) AeraScrimView *detailOverlay;

// Header
@property (nonatomic, strong) NSTextField *scoreLabel;
@property (nonatomic, strong) NSTextField *scoreDescLabel;
@property (nonatomic, strong) NSTextField *hwPillsLabel;

// CPU card
@property (nonatomic, strong) NSTextField *cpuRightTag;
@property (nonatomic, strong) NSTextField *cpuBigLabel;
@property (nonatomic, strong) AeraCoreBarsView *cpuBars;
@property (nonatomic, strong) NSTextField *cpuFooter;

// GPU card
@property (nonatomic, strong) NSTextField *gpuRightTag;
@property (nonatomic, strong) NSTextField *gpuBigLabel;
@property (nonatomic, strong) AeraSparklineView *gpuSpark;
@property (nonatomic, strong) NSTextField *gpuFooter;

// Memory card
@property (nonatomic, strong) NSTextField *memRightTag;
@property (nonatomic, strong) NSTextField *memBigLabel;
@property (nonatomic, strong) AeraSparklineView *memSpark;
@property (nonatomic, strong) NSTextField *memFooter;

// Disk card
@property (nonatomic, strong) NSTextField *diskRightTag;
@property (nonatomic, strong) NSTextField *diskBigLabel;
@property (nonatomic, strong) AeraProgressBarView *diskBar;
@property (nonatomic, strong) NSTextField *diskFooter;

// Network card
@property (nonatomic, strong) NSTextField *netRightTag;
@property (nonatomic, strong) NSTextField *netBigLabel;
@property (nonatomic, strong) AeraSparklineView *netSpark;
@property (nonatomic, strong) NSTextField *netFooter;

// Fan card (read-only)
@property (nonatomic, strong) NSTextField *fanRightTag;
@property (nonatomic, strong) NSTextField *fanBigLabel;
@property (nonatomic, strong) AeraProgressBarView *fanBar;
@property (nonatomic, strong) NSTextField *fanFooter;

// Battery & Power card
@property (nonatomic, strong) NSTextField *batTitleLabel;
@property (nonatomic, strong) NSTextField *batHealthLabel;
@property (nonatomic, strong) NSTextField *batBigLabel;
@property (nonatomic, strong) NSTextField *batStatusLabel;
@property (nonatomic, strong) AeraRingView *batRing;
@property (nonatomic, strong) AeraRingView *btRing;
@property (nonatomic, strong) NSTextField *btCaption;

// Top 5 processes
@property (nonatomic, strong) NSMutableArray<NSTextField *> *procNameLabels;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *procMemLabels;
@property (nonatomic, strong) NSMutableArray<NSTextField *> *procCpuLabels;
@property (nonatomic, strong) NSButton *procSortBtn;

// Footer actions & cumulative stats
@property (nonatomic, strong) NSButton *caffeinateBtn;
@property (nonatomic, strong) NSTextField *statCleanedVal;
@property (nonatomic, strong) NSTextField *statUninstalledVal;
@property (nonatomic, strong) NSTextField *statOptimizedVal;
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

- (NSTextField *)pillTag:(NSString *)text frame:(NSRect)frame {
    NSTextField *tf = [self label:text size:10.0 weight:NSFontWeightMedium
                            color:[NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.78]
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
        btn.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.92].CGColor;
    } else {
        btn.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
        btn.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.14].CGColor;
        btn.layer.borderWidth = 0.75;
    }
    NSMutableAttributedString *att = [[NSMutableAttributedString alloc] initWithString:title attributes:@{
        NSForegroundColorAttributeName: primary
            ? [NSColor colorWithSRGBRed:0.075 green:0.102 blue:0.169 alpha:1.0]
            : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.90],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:primary ? NSFontWeightSemibold : NSFontWeightMedium]
    }];
    btn.attributedTitle = att;
    btn.target = self;
    btn.action = sel;
    return btn;
}

- (AeraGlassCard *)makeInteractiveCard:(NSRect)frame key:(NSString *)key tip:(NSString *)tip {
    AeraGlassCard *card = [[AeraGlassCard alloc] initWithFrame:frame];
    card.cardKey = key;
    card.clickTarget = self;
    card.clickAction = @selector(onCardClicked:);
    card.toolTip = tip;
    return card;
}

- (void)buildPopover {
    const CGFloat W = 356.0;
    const CGFloat H = 648.0;
    const CGFloat pad = 12.0;
    const CGFloat gap = 8.0;
    const CGFloat colW = (W - pad * 2 - gap) / 2.0;

    NSColor *snow  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *sec   = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.64];
    NSColor *muted = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.44];
    NSColor *pine  = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSColor *amber = [NSColor colorWithSRGBRed:0.914 green:0.635 blue:0.231 alpha:1.0];

    NSViewController *vc = [[NSViewController alloc] init];
    NSVisualEffectView *root = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0, 0, W, H)];
    root.material = NSVisualEffectMaterialHUDWindow;
    root.blendingMode = NSVisualEffectBlendingModeBehindWindow;
    root.state = NSVisualEffectStateActive;
    root.wantsLayer = YES;
    root.layer.backgroundColor = [NSColor colorWithSRGBRed:0.075 green:0.102 blue:0.169 alpha:0.74].CGColor;
    self.rootGlass = root;

    // ---- 1. HEADER (y = 582 .. 638) ----
    self.scoreLabel = [self label:@"--" size:28 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.scoreLabel.frame = NSMakeRect(pad + 2, H - 40, 62, 32);
    [root addSubview:self.scoreLabel];

    self.scoreDescLabel = [self label:@"很好" size:13 weight:NSFontWeightMedium color:pine align:NSTextAlignmentLeft mono:NO];
    self.scoreDescLabel.frame = NSMakeRect(pad + 64, H - 35, 68, 20);
    [root addSubview:self.scoreDescLabel];

    NSButton *openMainBtn = [self pillButton:@"打开主界面 →" frame:NSMakeRect(W - pad - 98, H - 35, 98, 24) action:@selector(onOpenMain:) primary:YES];
    [root addSubview:openMainBtn];

    self.hwPillsLabel = [self label:@"正在读取硬件信息 · 点击任意卡片查看详情" size:10.5 weight:NSFontWeightRegular color:sec align:NSTextAlignmentLeft mono:NO];
    self.hwPillsLabel.frame = NSMakeRect(pad + 2, H - 59, W - pad * 2 - 4, 15);
    [root addSubview:self.hwPillsLabel];

    // ---- 2. ROW 1: CPU & GPU (y = 486, h = 92) ----
    CGFloat r1Y = H - 156.0;
    CGFloat cardH = 92.0;

    AeraGlassCard *cpuCard = [self makeInteractiveCard:NSMakeRect(pad, r1Y, colW, cardH) key:@"cpu" tip:@"点击查看 CPU 温度、性能/能效核频率与负载"];
    NSTextField *cpuT = [self label:@"CPU ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    cpuT.frame = NSMakeRect(10, cardH - 22, 62, 15);
    [cpuCard addSubview:cpuT];
    self.cpuRightTag = [self pillTag:@"--" frame:NSMakeRect(colW - 58, cardH - 23, 48, 16)];
    [cpuCard addSubview:self.cpuRightTag];
    self.cpuBigLabel = [self label:@"--%" size:20 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.cpuBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [cpuCard addSubview:self.cpuBigLabel];
    self.cpuBars = [[AeraCoreBarsView alloc] initWithFrame:NSMakeRect(10, 24, colW - 20, 14)];
    [cpuCard addSubview:self.cpuBars];
    self.cpuFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.cpuFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [cpuCard addSubview:self.cpuFooter];
    [root addSubview:cpuCard];

    AeraGlassCard *gpuCard = [self makeInteractiveCard:NSMakeRect(pad + colW + gap, r1Y, colW, cardH) key:@"gpu" tip:@"点击查看 GPU 功耗、温度与频率"];
    NSTextField *gpuT = [self label:@"GPU ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    gpuT.frame = NSMakeRect(10, cardH - 22, 62, 15);
    [gpuCard addSubview:gpuT];
    self.gpuRightTag = [self pillTag:@"--" frame:NSMakeRect(colW - 58, cardH - 23, 48, 16)];
    [gpuCard addSubview:self.gpuRightTag];
    self.gpuBigLabel = [self label:@"--%" size:20 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.gpuBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [gpuCard addSubview:self.gpuBigLabel];
    self.gpuSpark = [[AeraSparklineView alloc] initWithFrame:NSMakeRect(10, 23, colW - 20, 17)];
    self.gpuSpark.maxScale = 100.0;
    self.gpuSpark.strokeColor = amber;
    [gpuCard addSubview:self.gpuSpark];
    self.gpuFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.gpuFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [gpuCard addSubview:self.gpuFooter];
    [root addSubview:gpuCard];

    // ---- 3. ROW 2: MEMORY & DISK (y = 386, h = 92) ----
    CGFloat r2Y = r1Y - cardH - gap;

    AeraGlassCard *memCard = [self makeInteractiveCard:NSMakeRect(pad, r2Y, colW, cardH) key:@"memory" tip:@"点击查看内存缓存、可用量与交换内存"];
    NSTextField *memT = [self label:@"内存 ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    memT.frame = NSMakeRect(10, cardH - 22, 54, 15);
    [memCard addSubview:memT];
    self.memRightTag = [self pillTag:@"正常" frame:NSMakeRect(colW - 66, cardH - 23, 56, 16)];
    [memCard addSubview:self.memRightTag];
    self.memBigLabel = [self label:@"--%" size:20 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.memBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [memCard addSubview:self.memBigLabel];
    self.memSpark = [[AeraSparklineView alloc] initWithFrame:NSMakeRect(10, 23, colW - 20, 17)];
    self.memSpark.maxScale = 100.0;
    self.memSpark.strokeColor = amber;
    [memCard addSubview:self.memSpark];
    self.memFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.memFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [memCard addSubview:self.memFooter];
    [root addSubview:memCard];

    AeraGlassCard *diskCard = [self makeInteractiveCard:NSMakeRect(pad + colW + gap, r2Y, colW, cardH) key:@"disk" tip:@"点击查看硬盘健康度、累计写入、温度与废纸篓"];
    NSTextField *diskT = [self label:@"可用空间 ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    diskT.frame = NSMakeRect(10, cardH - 22, 74, 15);
    [diskCard addSubview:diskT];
    self.diskRightTag = [self pillTag:@"--" frame:NSMakeRect(colW - 62, cardH - 23, 52, 16)];
    [diskCard addSubview:self.diskRightTag];
    self.diskBigLabel = [self label:@"--" size:20 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.diskBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [diskCard addSubview:self.diskBigLabel];
    self.diskBar = [[AeraProgressBarView alloc] initWithFrame:NSMakeRect(10, 27, colW - 20, 7)];
    [diskCard addSubview:self.diskBar];
    self.diskFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.diskFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [diskCard addSubview:self.diskFooter];
    [root addSubview:diskCard];

    // ---- 4. ROW 3: NETWORK & FAN (y = 286, h = 92) ----
    CGFloat r3Y = r2Y - cardH - gap;

    AeraGlassCard *netCard = [self makeInteractiveCard:NSMakeRect(pad, r3Y, colW, cardH) key:@"network" tip:@"点击查看 IPv4、公网 IP、代理、信号强度与 Wi-Fi 链路"];
    NSTextField *netT = [self label:@"网络 ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    netT.frame = NSMakeRect(10, cardH - 22, 54, 15);
    [netCard addSubview:netT];
    self.netRightTag = [self pillTag:@"Wi-Fi" frame:NSMakeRect(colW - 58, cardH - 23, 48, 16)];
    [netCard addSubview:self.netRightTag];
    self.netBigLabel = [self label:@"< 1 KB/s" size:19 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.netBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [netCard addSubview:self.netBigLabel];
    self.netSpark = [[AeraSparklineView alloc] initWithFrame:NSMakeRect(10, 23, colW - 20, 17)];
    self.netSpark.maxScale = 0.0;
    self.netSpark.strokeColor = pine;
    [netCard addSubview:self.netSpark];
    self.netFooter = [self label:@"—" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.netFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [netCard addSubview:self.netFooter];
    [root addSubview:netCard];

    AeraGlassCard *fanCard = [self makeInteractiveCard:NSMakeRect(pad + colW + gap, r3Y, colW, cardH) key:@"fan" tip:@"点击查看风扇转速、存储温度与 Wi-Fi 温度（只读）"];
    NSTextField *fanT = [self label:@"风扇 ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    fanT.frame = NSMakeRect(10, cardH - 22, 54, 15);
    [fanCard addSubview:fanT];
    self.fanRightTag = [self pillTag:@"自动" frame:NSMakeRect(colW - 68, cardH - 23, 58, 16)];
    [fanCard addSubview:self.fanRightTag];
    self.fanBigLabel = [self label:@"0 RPM" size:19 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.fanBigLabel.frame = NSMakeRect(10, cardH - 48, colW - 20, 24);
    [fanCard addSubview:self.fanBigLabel];
    self.fanBar = [[AeraProgressBarView alloc] initWithFrame:NSMakeRect(10, 27, colW - 20, 7)];
    self.fanBar.fillColor = pine;
    [fanCard addSubview:self.fanBar];
    self.fanFooter = [self label:@"由系统自动调节" size:10 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:YES];
    self.fanFooter.frame = NSMakeRect(10, 7, colW - 20, 13);
    [fanCard addSubview:self.fanFooter];
    [root addSubview:fanCard];

    // ---- 5. ROW 4: BATTERY & POWER CARD (y = 200, h = 78) ----
    CGFloat batH = 78.0;
    CGFloat batY = r3Y - batH - gap;
    AeraGlassCard *batCard = [self makeInteractiveCard:NSMakeRect(pad, batY, W - pad * 2, batH) key:@"battery" tip:@"点击查看满充 mAh、电池功率、整机功耗与输入电压电流"];

    self.batTitleLabel = [self label:@"电池 ▸" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    self.batTitleLabel.frame = NSMakeRect(12, batH - 22, 180, 15);
    [batCard addSubview:self.batTitleLabel];

    self.batHealthLabel = [self pillTag:@"健康 --%" frame:NSMakeRect(W - pad * 2 - 74, batH - 23, 62, 16)];
    [batCard addSubview:self.batHealthLabel];

    self.batBigLabel = [self label:@"--%" size:19 weight:NSFontWeightBold color:snow align:NSTextAlignmentLeft mono:YES];
    self.batBigLabel.frame = NSMakeRect(12, 26, 200, 24);
    [batCard addSubview:self.batBigLabel];

    self.batStatusLabel = [self label:@"—" size:10.5 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:NO];
    self.batStatusLabel.frame = NSMakeRect(12, 9, 215, 14);
    [batCard addSubview:self.batStatusLabel];

    self.batRing = [[AeraRingView alloc] initWithFrame:NSMakeRect(W - pad * 2 - 90, 10, 36, 36)];
    self.batRing.centerGlyph = @"";
    self.batRing.ringColor = pine;
    [batCard addSubview:self.batRing];

    self.btRing = [[AeraRingView alloc] initWithFrame:NSMakeRect(W - pad * 2 - 48, 10, 36, 36)];
    self.btRing.centerGlyph = @"BT";
    self.btRing.ringColor = [NSColor colorWithSRGBRed:0.404 green:0.655 blue:0.961 alpha:1.0];
    self.btRing.hidden = YES;
    [batCard addSubview:self.btRing];

    self.btCaption = [self label:@"" size:8.5 weight:NSFontWeightMedium color:sec align:NSTextAlignmentCenter mono:YES];
    self.btCaption.frame = NSMakeRect(W - pad * 2 - 48, 1, 36, 10);
    [batCard addSubview:self.btCaption];
    [root addSubview:batCard];

    // ---- 6. ROW 5: TOP 5 PROCESSES (y = 66, h = 126) ----
    CGFloat procH = 126.0;
    CGFloat procY = batY - procH - gap;
    AeraGlassCard *procCard = [[AeraGlassCard alloc] initWithFrame:NSMakeRect(pad, procY, W - pad * 2, procH)];

    NSTextField *procT = [self label:@"高占用进程" size:11 weight:NSFontWeightSemibold color:sec align:NSTextAlignmentLeft mono:NO];
    procT.frame = NSMakeRect(12, procH - 22, 82, 15);
    [procCard addSubview:procT];

    self.procSortBtn = [self pillButton:@"按内存 ▾" frame:NSMakeRect(92, procH - 23, 64, 17) action:@selector(onToggleProcSort:) primary:NO];
    [procCard addSubview:self.procSortBtn];

    NSTextField *colMem = [self label:@"内存" size:10 weight:NSFontWeightMedium color:muted align:NSTextAlignmentRight mono:NO];
    colMem.frame = NSMakeRect(W - pad * 2 - 122, procH - 22, 58, 15);
    [procCard addSubview:colMem];
    NSTextField *colCpu = [self label:@"% CPU" size:10 weight:NSFontWeightMedium color:muted align:NSTextAlignmentRight mono:NO];
    colCpu.frame = NSMakeRect(W - pad * 2 - 60, procH - 22, 48, 15);
    [procCard addSubview:colCpu];

    self.procNameLabels = [NSMutableArray array];
    self.procMemLabels  = [NSMutableArray array];
    self.procCpuLabels  = [NSMutableArray array];
    for (int i = 0; i < 5; i++) {
        CGFloat py = procH - 42 - i * 17.5;
        NSTextField *nf = [self label:@"—" size:11 weight:NSFontWeightMedium color:snow align:NSTextAlignmentLeft mono:NO];
        nf.frame = NSMakeRect(12, py, W - pad * 2 - 140, 15);
        [procCard addSubview:nf];
        NSTextField *mf = [self label:@"" size:11 weight:NSFontWeightRegular color:sec align:NSTextAlignmentRight mono:YES];
        mf.frame = NSMakeRect(W - pad * 2 - 122, py, 58, 15);
        [procCard addSubview:mf];
        NSTextField *cf = [self label:@"" size:11 weight:NSFontWeightMedium color:sec align:NSTextAlignmentRight mono:YES];
        cf.frame = NSMakeRect(W - pad * 2 - 60, py, 48, 15);
        [procCard addSubview:cf];
        [self.procNameLabels addObject:nf];
        [self.procMemLabels addObject:mf];
        [self.procCpuLabels addObject:cf];
    }
    [root addSubview:procCard];

    // ---- 7. ROW 6: BOTTOM ACTIONS & LIFETIME STATS (y = 12, h = 46) ----
    CGFloat botY = 12.0;
    CGFloat botH = 46.0;
    AeraGlassCard *botCard = [[AeraGlassCard alloc] initWithFrame:NSMakeRect(pad, botY, W - pad * 2, botH)];

    self.caffeinateBtn = [self pillButton:@"☕ 常亮" frame:NSMakeRect(10, 11, 66, 24) action:@selector(onToggleCaffeinate:) primary:NO];
    [botCard addSubview:self.caffeinateBtn];

    NSButton *cleanBtn = [self pillButton:@"✦ 清理" frame:NSMakeRect(82, 11, 66, 24) action:@selector(onOpenClean:) primary:NO];
    [botCard addSubview:cleanBtn];

    CGFloat sx = 156;
    CGFloat sw = (W - pad * 2 - sx - 36) / 3.0;
    NSArray<NSString *> *sLabels = @[@"已清理", @"已卸载", @"已优化"];
    NSMutableArray<NSTextField *> *sVals = [NSMutableArray array];
    for (int i = 0; i < 3; i++) {
        NSTextField *v = [self label:@"0" size:11 weight:NSFontWeightSemibold color:snow align:NSTextAlignmentCenter mono:YES];
        v.frame = NSMakeRect(sx + i * sw, 22, sw, 15);
        [botCard addSubview:v];
        NSTextField *k = [self label:sLabels[i] size:9 weight:NSFontWeightRegular color:muted align:NSTextAlignmentCenter mono:NO];
        k.frame = NSMakeRect(sx + i * sw, 8, sw, 12);
        [botCard addSubview:k];
        [sVals addObject:v];
    }
    self.statCleanedVal     = sVals[0];
    self.statUninstalledVal = sVals[1];
    self.statOptimizedVal   = sVals[2];

    NSButton *quitBtn = [self pillButton:@"×" frame:NSMakeRect(W - pad * 2 - 30, 12, 22, 22) action:@selector(onQuitMenu:) primary:NO];
    quitBtn.toolTip = @"关闭顶部菜单栏图标";
    [botCard addSubview:quitBtn];
    [root addSubview:botCard];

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

// ==================== FLOATING CARD DETAIL OVERLAY ====================

- (NSString *)detailTitleForKey:(NSString *)key {
    if ([key isEqualToString:@"cpu"])     return @"处理器详情";
    if ([key isEqualToString:@"gpu"])     return @"图形处理器详情";
    if ([key isEqualToString:@"memory"])  return @"内存明细";
    if ([key isEqualToString:@"disk"])    return @"存储与 S.M.A.R.T. 详情";
    if ([key isEqualToString:@"network"]) return @"网络与 Wi-Fi 链路";
    if ([key isEqualToString:@"fan"])     return @"风扇与温控传感器（只读）";
    if ([key isEqualToString:@"battery"]) return @"电池与电源输入";
    return @"硬件详情";
}

- (void)onCardClicked:(NSString *)cardKey {
    self.activeDetailKey = cardKey;
    [self renderDetailOverlay];
}

- (void)dismissDetailOverlay:(id)sender {
    self.activeDetailKey = nil;
    [self.detailOverlay removeFromSuperview];
    self.detailOverlay = nil;
}

- (void)onCopyDetailRow:(AeraCopyButton *)sender {
    if (sender.payloadText.length == 0) return;
    NSPasteboard *pb = [NSPasteboard generalPasteboard];
    [pb clearContents];
    [pb setString:sender.payloadText forType:NSPasteboardTypeString];

    NSMutableAttributedString *okAtt = [[NSMutableAttributedString alloc] initWithString:@"✓" attributes:@{
        NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightBold]
    }];
    sender.attributedTitle = okAtt;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(1.2 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        if (sender.superview != nil) {
            NSMutableAttributedString *defAtt = [[NSMutableAttributedString alloc] initWithString:@"⧉" attributes:@{
                NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.65],
                NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightRegular]
            }];
            sender.attributedTitle = defAtt;
        }
    });
}

- (void)renderDetailOverlay {
    if (!self.rootGlass || self.activeDetailKey.length == 0) return;
    [self.detailOverlay removeFromSuperview];
    self.detailOverlay = nil;

    NSDictionary *detailsMap = self.lastSnapshot[@"details"];
    NSArray *rows = [detailsMap isKindOfClass:[NSDictionary class]] ? detailsMap[self.activeDetailKey] : nil;
    if (![rows isKindOfClass:[NSArray class]] || rows.count == 0) {
        rows = @[@{@"key": @"状态", @"value": @"正在采集硬件读数…"}];
    }

    NSRect bounds = self.rootGlass.bounds;
    AeraScrimView *scrim = [[AeraScrimView alloc] initWithFrame:bounds];
    scrim.wantsLayer = YES;
    scrim.layer.backgroundColor = [NSColor colorWithSRGBRed:0.04 green:0.06 blue:0.11 alpha:0.58].CGColor;
    scrim.dismissTarget = self;
    scrim.dismissAction = @selector(dismissDetailOverlay:);

    CGFloat boxW = bounds.size.width - 28.0;
    CGFloat rowH = 28.0;
    CGFloat headerH = 38.0;
    CGFloat padV = 12.0;
    CGFloat boxH = headerH + rows.count * rowH + padV;
    if (boxH > bounds.size.height - 40.0) boxH = bounds.size.height - 40.0;
    CGFloat boxY = (bounds.size.height - boxH) / 2.0;

    NSView *box = [[NSView alloc] initWithFrame:NSMakeRect(14.0, boxY, boxW, boxH)];
    box.wantsLayer = YES;
    box.layer.cornerRadius = 16.0;
    box.layer.backgroundColor = [NSColor colorWithSRGBRed:0.105 green:0.135 blue:0.215 alpha:0.97].CGColor;
    box.layer.borderColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.18].CGColor;
    box.layer.borderWidth = 1.0;

    NSColor *snow  = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:1.0];
    NSColor *muted = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.60];

    NSTextField *titleLbl = [self label:[self detailTitleForKey:self.activeDetailKey] size:12.5 weight:NSFontWeightSemibold color:snow align:NSTextAlignmentLeft mono:NO];
    titleLbl.frame = NSMakeRect(16, boxH - 30, boxW - 54, 18);
    [box addSubview:titleLbl];

    NSButton *closeBtn = [self pillButton:@"×" frame:NSMakeRect(boxW - 34, boxH - 31, 22, 22) action:@selector(dismissDetailOverlay:) primary:NO];
    [box addSubview:closeBtn];

    NSView *sep = [[NSView alloc] initWithFrame:NSMakeRect(14, boxH - headerH, boxW - 28, 0.75)];
    sep.wantsLayer = YES;
    sep.layer.backgroundColor = [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
    [box addSubview:sep];

    for (NSUInteger i = 0; i < rows.count; i++) {
        NSDictionary *r = rows[i];
        if (![r isKindOfClass:[NSDictionary class]]) continue;
        NSString *k = r[@"key"] ?: @"";
        NSString *v = r[@"value"] ?: @"—";
        NSString *cp = r[@"copy"];
        BOOL hasCopy = ([cp isKindOfClass:[NSString class]] && cp.length > 0);

        CGFloat ry = boxH - headerH - 8.0 - (i + 1) * rowH + 6.0;
        NSTextField *kl = [self label:k size:12.0 weight:NSFontWeightRegular color:muted align:NSTextAlignmentLeft mono:NO];
        kl.frame = NSMakeRect(16, ry, 108, 17);
        [box addSubview:kl];

        CGFloat rightPad = hasCopy ? 36.0 : 16.0;
        NSTextField *vl = [self label:v size:12.0 weight:NSFontWeightSemibold color:snow align:NSTextAlignmentRight mono:YES];
        vl.frame = NSMakeRect(124, ry, boxW - 124 - rightPad, 17);
        [box addSubview:vl];

        if (hasCopy) {
            AeraCopyButton *cb = [[AeraCopyButton alloc] initWithFrame:NSMakeRect(boxW - 32, ry - 2, 20, 20)];
            cb.payloadText = cp;
            cb.bordered = NO;
            cb.toolTip = @"复制";
            cb.target = self;
            cb.action = @selector(onCopyDetailRow:);
            cb.attributedTitle = [[NSAttributedString alloc] initWithString:@"⧉" attributes:@{
                NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.65],
                NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightRegular]
            }];
            [box addSubview:cb];
        }
    }

    [scrim addSubview:box];
    [self.rootGlass addSubview:scrim];
    self.detailOverlay = scrim;
}

// ==================== LIFECYCLE & LAZY TEARDOWN ====================

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    [[NSApplication sharedApplication] setActivationPolicy:NSApplicationActivationPolicyAccessory];

    self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    if (self.statusItem.button != nil) {
        self.statusItem.button.image = [self makeCrescentIcon];
        self.statusItem.button.imagePosition = NSImageLeft;
        self.statusItem.button.font = [NSFont monospacedDigitSystemFontOfSize:11.5 weight:NSFontWeightMedium];
        self.statusItem.button.title = @"";
        self.statusItem.button.toolTip = @"Aera 系统状态";
        self.statusItem.button.target = self;
        self.statusItem.button.action = @selector(togglePopover:);
    }
}

- (void)teardownPopover {
    [self dismissDetailOverlay:nil];
    self.popover = nil;
    self.rootGlass = nil;
    self.scoreLabel = nil;
    self.scoreDescLabel = nil;
    self.hwPillsLabel = nil;
    self.cpuRightTag = nil;
    self.cpuBigLabel = nil;
    self.cpuBars = nil;
    self.cpuFooter = nil;
    self.gpuRightTag = nil;
    self.gpuBigLabel = nil;
    self.gpuSpark = nil;
    self.gpuFooter = nil;
    self.memRightTag = nil;
    self.memBigLabel = nil;
    self.memSpark = nil;
    self.memFooter = nil;
    self.diskRightTag = nil;
    self.diskBigLabel = nil;
    self.diskBar = nil;
    self.diskFooter = nil;
    self.netRightTag = nil;
    self.netBigLabel = nil;
    self.netSpark = nil;
    self.netFooter = nil;
    self.fanRightTag = nil;
    self.fanBigLabel = nil;
    self.fanBar = nil;
    self.fanFooter = nil;
    self.batTitleLabel = nil;
    self.batHealthLabel = nil;
    self.batBigLabel = nil;
    self.batStatusLabel = nil;
    self.batRing = nil;
    self.btRing = nil;
    self.btCaption = nil;
    self.procNameLabels = nil;
    self.procMemLabels = nil;
    self.procCpuLabels = nil;
    self.procSortBtn = nil;
    self.caffeinateBtn = nil;
    self.statCleanedVal = nil;
    self.statUninstalledVal = nil;
    self.statOptimizedVal = nil;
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

    NSInteger score = [d[@"health_score"] integerValue];
    self.scoreLabel.stringValue = [NSString stringWithFormat:@"%ld", (long)score];
    self.scoreDescLabel.stringValue = d[@"health_label"] ?: @"很好";
    self.scoreDescLabel.textColor = (score < 60) ? rose : (score < 80 ? amber : pine);
    self.hwPillsLabel.stringValue = d[@"hw_summary"] ?: @"";

    // CPU
    self.cpuRightTag.stringValue = d[@"cpu_tag"] ?: @"";
    self.cpuBigLabel.stringValue = d[@"cpu_pct"] ?: @"--%";
    self.cpuFooter.stringValue   = d[@"cpu_footer"] ?: @"";
    self.cpuBars.pCoreCount      = [d[@"p_core_count"] integerValue];
    self.cpuBars.values          = [d[@"per_core"] isKindOfClass:[NSArray class]] ? d[@"per_core"] : @[];
    [self.cpuBars setNeedsDisplay:YES];

    // GPU
    self.gpuRightTag.stringValue = d[@"gpu_tag"] ?: @"";
    self.gpuBigLabel.stringValue = d[@"gpu_pct"] ?: @"--%";
    self.gpuFooter.stringValue   = d[@"gpu_footer"] ?: @"";
    self.gpuSpark.values         = [d[@"gpu_history"] isKindOfClass:[NSArray class]] ? d[@"gpu_history"] : @[];
    [self.gpuSpark setNeedsDisplay:YES];

    // Memory
    NSString *press = d[@"mem_pressure"] ?: @"normal";
    self.memRightTag.stringValue = d[@"mem_tag"] ?: @"压力正常";
    self.memRightTag.textColor   = [press isEqualToString:@"critical"] ? rose : ([press isEqualToString:@"warn"] ? amber : pine);
    self.memBigLabel.stringValue = d[@"mem_pct"] ?: @"--%";
    self.memFooter.stringValue   = d[@"mem_footer"] ?: @"";
    self.memSpark.values         = [d[@"mem_history"] isKindOfClass:[NSArray class]] ? d[@"mem_history"] : @[];
    self.memSpark.strokeColor    = [press isEqualToString:@"critical"] ? rose : ([press isEqualToString:@"warn"] ? amber : pine);
    [self.memSpark setNeedsDisplay:YES];

    // Disk
    self.diskRightTag.stringValue = d[@"disk_total"] ?: @"";
    self.diskBigLabel.stringValue = d[@"disk_free"] ?: @"--";
    self.diskFooter.stringValue   = d[@"disk_footer"] ?: @"";
    double dr = [d[@"disk_ratio"] doubleValue];
    self.diskBar.ratio = dr;
    self.diskBar.fillColor = (dr >= 0.90) ? rose : (dr >= 0.80 ? amber : [NSColor colorWithSRGBRed:0.404 green:0.655 blue:0.961 alpha:1.0]);
    [self.diskBar setNeedsDisplay:YES];

    // Network
    self.netRightTag.stringValue = d[@"net_tag"] ?: @"Wi-Fi";
    self.netBigLabel.stringValue = d[@"net_down"] ?: @"< 1 KB/s";
    self.netFooter.stringValue   = d[@"net_footer"] ?: @"";
    self.netSpark.values         = [d[@"net_history"] isKindOfClass:[NSArray class]] ? d[@"net_history"] : @[];
    [self.netSpark setNeedsDisplay:YES];

    // Fan
    self.fanRightTag.stringValue = d[@"fan_tag"] ?: @"自动";
    self.fanBigLabel.stringValue = d[@"fan_rpm"] ?: @"0 RPM";
    self.fanFooter.stringValue   = d[@"fan_footer"] ?: @"";
    double fr = [d[@"fan_ratio"] doubleValue];
    self.fanBar.ratio = fr;
    self.fanBar.fillColor = (fr >= 0.80) ? amber : pine;
    [self.fanBar setNeedsDisplay:YES];

    // Battery & Bluetooth
    self.batTitleLabel.stringValue = d[@"bat_title"] ?: @"电源";
    NSString *bh = d[@"bat_health"] ?: @"";
    self.batHealthLabel.hidden = (bh.length == 0);
    self.batHealthLabel.stringValue = bh;
    self.batBigLabel.stringValue = d[@"bat_big"] ?: @"";
    self.batStatusLabel.stringValue = d[@"bat_status"] ?: @"";
    double br = [d[@"bat_ratio"] doubleValue];
    self.batRing.ratio = br;
    self.batRing.ringColor = (br <= 0.20) ? rose : (br <= 0.35 ? amber : pine);
    [self.batRing setNeedsDisplay:YES];

    NSString *btl = d[@"bt_label"] ?: @"";
    if (btl.length > 0) {
        self.btRing.hidden = NO;
        self.btRing.ratio = [d[@"bt_ratio"] doubleValue];
        [self.btRing setNeedsDisplay:YES];
        self.btCaption.stringValue = btl;
    } else {
        self.btRing.hidden = YES;
        self.btCaption.stringValue = @"";
    }

    // Top 5 processes
    NSString *sortLbl = d[@"proc_sort_label"] ?: @"按内存 ▾";
    NSMutableAttributedString *att = [[NSMutableAttributedString alloc] initWithString:sortLbl attributes:@{
        NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.86],
        NSFontAttributeName: [NSFont systemFontOfSize:10.0 weight:NSFontWeightMedium]
    }];
    self.procSortBtn.attributedTitle = att;

    NSArray *procs = [d[@"procs"] isKindOfClass:[NSArray class]] ? d[@"procs"] : @[];
    for (int i = 0; i < 5; i++) {
        if (i < (int)procs.count && [procs[i] isKindOfClass:[NSDictionary class]]) {
            NSDictionary *p = procs[i];
            self.procNameLabels[i].stringValue = p[@"name"] ?: @"";
            self.procMemLabels[i].stringValue  = p[@"mem"] ?: @"";
            self.procCpuLabels[i].stringValue  = p[@"cpu"] ?: @"";
            double cpuVal = [p[@"cpu_num"] doubleValue];
            self.procCpuLabels[i].textColor = (cpuVal >= 60.0) ? rose : (cpuVal >= 30.0 ? amber : snow);
        } else {
            self.procNameLabels[i].stringValue = @"";
            self.procMemLabels[i].stringValue  = @"";
            self.procCpuLabels[i].stringValue  = @"";
        }
    }

    // Lifetime stats
    self.statCleanedVal.stringValue     = d[@"stat_cleaned"] ?: @"0 B";
    self.statUninstalledVal.stringValue = d[@"stat_uninstalled"] ?: @"0";
    self.statOptimizedVal.stringValue   = d[@"stat_optimized"] ?: @"0";

    // Refresh open detail overlay in real time!
    if (self.activeDetailKey.length > 0 && self.detailOverlay != nil) {
        [self renderDetailOverlay];
    }
}

- (void)setCaffeinateVisual:(BOOL)active {
    self.caffActive = active;
    if (self.caffeinateBtn == nil) return;
    NSColor *pine = [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:1.0];
    NSString *title = active ? @"☕ 常亮中" : @"☕ 常亮";
    self.caffeinateBtn.layer.backgroundColor = active
        ? [NSColor colorWithSRGBRed:0.373 green:0.722 blue:0.604 alpha:0.22].CGColor
        : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.10].CGColor;
    self.caffeinateBtn.layer.borderColor = active
        ? pine.CGColor
        : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.14].CGColor;
    NSMutableAttributedString *att = [[NSMutableAttributedString alloc] initWithString:title attributes:@{
        NSForegroundColorAttributeName: active ? pine : [NSColor colorWithSRGBRed:0.957 green:0.965 blue:0.980 alpha:0.90],
        NSFontAttributeName: [NSFont systemFontOfSize:11.0 weight:NSFontWeightMedium]
    }];
    self.caffeinateBtn.attributedTitle = att;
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
