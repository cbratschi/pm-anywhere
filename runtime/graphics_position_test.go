package pm

import (
    "image"
    "testing"
)

// TestPositionedCharacters exercises the public GPI entry points with
// overlapping input and output, including a negative CHS_VECTOR entry.
func TestPositionedCharacters(t *testing.T) {
    const (
        start    = rasterPage
        text     = start + pointBytes
        input    = "ABC"
        result   = text + dwordBytes
        vector   = 0x0002 // CHS_VECTOR.
        ordinary = 0      // Default advances.
        tooMany  = 513    // One character past the OS/2 positioning limit.
        empty    = 0      // Only the concatenation point is requested.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    pen := pair{9, 7}
    m.positions[h] = pen

    m.words(start, -2, 4)
    m.write(text, []byte(input))
    m.words(result, 5, -3, 11)

    if callOrdinal(t, m, "PMGPI.585", h, start, vector, len(input), text, result, result) != pmTrue {
        t.Fatal("GpiQueryCharStringPosAt rejected a valid vector")
    }

    for i, want := range []pair{{-2, 4}, {3, 4}, {3, 4}, {14, 4}} {
        if got := m.gpiPoint(result + i * pointBytes); got != want {
            t.Fatalf("origin %d: got %v, expected %v", i, got, want)
        }
    }

    if callOrdinal(t, m, "PMGPI.584", h, ordinary, empty, nullPointer, nullPointer, result) != pmTrue ||
        m.gpiPoint(result) != pen || m.positions[h] != pen {
        t.Fatal("position query changed or ignored the current pen")
    }

    if callOrdinal(t, m, "PMGPI.585", h, start, ordinary, tooMany, text, nullPointer, result) != pmFalse ||
        m.gpiPoint(result) != pen {
        t.Fatal("excessive count overwrote the caller's buffer")
    }
}

// TestGraphicsCodePage checks that CP437 changes drawing and measurement
// on one presentation space and leaves the process and other spaces alone.
func TestGraphicsCodePage(t *testing.T) {
    const (
        text     = rasterPage
        result   = text + dwordBytes
        symbol   = 0xe3 // Lowercase pi in CP437 and capital O with a grave accent in CP850.
        single   = 1    // One character followed by its concatenation point.
        ordinary = 0    // Use the character's own advance.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    m.workerFrame = false

    m.write(text, []byte{symbol})

    if callOrdinal(t, m, "PMGPI.518", h, pcCodePage) != pmTrue ||
        callOrdinal(t, m, "PMGPI.440", h) != pcCodePage ||
        callOrdinal(t, m, "PMGPI.440", m.frameHWND) != guestCodePage ||
        m.graphicsString(m.frameHWND, []byte{symbol}) != "Ò" {
        t.Fatal("GpiSetCp did not isolate the default character set")
    }

    width := m.face(h).Metrics().Width("π")

    if callOrdinal(t, m, "PMGPI.584", h, ordinary, single, text, nullPointer, result) != pmTrue ||
        m.gpiPoint(result + pointBytes) != (pair{width, 0}) {
        t.Fatal("GPI measurement ignored CP437")
    }

    if callOrdinal(t, m, "PMGPI.580", h, nullPointer, ordinary, single, text, nullPointer) != single ||
        len(m.Labels) != 1 || m.Labels[0].Text != "π" || m.positions[h] != (pair{width, 0}) {
        t.Fatal("GPI drawing and measurement disagree")
    }
}

// TestWindowWordBreak checks both the visible prefix and the original byte
// count used by a caller to advance through a multi-line paragraph.
func TestWindowWordBreak(t *testing.T) {
    m := newAPIMachine(t)
    metrics := m.face(m.clientHWND).Metrics()
    width := metrics.Width("a b")
    cases := []struct {
        data     string
        visible  string
        consumed string
    }{{
        data:     "a b   c",
        visible:  "a b",
        consumed: "a b   ",
    }, {
        data:     "~a b \r\nc",
        visible:  "~a b",
        consumed: "~a b \r\n",
    }, {
        data:     "\r\nb",
        consumed: "\r\n",
    }, {
        data:     "oversized word",
        visible:  "oversized",
        consumed: "oversized ",
    }}

    for _, tc := range cases {
        visible, consumed := windowLine([]byte(tc.data), metrics, width, true)

        if visible != len(tc.visible) || consumed != len(tc.consumed) {
            t.Errorf("%q: displayed %d and consumed %d bytes", tc.data, visible, consumed)
        }
    }
}

// TestTextEdgeErase clips a retained run in place as a scrollbar covers
// its right edge. A second partial erase cannot uncover the first strip.
func TestTextEdgeErase(t *testing.T) {
    run := TextRun{Text: "unchanged"}
    cell := image.Rect(10, 20, 110, 40)

    if run.eraseTextEdge(cell, image.Rect(100, 20, 130, 40)) ||
        run.eraseTextEdge(cell, image.Rect(4, 20, 20, 40)) ||
        run.clip != image.Rect(10, 0, 90, 20) {
        t.Fatalf("remaining clip %v", run.clip)
    }

    if !run.eraseTextEdge(cell, image.Rect(20, 20, 100, 40)) {
        t.Fatal("empty run retained after the last strip was erased")
    }
}
