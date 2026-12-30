package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"
)

// pipeReport reads the visible PMPIPE table by guest control ID. Keep
// empty cells in place so that a missing value cannot move another row.
func pipeReport(t *testing.T, m *Machine, run string) []string {
    t.Helper()

    const (
        heading   = 111 // IdHeading in PMPIPE.PAS.
        table     = 120 // IdTable starts with the column names.
        columns   = 6
        rowCount  = 16
        firstCell = table + columns
    )

    view := m.Canvas()

    if view == nil || m.Modal() || m.Busy() || m.Stopped() {
        t.Fatal("missing idle PMPIPE client")
    }

    var cells [rowCount * columns]string
    var title string

    for _, text := range view.Runs {
        metrics := text.Font.Metrics()
        left, right := text.Font.Overhang()
        width := left + metrics.Width(text.Text) + right

        if text.Width() < width || text.Left() < 0 || text.Left() + width > view.Width ||
            text.Y < 0 || text.Y + metrics.Height() > view.Height {
            t.Fatalf("clipped PMPIPE label %q", text.Text)
        }

        id := m.windowID(text.Window)

        if id == heading {
            title = strings.Join(strings.Fields(text.Text), " ")
        }

        i := id - firstCell

        if i >= 0 && i < len(cells) {
            if cells[i] != "" {
                t.Fatalf("duplicate PMPIPE cell %d", id)
            }

            cells[i] = text.Text
        }
    }

    if !strings.HasPrefix(title, run + " ") {
        t.Fatalf("expected %q, got %q", run, title)
    }

    var rows []string

    for start := 0; start < len(cells); start += columns {
        row := strings.Join(cells[start:start + columns], " ")
        row = strings.Join(strings.Fields(row), " ")

        if row != "" {
            rows = append(rows, row)
        }
    }

    return rows
}

// TestPipeProbe checks the complete local GP19 transcript, including the
// split request, opposite direction reply, close and immediate repeat.
// Set PMANYWHERE_TEST_PMPIPE to PMPIPE.EXE compiled by Virtual Pascal.
func TestPipeProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMPIPE")

    //step numbers interleave the two tables. PIPEINFO reports argument
    //positions five and six in CP1 order and AVAILDATA includes the header
    connections := []string{
        "1 Server DosCreateNPipe 0 Arg 5 512 Arg 6 2048",
        "2 Server DosQueryNPipeInfo 0 Out 512 In 2048 Name 23 Inst 1/1",
        "3 Server DosQueryNPHState 0 Ready 0000C501",
        "4 Server DosConnectNPipe 233 Listen",
        "5 Client DosOpen 0 First Action 1",
        "6 Client DosQueryNPipeInfo 0 Out 512 In 2048 Name 23 Inst 1/1",
        "7 Client DosQueryNPHState 0 Initial 00000401",
        "8 Client DosSetNPHState 0 Set 00008100",
        "9 Client DosQueryNPHState 0 Ready 00008501",
        "10 Client DosOpen 231 Second",
        "24 Client DosClose 0 First",
        "27 Server DosConnectNPipe 109 Peer closed",
        "28 Server DosDisConnectNPipe 0 Acknowledge",
        "30 Server DosConnectNPipe 233 Listen again",
        "31 Client DosWaitNPipe 0 Limit 10 ms",
        "32 Server DosClose 0 Server",
    }

    messages := []string{
        "11 Server DosPeekNPipe 0 0 State 3 Pipe 0 Msg 0",
        "12 Client DosWrite 0 7 REQUEST",
        "13 Client DosRead 232 0 Limit 16",
        "14 Server DosPeekNPipe 0 7 State 3 Pipe 9 Msg 7 REQUEST",
        "15 Server DosRead 234 3 Limit 3 REQ",
        "16 Server DosPeekNPipe 0 4 State 3 Pipe 6 Msg 4 UEST",
        "17 Server DosRead 0 4 Limit 16 UEST",
        "18 Server DosPeekNPipe 0 0 State 3 Pipe 0 Msg 0",
        "19 Server DosWrite 0 5 REPLY",
        "20 Server DosRead 232 0 Limit 16",
        "21 Client DosPeekNPipe 0 5 State 3 Pipe 7 Msg 5 REPLY",
        "22 Client DosRead 0 5 Limit 16 REPLY",
        "23 Client DosPeekNPipe 0 0 State 3 Pipe 0 Msg 0",
        "25 Server DosPeekNPipe 0 0 State 4 Pipe 0 Msg 0",
        "26 Server DosRead 0 0 Limit 16",
        "29 Server DosPeekNPipe 0 0 State 1 Pipe 0 Msg 0",
    }

    check := func(run string, want []string) {
        t.Helper()

        if rows := pipeReport(t, m, run); !slices.Equal(rows, want) {
            t.Fatalf("%s returned %q", run, rows)
        }

        if len(m.pipes) != 0 || len(m.blocked) != 0 || m.mainPipe != nil {
            t.Fatal("PMPIPE left an open handle or a waiting thread")
        }
    }

    check("GP19 Run 1", connections)
    clickTrace(t, m, "Messages")
    check("GP19 Run 1", messages)
    clickTrace(t, m, "Repeat")
    check("GP19 Run 2", messages)
    clickTrace(t, m, "Connections")
    check("GP19 Run 2", connections)
    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatal("PMPIPE did not close cleanly", m.ExitCode)
    }
}

// TestPipeProbeOccupied protects an existing listener even if a second
// server can be created under its name. The probe must leave that listener
// alone, release its own handles and recover when the name becomes free.
func TestPipeProbeOccupied(t *testing.T) {
    const (
        oneServer = 1 // Only the original listener may remain.
        shared    = 2 // A second instance can be created but must not be opened.
        mode      = pipeNoWait | pipeReadMessage | pipeTypeMessage
        capacity  = 512 // Large enough for the probe's complete messages.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMPIPE")
    first := pipeReport(t, m, "GP19 Run 1")
    name := fmt.Sprintf("\\PIPE\\PMA_GP19_%08X", m.word(pib))
    block := m.allocatePMBlock(dwordBytes + len(name) + 1)

    if block == nullPointer {
        t.Fatal("could not allocate the listener name and handle")
    }

    address := block + dwordBytes

    m.putText(address, name, len(name) + 1)

    for _, instances := range []int{oneServer, shared} {
        request := params{address, block, openAccessReadWrite, mode | instances, capacity, capacity}

        if m.dosCreateNPipe(request) != rcOK {
            t.Fatal("could not create the existing server")
        }

        handle := m.word(block)
        server := m.pipes[handle]

        if m.dosConnectNPipe(params{handle}) != rcPipeNotConnected {
            t.Fatal("existing server did not start listening")
        }

        var trace strings.Builder

        m.Trace = &trace

        clickTrace(t, m, "Repeat")

        m.Trace = nil

        if strings.Contains(trace.String(), "DosOpen [") || len(m.pipes) != oneServer ||
            m.pipes[handle] != server || server.named.peer != nil || server.named.state != pipeListening {
            t.Fatal("PMPIPE opened or disturbed an existing listener")
        }

        if m.dosClose(params{handle}) != rcOK {
            t.Fatal("could not release the test listener")
        }
    }

    if m.dosFreeMem(params{block}) != rcOK {
        t.Fatal("could not release the listener's scratch block")
    }

    clickTrace(t, m, "Repeat")

    if rows := pipeReport(t, m, "GP19 Run 4"); !slices.Equal(first, rows) || len(m.pipes) != 0 {
        t.Fatal("could not repeat the probe after an occupied name", rows)
    }
}
