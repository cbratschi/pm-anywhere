package desktop

// checkDrivePicker verifies the host menu in a regular PM session and the
// absence of guest navigation commands on the already mounted volumes.
func (w *window) checkDrivePicker() error {
    call(
        "createDrivePicker",
        w.guest.Drive.Letters(),
        w.label("Virtual drives"),
        w.label("Mount folder…"),
        w.label("Read-only copy for this session"),
        w.label("Cancel"),
    )

    defer call("destroy", ".drives")

    const script = `
        set index [$::hostMenu index "Drives…"]
        if {[$::hostMenu entrycget $index -command] ne "post drives"} {
            error "missing Drives command in host menu"
        }
        foreach root [winfo children .drives.roots] {
            if {[winfo class $root] ne "TLabel"} {error "active drive root $root"}
        }
        if {[.drives.roots.b0 cget -text] ne "C:\\" || [.drives.letter get] ne "D:"} {
            error "expected a mounted C: and a free D:"
        }
        .drives.mount invoke
        if {$::driveChoice ne "D"} {error "unexpected mount letter"}
        .drives.cancel invoke
        if {$::driveChoice ne ""} {error "cancel did not clear the mount letter"}
    `

    _, err := evalScript(script)

    return err
}
