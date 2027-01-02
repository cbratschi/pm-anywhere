package installkit

import (
    "slices"
    "strings"

    pm "pmanywhere/runtime"
)

// Programs lists Workplace shortcuts or document handlers for either launcher.
// Opening a document always uses the original associations, including the
// first WPI. Only the database shortcut depends on installed packages.
func Programs(d *pm.Drive, document string) ([]pm.WorkplaceProgram, error) {
    programs, err := d.WorkplacePrograms(document)

    if err != nil || document != "" {
        return programs, err
    }

    return slices.DeleteFunc(programs, func(row pm.WorkplaceProgram) bool {
        return emptyDatabaseShortcut(d, row)
    }), nil
}

// emptyDatabaseShortcut recognizes the WarpIN GUI installation by its
// executable and companion library, independently of the localized title.
// WPI0156 describes its no-argument mode. Setup creates DATBAS_C.INI
// before the first package has an InstallDateTime entry on Shared C:.
func emptyDatabaseShortcut(d *pm.Drive, row pm.WorkplaceProgram) bool {
    directory, gui := strings.CutSuffix(row.Executable, "WARPIN.EXE")

    if !gui || !strings.HasSuffix(directory, "\\") || row.Arguments != "" ||
        d.VolumeFile(directory + "WPIRTL.DLL") == "" {
        return false
    }

    return !d.HasProfileValue(directory + "DATBAS_C.INI", "InstallDateTime")
}
