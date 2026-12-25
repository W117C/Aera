//go:build darwin

package macos

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

// Recursively tune any NSVisualEffectView installed by Wails so the window uses genuine
// macOS dark frosted glass (HUD / UnderWindowBackground) behind the transparent WKWebView.
static void aeraTuneVisualEffectViews(NSView *view) {
    if (view == nil) return;
    if ([view isKindOfClass:[NSVisualEffectView class]]) {
        NSVisualEffectView *vev = (NSVisualEffectView *)view;
        vev.blendingMode = NSVisualEffectBlendingModeBehindWindow;
        vev.state = NSVisualEffectStateActive;
        if (@available(macOS 10.14, *)) {
            vev.material = NSVisualEffectMaterialHUDWindow;
            vev.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        }
    }
    for (NSView *sub in view.subviews) {
        aeraTuneVisualEffectViews(sub);
    }
}

static void aeraEnableNativeFrostedGlass(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            NSApplication *app = [NSApplication sharedApplication];
            if (@available(macOS 10.14, *)) {
                app.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
            }
            for (NSWindow *win in app.windows) {
                if (@available(macOS 10.14, *)) {
                    win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
                }
                win.opaque = NO;
                win.backgroundColor = [NSColor clearColor];
                if (win.contentView != nil) {
                    aeraTuneVisualEffectViews(win.contentView);
                    if (win.contentView.superview != nil) {
                        aeraTuneVisualEffectViews(win.contentView.superview);
                    }
                }
            }
        }
    });
}
*/
import "C"

// EnableNativeFrostedGlass tunes the live macOS NSWindow & NSVisualEffectView
// to genuine dark frosted behind-window vibrancy.
func EnableNativeFrostedGlass() {
	C.aeraEnableNativeFrostedGlass()
}
