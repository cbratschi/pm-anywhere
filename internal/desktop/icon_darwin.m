//go:build darwin && cgo

#import <AppKit/AppKit.h>

// Use a single Dock icon even when Tk creates a new root for a modal dialog.
int pmSetDockIcon(const unsigned char *png, size_t length) {
    @autoreleasepool {
        NSData *data = [NSData dataWithBytes:png length:length];
        NSImage *image = [[NSImage alloc] initWithData:data];
        if (!image) {
            return NO;
        }

        [NSApp setApplicationIconImage:image];
        [image release];

        return [NSApp applicationIconImage] != nil;
    }
}
