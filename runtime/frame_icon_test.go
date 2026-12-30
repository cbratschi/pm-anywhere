package pm

import "testing"

// TestFrameIconSelection checks a menu with an identically numbered icon.
// Only FCF_ICON may load the frame resource. WM_SETICON can still select a
// different module or explicitly remove an icon after creation.
func TestFrameIconSelection(t *testing.T) {
    const (
        address    = rasterPage // Writable ULONG holding the frame creation flags.
        frameStyle = fcfTitleBar | fcfSysMenu | fcfMenu
        entries    = 1 // The DLL and EXE each provide a single, distinct menu command.
    )

    for _, flags := range []int{frameStyle, frameStyle | fcfIcon} {
        m := modulePointerMachine(t)

        m.words(address, flags)

        frame := callOrdinal(
            t,
            m,
            "PMWIN.908",
            hwndDesktop,
            wsVisible,
            address,
            nullPointer,
            nullPointer,
            unusedParam,
            firstDLLHandle,
            moduleResourceID,
        )

        if frame == nullHandle || len(m.Menu) != entries || m.Menu[0].Label != "DLL" {
            t.Fatal("frame did not load its requested menu")
        }

        initial := m.winDefWindowProc(params{frame, wmQueryIcon})

        if flags & fcfIcon == 0 {
            if initial != nullHandle || m.IconID() != nullHandle || m.FrameIconID() != nullHandle {
                t.Fatal("menu resource ID loaded an unrequested icon", initial, m.FrameIconID())
            }
        } else if !isModuleIcon(t, m, initial) || m.FrameIconID() != pointerResource(firstDLLHandle, moduleResourceID) {
            t.Fatal("FCF_ICON did not select the DLL icon")
        }

        pointer := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, moduleResourceID)

        m.winDefWindowProc(params{frame, wmSetIcon, pointer})

        if pointer == nullHandle || m.winDefWindowProc(params{frame, wmQueryIcon}) != pointer ||
            m.FrameIconID() != moduleResourceID {
            t.Fatal("explicit executable icon did not replace the initial selection")
        }

        m.winDefWindowProc(params{frame, wmSetIcon, nullHandle})

        if m.winDefWindowProc(params{frame, wmQueryIcon}) != nullHandle ||
            m.IconID() != nullHandle || m.FrameIconID() != nullHandle {
            t.Fatal("explicit clear restored an application resource")
        }
    }
}
