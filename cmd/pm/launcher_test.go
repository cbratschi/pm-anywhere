package main

import (
    "flag"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "testing"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
)

// catalogFixtureMode keeps all temporary program lists private to the test user.
const catalogFixtureMode = 0600

// TestApplicationLabel checks direct examples and multiple programs in one
// archive. A document name must never become the native application's label.
func TestApplicationLabel(t *testing.T) {
    t.Setenv("PMANYWHERE_LAUNCHER_CHILD", "")
    t.Setenv(launcherDisplayName, "Unrelated parent")

    cases := []struct {
        launch options
        want   string
    }{
        {options{bitmap: true, imports: []string{"private.bmp"}}, "Bitmap Viewer"},
        {options{fileBrowser: true}, "File Browser"},
        {options{path: "apps/FBROWSER.ZIP", member: "fbcenter.exe"}, "File Browser Center"},
        {options{path: "apps/FBROWSER.ZIP", member: "other.exe"}, ""},
        {options{path: "apps/MIXOM200.ZIP", member: "MIXOMAT.EXE"}, "Mixomat"},
        {options{example: "pmview"}, "PMView Pro"},
        {options{path: "personal.exe"}, ""},
    }

    for _, test := range cases {
        if got := test.launch.applicationLabel(); got != test.want {
            t.Errorf("application label = %q, want %q", got, test.want)
        }
    }
}

// TestLauncherLabelScope keeps a local catalog name out of descendant sessions.
func TestLauncherLabelScope(t *testing.T) {
    const displayName = "Öffentliche Dateien"

    t.Setenv("PMANYWHERE_LAUNCHER_CHILD", "1")
    t.Setenv(launcherDisplayName, displayName)

    launch := options{path: "my-tool.exe"}

    if name := launch.applicationLabel(); name != displayName {
        t.Fatal(name)
    }

    if name := launch.applicationLabel(); name != "" {
        t.Fatal("inherited launcher label", name)
    }
}

// TestLocalLauncherCatalog checks guest path resolution and forbids keys
// which could redirect a private workspace outside its catalog profiles.
func TestLocalLauncherCatalog(t *testing.T) {
    file := filepath.Join(t.TempDir(), "catalog.json")
    rows := []byte(`[{"Key":"pm-list","Name":"PMList","Detail":"List test","Program":"PMLIST.EXE","Transient":true,"Demo":true}]`)

    if err := os.WriteFile(file, rows, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    entries, err := loadLauncherCatalog(file)

    if err != nil || len(entries) != 1 || entries[0].key != "local-pm-list" ||
        entries[0].archive != filepath.Join(filepath.Dir(file), "PMLIST.EXE") ||
        !entries[0].transient || !entries[0].demo {
        t.Fatal(entries, err)
    }

    unsafeKey := []byte(`[{"Key":"../other","Name":"Unsafe","Program":"a.exe"}]`)

    if err = os.WriteFile(file, unsafeKey, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    if _, err = loadLauncherCatalog(file); err == nil {
        t.Fatal("unsafe profile key accepted")
    }
}

// TestLauncherCategories keeps the choice of workspace lifetime independent
// from where a program appears. Both utilities and demos can be transient.
func TestLauncherCategories(t *testing.T) {
    const entries = 2 // One utility and one demo.

    path := filepath.Join(t.TempDir(), "programs.json")
    rows := []byte(`[
        {"Key":"viewer","Name":"Viewer","Program":"viewer.exe","Transient":true},
        {"Key":"sample","Name":"Sample","Program":"demo.exe","Demo":true}
    ]`)

    if err := os.WriteFile(path, rows, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    apps, err := loadLauncherCatalog(path)

    if err != nil || len(apps) != entries {
        t.Fatalf("loading catalog: %v %v", apps, err)
    }

    utility, sample := apps[0], apps[1]

    if utility.demo || !utility.transient || !sample.demo || sample.transient {
        t.Fatalf("program category changed the workspace policy: %v", apps)
    }
}

// TestLocalLauncherMetadata checks that local descriptions, filters and tags
// come from the selected catalog. A key alone says nothing about the binary.
func TestLocalLauncherMetadata(t *testing.T) {
    const expectedRows = 3 // A tagged viewer, an unclassified program and a demo.

    root := t.TempDir()
    file := filepath.Join(root, "choices.json")
    rows := []byte(`[
        {"Key":"viewer","Name":"Viewer","Program":"read.exe","Category":"Books","Tags":["Text", " Help "]},
        {"Key":"pmcalc","Name":"New program","Program":"other.exe"},
        {"Key":"sample","Name":"Tools","Program":"probe.exe","Demo":true,"Tags":["Keyboard"]}
    ]`)

    if err := os.WriteFile(file, rows, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    entries, err := loadLauncherCatalog(file)

    if err != nil || len(entries) != expectedRows {
        t.Fatalf("reading catalog: %v %v", entries, err)
    }

    viewer := launcherChoice(entries[0], root, root)
    other := launcherChoice(entries[1], root, root)
    sample := launcherChoice(entries[2], root, root)

    if viewer.Category != "Books" || viewer.Tags != "Text · Help" ||
        viewer.Recommended || viewer.Showcase {
        t.Fatalf("unexpected viewer metadata %q, %q or discovery status", viewer.Category, viewer.Tags)
    }

    if other.Category != "Other" || other.Tags != "" || other.Recommended {
        t.Fatalf("inferred capabilities from an opaque key: %q, %q", other.Category, other.Tags)
    }

    if sample.Category != "Diagnostics" || sample.Tags != "Keyboard" || !sample.Demo {
        t.Fatalf("unexpected demo metadata %q, %q", sample.Category, sample.Tags)
    }
}

// TestLocalLauncherCategoryFilter reserves the unfiltered option for the
// entire page and rejects control characters in single-line search fields.
func TestLocalLauncherCategoryFilter(t *testing.T) {
    file := filepath.Join(t.TempDir(), "choices.json")

    for _, field := range []string{`"Category":" All "`, `"Category":"A\u0000B"`, `"Tags":["A\nB"]`} {
        data := []byte(`[{"Key":"sample","Name":"Program","Program":"viewer.exe",` + field + `}]`)

        if err := os.WriteFile(file, data, catalogFixtureMode); err != nil {
            t.Fatal(err)
        }

        if _, err := loadLauncherCatalog(file); err == nil {
            t.Errorf("accepted invalid metadata %s", field)
        }
    }
}

// TestLauncherZIPFolder keeps folder expansion an explicit choice per
// catalog entry. A regular executable can never request ZIP extraction.
func TestLauncherZIPFolder(t *testing.T) {
    const expected = 2 // Same ZIP with the two supported layouts.

    path := filepath.Join(t.TempDir(), "programs.json")
    rows := []byte(`[
        {"Key":"root","Name":"Client","Program":"client.zip"},
        {"Key":"assets","Name":"Client and files","Program":"client.zip","ZIPFolder":true}
    ]`)

    if err := os.WriteFile(path, rows, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    apps, err := loadLauncherCatalog(path)

    if err != nil || len(apps) != expected || apps[0].zipFolder || !apps[1].zipFolder {
        t.Fatalf("lost the selected ZIP layout: %v %v", apps, err)
    }

    raw := []byte(`[{"Key":"app","Name":"Client","Program":"client.exe","ZIPFolder":true}]`)

    if err := os.WriteFile(path, raw, catalogFixtureMode); err != nil {
        t.Fatal(err)
    }

    if _, err := loadLauncherCatalog(path); err == nil {
        t.Fatal("a raw executable accepted ZIP folder mode")
    }
}

// TestLauncherSettings checks durable validated settings and new-file-only
// export through the same storage entry points as the dashboard.
func TestLauncherSettings(t *testing.T) {
    dir := t.TempDir()
    original := desktop.Options{Theme: "warp4", Language: "en"}
    opts := desktop.Options{Theme: "ecs", Language: "de"}

    if got, err := loadLauncherSettings(dir, original); err != nil || got != original {
        t.Fatal(got, err)
    }

    if err := saveLauncherSettings(dir, opts); err != nil {
        t.Fatal(err)
    }

    if err := saveLauncherSettings(dir, desktop.Options{Theme: "invalid", Language: "de"}); err == nil {
        t.Fatal("invalid theme accepted")
    }

    if got, err := loadLauncherSettings(dir, original); err != nil || got != opts {
        t.Fatal(got, err)
    }

    path := filepath.Join(dir, "export.txt")

    if err := exportLauncherFile(path, []byte("original")); err != nil {
        t.Fatal(err)
    }

    if err := exportLauncherFile(path, []byte("overwrite")); err == nil {
        t.Fatal("existing file overwritten")
    }

    data, err := os.ReadFile(path)

    if err != nil || string(data) != "original" {
        t.Fatal(string(data), err)
    }
}

// TestRegisteredPrograms verifies the stable profile key and persisted
// user-selected original program path without loading an executable.
func TestRegisteredPrograms(t *testing.T) {
    dir := t.TempDir()
    path := filepath.Join(dir, "My Program.EXE")
    file := programLocation{Path: path}

    if err := rememberProgram(dir, file); err != nil {
        t.Fatal(err)
    }

    if err := rememberProgram(dir, file); err != nil {
        t.Fatal(err)
    }

    if err := rememberProgram(dir, programLocation{Path: "relative.exe"}); err == nil {
        t.Fatal("relative original path registered")
    }

    paths, err := loadRegisteredPrograms(dir)

    if err != nil || len(paths) != 1 || paths[0] != file || paths[0].application().key != file.application().key {
        t.Fatal(paths, err)
    }
}

// TestLauncherActivity records a child start and normal finish under the
// same local storage entry used by separate processes.
func TestLauncherActivity(t *testing.T) {
    dir := t.TempDir()

    const key = "editor"

    t.Setenv("PMANYWHERE_LAUNCHER_CHILD", "1")
    t.Setenv(launchActivityBase, dir)
    t.Setenv(launchActivityKey, key)

    finish := beginLaunchActivity()
    records, err := workspace.ReadLauncherActivity(dir)

    if err != nil || records[key].Starts != 1 || records[key].LastStart.IsZero() {
        t.Fatal(records, err)
    }

    addFavorite := func(record workspace.ApplicationActivity) workspace.ApplicationActivity {
        record.Favorite = true

        return record
    }

    if err = workspace.UpdateLauncherActivity(dir, key, addFavorite); err != nil {
        t.Fatal(err)
    }

    finish()

    records, err = workspace.ReadLauncherActivity(dir)

    if err != nil || records[key].TotalTime <= 0 || !records[key].Favorite || records[key].Starts != 1 {
        t.Fatal(records, err)
    }
}

// TestRejectedLauncherChild runs the actual child entry point. A failed guest
// load must leave both start counts and elapsed time untouched.
func TestRejectedLauncherChild(t *testing.T) {
    const (
        childInput = "PMANYWHERE_TEST_REJECTED_LAUNCH"
        key        = "missing"
    )

    if input := os.Getenv(childInput); input != "" {
        flag.CommandLine = flag.NewFlagSet("pm", flag.ExitOnError)
        os.Args = []string{"pm", "-headless", input}

        main()

        return
    }

    dir := t.TempDir()
    child := exec.Command(os.Args[0], "-test.run=^TestRejectedLauncherChild$")
    child.Env = append(os.Environ(),
        "PMANYWHERE_LAUNCHER_CHILD=1",
        launchActivityBase + "=" + dir,
        launchActivityKey + "=" + key,
        childInput + "=" + filepath.Join(dir, "MISSING.EXE"),
    )

    if output, err := child.CombinedOutput(); err == nil || !strings.Contains(string(output), "MISSING.EXE") {
        t.Fatalf("expected a missing guest error, got %q, %v", output, err)
    }

    records, err := workspace.ReadLauncherActivity(dir)

    if err != nil || len(records) != 0 {
        t.Fatalf("rejected launch changed usage: %+v, %v", records, err)
    }
}

// TestLauncherInstallerRecord keeps an unrelated same-name file from
// supplying a pinned package's size, version date, or executable artwork.
func TestLauncherInstallerRecord(t *testing.T) {
    const (
        installerBytes = 4571708 // English PMView Pro 3.23 archive listing size.
        privateFile    = 0600
    )

    base := t.TempDir()
    apps := t.TempDir()
    path := filepath.Join(apps, "pmvos2e_323.exe")

    t.Setenv("HOME", base)
    t.Setenv("XDG_CACHE_HOME", base)
    t.Setenv("LocalAppData", base)

    if err := os.WriteFile(path, []byte("unverified"), privateFile); err != nil {
        t.Fatal(err)
    }

    choice := launcherChoice(launcherApp{key: "pmview", example: "pmview"}, base, apps)

    if choice.Updated != "2006-01-17 (archive record)" || choice.SizeBytes != installerBytes {
        t.Fatalf("unexpected trial metadata: %s, %d bytes", choice.Updated, choice.SizeBytes)
    }

    raw := launcherChoice(programLocation{Path: path}.application(), base, apps)

    if raw.Updated != "Unknown" {
        t.Fatalf("attributed an archive date to a local file: %s", raw.Updated)
    }
}
