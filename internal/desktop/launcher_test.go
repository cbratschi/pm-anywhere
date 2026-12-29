package desktop

import "fmt"

// checkLauncherUI runs the actual Tk selection procedures on the startup
// thread, without choosing any real files or mounts on the host.
func checkLauncherUI() error {
    if err := initialize(); err != nil {
        return err
    }

    choices := []ApplicationChoice{
        {Key: "first", Name: "Editor+", Detail: "Text editor"},
        {Key: "second", Name: "File Browser", Detail: "Virtual files"},
    }

    fmt.Println("Testing native application selection")
    call("after", "200", ".launcher.apps selection set 1; .launcher.buttons.open invoke")

    key, file, err := SelectApplication(choices)

    if err != nil || key != "second" || file != "" {
        return fmt.Errorf("native application selection failed: %q %q %v", key, file, err)
    }

    call("wm", "deiconify", ".")
    call("update")
    fmt.Println("Testing default RO selection")
    call("after", "200", ".drives.mount invoke")

    if result := call("drivePicker", "C", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "D" {
        return fmt.Errorf("new mount must default to read-only: %q", result)
    }

    fmt.Println("Testing explicit RW selection")
    call("after", "200", ".drives.rw invoke; .drives.mount invoke")

    if result := call("drivePicker", "C", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "D rw" {
        return fmt.Errorf("explicit writable mount selection failed: %q", result)
    }

    fmt.Println("Testing explicit sync")
    call("after", "200", ".drives.sync invoke")

    if result := call("drivePicker", "CD", "Drives", "Mount", "Read-only", "Cancel", "Read-write", "Sync"); result != "sync" {
        return fmt.Errorf("explicit sync selection failed: %q", result)
    }

    fmt.Println("Native catalogue, default RO, explicit RW and sync selectors passed")

    return nil
}
