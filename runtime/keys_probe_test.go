package pm

import (
    "fmt"
    "strings"
    "testing"
)

// keysProbeTrial records one WinTranslateAccel result from the visible
// PMKEYS labels. The metadata following mp2 is checked on both rows.
type keysProbeTrial struct {
    title  string
    handle int
    result int
    before event
    after  event
}

// keysProbeMessage reads the four dispatch words in a PMKEYS QMSG row.
// The timestamp, point and reserved word are independent fixture values.
func keysProbeMessage(t *testing.T, row, label string) event {
    t.Helper()

    const metadata = " T 1234ABCD P 17,29 R 00000000" // TestTime, TestX, TestY and QMSG.reserved.

    var msg event

    _, err := fmt.Sscanf(row, label + " H %x M %x A %x B %x", &msg[0], &msg[1], &msg[2], &msg[3])

    if err != nil || !strings.HasSuffix(row, metadata) {
        t.Fatalf("invalid PMKEYS message or changed metadata in %q", row)
    }

    return msg
}

// keysProbePage presses a real button and reads each trial's title,
// input and output in guest control order. No test injects a WM_CHAR.
func keysProbePage(t *testing.T, m *Machine, action string) []keysProbeTrial {
    t.Helper()

    const (
        firstRow   = 310 // IdRows and RowCount in PMKEYS.PAS.
        rowCount   = 17
        trialCount = 4 // Every experiment displays four QMSG pairs.
        trialRows  = 3 // One heading followed by In and Out.
    )

    tables := len(m.tables)
    frameTable := m.accels[m.frameHWND]
    queueTable := m.accels[nullHandle]

    clickTrace(t, m, action)

    view := m.Canvas()

    if view == nil || m.Busy() || len(m.tables) != tables ||
        m.accels[m.frameHWND] != frameTable || m.accels[nullHandle] != queueTable {
        t.Fatalf("PMKEYS did not return to the original accelerator bindings after %s", action)
    }

    var rows [rowCount]string

    for _, run := range view.Runs {
        id := m.windowID(run.Window)
        left, right := run.Font.Overhang()
        ink := left + run.Font.Metrics().Width(run.Text) + right

        if run.Width() < ink || run.Left() < 0 || run.Left() + ink > view.Width ||
            run.Y < 0 || run.Y + run.Font.Metrics().Height() > view.Height {
            t.Fatalf("clipped PMKEYS label %q after %s", run.Text, action)
        }

        if id >= firstRow && id < firstRow + rowCount {
            rows[id - firstRow] = strings.Join(strings.Fields(run.Text), " ")
        }
    }

    if action == "Clear" {
        if rows != [rowCount]string{} {
            t.Fatalf("Clear left stale PMKEYS rows %v", rows)
        }

        return nil
    }

    var (
        trials []keysProbeTrial
        masks  []string
    )

    for i, row := range rows {
        if _, mask, ok := strings.Cut(row, " disabled mask "); ok {
            masks = append(masks, mask)

            continue
        }

        name, fields, ok := strings.Cut(row, " table ")

        if !ok {
            continue
        }

        trial := keysProbeTrial{title: name}

        _, err := fmt.Sscanf(fields, "%x result %d", &trial.handle, &trial.result)

        if err != nil || i + trialRows > len(rows) {
            t.Fatalf("invalid PMKEYS trial %q", row)
        }

        trial.before = keysProbeMessage(t, rows[i + 1], "In")
        trial.after = keysProbeMessage(t, rows[i + 2], "Out")
        trials = append(trials, trial)
    }

    if len(trials) != trialCount {
        t.Fatalf("incomplete PMKEYS %s page %v", action, rows)
    }

    if action == "Disabled" || action == "Shared ID" {
        const samples = 3 // Before, after the temporary change and after restoration.

        if len(masks) != samples || masks[0] == masks[1] || masks[0] != masks[2] {
            t.Fatalf("%s did not change and restore the menu attributes in %v", action, masks)
        }
    }

    return trials
}

// check compares a displayed result to the original input and the requested
// destination. A miss keeps the entire record. WM_NULL has no payload.
func (trial keysProbeTrial) check(t *testing.T, key, want event) {
    t.Helper()

    matched := guestBool(want[1] != wmChar)
    result := trial.after

    if want[1] == wmNull {
        result = event{result[0], result[1]}
    }

    if trial.before != key || trial.result != matched || result != want {
        t.Fatalf("PMKEYS %q got %+v, want %v to %v with result %d", trial.title, trial, key, want, matched)
    }
}

// TestKeysProbe runs the private PMANYWHERE_TEST_PMKEYS sample on either
// backend. The guest calls PMWIN.904 without dispatching the changed QMSG.
func TestKeysProbe(t *testing.T) {
    const (
        vkF5        = 0x24 // VK_F5 and VK_F6 in PMWIN.H.
        vkF6        = 0x25
        explicitID  = 201 // PMKEYS.PAS command IDs, independent of the translated output.
        inactiveID  = 402
        helpID      = 403
        charID      = 404
        frameID     = 501
        queueID     = 502
        queueOnlyID = 503
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMKEYS")

    if m.Title() != "PM Keys Probe 1.0" {
        t.Fatalf("unexpected PMKEYS title %q", m.Title())
    }

    frame, client := m.frameHWND, m.clientHWND
    f5 := event{client, wmChar, singleKey | kcVirtualKey, vkF5 << wordBits}
    f6 := event{client, wmChar, singleKey | kcVirtualKey, vkF6 << wordBits}
    shiftF5, shiftF6 := f5, f6
    shiftF5[2] |= kcShift
    shiftF6[2] |= kcShift
    k := event{client, wmChar, singleKey | kcChar, 'k'}
    q := event{client, wmChar, singleKey | kcChar, 'q'}
    disabled := event{frame, wmNull}

    explicit := keysProbePage(t, m, "Explicit")

    if explicit[0].handle == nullHandle {
        t.Fatal("PMKEYS did not supply its explicit table")
    }

    explicit[0].check(t, f5, event{frame, command, explicitID, cmdSrcAccelerator})
    explicit[1].check(t, shiftF5, shiftF5)
    explicit[2].check(t, shiftF6, event{frame, wmHelp, helpID, cmdSrcAccelerator})
    explicit[3].check(t, k, event{frame, command, charID, cmdSrcAccelerator})

    current := keysProbePage(t, m, "Current")

    if current[0].handle != nullHandle || current[1].handle != nullHandle ||
        current[2].handle == nullHandle || current[3].handle != nullHandle {
        t.Fatalf("wrong explicit and current PMKEYS handles %v", current)
    }

    current[0].check(t, k, event{frame, command, frameID, cmdSrcAccelerator})

    //record direct NULL translation after a frame miss for eCS comparison
    //because the Toolkit describes automatic key lookup separately
    if current[1].result == pmTrue {
        current[1].check(t, q, event{frame, command, queueOnlyID, cmdSrcAccelerator})
    } else {
        current[1].check(t, q, q)
    }

    t.Logf("Direct HACCEL=NULL with a queue-only key returned %+v", current[1])

    current[2].check(t, q, q)
    current[3].check(t, k, event{frame, command, queueID, cmdSrcAccelerator})

    inactive := keysProbePage(t, m, "Disabled")

    inactive[0].check(t, f5, disabled)
    inactive[1].check(t, f6, disabled)
    inactive[2].check(t, f5, event{frame, command, inactiveID, cmdSrcAccelerator})
    inactive[3].check(t, f6, event{frame, wmHelp, inactiveID, cmdSrcAccelerator})

    shared := keysProbePage(t, m, "Shared ID")

    shared[0].check(t, f5, disabled)
    shared[1].check(t, f6, event{frame, wmSysCommand, scMove, cmdSrcAccelerator})
    shared[2].check(t, f5, event{frame, command, scMove, cmdSrcAccelerator})
    shared[3].check(t, f6, disabled)

    keysProbePage(t, m, "Clear")
    clickTrace(t, m, "Close")
}
