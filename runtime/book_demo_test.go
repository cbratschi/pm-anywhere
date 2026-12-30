package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// PMBOOK.PAS declares the visible report labels from IdLines in display
// order. IdBody identifies the one child of each dynamic dialog template.
const (
    bookDemoBody    = 121
    bookDemoAction  = 301
    bookDemoHandles = 302
    bookDemoLoads   = 303
    bookDemoEvents  = 304
    bookDemoInfo    = 305
    bookDemoScalar  = 306
)

// notebookReport reads the visible guest output, checking that a page
// switch has not left duplicate or clipped labels in the client.
func notebookReport(t *testing.T, m *Machine) map[int]string {
    t.Helper()

    view := m.Canvas()

    if view == nil || m.Busy() || m.Stopped() {
        t.Fatal("PMBOOK did not settle on a visible notebook")
    }

    client := image.Rectangle{Max: image.Pt(view.Width, view.Height)}
    rows := make(map[int]string)

    for _, run := range view.Runs {
        id := m.windowID(run.Window)

        if id != bookDemoBody && (id < bookDemoAction || id > bookDemoScalar) {
            continue
        }

        if _, duplicate := rows[id]; duplicate {
            t.Fatalf("multiple visible PMBOOK controls with ID %d", id)
        }

        left, right := run.Font.Overhang()
        metrics := run.Font.Metrics()
        ink := image.Pt(left + metrics.Width(run.Text) + right, metrics.Height())
        at := image.Pt(run.Left(), run.Y)
        rect := image.Rectangle{Min: at, Max: at.Add(ink)}

        if !rect.In(client) || run.Width() < ink.X {
            t.Fatalf("clipped PMBOOK control %d at %v in %v", id, rect, client)
        }

        rows[id] = strings.Join(strings.Fields(run.Text), " ")
    }

    for id := bookDemoAction; id <= bookDemoScalar; id++ {
        if rows[id] == "" {
            t.Fatalf("missing PMBOOK report line %d", id)
        }
    }

    t.Logf(
        "%s | %s | %s | %s | %s | %s | %s",
        rows[bookDemoAction],
        rows[bookDemoHandles],
        rows[bookDemoLoads],
        rows[bookDemoEvents],
        rows[bookDemoInfo],
        rows[bookDemoScalar],
        rows[bookDemoBody],
    )

    return rows
}

// notebookDemoHandles extracts numeric handles from the guest, without
// assuming any particular values for the actual dialog windows.
func notebookDemoHandles(t *testing.T, rows map[int]string, page int) (int, int) {
    t.Helper()

    const fields = 4 // Page ID, immediate, deferred and shared HWND.

    var top, now, later, shared int

    count, err := fmt.Sscanf(
        rows[bookDemoHandles],
        "Top %d HWND Now %d Later %d Shared %d",
        &top,
        &now,
        &later,
        &shared,
    )

    if err != nil || count != fields || top != page || now == nullHandle || shared != now {
        t.Fatalf("invalid report for page %d: %s", page, rows[bookDemoHandles])
    }

    return now, later
}

// TestNotebookDemo drives PMBOOK.EXE through the same PM button and tab
// hits on both engines. Set PMANYWHERE_TEST_PMBOOK to the private sample.
func TestNotebookDemo(t *testing.T) {
    const (
        first         = 1 // PMBOOK inserts three pages in order.
        second        = first + 1
        shared        = second + 1
        immediateBody = "Immediate dialog"
        deferredBody  = "Deferred dialog"
        success       = 0 // Normal guest exit.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMBOOK")
    rows := notebookReport(t, m)
    immediate, pending := notebookDemoHandles(t, rows, first)

    if m.Title() != "PM Notebook Probe 1.0" || pending != nullHandle ||
        rows[bookDemoAction] != "Set dialog Now 1 Later 1 Share 1 Labels 1" ||
        rows[bookDemoBody] != immediateBody ||
        rows[bookDemoLoads] != fmt.Sprintf("WM_INITDLG Now 1 Later 0 HWND at init %d / 0", immediate) ||
        rows[bookDemoInfo] != fmt.Sprintf("PageInfo 1 Shared / Minor status Shared window tag 503 HWND %d", immediate) {
        t.Fatal("the initial report lost the delayed state or shared page information")
    }

    clickTrace(t, m, "Veto once")
    clickTrace(t, m, "Next")

    rows = notebookReport(t, m)
    now, later := notebookDemoHandles(t, rows, first)

    if rows[bookDemoEvents] != "Pending 2 veto" || now != immediate || later != nullHandle ||
        rows[bookDemoBody] != immediateBody {
        t.Fatal("the vetoed turn left the first page")
    }

    clickTrace(t, m, "Next")

    rows = notebookReport(t, m)
    now, later = notebookDemoHandles(t, rows, second)
    loaded := fmt.Sprintf("WM_INITDLG Now 1 Later 1 HWND at init %d / %d", immediate, later)

    if now != immediate || later == nullHandle || now == later || rows[bookDemoLoads] != loaded ||
        rows[bookDemoEvents] != "Pending 2 Init 2 Selected 2" || rows[bookDemoBody] != deferredBody {
        t.Fatal("the first accepted turn did not initialize the second dialog")
    }

    clickTrace(t, m, "Next")
    clickTrace(t, m, "Two labels")

    rows = notebookReport(t, m)
    same, existing := notebookDemoHandles(t, rows, shared)

    if same != immediate || existing != later || rows[bookDemoBody] != immediateBody ||
        rows[bookDemoInfo] != fmt.Sprintf("PageInfo 1 Major / Minor status Two labels tag 503 HWND %d", immediate) ||
        rows[bookDemoScalar] != "Scalar tab Major (5) status Two labels tag 503" {
        t.Fatal("the shared page did not preserve its separate labels, status or tag")
    }

    clickTrace(t, m, "Short")

    rows = notebookReport(t, m)

    if rows[bookDemoAction] != "Short 1 text Maj cb 5 next byte 35 size only 5" {
        t.Fatal("the short buffer changed its guard or returned a wrong length")
    }

    clickTrace(t, m, "One label")
    clickTrace(t, m, "Read")

    rows = notebookReport(t, m)

    if rows[bookDemoInfo] != fmt.Sprintf("PageInfo 1 Copy / Copy status One label tag 503 HWND %d", immediate) ||
        rows[bookDemoScalar] != "Scalar tab Copy (4) status One label tag 503" {
        t.Fatal("the scalar setter lost the shared page or changed only one label")
    }

    clickTrace(t, m, "Short")

    rows = notebookReport(t, m)

    if rows[bookDemoAction] != "Short 1 text Cop cb 4 next byte 35 size only 4" {
        t.Fatal("the four-byte label was not bounded by the four-byte destination")
    }

    clickTrace(t, m, "Now")
    clickTrace(t, m, "Later")

    rows = notebookReport(t, m)
    same, existing = notebookDemoHandles(t, rows, second)

    if same != immediate || existing != later || rows[bookDemoLoads] != loaded ||
        rows[bookDemoEvents] != "Pending 2 Selected 2" || rows[bookDemoBody] != deferredBody {
        t.Fatal("turning by tab recreated a dialog or left the wrong page visible")
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != success {
        t.Fatalf("PMBOOK exited with %d", m.ExitCode)
    }
}

// TestNotebookContextList selects PMBOOK pages via the PM secondary click.
// The control must respect a pending veto and lazy creation just as it does
// when the program sends BKM_TURNTOPAGE directly.
func TestNotebookContextList(t *testing.T) {
    const (
        pageCount = 3 // Now, Later and Shared in PMBOOK.PAS.
        later     = firstBookPage + 1
        corner    = 1 // Just inside the upper left notebook border.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMBOOK")

    notebookReport(t, m)

    var book *notebook

    for _, entry := range m.books {
        if len(entry.pages) == pageCount {
            book = entry

            break
        }
    }

    if book == nil {
        t.Fatal("missing probe notebook")
    }

    at := m.menuSurfacePoint(book.handle, corner, m.sizes[book.handle][1] - corner)
    open := func() {
        t.Helper()

        if err := m.ContextAt(at.X, at.Y); err != nil {
            t.Fatal(err)
        }

        menu := m.Context

        if menu == nil || len(menu.Items) != pageCount || menu.pageBook != book ||
            menu.X != at.X || menu.Y != at.Y || menu.Items[0].Label != "Now" ||
            menu.Items[1].Label != "Later" || menu.Items[2].Label != "Shared" {
            t.Fatalf("unexpected page list at %v: %+v", at, menu)
        }

        for _, item := range menu.Items {
            if enabled, checked := m.MenuState(item.ID); !enabled || checked != (item.ID == book.active) {
                t.Fatalf("wrong page state for %q", item.Label)
            }
        }
    }

    open()

    if err := m.DismissContext(); err != nil || m.Context != nil || book.active != firstBookPage {
        t.Fatalf("dismissing the page list changed the notebook: %v", err)
    }

    clickTrace(t, m, "Veto once")
    open()

    if err := m.Command(later); err != nil || m.Context != nil || book.active != firstBookPage ||
        notebookReport(t, m)[bookDemoEvents] != "Pending 2 veto" {
        t.Fatalf("page-list command ignored the guest veto: %v", err)
    }

    open()

    if err := m.Command(later); err != nil || m.Context != nil || book.active != later ||
        notebookReport(t, m)[bookDemoBody] != "Deferred dialog" {
        t.Fatalf("page-list command missed the delayed dialog: %v", err)
    }

    open()

    if err := m.DismissContext(); err != nil {
        t.Fatal(err)
    }
}
