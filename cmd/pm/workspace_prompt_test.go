package main

import (
    "os"
    "path/filepath"
    "slices"
    "strings"
    "testing"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/vp"
    "pmanywhere/internal/workspace"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// TestWorkspacePrompt runs the packaged Pascal interpreter with a live
// sibling, then starts an unmodified PM image through the guest's DosExecPgm.
func TestWorkspacePrompt(t *testing.T) {
    useNativeTestEngine(t)

    root := filepath.Join("..", "..")
    image, err := vp.LocalCommandProcessor(root)

    if err != nil {
        t.Fatal(err)
    }

    _, viewer, err := program.Read(filepath.Join(root, "apps", "bitmap.zip"), "")

    if err != nil {
        t.Fatal(err)
    }

    owner, err := pm.New("SAMPLE.EXE", viewer, "")

    if err != nil {
        t.Fatal(err)
    }

    defer owner.Drive.Close()
    defer owner.Close()

    if _, err := owner.Drive.StartCommandPrompt(viewer); err == nil {
        t.Fatal("a PM image was accepted as a command interpreter")
    }

    shell, err := owner.Drive.StartCommandPrompt(image)

    if err != nil {
        t.Fatal(err)
    }

    defer shell.Close()

    if err := shell.Run(); err != nil {
        t.Fatal(err)
    }

    if _, err := owner.Drive.Put("LIVE.TXT", []byte("Current content")); err != nil {
        t.Fatal(err)
    }

    if screen := runPromptCommand(t, shell, "type live.txt"); !strings.Contains(screen, "Current content") {
        t.Fatal(screen)
    }

    runPromptCommand(t, shell, "echo OK>REPLY.TXT")

    reply, err := owner.Drive.CopyFile("REPLY.TXT")

    if err != nil || strings.TrimSpace(string(reply)) != "OK" {
        t.Fatalf("owner read %q, %v", reply, err)
    }

    screen := runPromptCommand(t, shell, "sample")
    app := shell.ForegroundProgram()

    if app == nil || app == owner || app.Name != owner.Name {
        t.Fatalf("expected a new instance of %s, got %v: %s", owner.Name, app != nil, screen)
    }

    if shell.CloseCommandPrompt() {
        t.Fatal("a suspended prompt was treated as an orderly close")
    }

    if err := app.Run(); err != nil || app.Stopped() {
        t.Fatalf("child startup: %v", err)
    }

    if _, err := app.Drive.Put("CHILD.TXT", []byte("From PM")); err != nil {
        t.Fatal(err)
    }

    if err := shell.FinishForeground(false); err != nil {
        t.Fatal(err)
    }

    if shell.ForegroundProgram() != nil || !app.Stopped() || shell.FinishForeground(false) == nil {
        t.Fatal("the child was not collected exactly once")
    }

    if screen := runPromptCommand(t, shell, "type child.txt"); !strings.Contains(screen, "From PM") {
        t.Fatal(screen)
    }

    runPromptCommand(t, shell, "exit")

    if !shell.Stopped() || owner.Stopped() || owner.Drive.HasPath("C:\\OS2\\CMD.EXE") {
        t.Fatal("closing the command session changed the owner or installed a persistent interpreter")
    }
}

// TestWorkspacePromptPersistence closes a private workspace, restores its
// mounts on a later visit, and checks both sides of the sync boundary.
func TestWorkspacePromptPersistence(t *testing.T) {
    const (
        privateFile = 0600 // Only this test can read the host input.
        original    = "read only"
    )

    useNativeTestEngine(t)

    selected := options{
        Options:      desktop.Options{Language: "en", Theme: "warp4"},
        headless:     true,
        workspaceDir: t.TempDir(),
        path:         "../../apps/bitmap.zip",
    }

    if _, err := start(selected); err != nil {
        t.Fatal(err)
    }

    image, err := vp.LocalCommandProcessor(filepath.Join("..", ".."))

    if err != nil {
        t.Fatal(err)
    }

    readOnly, writable := t.TempDir(), t.TempDir()
    input := filepath.Join(readOnly, "INPUT.TXT")
    output := filepath.Join(writable, "OUTPUT.TXT")

    if err := os.WriteFile(input, []byte(original), privateFile); err != nil {
        t.Fatal(err)
    }

    profile, drive := reopenPromptDrive(t, selected.workspaceDir)

    if err := profile.MountFolder(drive, "D", readOnly, false); err != nil {
        t.Fatal(err)
    }

    if err := profile.MountFolder(drive, "E", writable, true); err != nil {
        t.Fatal(err)
    }

    drive.Close()
    profile.Close()

    profile, drive = reopenPromptDrive(t, selected.workspaceDir)
    shell, err := drive.StartCommandPrompt(image)

    if err != nil {
        t.Fatal(err)
    }

    defer shell.Close()

    if err := shell.Run(); err != nil {
        t.Fatal(err)
    }

    if screen := runPromptCommand(t, shell, "type D:\\INPUT.TXT"); !strings.Contains(screen, original) {
        t.Fatal(screen)
    }

    runPromptCommand(t, shell, "echo changed>D:\\INPUT.TXT")
    runPromptCommand(t, shell, "echo saved>C:\\SAVE.TXT")
    runPromptCommand(t, shell, "echo published>E:\\OUTPUT.TXT")

    if data, err := drive.CopyVolumeFile("D:\\INPUT.TXT"); err != nil || string(data) != original {
        t.Fatalf("guest changed a read-only mount: %q, %v", data, err)
    }

    if _, err := os.Stat(output); !os.IsNotExist(err) {
        t.Fatalf("premature write to the host: %v", err)
    }

    if !shell.CloseCommandPrompt() || shell.ExitCode != launchSuccess {
        t.Fatal("the idle shell did not close cleanly")
    }

    if err := profile.Checkpoint(drive, true); err != nil {
        t.Fatal(err)
    }

    drive.Close()
    profile.Close()

    _, restored := reopenPromptDrive(t, selected.workspaceDir)

    if data, err := restored.CopyFile("C:\\SAVE.TXT"); err != nil || strings.TrimSpace(string(data)) != "saved" {
        t.Fatalf("guest file after reopening: %q, %v", data, err)
    }

    if data, err := os.ReadFile(input); err != nil || string(data) != original {
        t.Fatalf("read-only input after closing: %q, %v", data, err)
    }

    if data, err := os.ReadFile(output); err != nil || strings.TrimSpace(string(data)) != "published" {
        t.Fatalf("writable output after closing: %q, %v", data, err)
    }
}

// reopenPromptDrive recreates the private C: drive and its remembered
// volume mappings using the same lock as a launcher command session.
func reopenPromptDrive(t *testing.T, dir string) (*workspace.Profile, *pm.Drive) {
    t.Helper()

    profile, err := workspace.OpenSaved(dir)

    if err != nil {
        t.Fatal(err)
    }

    drive := pm.NewDrive()

    t.Cleanup(profile.Close)
    t.Cleanup(drive.Close)

    if err := profile.Restore(drive); err != nil {
        t.Fatal(err)
    }

    if failures := profile.RestoreMounts(drive); len(failures) != 0 {
        t.Fatal(failures)
    }

    return profile, drive
}

// TestWorkspacePromptArguments keeps the executable, archive selection and
// starter documents for initial setup, but never runs the app's arguments
// or routes a shared shell through a live program's launch pipe.
func TestWorkspacePromptArguments(t *testing.T) {
    base := filepath.Join(t.TempDir(), "Saved drives")
    opts := desktop.Options{Language: "de", Theme: "warp4", LiveDesktop: true}
    private := launcherApp{
        key:              "viewer",
        archive:          "Example files.zip",
        member:           "BIN/VIEWER.EXE",
        starterFiles:     true,
        workspaceCommand: true,
        guestArgs:        "IMAGE.BMP",
        clientSize:       "640x480",
        imports:          []string{"DOCUMENT.TXT"},
    }
    profile := filepath.Join(base, private.key)
    first := []string{
        "-lang", "de", "-theme", "warp4", "-cmd",
        "-member", private.member, "-starter-files", "-workspace", profile,
        private.archive, private.imports[0],
    }

    if args := private.arguments(base, opts); !slices.Equal(args, first) {
        t.Fatalf("initial workspace prompt: %q", args)
    }

    shared := launcherApp{
        terminal:         true,
        workspaceCommand: true,
        installed:        &systemSelection{},
    }
    system := []string{"-lang", "de", "-theme", "warp4", "-cmd", "-system-drive", sharedDirectory(base)}

    if args := shared.arguments(base, opts); !slices.Equal(args, system) || shared.liveSelection() {
        t.Fatalf("shared prompt: %q", args)
    }

    for _, invalid := range []options{
        {workspaceDir: profile, systemDir: sharedDirectory(base)},
        {workspaceDir: profile, internet: true},
        {workspaceDir: profile, terminal: true},
        {workspaceDir: profile, guestCommands: true},
        {systemDir: sharedDirectory(base), path: private.archive},
    } {
        if err := invalid.validateWorkspaceCommand(); err == nil {
            t.Fatal("accepted ambiguous or additional launch authority")
        }
    }
}
