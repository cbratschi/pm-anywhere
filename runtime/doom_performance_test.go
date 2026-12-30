package pm

import (
    "crypto/sha256"
    "fmt"
    "image"
    "os"
    "testing"
    "time"

    "pmanywhere/program"
)

// TestDoomNativePerformance measures the original local, checksum-verified
// 1.9b shareware guest at its native game clock. No speakers, display, or
// guest files are written. The default suite does not require this fixture.
func TestDoomNativePerformance(t *testing.T) {
    if os.Getenv("PMANYWHERE_DOOM_BENCH") != "1" {
        t.Skip("set PMANYWHERE_DOOM_BENCH=1 with the private original archive")
    }

    useTestEngine(t)

    const (
        archive = "../apps/dmos219s.zip"
        member  = "doom.exe"
        digest  = "cb2f8ef6e806dc7b05d156c5f0a148966e5d49e4b4b6e990fd654238f4bc81d5"
        newGame = 4097
        start   = 112
        width   = 640
        height  = 400
        frames  = 120
        timeout = 30 * time.Second
        warmup  = 2 * time.Second
    )

    packed, err := os.ReadFile(archive)

    if err != nil {
        t.Fatal(err)
    }

    if fmt.Sprintf("%x", sha256.Sum256(packed)) != digest {
        t.Fatal("unexpected DOOM fixture")
    }

    name, data, err := program.Decode(archive, packed, member)

    if err != nil {
        t.Fatal(err)
    }

    inputs, err := program.ArchiveInputs(packed, member)

    if err != nil {
        t.Fatal(err)
    }

    m, err := NewWithDirectory(name, data, "", inputs.Libraries, inputs.Directory)

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    inputs.Times.Apply(m.Drive)

    const mutableCode = executeAccess | writeAccess

    mutableObjects := 0

    for _, object := range m.Image.objects {
        if object.flags & mutableCode == mutableCode {
            mutableObjects++
        }
    }

    t.Logf("guest executable-writable objects=%d port hooks=%t", mutableObjects, m.releasePorts != nil)

    startAt := time.Now()
    pump := func() time.Duration {
        if ms := m.WakeDelay(); ms > 0 {
            time.Sleep(time.Duration(ms) * time.Millisecond)
        }

        began := time.Now()

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        spent := time.Since(began)

        m.TakeAudio() // Discard samples; no audio device or output file.

        return spent
    }
    wait := func(ready func() bool) {
        deadline := time.Now().Add(timeout)

        for !ready() && time.Now().Before(deadline) {
            pump()
        }

        if !ready() {
            t.Fatalf("guest not ready: title=%s busy=%t video=%t", m.Title(), m.Busy(), m.VideoInput())
        }
    }

    if err = m.Run(); err != nil {
        t.Fatal(err)
    }

    wait(func() bool { return m.VideoInput() && !m.Busy() })
    t.Logf("startup: %v calls=%d", time.Since(startAt), m.Calls)

    if err = m.Command(newGame); err != nil {
        t.Fatal(err)
    }

    wait(func() bool { return m.Modal() && m.Title() == "New Game" })

    if err = m.Command(start); err != nil {
        t.Fatal(err)
    }

    wait(func() bool { return m.VideoInput() && !m.Busy() && !m.Modal() })

    if err = m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    var prev image.Image

    frame := func() image.Image {
        if d := m.DisplayDrawing(); d != nil {
            return d.Image
        }

        return nil
    }

    warm := time.Now().Add(warmup)

    for time.Now().Before(warm) {
        pump()
    }

    if err = m.Key(0, vkRight, 0); err != nil {
        t.Fatal(err)
    }

    prev = frame()
    began := time.Now()
    calls := m.Calls
    batches := m.display.indexedBatches

    var cpu time.Duration

    count, turns := 0, 0

    for count < frames && time.Since(began) < timeout {
        cpu += pump()

        turns++

        next := frame()

        if next != nil && next != prev {
            count++

            prev = next
        }
    }

    elapsed := time.Since(began)
    apiCalls := m.Calls - calls
    indexedBatches := m.display.indexedBatches - batches

    if err = m.KeyUp(0, vkRight, 0); err != nil {
        t.Fatal(err)
    }

    if count != frames {
        t.Fatalf("only %d video frames", count)
    }

    t.Logf(
        "DOOM %d new video frames in %v (%.2f fps), guest dispatch %v (%.3f ms/frame), " +
            "%d Run calls, %d APIs, %d indexed batches",
        count,
        elapsed,
        float64(count) / elapsed.Seconds(),
        cpu,
        float64(cpu) / float64(time.Millisecond) / float64(count),
        turns,
        apiCalls,
        indexedBatches,
    )
}
