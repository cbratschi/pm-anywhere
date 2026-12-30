//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>

NSWindow *pmWindowForDrawable(uintptr_t drawable);

// Each video view keeps its opaque guest image below all optional overlays.
static const NSUInteger pmVideoBaseLayerCount = 1;

// This view owns no responder or application state. All mouse and keyboard
// handling stays with the underlying Tk window and its existing PM bindings.
@interface PMVideoView : NSView
@property(nonatomic, readonly) CALayer *imageLayer;
@end

@implementation PMVideoView
- (instancetype)initWithFrame:(NSRect)frame {
    self = [super initWithFrame:frame];
    if (self) {
        self.wantsLayer = YES;
        self.layer.masksToBounds = YES;
        CALayer *image = [CALayer layer];
        image.magnificationFilter = kCAFilterNearest;
        image.minificationFilter = kCAFilterLinear;
        [self.layer addSublayer:image];
        _imageLayer = image;
    }
    return self;
}

- (NSView *)hitTest:(NSPoint)point {
    return nil;
}
@end

// Make an owned copy of one premultiplied Go RGBA image. AppKit and
// Core Animation can retain the CGImage after the call returns.
CGImageRef pmCopyRGBA(unsigned char *pixels, int width, int height, int stride) {
    const size_t channelBits = 8;
    const size_t rgbaChannels = 4;
    const size_t pixelBits = rgbaChannels * channelBits;
    CFDataRef data = CFDataCreate(NULL, pixels, (CFIndex)stride * height);
    if (!data) {
        return NULL;
    }
    CGDataProviderRef provider = CGDataProviderCreateWithCFData(data);
    CFRelease(data);
    if (!provider) {
        return NULL;
    }
    CGColorSpaceRef color = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGImageRef image = CGImageCreate(width, height, channelBits, pixelBits, stride, color,
        kCGBitmapByteOrder32Big | kCGImageAlphaPremultipliedLast, provider, NULL, false,
        kCGRenderingIntentDefault);
    CGColorSpaceRelease(color);
    CGDataProviderRelease(provider);
    return image;
}

// Frame and clipping coordinates are AppKit points relative to the top-left
// corner of Tk's content view. A missing drawable selects the portable path.
uintptr_t pmPresentVideo(uintptr_t drawable, uintptr_t handle, unsigned char *pixels,
    int width, int height, int stride, int left, int top, int clipWidth, int clipHeight,
    int x, int y, int targetWidth, int targetHeight) {
    const uintptr_t noView = 0; // Select the Tk fallback when no layer is ready.
    @autoreleasepool {
        NSView *content = pmWindowForDrawable(drawable).contentView;
        PMVideoView *view = (PMVideoView *)handle;
        if (!content || (view && view.superview != content) || (!view && !pixels)) {
            return noView;
        }
        CGImageRef image = pixels ? pmCopyRGBA(pixels, width, height, stride) : NULL;
        if (pixels && !image) {
            return noView;
        }
        CGFloat bottom = content.isFlipped ? top : NSHeight(content.bounds) - top - clipHeight;
        NSRect clip = NSMakeRect(left, bottom, clipWidth, clipHeight);
        [CATransaction begin];
        [CATransaction setDisableActions:YES];
        if (!view) {
            view = [[PMVideoView alloc] initWithFrame:clip];
            [content addSubview:view];
        } else if (!NSEqualRects(view.frame, clip)) {
            view.frame = clip;
        }
        view.imageLayer.frame = CGRectMake(x, clipHeight - y - targetHeight, targetWidth, targetHeight);
        if (image) {
            view.imageLayer.contents = (id)image;
            CGImageRelease(image);
        }
        [CATransaction commit];
        return (uintptr_t)view;
    }
}

// Add or replace one device-resolution transparent overlay above the base
// image. The same clipped noninteractive AppKit view owns every layer.
int pmPresentVideoOverlay(uintptr_t handle, unsigned index, unsigned char *pixels,
    int width, int height, int stride, int x, int y, int targetWidth, int targetHeight) {
    @autoreleasepool {
        PMVideoView *view = (PMVideoView *)handle;
        if (!view || !view.superview || targetWidth <= 0 || targetHeight <= 0) {
            return 0;
        }
        NSArray<CALayer *> *layers = view.layer.sublayers;
        NSUInteger slot = (NSUInteger)index + pmVideoBaseLayerCount;
        if (slot > layers.count || (slot == layers.count && !pixels)) {
            return 0;
        }
        CGImageRef image = pixels ? pmCopyRGBA(pixels, width, height, stride) : NULL;
        if (pixels && !image) {
            return 0;
        }
        [CATransaction begin];
        [CATransaction setDisableActions:YES];
        CALayer *overlay;
        if (slot == layers.count) {
            overlay = [CALayer layer];
            overlay.magnificationFilter = kCAFilterNearest;
            overlay.minificationFilter = kCAFilterLinear;
            [view.layer addSublayer:overlay];
        } else {
            overlay = layers[slot];
        }
        overlay.frame = CGRectMake(x, NSHeight(view.bounds) - y - targetHeight, targetWidth, targetHeight);
        if (image) {
            overlay.contents = (id)image;
            CGImageRelease(image);
        }
        [CATransaction commit];
        return 1;
    }
}

// Remove stale overlays after a shorter frame, retaining the base image.
void pmTrimVideoOverlays(uintptr_t handle, unsigned count) {
    PMVideoView *view = (PMVideoView *)handle;
    if (!view) {
        return;
    }
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    while (view.layer.sublayers.count > (NSUInteger)count + pmVideoBaseLayerCount) {
        [view.layer.sublayers.lastObject removeFromSuperlayer];
    }
    [CATransaction commit];
}

// The Tk window may already be gone when the last DIVE buffer is released.
void pmCloseVideo(uintptr_t handle) {
    PMVideoView *view = (PMVideoView *)handle;
    [view removeFromSuperview];
    [view release];
}

// Capture only the requested application's content rectangle. This test helper
// never captures the desktop, other windows, or a user's documents.
int pmCaptureClient(uintptr_t drawable, int left, int top, int width, int height, const char *path) {
    @autoreleasepool {
        NSView *content = pmWindowForDrawable(drawable).contentView;
        if (!content || width <= 0 || height <= 0) {
            return 0;
        }
        CGFloat bottom = content.isFlipped ? top : NSHeight(content.bounds) - top - height;
        NSRect bounds = NSMakeRect(left, bottom, width, height);
        NSBitmapImageRep *rep = [content bitmapImageRepForCachingDisplayInRect:bounds];
        if (!rep) {
            return 0;
        }
        [content cacheDisplayInRect:bounds toBitmapImageRep:rep];
        NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        return [png writeToFile:[NSString stringWithUTF8String:path] atomically:YES] ? 1 : 0;
    }
}
