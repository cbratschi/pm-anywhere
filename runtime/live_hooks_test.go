package pm

import "testing"

// receiveFrameNotice advances one real PM message turn without a timer or
// synthetic mouse event. Guest code must update its own switch view.
func receiveFrameNotice(t *testing.T, panel *Machine) {
    t.Helper()

    if len(panel.observer.pending) == 0 || panel.WakeDelay() != nextTurn {
        t.Fatal("the observing queue was not woken")
    }

    if _, err := panel.WakeWorker(); err != nil {
        t.Fatal(err)
    }

    if panel.observer.current != nil || len(panel.observer.pending) != 0 {
        t.Fatal("an expired frame was retained after the receiving turn")
    }
}

// TestLiveSwitch exercises FBCenter's original DLL, task icon painting,
// WinSwitchToProgram and removal with two identical local window numbers.
func TestLiveSwitch(t *testing.T) {
    d, keys := sharedTestDrive(t)
    panel := runningProgram(t, d, keys["FBCENTER.EXE"])
    original := len(panel.Canvas().Icons)
    browser := runningProgram(t, d, keys["FBROWSER.EXE"])
    editor := runningProgram(t, d, keys["EDITOR.EXE"])

    receiveFrameNotice(t, panel)

    browserWindow := panel.desktopHandle(browser, browser.frameHWND)
    editorWindow := panel.desktopHandle(editor, editor.frameHWND)
    first := panel.services.desktopIcons[browserWindow].local
    second := panel.services.desktopIcons[editorWindow].local

    if first == nullHandle || second == nullHandle || first == second {
        t.Fatal("distinct applications did not supply distinct guest icons", first, second)
    }

    for _, icon := range panel.Canvas().Icons {
        if icon.Resource == first {
            if err := panel.Click(icon.X + icon.W / 2, icon.Y + icon.H / 2); err != nil {
                t.Fatal(err)
            }

            break
        }
    }

    target, hwnd := d.TakeDesktopSwitch()

    if target != browser || hwnd != browser.frameHWND {
        t.Fatal("clicking the browser icon did not switch to its own frame")
    }

    target.RaiseOnDesktop()

    if panel.winQueryWindow(params{hwndDesktop, qwTop}) != browserWindow {
        t.Fatal("the activated frame was not first in Z order")
    }

    browser.Close()
    receiveFrameNotice(t, panel)

    if panel.winIsWindow(params{pmAnchor, browserWindow}) != pmFalse ||
        panel.winQuerySwitchHandle(params{browserWindow, nullHandle}) != nullHandle ||
        panel.services.desktopIcons[editorWindow].local != second {
        t.Fatal("a stale frame survived or closing it removed its neighbor")
    }

    editor.Close()
    receiveFrameNotice(t, panel)

    if len(panel.Canvas().Icons) != original || len(panel.services.desktopIcons) != 0 {
        t.Fatal("the panel did not return to its original icons after shutdown")
    }
}

// TestLiveHookRelease checks that a queued event cannot call an unregistered
// DLL, a new registration at the same address or a private guest.
func TestLiveHookRelease(t *testing.T) {
    d, keys := sharedTestDrive(t)
    panel := runningProgram(t, d, keys["FBCENTER.EXE"])
    private := newAPIMachine(t)

    if len(panel.observer.hooks) == 0 {
        t.Fatal("the original panel did not register its DLL")
    }

    h := panel.observer.hooks[0]
    p := params{pmAnchor, nullHandle, hkSendMsg, h.proc, h.module}
    invalid := p
    invalid[3] = panel.mapPages(page, false)

    if private.winSetHook(p) != pmFalse || panel.winSetHook(invalid) != pmFalse {
        t.Fatal("invalid module or procedure accepted")
    }

    browser := runningProgram(t, d, keys["FBROWSER.EXE"])

    if panel.winReleaseHook(p) != pmTrue || panel.winReleaseHook(p) != pmFalse ||
        panel.winSetHook(p) != pmTrue {
        t.Fatal("registration could not be independently retired")
    }

    receiveFrameNotice(t, panel)

    if len(panel.services.desktopIcons) != 0 {
        t.Fatal("a canceled callback was delivered to a new registration")
    }

    browser.Close()
    receiveFrameNotice(t, panel)
}
