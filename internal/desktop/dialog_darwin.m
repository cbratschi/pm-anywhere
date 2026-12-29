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

// Exercise the same AppKit key dispatch as a physical Right Arrow, limited
// to this process's visible key window. Never post a system-global event.
int pmTestRightArrow(uintptr_t drawable) {
    enum {
        missingWindow = -1,
        cannotBecomeKey = -2,
        notKeyWindow = -3,
        inactiveApplication = -4,
        queuedEvent = 1,
        rightArrowKeyCode = 124 // macOS virtual key code for Right Arrow.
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
    unichar right = NSRightArrowFunctionKey;
    NSString *characters = [NSString stringWithCharacters:&right length:1];
    NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown
        location:NSZeroPoint modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:window.windowNumber context:nil characters:characters
        charactersIgnoringModifiers:characters isARepeat:NO keyCode:rightArrowKeyCode];
    [NSApp postEvent:event atStart:NO];
    return queuedEvent;
}
