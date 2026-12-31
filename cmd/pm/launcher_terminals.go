package main

import (
    "os"
    "path/filepath"

    "pmanywhere/program"
)

// launcherTerminals lists locally installed command processors next to
// the native launcher. The caller applies its usual file availability
// check. Both sessions start with a fresh drive, just like examples/run.sh.
func launcherTerminals(executable string) []launcherApp {
    guests := filepath.Join(filepath.Dir(executable), "guest")
    shells := []launcherApp{{
        key:       "pmcmd",
        name:      "PM Cmd",
        category:  "Development",
        tags:      "System · OS/2 commands · batch files · history",
        detail:    "Pascal command interpreter with a temporary drive",
        archive:   filepath.Join(guests, "pmcmd", "PMCMD.EXE"),
        prompt:    true,
        transient: true,
    }}

    settings := filepath.Join(program.DataRoot(executable), "examples", "text", "4OS2.INI")

    if info, err := os.Stat(settings); err != nil || !info.Mode().IsRegular() {
        settings = filepath.Join(guests, "4os2", "4OS2.INI")
    }

    shell := launcherApp{
        key:       "4os2",
        name:      "4OS2",
        category:  "System",
        tags:      "Development · OS/2 commands · history · VIO",
        detail:    "Original OS/2 command processor with a temporary drive",
        archive:   filepath.Join(guests, "4os2", "4os2.zip"),
        member:    "4OS2.EXE",
        zipFolder: true,
        terminal:  true,
        transient: true,
    }

    if info, err := os.Stat(settings); err == nil && info.Mode().IsRegular() {
        shell.imports = []string{settings}
        shell.guestArgs = "@4OS2.INI"
    }

    return append(shells, shell)
}
