//go:build darwin

package macos

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#import <stdlib.h>

static unsigned char* aeraIconPNGForFile(const char* cPath, int sizePx, int* outLen) {
    @autoreleasepool {
        if (cPath == NULL || outLen == NULL) {
            return NULL;
        }
        *outLen = 0;
        NSString *path = [NSString stringWithUTF8String:cPath];
        if (path == nil || [path length] == 0) {
            return NULL;
        }
        NSImage *icon = [[NSWorkspace sharedWorkspace] iconForFile:path];
        if (icon == nil) {
            return NULL;
        }
        NSSize targetSize = NSMakeSize(sizePx, sizePx);
        NSBitmapImageRep *rep = [[NSBitmapImageRep alloc]
            initWithBitmapDataPlanes:NULL
                          pixelsWide:sizePx
                          pixelsHigh:sizePx
                       bitsPerSample:8
                     samplesPerPixel:4
                            hasAlpha:YES
                            isPlanar:NO
                      colorSpaceName:NSCalibratedRGBColorSpace
                         bytesPerRow:0
                        bitsPerPixel:0];
        if (rep == nil) {
            return NULL;
        }
        [rep setSize:targetSize];
        [NSGraphicsContext saveGraphicsState];
        NSGraphicsContext *ctx = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
        [NSGraphicsContext setCurrentContext:ctx];
        [ctx setImageInterpolation:NSImageInterpolationHigh];
        [icon drawInRect:NSMakeRect(0, 0, sizePx, sizePx)
                fromRect:NSZeroRect
               operation:NSCompositingOperationCopy
                fraction:1.0];
        [NSGraphicsContext restoreGraphicsState];

        NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        if (png == nil || [png length] == 0) {
            return NULL;
        }
        NSUInteger len = [png length];
        unsigned char *buf = (unsigned char*)malloc(len);
        if (buf == NULL) {
            return NULL;
        }
        memcpy(buf, [png bytes], len);
        *outLen = (int)len;
        return buf;
    }
}
*/
import "C"

import (
	"encoding/base64"
	"sync"
	"unsafe"
)

var (
	iconCacheMu sync.RWMutex
	iconCache   = make(map[string]string)
)

// FileIconDataURL returns a cached base64 PNG data URL for any macOS file, folder, or .app bundle.
func FileIconDataURL(path string, sizePx int) string {
	cleaned := expandHome(path)
	if cleaned == "" {
		return ""
	}
	if sizePx <= 0 || sizePx > 256 {
		sizePx = 64
	}

	iconCacheMu.RLock()
	if cached, ok := iconCache[cleaned]; ok {
		iconCacheMu.RUnlock()
		return cached
	}
	iconCacheMu.RUnlock()

	cPath := C.CString(cleaned)
	defer C.free(unsafe.Pointer(cPath))

	var outLen C.int
	buf := C.aeraIconPNGForFile(cPath, C.int(sizePx), &outLen)
	if buf == nil || outLen <= 0 {
		return ""
	}
	defer C.free(unsafe.Pointer(buf))

	raw := C.GoBytes(unsafe.Pointer(buf), outLen)
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)

	iconCacheMu.Lock()
	if len(iconCache) > 512 {
		// Prevent unbounded growth across long desktop sessions.
		iconCache = make(map[string]string, 128)
	}
	iconCache[cleaned] = dataURL
	iconCacheMu.Unlock()

	return dataURL
}
