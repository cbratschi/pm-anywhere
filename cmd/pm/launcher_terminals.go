package main

import (
    "os"
    "path/filepath"

    "pmanywhere/program"
)

// launcherTerminals offers the bundled PM Cmd source and an optional local
// 4OS2 distribution. Both sessions use a temporary drive. The launcher
// checks the selected input before adding it to Programs.
func launcherTerminals(executable string) []launcherApp {
    guests := filepath.Join(filepath.Dir(executable), "guest")
    shells := []launcherApp{{
        key:       "pmcmd",
        name:      "PM Cmd",
        category:  "Development",
        tags:      "System · OS/2 command prompt · batch files · history",
        detail:    "OS/2 command prompt with a temporary drive",
        archive:   promptSource(program.DataRoot(executable)),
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
