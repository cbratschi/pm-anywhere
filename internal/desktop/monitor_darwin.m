//go:build darwin && cgo

#import <AppKit/AppKit.h>

// Tk measures screen points down from the top of the primary display.
// AppKit measures them up from its bottom. Prefer the display containing
// the largest part of this frame, even when another session has focus.
void pmScreenBounds(int x, int y, int width, int height, int *bounds) {
    @autoreleasepool {
        NSArray<NSScreen *> *screens = [NSScreen screens];
        NSScreen *owner = screens.firstObject;
        if (!owner) {
            return;
        }

        CGFloat top = NSMaxY(owner.frame);
        NSRect frame = NSMakeRect(x, top - y - height, width, height);
        CGFloat largest = 0;

        for (NSScreen *screen in screens) {
            NSRect overlap = NSIntersectionRect(frame, screen.frame);
            CGFloat area = NSWidth(overlap) * NSHeight(overlap);

            if (area > largest) {
                owner = screen;
                largest = area;
            }
        }

        for (NSValue *value in @[[NSValue valueWithRect:owner.visibleFrame],
                                 [NSValue valueWithRect:owner.frame]]) {
            NSRect rect = value.rectValue;

            *bounds++ = NSMinX(rect);
            *bounds++ = top - NSMaxY(rect);
            *bounds++ = NSWidth(rect);
            *bounds++ = NSHeight(rect);
        }
    }
}
