package desktop

import (
    "fmt"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkWorkspacePrompt keeps a real private PM window open while its menu
// starts CMD.EXE. Type through Tk, wait for a second PM process, and verify
// that returning from it preserves the original window and drive.
func checkWorkspacePrompt() error {
    const (
        ownerIndex = 0 // The initial document precedes the new VIO and PM windows.
        shellIndex = 1
        childIndex = 2
        visible    = "1" // Tcl's true result for a mapped widget.
    )

    _, image, err := program.Read("../../apps/bitmap.zip", "")

    if err != nil {
        return err
    }

    owner, err := pm.New("SAMPLE.EXE", image, "")

    if err != nil {
        return err
    }

    defer owner.Drive.Close()
    defer owner.Close()

    if err := owner.Run(); err != nil {
        return err
    }

    group := sessionGroup{nextID: firstNativeSessionID}
    opts := Options{Theme: "warp4", Language: "de", Workspace: &WorkspaceOptions{}}

    defer group.closeAll(activeInterpreter())

    if err := group.open(owner, opts, false); err != nil {
        return err
    }

    source := group.sessions[ownerIndex]

    call("set", "::pending", "")
    call(call("set", "::hostMenu"), "invoke", "Befehlszeile…")

    if event := call("nextEvent", "0"); event != "workspacePrompt" {
        return fmt.Errorf("host menu posted %q", event)
    }

    if err := group.promptFrom(source, "../.."); err != nil {
        return err
    }

    shell := group.sessions[shellIndex]

    if _, err := owner.Drive.Put("CURRENT.TXT", []byte("Visible now")); err != nil {
        return err
    }

    if err := shell.typeCommand("type current.txt"); err != nil {
        return err
    }

    if !strings.Contains(call(".terminal.vio", "get", "1.0", "end"), "Visible now") {
        return fmt.Errorf("terminal did not see current guest files")
    }

    if err := shell.typeCommand("sample"); err != nil {
        return err
    }

    if _, err := group.presentCommand(shell, false); err != nil {
        return err
    }

    if len(group.sessions) <= childIndex {
        return fmt.Errorf("no PM child appeared")
    }

    child := group.sessions[childIndex]

    for _, session := range []*nativeSession{source, child} {
        selectInterpreter(session.interp)
        call("update")

        if call("winfo", "ismapped", ".") != visible {
            return fmt.Errorf("a concurrent PM window disappeared")
        }
    }

    if err := group.finishSession(child, false); err != nil {
        return err
    }

    if err := shell.typeCommand("echo DONE>RESULT.TXT"); err != nil {
        return err
    }

    if err := shell.typeCommand("exit"); err != nil {
        return err
    }

    if !shell.window.guest.Stopped() {
        return fmt.Errorf("EXIT failed to end the prompt")
    }

    if err := group.finishSession(shell, false); err != nil {
        return err
    }

    data, err := owner.Drive.CopyFile("RESULT.TXT")

    if err != nil || strings.TrimSpace(string(data)) != "DONE" || owner.Stopped() {
        return fmt.Errorf("prompt changed its owner's session or lost the file: %q, %v", data, err)
    }

    return nil
}

// typeCommand delivers literal characters, including spaces, through the
// native terminal queue. Never evaluate the command as a Tcl script.
func (s *nativeSession) typeCommand(line string) error {
    selectInterpreter(s.interp)

    for _, ch := range line + "\r" {
        key := string(ch)

        if ch == '\r' {
            key = "Enter"
        }

        call("set", "::vioKey", "0 " + key)

        for {
            event := strings.Fields(call("nextEvent", "0"))

            if len(event) == 0 {
                break
            }

            if event[0] == "vioInput" {
                if _, err := s.terminalStep(event); err != nil {
                    return err
                }

                if s.window.guest.Stopped() || s.window.guest.ForegroundProgram() != nil {
                    break
                }
            }
        }
    }

    return nil
}
