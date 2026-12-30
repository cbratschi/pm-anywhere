package pm

import (
    "slices"
    "strings"
    "testing"
)

// textProbeRows reconstructs the PMTEXT report from painted WC_STATIC
// cells in guest ID order. A blank column must not shift the next row.
func textProbeRows(t *testing.T, m *Machine) []string {
    t.Helper()

    const (
        table     = 120 // PMTEXT.PAS IdTable starts with a header row.
        columns   = 5
        rowCount  = 16
        firstCell = table + columns
    )

    view := m.Canvas()

    if view == nil || m.Busy() || m.Stopped() {
        t.Fatal("PMTEXT did not reach a visible idle client")
    }

    var cells [rowCount * columns]string

    for _, run := range view.Runs {
        left, right := run.Font.Overhang()
        metrics := run.Font.Metrics()
        ink := left + metrics.Width(run.Text) + right

        if run.Width() < ink || run.Left() < 0 || run.Left() + ink > view.Width ||
            run.Y < 0 || run.Y + metrics.Height() > view.Height {
            t.Fatalf("clipped PMTEXT label %q", run.Text)
        }

        i := m.windowID(run.Window) - firstCell

        if i >= 0 && i < len(cells) {
            if cells[i] != "" {
                t.Fatalf("duplicate PMTEXT cell %d", i)
            }

            cells[i] = run.Text
        }
    }

    rows := make([]string, rowCount)

    for i := range rows {
        start := i * columns
        text := strings.Join(cells[start:start + columns], " ")
        rows[i] = strings.Join(strings.Fields(text), " ")

        if rows[i] == "" {
            t.Fatalf("missing PMTEXT row %d", i)
        }
    }

    return rows
}

// checkTextProbePage verifies every reported row, the Help round trip and a
// second run of the same calls from the painted button.
func checkTextProbePage(t *testing.T, m *Machine, label string, want []string) {
    t.Helper()

    clickTrace(t, m, label)

    if rows := textProbeRows(t, m); !slices.Equal(rows, want) {
        t.Fatalf("wrong %s results in %q", label, rows)
    }

    focus := m.focus

    clickTrace(t, m, "Help")

    if !m.Modal() {
        t.Fatalf("no Help on %s", label)
    }

    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil || m.Modal() || m.focus != focus {
        t.Fatalf("Help did not return to %s, error %v", label, err)
    }

    clickTrace(t, m, label)

    if rows := textProbeRows(t, m); !slices.Equal(rows, want) {
        t.Fatalf("changed %s results after Help in %q", label, rows)
    }
}

// TestTextProbe runs the original 32-bit Pascal caller through the PM and
// DOS entry points. Set PMANYWHERE_TEST_PMTEXT to the private PMTEXT.EXE.
func TestTextProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMTEXT")
    first := textProbeRows(t, m)

    //only the counted DOS conversion changes the lowercase a after the NUL
    if m.queueEncoding() != guestCodePage ||
        !slices.Contains(first, "850 WinUpper 4 00000000 9D9A8E99 00610067") ||
        !slices.Contains(first, "850 DosMapCase 0 9D9A8E99 00410067") ||
        !slices.Contains(first, "437 WinUpperChar 0000009B 00000000 Input 9B") {
        t.Fatalf("wrong code page or case mapping in %q", first)
    }

    clickTrace(t, m, "Insertions")

    fields := textProbeRows(t, m)

    //the first insert contains a literal %2, and CC guards each buffer
    if !slices.Contains(fields, "10 %2%1%3%2 0 10 4F532F32 25324F53 2F32CC") ||
        !slices.Contains(fields, "10 A NUL %2 CR LF 0 8 41004F53 2F320D0A CCCCCC") ||
        !slices.Contains(fields, "0 %2 316 0 CC") ||
        !slices.Contains(fields, "0 %3 0 0 CC") {
        t.Fatalf("wrong insertion bytes or counts in %q", fields)
    }

    clickTrace(t, m, "Diagnostic")

    if rows := textProbeRows(t, m); rows[0] != "0 53595330 3332303A SYS0320:" {
        t.Fatalf("missing invalid-count message in %q", rows)
    }

    //IBM's example allocates ten bytes but advertises nine. Keep the
    //short result provisional until GP23 is compared with eCS
    checkTextProbePage(t, m, "Translate", []string{
        "Char 437 > 850 00000041 00000000 41 > 41",
        "Char 437 > 850 000000BD 00000000 9B > BD",
        "Char 850 > 437 000000FF 00000000 9B > FF",
        "Char 852 > 1004 00000005 00000000 F4 > 05",
        "Char 850 > 37 000000BA 00000000 5B > BA",
        "Char 850 > 500 0000004A 00000000 5B > 4A",
        "Char 37 > 850 00000000 0002101D 41 > 00",
        "Char 500 > 850 00000000 0002101D 41 > 00",
        "Char 0 > 850 00000000 0002101D 9B > 00",
        "Char 850 > 0 00000000 0002101E 9B > 00",
        "Char 65535 > 850 00000000 0002101D 9B > 00",
        "Char 850 > 65535 00000000 0002101E 9B > 00",
        "Source 437 > 850 CC545241 4E534C41 544500CC",
        "Size 9 Destination 0 00021003 CCCCCCCC CCCCCCCC CCCCCCCC",
        "Source 437 > 850 CC545241 4E534C41 544500CC",
        "Size 10 Destination 1 00000000 CC545241 4E534C41 544500CC",
    })

    //the missing page falls back to the CP850 queue. Both calls leave
    //the entire input and both guards unchanged, including at NUL
    var pointers []string

    for _, page := range []string{"850", "65535"} {
        for _, step := range []string{
            "WinNextChar 0 > 1",
            "WinPrevChar 0 > 0",
            "WinNextChar 1 > 2",
            "WinPrevChar 1 > 0",
            "WinNextChar 2 > 3",
            "WinPrevChar 2 > 1",
            "WinNextChar 3 > 3",
            "WinPrevChar 3 > 2",
        } {
            pointers = append(pointers, page + " " + step + " 00000000 CC418142 00CC")
        }
    }

    checkTextProbePage(t, m, "Pointers", pointers)

    //GP38 reports size/length, source, call count/indexes, PM error and
    //the complete destination between CC guards. Compare the null reply,
    //zero capacity and callback order at truncation on eCS
    checkTextProbePage(t, m, "Substitutions", []string{
        "10/5 %0%9%0 3/0,9,0 00000000 CC253294 253200CC CCCCCCCC",
        "10/2 %%1 0 00000000 CC253100 CCCCCCCC CCCCCCCC",
        "10/5 %%%1 1/1 00000000 CC254F53 2F3200CC CCCCCCCC",
        "10/3 %X% 0 00000000 CC255825 00CCCCCC CCCCCCCC",
        "10/2 A%2B 1/2 00000000 CC414200 CCCCCCCC CCCCCCCC",
        "10/4 A%3B 1/3 00000000 CC412533 4200CCCC CCCCCCCC",
        "10/2 81 hex then %9 1/9 00000000 CC819400 CCCCCCCC CCCCCCCC",
        "10/5 %10 1/1 00000000 CC4F532F 323000CC CCCCCCCC",
        "10/8 %1%1 2/1,1 00000000 CC4F532F 324F532F 3200CCCC",
        "5/4 %1 1/1 00000000 CC4F532F 3200CC",
        "4/3 %1 1/1 00000000 CC4F532F 00CC",
        "1/0 %1 0 00000000 CC00CC",
        "0/0 %1 0 00021003 CCCC",
        "3/2 AB%1 0 00000000 CC414200 CC",
        "3/2 %1%9 1/1 00000000 CC4F5300 CC",
        "5/4 %1%9 1/1 00000000 CC4F532F 3200CC",
    })

    clickTrace(t, m, "Case mapping")

    if !slices.Equal(first, textProbeRows(t, m)) || m.queueEncoding() != guestCodePage {
        t.Fatal("switching pages changed the report or the queue code page")
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatal("PMTEXT did not close cleanly", m.ExitCode)
    }
}
