//go:build darwin && cgo

#import <AppKit/AppKit.h>
#include <stdbool.h>

CGImageRef pmCopyRGBA(unsigned char *pixels, int width, int height, int stride);

// AppKit copies the pixel data before the caller returns to Go. NSCursor
// measures its hotspot from the top left of the source image in points.
uintptr_t pmNewCursor(unsigned char *pixels, int width, int height, int stride, int x, int y) {
    @autoreleasepool {
        CGImageRef copy = pmCopyRGBA(pixels, width, height, stride);
        if (!copy) {
            return 0;
        }

        NSImage *image = [[NSImage alloc] initWithCGImage:copy size:NSMakeSize(width, height)];
        CGImageRelease(copy);

        NSCursor *cursor = [[NSCursor alloc] initWithImage:image hotSpot:NSMakePoint(x, y)];
        [image release];

        return (uintptr_t)cursor;
    }
}

// A motion handler may run after an editor or a window edge has already
// selected its own shape. Never replace that widget's cursor on release.
void pmSelectCursor(uintptr_t handle, bool active) {
    NSCursor *cursor = (NSCursor *)handle;

    if (active) {
        [cursor set];
    } else if (NSCursor.currentCursor == cursor) {
        [NSCursor.arrowCursor set];
    }
}

// Balance pmNewCursor on the UI thread before disposing the Tk client.
void pmFreeCursor(uintptr_t handle) {
    pmSelectCursor(handle, false);
    [(NSCursor *)handle release];
}
