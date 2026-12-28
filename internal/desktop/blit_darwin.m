//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>

NSWindow *pmWindowForDrawable(uintptr_t drawable);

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

// Copy only the guest-size RGBA frame. Core Animation can scale it to
// the client and Retina backing resolution without a second software image.
static CGImageRef copiedVideoFrame(unsigned char *pixels, int width, int height, int stride) {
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
        CGImageRef image = pixels ? copiedVideoFrame(pixels, width, height, stride) : NULL;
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

// The Tk window may already be gone when the last DIVE buffer is released.
void pmCloseVideo(uintptr_t handle) {
    PMVideoView *view = (PMVideoView *)handle;
    [view removeFromSuperview];
    [view release];
}
