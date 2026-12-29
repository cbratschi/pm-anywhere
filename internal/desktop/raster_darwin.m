//go:build darwin && cgo

#import <AppKit/AppKit.h>

NSWindow *pmWindowForDrawable(uintptr_t drawable);
CGImageRef pmCopyRGBA(unsigned char *pixels, int width, int height, int stride);

// Tk measures its canvas in points. The backing scale is a property of
// the window's current screen and can change without a PM layout change.
double pmRasterScale(uintptr_t drawable) {
    NSWindow *window = pmWindowForDrawable(drawable);
    return window ? window.backingScaleFactor : NSScreen.mainScreen.backingScaleFactor;
}

// The two NSImage variants share device pixels between the light and
// dark copies that Tk makes of a named image. Tk still owns clipping,
// placement, stacking and input. No Go pointers escape the upload.
@interface PMRasterSource : NSObject {
@public
    CGImageRef pixels;
    NSImage *pending;
}
@end

@implementation PMRasterSource
- (void)dealloc {
    if (pixels) {
        CGImageRelease(pixels);
    }
    [super dealloc];
}
@end

// PMCanvasRaster presents the absolute PM pixels of a Tk canvas image.
// The Aqua canvas supplies the full destination and a top-left dirty
// rectangle in image points. Map that rectangle to a clip on the same
// grid so a partially exposed band retains its original position.
@interface PMCanvasRaster : NSImage {
    PMRasterSource *source;
}

- (instancetype)initWithSize:(NSSize)size source:(PMRasterSource *)backing;
@end

@implementation PMCanvasRaster
- (instancetype)initWithSize:(NSSize)size source:(PMRasterSource *)backing {
    self = [super initWithSize:size];
    if (self) {
        source = [backing retain];
        self.cacheMode = NSImageCacheNever;
    }
    return self;
}

- (id)copyWithZone:(NSZone *)zone {
    return [[PMCanvasRaster allocWithZone:zone] initWithSize:self.size source:source];
}

- (void)dealloc {
    [source release];
    [super dealloc];
}

- (void)drawInRect:(NSRect)frame
          fromRect:(NSRect)dirty
         operation:(NSCompositingOperation)operation
          fraction:(CGFloat)alpha
    respectFlipped:(BOOL)respectFlipped
             hints:(NSDictionary *)hints {
    CGImageRef pixels = source->pixels;
    NSGraphicsContext *graphics = NSGraphicsContext.currentContext;
    CGContextRef context = graphics.CGContext;
    if (!pixels || !context || NSIsEmptyRect(frame)) {
        return;
    }

    CGContextSaveGState(context);
    CGContextSetAlpha(context, alpha);
    if (!NSIsEmptyRect(dirty)) {
        CGContextClipToRect(context, NSOffsetRect(dirty, NSMinX(frame), NSMinY(frame)));
    }
    if (respectFlipped && graphics.isFlipped) {
        CGContextTranslateCTM(context, NSMinX(frame), NSMaxY(frame));
        CGContextScaleCTM(context, 1, -1);
        frame.origin = NSZeroPoint;
    }

    CGContextSetInterpolationQuality(context, kCGInterpolationHigh);
    CGContextDrawImage(context, frame, pixels);
    CGContextRestoreGState(context);
}
@end

// Only the UI thread creates images. Reserve the name for one synchronous
// "image create nsimage" call, then release it before the next upload.
uintptr_t pmNewRaster(const char *name, int width, int height) {
    @autoreleasepool {
        PMRasterSource *source = [[PMRasterSource alloc] init];
        NSSize size = NSMakeSize(width, height);
        NSImage *image = [[[PMCanvasRaster alloc] initWithSize:size source:source] autorelease];
        if (![image setName:[NSString stringWithUTF8String:name]]) {
            [source release];
            return 0;
        }
        source->pending = [image retain];
        return (uintptr_t)source;
    }
}

// The NSImage held by Tk is independent of its short-lived registered name.
void pmFinishRaster(uintptr_t handle) {
    PMRasterSource *source = (PMRasterSource *)handle;
    [source->pending setName:nil];
    [source->pending release];
    source->pending = nil;
}

// The canvas item is recreated at each refresh, so replacing the backing
// updates a pressed button without registering a new image with Tk.
int pmUploadRaster(uintptr_t handle, unsigned char *data, int width, int height, int stride) {
    PMRasterSource *source = (PMRasterSource *)handle;
    CGImageRef next = pmCopyRGBA(data, width, height, stride);
    if (!next) {
        return 0;
    }
    if (source->pixels) {
        CGImageRelease(source->pixels);
    }
    source->pixels = next;
    return 1;
}

// Discard pixel storage even if AppKit still holds a cached image copy.
void pmCloseRaster(uintptr_t handle) {
    PMRasterSource *source = (PMRasterSource *)handle;
    if (source->pixels) {
        CGImageRelease(source->pixels);
        source->pixels = NULL;
    }
    [source release];
}
