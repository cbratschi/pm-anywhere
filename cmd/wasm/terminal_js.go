package main

import (
    "fmt"
    "strings"
    "syscall/js"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// openTerminalArchive opens a windowed VIO guest with the same private
// archive, member and optional name/content pairs as a PM application.
// The old session survives an invalid archive or a failed startup.
func openTerminalArchive(args []js.Value) error {
    if len(args) < loadInputStart || (len(args) - loadInputStart) % loadPair != 0 {
        return fmt.Errorf("missing VIO program or incomplete file pair")
    }

    archive := bytesFrom(args[2])
    member := args[3].String()
    name, data, err := program.Decode(args[1].String(), archive, member)

    if err != nil {
        return err
    }

    load := program.ArchiveInputs

    if strings.HasSuffix(strings.ToLower(args[1].String()), ".zip") {
        load = program.ArchiveFolder
    }

    inputs, err := load(archive, member)

    if err != nil {
        return err
    }

    next, err := pm.NewWithDirectory(name, data, "", inputs.Libraries, inputs.Directory)

    if err != nil {
        return err
    }

    defer func() {
        if guest != next {
            next.Close()
        }
    }()

    if err := configureStorage(next); err != nil {
        return err
    }

    if err := inputs.ApplyMetadata(next.Drive); err != nil {
        return err
    }

    for i := loadInputStart; i < len(args); i += loadPair {
        path, err := program.ImportPath("", args[i].String())

        if err != nil {
            return err
        }

        if next.Drive.HasPath(path) {
            return fmt.Errorf("duplicate terminal file %q", path)
        }

        if _, err := next.Drive.Put(path, bytesFrom(args[i + 1])); err != nil {
            return err
        }
    }

    if err := next.EnableWindowedTerminal(); err != nil {
        return err
    }

    next.EnableInteractiveScheduling()

    if err := next.Run(); err != nil {
        return err
    }

    if guest != nil {
        guest.Close()
    }

    guest = next
    preparedKit = nil

    return nil
}

// terminalScroll renders the PM bar and selected rows without sending any
// keyboard, pointer or video operations to the running guest.
func terminalScroll(args []js.Value) any {
    if guest == nil || !guest.WindowedTerminal() {
        return "No windowed VIO terminal"
    }

    bar, delay := guest.TerminalBar(args[1].Int(), displayDPI(), args[2].String(), args[3].Int(), args[4].Int())
    view, err := terminalView()

    if err != nil {
        return err.Error()
    }

    if bar != nil {
        view["bar"] = pixels(bar)
        view["delay"] = delay
    }

    return view
}
