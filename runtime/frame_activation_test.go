package pm

import (
    "slices"
    "testing"
)

// TestFrameActivationFocus sends a real SWP_ACTIVATE to a standard frame.
// The first WM_SETFOCUS follows WM_ACTIVATE. Applications can replace the
// initial target during activation, including a deliberate NULLHANDLE.
func TestFrameActivationFocus(t *testing.T) {
    const (
        observer     = 0   // Synthetic client procedure import.
        unchanged    = 0   // SWP_ACTIVATE leaves all geometry unchanged.
        buttonID     = 101 // An alternative focus target in FID_CLIENT.
        buttonWidth  = 60
        buttonHeight = 20
        origin       = 0 // Lower-left corner.
    )

    for _, mode := range []string{"client", "child", "clear", "existing", "disabled", "destroyed"} {
        t.Run(mode, func(t *testing.T) {
            m := newCallbackMachine(t, nil)
            client := m.clientHWND
            child := m.addSystemControl(buttonID, wcButton, bsPushButton, "Child", origin, origin, buttonWidth, buttonHeight)
            want := client

            var messages []int

            m.children[pair{m.frameHWND, fidClient}] = client
            m.focus = nullHandle
            m.procs[client] = trapAddress(observer)

            switch mode {
                case "child":
                    want = child

                case "clear", "destroyed":
                    want = nullHandle

                case "disabled":
                    m.Disabled[client] = true
                    want = nullHandle

                case "existing":
                    m.focus = child
                    want = child
            }

            //the guest may choose its own target synchronously from WM_ACTIVATE
            receive := func(m *Machine, p params) int {
                switch p[1] {
                    case wmActivate:
                        messages = append(messages, wmActivate)

                        switch mode {
                            case "child":
                                m.winSetFocus(params{hwndDesktop, child})

                            case "clear":
                                m.winSetFocus(params{hwndDesktop, hwndDesktop})

                            case "destroyed":
                                delete(m.children, pair{m.frameHWND, fidClient})
                        }

                    case wmSetFocus:
                        messages = append(messages, wmSetFocus)
                }

                return m.winDefWindowProc(p)
            }

            m.imports = []boundImport{{flatExport: &flatExport{name: "Client", call: receive}}}
            activation := params{m.frameHWND, hwndTop, unchanged, unchanged, unchanged, unchanged, swpActivate}

            m.winSetWindowPos(activation)
            m.winSetWindowPos(activation)

            expected := []int{wmActivate}

            if want == client {
                expected = append(expected, wmSetFocus)
            }

            if m.focus != want || !slices.Equal(messages, expected) {
                t.Errorf("focus %#x, messages %v, want %#x, %v", m.focus, messages, want, expected)
            }
        })
    }
}
