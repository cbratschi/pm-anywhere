package vp

import (
    "bytes"
    "os"
    "strings"
    "testing"
    "time"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// waitForIDE follows VIO timers until the guest completes a command. Input
// polls can publish intermediate states such as Linking before Success.
func waitForIDE(t *testing.T, m *pm.Machine, ready func() bool) {
    t.Helper()

    const (
        timeout = 30 * time.Second // The first Make can compile the unit cache.
        noKey   = 0                // Timer event, without any keyboard input.
    )

    until := time.Now().Add(timeout)

    for !ready() {
        delay := time.Duration(m.TerminalWakeDelay()) * time.Millisecond

        if delay <= 0 || time.Now().Add(delay).After(until) {
            t.Fatalf("IDE command did not complete: %s", ideText(t, m))
        }

        time.Sleep(delay)

        if err := m.TerminalKey(noKey); err != nil {
            t.Fatal(err)
        }
    }
}

// waitForIDELaunch takes exactly one executable from the pending request.
func waitForIDELaunch(t *testing.T, m *pm.Machine) []byte {
    t.Helper()

    var image []byte

    waitForIDE(t, m, func() bool {
        if image == nil {
            image = m.TakeTerminalLaunch()
        }

        return image != nil && !strings.Contains(ideText(t, m), "Loading program")
    })

    return image
}

// builtKits collects the first compiler setup result from a private session.
type builtKits [][]byte

// capture records an emitted kit so tests can check that setup runs once.
func (kits *builtKits) capture(kit []byte) {
    *kits = append(*kits, kit)
}

// builtUnits records completed unit counts in the order VPC closes them.
type builtUnits struct {
    names  []string
    counts []int
}

// record remembers each real compiler progress event for later checks.
func (units *builtUnits) record(name string, completed int) {
    units.names = append(units.names, name)
    units.counts = append(units.counts, completed)
}

// check verifies that exactly the generated interfaces were reported once.
func (units *builtUnits) check(t *testing.T) {
    t.Helper()

    expected := make(map[string]bool)

    for file := range components {
        if file != "SYSTEM.VPI" && strings.HasSuffix(file, ".VPI") {
            expected[strings.TrimSuffix(file, ".VPI")] = true
        }
    }

    for i, name := range units.names {
        if !expected[name] || units.counts[i] != i + 1 {
            t.Fatalf("unexpected unit %q at index %d, counts %v", name, i, units.counts)
        }

        delete(expected, name)
    }

    if len(expected) != 0 {
        t.Fatalf("missing unit reports %v, got %v", expected, units.names)
    }
}

// ideText returns the visible VIO characters without the color attributes.
func ideText(t *testing.T, m *pm.Machine) string {
    t.Helper()

    cells, _, err := m.TerminalScreen()

    if err != nil || len(cells) == 0 {
        t.Fatalf("read VP2 screen: %v", err)
    }

    var text strings.Builder

    for i := 0; i < len(cells); i += 2 {
        text.WriteByte(cells[i])
    }

    return text.String()
}

// TestFirstMake opens the original ZIP without a prepared kit, then lets VP2
// build Afterglow and PMApp on F9. A later Make reuses the same units.
// The returned kit starts another editor without the first session's files.
func TestFirstMake(t *testing.T) {
    archive := testDistribution(t)
    source, err := os.ReadFile("../../web/demos/pascal/COAST.PAS")

    if err != nil || len(source) == 0 {
        t.Fatalf("read Afterglow source: %v", err)
    }

    var kits builtKits
    var units builtUnits

    events := IDEEvents{
        UnitBuilt: units.record,
        KitReady:  kits.capture,
    }
    started := time.Now()
    m, err := OpenIDEWithEvents(archive, string(source), events)

    if err != nil || m == nil {
        t.Fatalf("open VP2: %v", err)
    }

    t.Cleanup(m.Close)

    if len(kits) != 0 || len(units.names) != 0 || !strings.Contains(ideText(t, m), "MAIN.PAS") {
        t.Fatal("expected the original editor before any compiler setup")
    }

    t.Logf("first editor screen after %s", time.Since(started))

    for _, name := range []string{"PMAPP.VPI", "PMAPP.PAS", "OS2PMAPI.PAS", "MAIN.EXE"} {
        if _, err := m.Drive.CopyFile(name); err == nil {
            t.Fatalf("%s was present before the first build", name)
        }
    }

    polls := 0
    m.Child.Poll = func() {
        polls++
    }

    for range 2 {
        if err := m.TerminalKey(vio.Key("F9", 0)); err != nil {
            t.Fatal(err)
        }

        waitForIDE(t, m, func() bool {
            return strings.Contains(ideText(t, m), "Success.")
        })

        if text := ideText(t, m); len(kits) != 1 || !strings.Contains(text, "Success.") {
            t.Fatalf(
                "expected one kit and a successful Make, got %d kits and %s",
                len(kits),
                text,
            )
        }
    }

    if polls == 0 {
        t.Fatal("the compiler did not service any host events")
    }

    units.check(t)

    image, err := m.Drive.CopyFile("MAIN.EXE")

    if err != nil || len(image) == 0 {
        t.Fatalf("read MAIN.EXE: %v", err)
    }

    if _, err := pm.Load(image); err != nil {
        t.Fatal(err)
    }

    if err := m.TerminalKey(vio.Key("F9", 4)); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(waitForIDELaunch(t, m), image) || len(kits) != 1 {
        t.Fatal("Ctrl+F9 did not launch the current build")
    }

    if usable, ide := CacheStatus(kits[0], false); !usable || !ide {
        t.Fatal("first Make did not retain the bundled VP recipe")
    }

    t.Logf("reusable kit is %d bytes", len(kits[0]))

    next, err := OpenIDE(kits[0], "program Other; begin end.")

    if err != nil || next == nil {
        t.Fatalf("open VP2: %v", err)
    }

    t.Cleanup(next.Close)

    if _, err := next.Drive.CopyFile("PMAPP.VPI"); err != nil {
        t.Fatal(err)
    }

    if _, err := next.Drive.CopyFile("MAIN.EXE"); err == nil {
        t.Fatal("previous executable leaked into the reusable kit")
    }
}

// TestIDEArchiveIdentity rejects a damaged distribution before decoding.
func TestIDEArchiveIdentity(t *testing.T) {
    if _, err := OpenIDE(make([]byte, DistributionSize), "begin end."); err == nil {
        t.Fatal("accepted an unverified distribution")
    }
}

// TestDeferredUnitFiles verifies that the first build preserves edits, installs
// missing libraries and keeps private setup sources off the virtual drive.
func TestDeferredUnitFiles(t *testing.T) {
    drive := pm.NewDrive()
    build := firstBuild{
        files: map[string][]byte{
            "PMAPP.RES": []byte("default"),
            "OS2.LIB":   []byte("library"),
            "PMAPP.PAS": []byte("private"),
        },
    }

    if _, err := drive.Put("pmapp.res", []byte("edited")); err != nil {
        t.Fatal(err)
    }

    if err := build.installUnits(drive); err != nil {
        t.Fatal(err)
    }

    for name, want := range map[string]string{"PMAPP.RES": "edited", "OS2.LIB": "library"} {
        data, err := drive.CopyFile(name)

        if err != nil || string(data) != want {
            t.Errorf("%s contains %q, want %q: %v", name, data, want, err)
        }
    }

    if _, err := drive.CopyFile("PMAPP.PAS"); err == nil {
        t.Error("private compiler source reached the IDE")
    }
}

// TestIDEBuildFailure keeps the editor and its source available when setup
// cannot install the first compiler process.
func TestIDEBuildFailure(t *testing.T) {
    const source = "program Example; begin end."

    m, err := OpenIDE(testDistribution(t), source)

    if err != nil || m == nil {
        t.Fatalf("open VP2: %v", err)
    }

    t.Cleanup(m.Close)

    m.Child.Prepare = func(*pm.Drive) error {
        return os.ErrPermission
    }

    if err := m.TerminalKey(vio.Key("F9", 0)); err != nil {
        t.Fatal(err)
    }

    waitForIDE(t, m, func() bool {
        return strings.Contains(ideText(t, m), "Cannot execute")
    })

    if err := m.TerminalKey(vio.Key("Enter", 0)); err != nil {
        t.Fatal(err)
    }

    if m.Stopped() || m.Child.Prepare == nil {
        t.Fatal("failed child setup ended the editor or disabled retry")
    }

    data, err := m.Drive.CopyFile("MAIN.PAS")

    if err != nil || !strings.Contains(string(data), source) {
        t.Fatalf("failed build lost the source %q: %v", data, err)
    }
}

// TestBuildRetryInputs exercises an actual setup failure without VPC.EXE.
// Each attempt must start with the original catalog and no generated files.
func TestBuildRetryInputs(t *testing.T) {
    const catalog = "message catalog"

    build := firstBuild{
        files: map[string][]byte{
            "VP.STR": []byte(catalog),
        },
    }
    drive := pm.NewDrive()

    for range 2 {
        if err := build.install(drive); err == nil {
            t.Fatal("accepted a setup without VPC.EXE")
        }

        if len(build.files) != 1 || string(build.files["VP.STR"]) != catalog {
            t.Fatal("failed setup changed the input files for the next attempt")
        }
    }
}
