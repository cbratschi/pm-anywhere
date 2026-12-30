package pm

import (
    "bytes"
    "image"
    "strings"
    "testing"
)

// rasterLoopFixture gives a PM main thread a client and its own window DC.
// Leave the default worker surface and any DIVE image out of the transfer.
func rasterLoopFixture(t *testing.T, m *Machine) {
    t.Helper()

    const openDC = "PMWIN.794" // WinOpenWindowDC

    m.workerFrame = false
    m.Image.kind = windowAPI
    m.parents[m.clientHWND] = m.frameHWND
    m.sizes[m.clientHWND] = pair{defaultClientWidth, defaultClientHeight}

    if callOrdinal(t, m, openDC, m.clientHWND) != m.clientHWND {
        t.Fatal("could not open a private client DC")
    }
}

// TestRasterPoll copies a full-sized window twice. The idle poll after the
// first copy must return FALSE and arrange another PM turn without changing
// QMSG. A filtered inspection or a blocking wait must keep its own semantics.
func TestRasterPoll(t *testing.T) {
    const (
        peek  = "PMWIN.918" // WinPeekMsg
        guard = 0x5a5a5a5a  // Detect an unexpected write into an empty QMSG.
        count = 1           // Only the newest full image belongs to this client.
    )

    m := newAPIMachine(t)

    rasterLoopFixture(t, m)

    h := m.clientHWND
    bounds := m.clientRect(h)
    front := m.winGetPS(params{h})
    back, id := bitmapTestSpace(t, m, bitmapBGR)
    source := image.NewRGBA(bounds)
    top := bounds.Min
    bottom := bounds.Max.Sub(image.Pt(1, 1))

    m.bitmaps[id] = source

    source.SetRGBA(top.X, top.Y, rasterColor(bitmapTestRed))
    source.SetRGBA(bottom.X, bottom.Y, rasterColor(bitmapTestBlue))
    m.words(bitmapTestPoints, top.X, top.Y, bounds.Dx(), bounds.Dy(), top.X, top.Y)

    if copyFramePixels(t, m, front, back, copyPointCount) != pmTrue || len(m.marks[h]) != count {
        t.Fatalf("missing first frame on client %#x", h)
    }

    first := m.marks[h][0].pixels

    if first == nil || first.Bounds() != bounds || !bytes.Equal(first.Pix, source.Pix) {
        t.Fatal("screen copy lost rows, channels or orientation")
    }

    m.words(bitmapTestInfo, guard)

    if callOrdinal(t, m, peek, pmAnchor, bitmapTestInfo, h) != pmFalse ||
        m.rasterPending || m.WakeDelay() != noWake {
        t.Fatal("a filtered poll yielded a frame")
    }

    if callOrdinal(t, m, peek, pmAnchor, bitmapTestInfo) != pmFalse ||
        !m.rasterPending || m.WakeDelay() != nextTurn || m.VideoPending() ||
        m.word(bitmapTestInfo) != guard {
        t.Fatal("an empty PM poll lost the runnable client or rewrote QMSG")
    }

    m.rasterPending = false

    if callOrdinal(t, m, peek, pmAnchor, bitmapTestInfo) != pmFalse || m.WakeDelay() != noWake {
        t.Fatal("a second empty poll presented the same picture twice")
    }

    source.SetRGBA(top.X, top.Y, rasterColor(bitmapTestGreen))

    if copyFramePixels(t, m, front, back, copyPointCount) != pmTrue ||
        len(m.marks[h]) != count || m.marks[h][0].pixels == first ||
        !bytes.Equal(m.marks[h][0].pixels.Pix, source.Pix) ||
        packedRGB(first.At(top.X, top.Y)) != bitmapTestRed {
        t.Fatal("a subsequent screen copy mutated the old snapshot or leaked marks")
    }

    if m.winGetMsg(params{pmAnchor, bitmapTestInfo}) != wait || m.rasterPending {
        t.Fatal("blocking WinGetMsg must still wait at the original call")
    }
}

// TestRasterWindowClip verifies an offset, clipped screen copy with a
// larger source. Reading past that source must leave the first frame intact.
func TestRasterWindowClip(t *testing.T) {
    const (
        left   = 7 // Nonzero origin in the source, in device pels.
        bottom = 3 // Offset to the first source row counted from the bottom.
        excess = 1 // One missing source column at the right edge.
        count  = 1 // A rejected operation must preserve the only raster.
    )

    m := newAPIMachine(t)

    rasterLoopFixture(t, m)

    h := m.clientHWND
    area := m.clientRect(h)
    source := image.NewRGBA(area.Add(image.Pt(left, bottom)).Union(area))
    op := bitmapTransfer{
        src:  source,
        from: source.Bounds(),
        to:   source.Bounds().Sub(image.Pt(left, bottom)),
        rop:  ropSourceCopy,
    }

    source.SetRGBA(left, area.Min.Y, rasterColor(bitmapTestBlue))
    source.SetRGBA(area.Max.X + left - 1, area.Max.Y - 1, rasterColor(bitmapTestRed))

    if m.transferWindow(h, h, &op) != pmTrue || len(m.marks[h]) != count {
        t.Fatal("device clipping rejected a valid large transfer")
    }

    first := m.marks[h][0].pixels

    if first == nil || first.Bounds() != area ||
        packedRGB(first.At(area.Min.X, area.Min.Y)) != bitmapTestBlue ||
        packedRGB(first.At(area.Max.X - 1, area.Max.Y - 1)) != bitmapTestRed {
        t.Fatal("clipping changed the sampling origin or device orientation")
    }

    op.from = op.from.Add(image.Pt(excess, 0))

    if m.transferWindow(h, h, &op) != pmFalse || len(m.marks[h]) != count || m.marks[h][0].pixels != first {
        t.Fatal("an invalid source erased the prior display")
    }
}

// TestRasterMainBudget verifies that only an actual display loop can span
// ordinary callback slices. A guest that never reaches PM still has a finite
// instruction count, independent of host timing.
func TestRasterMainBudget(t *testing.T) {
    const (
        loopInstructions = 2                                            // DEC ECX followed by JNZ.
        count            = interactiveInstructions / loopInstructions + 1 // Cross the callback limit.
    )

    body := le.AppendUint32([]byte{0xb9}, count) // MOV ECX, count

    body = append(body, 0x49, 0x75, 0xfd, nearReturn) // DEC ECX, JNZ back, RET

    for _, test := range []struct {
        name      string
        code      []byte
        privateDC bool
        succeeds  bool
    }{
        {"raster", body, true, true},
        {"ordinary", body, false, false},
        {"runaway", []byte{0xeb, 0xfe}, true, false}, // JMP to itself
    } {
        t.Run(test.name, func(t *testing.T) {
            m := newCallbackMachine(t, test.code)
            m.Image.kind = windowAPI

            if test.privateDC {
                rasterLoopFixture(t, m)
            }

            m.set(ip, rasterPage)
            m.words(m.reg(sp), traps)

            err := m.Run()

            if test.succeeds {
                if err != nil || !m.stopped || m.reg(cx) != 0 {
                    t.Fatalf("a finite display loop did not finish: %v", err)
                }

                return
            }

            if err == nil || !strings.Contains(err.Error(), "instruction budget") || !m.stopped {
                t.Fatalf("the bounded guest ended with %v", err)
            }
        })
    }
}
