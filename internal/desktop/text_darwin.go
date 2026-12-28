//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework CoreText -framework CoreGraphics -framework CoreFoundation
#include <CoreText/CoreText.h>

// Core Text retains its own copy for this process only. Tk enumerates the
// available families at startup, so register the faces before loading it.
static void register_display_font(const unsigned char *bytes, size_t size) {
    CFDataRef data = CFDataCreate(NULL, bytes, size);
    if (!data) {
        return;
    }
    CGDataProviderRef provider = CGDataProviderCreateWithCFData(data);
    CFRelease(data);
    if (!provider) {
        return;
    }
    CGFontRef font = CGFontCreateWithDataProvider(provider);
    CGDataProviderRelease(provider);
    if (font) {
        // Tk needs family lookup. Descriptors created from memory alone fail
        // registration with kCTFontManagerErrorInsufficientInfo on macOS 26.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
        CTFontManagerRegisterGraphicsFont(font, NULL);
#pragma clang diagnostic pop
        CGFontRelease(font);
    }
}
*/
import "C"

import (
    "golang.org/x/image/font/gofont/gomono"
    "golang.org/x/image/font/gofont/goregular"

    "pmanywhere/internal/pmfont"
)

// registerDisplayFonts gives Aqua the private WarpSans outlines when
// available and the bundled fonts. No system registration is changed.
func registerDisplayFonts() {
    faces := [][]byte{
        pmfont.WorkplaceSans(false),
        pmfont.WorkplaceSans(true),
        goregular.TTF,
        gomono.TTF,
    }

    for _, data := range append(faces, pmfont.WarpDisplayFonts()...) {
        C.register_display_font((*C.uchar)(&data[0]), C.size_t(len(data)))
    }
}
