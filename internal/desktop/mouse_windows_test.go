package desktop

import (
    "fmt"
    "strconv"
    "strings"
)

// init registers the Windows input check with the portable Tk test.
func init() {
    checkSideButtons = checkWindowsNavigation
}

// checkWindowsNavigation sends messages only to the test's mapped client.
// A press and release must produce exactly one guest navigation.
func checkWindowsNavigation(w *window) error {
    remove := installMouseNavigation()

    defer remove()

    hwnd, err := strconv.ParseUint(call("winfo", "id", ".paper.view"), 0, 64)

    if err != nil {
        return err
    }

    if err := w.guest.EnterAddress("C:\\NOTES.TXT"); err != nil {
        return err
    }

    send := user32.NewProc("SendMessageW")

    type navigationCase struct {
        button uintptr
        want   string
        driver bool
    }

    cases := []navigationCase{{
        button: 1,
        want:   "C:\\",
    }, {
        button: 2,
        want:   "C:\\NOTES.TXT",
    }, {
        button: 1,
        want:   "C:\\",
        driver: true,
    }}

    for _, tc := range cases {
        call("set", "::pending", "")

        if tc.driver {
            send.Call(uintptr(hwnd), 0x0319, uintptr(hwnd), tc.button << 16)
        } else {
            send.Call(uintptr(hwnd), 0x020b, tc.button << 16, 0)
            send.Call(uintptr(hwnd), 0x020c, tc.button << 16, 0)
        }

        events := call("set", "::pending")

        if call("llength", events) != "1" {
            return fmt.Errorf("side button %d posted %q", tc.button, events)
        }

        if err := w.dispatch(strings.Fields(call("nextEvent"))); err != nil {
            return err
        }

        if got := w.guest.Browser().Address; got != tc.want {
            return fmt.Errorf("side button %d navigated to %q, want %q", tc.button, got, tc.want)
        }
    }

    w.refresh()

    return nil
}
