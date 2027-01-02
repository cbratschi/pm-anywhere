package pm

import (
    "slices"
    "testing"
)

// desktopSnapshot traverses the actual PM desktop enumeration once.
// Reject duplicate handles even across guests with the same local frame ID.
func desktopSnapshot(t *testing.T, m *Machine) []int {
    t.Helper()

    cursor := m.winBeginEnumWindows(params{hwndDesktop})

    defer m.winEndEnumWindows(params{cursor})

    var result []int

    for {
        hwnd := m.winGetNextWindow(params{cursor})

        if hwnd == nullHandle {
            return result
        }

        if slices.Contains(result, hwnd) || m.winIsWindow(params{nullHandle, hwnd}) != pmTrue {
            t.Fatalf("invalid or duplicate desktop handle %#x", hwnd)
        }

        result = append(result, hwnd)
    }
}

// TestLiveDiscovery starts two original programs whose private frame
// numbers collide. FBCenter must see both tasks through the public PM APIs.
func TestLiveDiscovery(t *testing.T) {
    const (
        noBuffer     = 0  // WinQuerySwitchList counts entries without a destination.
        captionSize  = 96 // Allow a full switch title plus additional window text.
        minimumTasks = 2  // The editor and browser each request FCF_TASKLIST.
    )

    d, keys := sharedTestDrive(t)
    browser := runningProgram(t, d, keys["FBROWSER.EXE"])
    editor := runningProgram(t, d, keys["EDITOR.EXE"])
    panel := runningProgram(t, d, keys["FBCENTER.EXE"])
    private := newAPIMachine(t)

    if editor.frameHWND != browser.frameHWND {
        t.Fatal("fixture requires two processes with the same local window number")
    }

    count := panel.winQuerySwitchList(params{nullHandle, nullPointer, noBuffer})

    if count < minimumTasks {
        t.Fatalf("only %d tasks appeared in the shared switch list", count)
    }

    windows := desktopSnapshot(t, panel)
    privateWindows := desktopSnapshot(t, private)
    process := panel.mapPages(page, false)
    thread := process + dwordBytes
    title := thread + dwordBytes
    exposed := make(map[*Machine]int)

    for _, peer := range []*Machine{browser, editor} {
        for _, hwnd := range windows {
            if panel.winQueryWindowProcess(params{hwnd, process, thread}) != pmTrue ||
                panel.word(process) != peer.word(pib) {
                continue
            }

            panel.winQueryWindowText(params{hwnd, captionSize, title})

            if panel.text(title) != peer.hostCaption() {
                continue
            }

            if panel.word(thread) != pmThreadID || panel.winIsWindowVisible(params{hwnd}) != pmTrue ||
                panel.winQueryWindow(params{hwnd, qwParent}) != hwndDesktop ||
                panel.winQuerySwitchHandle(params{hwnd, nullHandle}) == nullHandle {
                t.Fatalf("inconsistent desktop record for %q", peer.hostCaption())
            }

            if slices.Contains(privateWindows, hwnd) || private.winIsWindow(params{nullHandle, hwnd}) != pmFalse {
                t.Fatalf("private process can see %#x", hwnd)
            }

            exposed[peer] = hwnd
        }

        if exposed[peer] == nullHandle {
            t.Fatalf("missing %q among %x", peer.hostCaption(), windows)
        }
    }

    stale := exposed[editor]
    entry := panel.winQuerySwitchHandle(params{stale, nullHandle})

    editor.Close()

    if panel.winIsWindow(params{nullHandle, stale}) != pmFalse ||
        panel.winQuerySwitchEntry(params{entry, title}) != rcInvalidHandle ||
        panel.winSwitchToProgram(params{entry}) != rcInvalidHandle ||
        panel.winIsWindow(params{nullHandle, exposed[browser]}) != pmTrue {
        t.Fatal("a stale editor handle resolved to another program")
    }
}
