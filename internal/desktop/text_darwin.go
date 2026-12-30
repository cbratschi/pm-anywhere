//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework CoreText -framework CoreGraphics -framework CoreFoundation
#include <CoreText/CoreText.h>

// Core Text retains its own copy for this process only. Aqua can enumerate
// the available families at startup, so register the faces before loading Tk.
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

// Require an exact family so a system substitute cannot silently replace
// either private WarpSans size. The registered fonts are process-local.
static bool has_display_family(CFStringRef name) {
    enum { familyAttributes = 1 }; // Only the family name is mandatory.

    const void *key = kCTFontFamilyNameAttribute;
    const void *value = name;
    CFDictionaryRef attributes = CFDictionaryCreate(NULL, &key, &value, familyAttributes,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    if (!attributes) {
        return false;
    }

    CTFontDescriptorRef request = CTFontDescriptorCreateWithAttributes(attributes);
    CFRelease(attributes);
    if (!request) {
        return false;
    }

    CFSetRef required = CFSetCreate(NULL, &key, familyAttributes, &kCFTypeSetCallBacks);
    if (!required) {
        CFRelease(request);
        return false;
    }

    CTFontDescriptorRef face = CTFontDescriptorCreateMatchingFontDescriptor(request, required);
    CFRelease(required);
    CFRelease(request);
    if (!face) {
        return false;
    }

    CFTypeRef family = CTFontDescriptorCopyAttribute(face, kCTFontFamilyNameAttribute);
    CFRelease(face);
    if (!family) {
        return false;
    }

    bool exact = CFEqual(family, name);
    CFRelease(family);
    return exact;
}

// Return a hint only when the complete family is available. The Tcl
// script retains its normal discovery path if neither choice matches.
static const char *display_family(void) {
    if (has_display_family(CFSTR("PM WarpSans")) &&
            has_display_family(CFSTR("PM WarpSans Large"))) {
        return "PM WarpSans";
    }

    if (has_display_family(CFSTR("Workplace Sans"))) {
        return "Workplace Sans";
    }

    return "";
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

// displayFamily checks only the PM families needed by the startup script.
// Enumerating every installed font through AppKit delays the first window.
func displayFamily() string {
    return C.GoString(C.display_family())
}
