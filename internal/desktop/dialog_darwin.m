//go:build darwin && cgo

#import <AppKit/AppKit.h>

// Aqua's TKWindow supplies the same drawable identifier as winfo id.
// Check the selector before use because AppKit also owns non-Tk windows.
@protocol PMDrawable
- (uintptr_t)tkWindow;
@end

NSWindow *pmWindowForDrawable(uintptr_t drawable) {
    for (NSWindow *window in NSApp.windows) {
        if ([window respondsToSelector:@selector(tkWindow)] &&
            [(id<PMDrawable>)window tkWindow] == drawable) {
            return window;
        }
    }

    return nil;
}

// AppKit keeps the dialog over its owner. Confine event filtering to the
// suspended parent so unrelated PM sessions stay usable during a modal loop.
uintptr_t pmOwnDialog(uintptr_t ownerID, uintptr_t dialogID) {
    NSWindow *owner = pmWindowForDrawable(ownerID);
    NSWindow *dialog = pmWindowForDrawable(dialogID);
    if (!owner || !dialog || owner == dialog) {
        return 0;
    }

    [owner addChildWindow:dialog ordered:NSWindowAbove];

    NSEventMask mask = NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown |
        NSEventMaskOtherMouseDown | NSEventMaskKeyDown | NSEventMaskScrollWheel;
    id monitor = [NSEvent addLocalMonitorForEventsMatchingMask:mask handler:^NSEvent *(NSEvent *event) {
        if (event.window != owner) {
            return event;
        }

        NSWindow *target = dialog;
        while (target.childWindows.lastObject) {
            target = target.childWindows.lastObject;
        }

        [target makeKeyAndOrderFront:nil];
        return nil;
    }];

    return (uintptr_t)monitor;
}

// Release the local monitor before Tk destroys the child window.
void pmReleaseDialog(uintptr_t child, uintptr_t token) {
    NSWindow *dialog = pmWindowForDrawable(child);
    [dialog.parentWindow removeChildWindow:dialog];

    if (token) {
        [NSEvent removeMonitor:(id)token];
    }
}

// Exercise AppKit input dispatch for the original viewer's documented
// orbit and zoom keys, limited to this process's visible key window.
int pmTestGLKey(uintptr_t drawable, int key) {
    enum {
        missingWindow = -1,
        cannotBecomeKey = -2,
        notKeyWindow = -3,
        inactiveApplication = -4,
        queuedEvent = 1,
        rightArrowKeyCode = 124, // macOS virtual key code for Right Arrow.
        zoomInKeyCode = 8, // ANSI C.
        zoomOutKeyCode = 9 // ANSI V.
    };
    NSWindow *window = pmWindowForDrawable(drawable);
    if (!window) {
        return missingWindow;
    }
    if (![window canBecomeKeyWindow]) {
        return cannotBecomeKey;
    }
    if (![window isKeyWindow]) {
        return notKeyWindow;
    }
    if (![NSApp isActive]) {
        return inactiveApplication;
    }
    unichar character;
    unsigned short keyCode;
    switch (key) {
        case 0: character = NSRightArrowFunctionKey; keyCode = rightArrowKeyCode; break;
        case 1: character = 'c'; keyCode = zoomInKeyCode; break;
        case 2: character = 'v'; keyCode = zoomOutKeyCode; break;
        default: return missingWindow;
    }
    NSString *characters = [NSString stringWithCharacters:&character length:1];
    NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown
        location:NSZeroPoint modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:window.windowNumber context:nil characters:characters
        charactersIgnoringModifiers:characters isARepeat:NO keyCode:keyCode];
    [NSApp postEvent:event atStart:NO];
    return queuedEvent;
}


// A newly launched borderless Aqua document must become a real AppKit key
// window, not just a Tcl focus target. Call only on a GL launch or click.
int pmFocusGLWindow(uintptr_t drawable) {
    NSWindow *window = pmWindowForDrawable(drawable);
    if (!window || !window.isVisible || !window.canBecomeKeyWindow) {
        return 0;
    }

    if (!NSApp.active) {
        [NSApp activateIgnoringOtherApps:YES];
    }

    [window makeKeyAndOrderFront:nil];
    return 1;
}

// Post an ordinary window-local mouse click through the Aqua event loop.
// The test never sends a click outside its own current GL window.
int pmTestGLClick(uintptr_t drawable) {
    NSWindow *window = pmWindowForDrawable(drawable);
    if (!window || !window.isVisible || !window.isKeyWindow) {
        return 0;
    }

    NSRect bounds = window.contentView.bounds;
    NSPoint point = NSMakePoint(NSMidX(bounds), NSMidY(bounds));
    NSTimeInterval now = NSProcessInfo.processInfo.systemUptime;
    NSArray *events = @[
        [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown location:point modifierFlags:0
            timestamp:now windowNumber:window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:1],
        [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp location:point modifierFlags:0
            timestamp:now windowNumber:window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:0]
    ];
    for (NSEvent *event in events) {
        [NSApp postEvent:event atStart:NO];
    }
    return 1;
}

// In diagnostic mode report only whether a local key event arrived for
// this particular GL window. Never intercept, capture text or log key data.
uintptr_t pmMonitorGLKeys(uintptr_t drawable, uintptr_t interp) {
    NSWindow *window = pmWindowForDrawable(drawable);
    if (!window) {
        return 0;
    }
    id monitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown
        handler:^NSEvent *(NSEvent *event) {
        if (NSApp.keyWindow == window && (!event.window || event.window == window)) {
            fprintf(stderr, "GL AppKit local key received at %.6f\n", event.timestamp);
            fflush(stderr);
        }
        return event;
    }];
    return (uintptr_t)monitor;
}

void pmReleaseGLKeys(uintptr_t monitor) {
    if (monitor) {
        [NSEvent removeMonitor:(id)monitor];
    }
}
