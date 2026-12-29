package pm

import (
    "bytes"
    "os"
    "path/filepath"
    "slices"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/midi"
)

// fixtureFile reads an optional unmodified guest or one of its sibling files.
// A configured but incomplete fixture must fail instead of silently skipping.
func fixtureFile(t *testing.T, variable, sibling string) []byte {
    t.Helper()

    path := os.Getenv(variable)

    if path == "" {
        t.Skip("set " + variable + " to the local OS/2 test file")
    }

    if sibling != "" {
        path = filepath.Join(filepath.Dir(path), sibling)
    }

    data, err := os.ReadFile(path)

    if err != nil {
        t.Fatal(err)
    }

    return data
}

// fixtureLabel finds rendered text in the current client. A suffix allows
// dynamically allocated window handles to vary between runs.
func fixtureLabel(t *testing.T, m *Machine, suffix string) TextRun {
    t.Helper()

    view := m.Canvas()

    if view != nil {
        for _, run := range view.Runs {
            if strings.HasSuffix(run.Text, suffix) {
                return run
            }
        }
    }

    t.Fatalf("missing %q in %q", suffix, m.Title())

    return TextRun{}
}

// TestPMCalc checks the original nested display, PC symbols, colors and
// keyboard accelerators, then drives memory and scientific keys by position.
func TestPMCalc(t *testing.T) {
    const (
        darkRed = 0x800000 // CLR_DARKRED in the original key palette.
        gray    = 0x808080 // CLR_DARKGRAY.
        pale    = 0xcccccc // CLR_PALEGRAY.
        white   = 0xffffff // SYSCLR_WINDOW in the default theme.
        black   = 0x000000 // Standard push-button text and BS_DEFAULT indicator.
        sample  = 5        // Logical pels inside a key, away from its caption and rim.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMCALC")
    view := m.Canvas()

    if view == nil || m.queueEncoding() != pcCodePage || m.Title() != "Pocket Calculator" {
        t.Fatal("missing calculator client or incorrect PM encoding")
    }

    surface := view.ControlLayer(logicalDPI)

    if surface == nil || surface.RGBAAt(0, 0) != rasterColor(white) {
        t.Fatal("the dialog did not retain its white background")
    }

    labels := make(map[string]TextRun)

    for _, run := range view.Runs {
        labels[run.Text] = run
    }

    display := labels["0."].Window

    if display == nullHandle || m.systemClasses[m.parents[display]] != wcEntryField {
        t.Fatal("the result is no longer a child of the display field")
    }

    for key, color := range map[string]int{
        "7": gray,
        "0": gray,
        "∙": gray,

        "C":  darkRed,
        "AC": darkRed,

        "π":   pale,
        "÷":   pale,
        "x↔y": pale,
        "x↔M": pale,
        "=":   pale,
    } {
        run, found := labels[key]

        if !found || run.RGB() != black {
            t.Fatalf("missing or incorrectly colored caption %q", key)
        }

        index := slices.IndexFunc(m.dialogItems, func(c dialogItem) bool {
            return c.Handle == run.Window
        })

        if index < 0 {
            t.Fatalf("no control for %q", key)
        }

        button := m.dialogItems[index]
        top := view.Height - button.Y - button.H

        if run.Left() < button.X || run.Left() + run.Width() > button.X + button.W ||
            surface.RGBAAt(button.X + sample, top + sample) != rasterColor(color) {
            t.Fatalf("clipped text or incorrect face on %q", key)
        }

        if outlined := surface.RGBAAt(button.X + sample, top) == rasterColor(black); outlined != (key == "=") {
            t.Fatalf("wrong default key border on %q", key)
        }
    }

    for _, ch := range "2+3*4" {
        if err := m.Key(ch, noVirtualKey, noModifiers); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Key(noCharacter, vkEnter, noModifiers); err != nil || m.titles[display] != "14." {
        t.Fatalf("precedence result %q, error %v", m.titles[display], err)
    }

    //the guest preserves memory across AC and exchanges it with the displayed value
    for _, step := range []struct{ key, result string }{
        {"Min", "14."}, {"AC", "0."}, {"MR", "14."},
        {"Rad", "14."}, {"Deg", "14."}, {"π", "3.14159265359"},
        {"x↔M", "14."}, {"AC", "0."}, {"∙", "0."}, {"5", "0.5"},
    } {
        run := labels[step.key]
        x := run.Left() + run.Width() / 2
        y := run.Y + run.Font.Metrics().Height() / 2

        if err := m.Click(x, y); err != nil || m.titles[display] != step.result {
            t.Fatalf("after %q got %q, error %v", step.key, m.titles[display], err)
        }

        if step.key == "Rad" || step.key == "Deg" {
            if m.checks[run.Window] != pmTrue || m.checks[labels["Rad"].Window] == m.checks[labels["Deg"].Window] {
                t.Fatalf("angle selectors after %s: %v", step.key, m.checks)
            }
        }
    }

    if err := m.Quit(); err != nil || !m.stopped {
        t.Fatalf("calculator did not exit: %v", err)
    }
}

// checkMetafileTree plays the exported picture into an independent window
// so the guest can continue to scroll and repaint its original presentation.
func checkMetafileTree(t *testing.T, data []byte) {
    t.Helper()

    const (
        noOptions = 0
        capacity  = 1 // Empty, NUL-terminated description.
    )

    m := newAPIMachine(t)
    file := m.storeMetafile(data)

    rc := callOrdinal(
        t, m, "PMGPI.411", m.clientHWND, file,
        noOptions, nullPointer, nullPointer, capacity, rasterPage,
    )

    if rc != pmTrue {
        t.Fatalf("playing saved tree failed with %#x", m.takePMError(false))
    }

    for _, suffix := range []string{" Tree Window", " Titlebar"} {
        found := slices.ContainsFunc(m.Labels, func(run TextRun) bool { return strings.HasSuffix(run.Text, suffix) })

        if !found {
            t.Fatalf("replayed tree lost %q", suffix)
        }
    }
}

// TestPMTree exercises the original PM menu and extension on the private
// desktop. Retained picking must follow both axes after repeated scrolling.
func TestPMTree(t *testing.T) {
    const (
        variable   = "PMANYWHERE_TEST_PMTREE"
        extension  = "PMTREEX.DLL"
        library    = "PMTREE.HLP"
        desktop    = 101 // Window > Desktop.
        objects    = 102 // Window > Object.
        save       = 114 // Window > Save to Metafile.
        output     = "C:\\PMTREE.MET"
        nameFields = 1   // The filename is the only entry in this dialog.
        oneLevel   = 303 // Toggle Display One Level.
        width      = 360 // Small enough to show just the first two columns.
        height     = 215 // Force vertical overflow.
        cycles     = 3   // Exercise replays beyond the initial invalidation.
        frameTitle = "PMTREE 3.0"
    )

    exe := fixtureFile(t, variable, "")
    libs := map[string][]byte{extension: fixtureFile(t, variable, extension)}

    useTestEngine(t)

    m, err := NewWithLibraries("PMTREE.EXE", exe, "", libs)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if _, err := m.Drive.Put(library, fixtureFile(t, variable, library)); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil || m.Title() != frameTitle || m.queryHelp(m.clientHWND) == nullHandle {
        t.Fatalf("frame activation failed: %q, %v", m.Title(), err)
    }

    if err := m.Command(desktop); err != nil {
        t.Fatal(err)
    }

    frame := fixtureLabel(t, m, frameTitle)
    centerX := frame.Left() + frame.Width() / 2
    centerY := frame.Y + frame.Font.Metrics().Height() / 2

    if err := m.DoubleClick(centerX, centerY, noModifiers); err != nil {
        t.Fatal(err)
    }

    fixtureLabel(t, m, " Tree Window")
    fixtureLabel(t, m, " Titlebar")

    before := m.Canvas()

    if err := m.Command(save); err != nil || !m.Modal() {
        t.Fatalf("opening the metafile dialog: %v", err)
    }

    fields := m.Canvas().Fields

    if len(fields) != nameFields {
        t.Fatalf("metafile dialog has %d fields", len(fields))
    }

    if err := m.SetField(fields[0].Handle, output, litNone); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(didOK); err != nil || m.Modal() {
        t.Fatalf("saving the metafile: %v", err)
    }

    data, err := m.Drive.CopyFile(output)

    if err != nil || !bytes.Contains(data, []byte(" Tree Window")) || !bytes.Contains(data, []byte(" Titlebar")) {
        t.Fatalf("missing tree in %d-byte metafile: %v", len(data), err)
    }

    checkMetafileTree(t, data)

    if len(m.recorders) != 0 || len(m.services.metafiles) != 0 || !slices.Equal(before.Runs, m.Canvas().Runs) {
        t.Fatal("saving left a live metafile or changed the displayed tree")
    }

    for _, id := range []int{desktop, oneLevel} {
        if err := m.Command(id); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    initial := m.Canvas()
    origin := fixtureLabel(t, m, frameTitle)

    if initial.Width != width || initial.Height != height ||
        initial.ScrollWidth <= 0 || len(initial.ScrollControls) == 0 {
        t.Fatalf("missing scrollbars at %dx%d", width, height)
    }

    for range cycles {
        for _, horizontal := range []bool{true, false} {
            if err := m.ScrollAxis(true, false, horizontal); err != nil {
                t.Fatal(err)
            }

            moved := fixtureLabel(t, m, frameTitle)

            if (moved.X < origin.X) != horizontal || (moved.Y < origin.Y) == horizontal {
                t.Fatalf("wrong scroll direction, horizontal=%t: %v -> %v", horizontal, origin, moved)
            }

            if err := m.ScrollAxis(false, false, horizontal); err != nil {
                t.Fatal(err)
            }

            current := m.Canvas()

            if !slices.Equal(initial.Runs, current.Runs) {
                t.Fatalf("stale text after scrolling: %d runs, expected %d", len(current.Runs), len(initial.Runs))
            }
        }
    }

    if err := m.Command(objects); err != nil {
        t.Fatal(err)
    }

    fixtureLabel(t, m, "HWND: 0x2")

    for _, help := range []struct {
        command int
        title   string
    }{
        {scHelpExtended, "PMTREE Main Window"},
        {scHelpKeys, "Help for Key Assignments"},
        {scHelpIndex, "Index"},
    } {
        if err := m.Command(help.command); err != nil || !m.Modal() {
            t.Fatalf("could not open %q: %v", help.title, err)
        }

        fixtureLabel(t, m, help.title)

        if err := m.Quit(); err != nil || m.Modal() || m.stopped {
            t.Fatalf("could not return to the tree: %v", err)
        }
    }

    if err := m.Quit(); err != nil || !m.stopped {
        t.Fatalf("tree did not exit: %v", err)
    }
}

// TestQPlay advances a private WAVE file at the guest's actual scheduler
// deadlines. No audio device, wall-clock delay or visible frame is required.
func TestQPlay(t *testing.T) {
    const (
        name     = "TWO WORDS.WAV"
        duration = time.Second / 4 // Longer than the mixer's initial lead.
        sample   = 148             // Non-silent unsigned PCM.
        frames   = int(duration * minAudioRate / time.Second)
        maxTurns = int(duration / outputPeriod) + 1
    )

    exe := fixtureFile(t, "PMANYWHERE_TEST_QPLAY", "")

    useTestEngine(t)

    m, err := New("QPLAY.EXE", exe, "\"C:\\" + name + "\"")

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    pcm := make([]byte, frames)

    for i := range pcm {
        pcm[i] = sample
    }

    if _, err := m.Drive.Put(name, testWave(pcm)); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil || !m.AudioOnly() || m.element.notify == nullHandle {
        t.Fatalf("could not start the object-window player: %v", err)
    }

    played := 0

    for range maxTurns {
        for _, packet := range m.TakeAudio() {
            if packet.Channels != audioStereo || packet.Rate != minAudioRate ||
                packet.Reset || len(packet.Samples) == 0 || packet.Samples[0] == 0 {
                t.Fatal("invalid audio output")
            }

            played += len(packet.Samples) / packet.Channels
        }

        m.playElement(m.element.wake)

        if m.element.wake.IsZero() {
            break
        }
    }

    if played != frames || !m.element.wake.IsZero() {
        t.Fatalf("submitted %d of %d frames", played, frames)
    }

    if err := m.Run(); err != nil || !m.stopped || m.ExitCode != rcOK || m.AudioOnly() {
        t.Fatalf("the original program did not consume MM_MCINOTIFY and quit: %v", err)
    }
}

// TestQPlayMIDI exercises the file-based MCI sequencer path through the
// original guest, including its completion callback and device close.
func TestQPlayMIDI(t *testing.T) {
    const (
        name     = "TONE.MID"
        duration = time.Second / 2 // One quarter note at the default SMF tempo.
        frames   = int(duration * midi.Rate / time.Second)
        maxTurns = int(duration / outputPeriod) + 1 // Include the last completion.
    )

    exe := fixtureFile(t, "PMANYWHERE_TEST_QPLAY", "")

    useTestEngine(t)

    m, err := New("QPLAY.EXE", exe, "C:\\" + name)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)

    if _, err := m.Drive.Put(name, quarterNoteSMF()); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil || !m.AudioOnly() || m.sequence.notify == nullHandle {
        t.Fatalf("MIDI player did not start: %v", err)
    }

    played := 0
    audible := false

    for range maxTurns {
        for _, packet := range m.TakeAudio() {
            if !packet.Music || packet.Reset || packet.Rate != midi.Rate || packet.Channels != audioStereo {
                t.Fatal("invalid sequencer output")
            }

            played += len(packet.Samples) / packet.Channels

            for _, sample := range packet.Samples {
                audible = audible || sample != 0
            }
        }

        m.playMusic(m.sequence.wake)

        if !m.sequence.playing {
            break
        }
    }

    if played != frames || !audible || m.sequence.playing {
        t.Fatalf("played %d of %d MIDI frames, audible=%t", played, frames, audible)
    }

    if err := m.Run(); err != nil || !m.stopped || m.ExitCode != rcOK || m.sequence.player != nil {
        t.Fatalf("MIDI player did not close its device and quit: %v", err)
    }
}
