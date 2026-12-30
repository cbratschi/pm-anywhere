package desktop

import "fmt"

// checkArchivePicker drives the real tree without opening a host file
// picker. Exercise full paths, a shared leaf, cancellation and independent
// choices after the launcher has released its own scrollbars.
func checkArchivePicker() error {
    const (
        ready        = "160"  // Time for Tk to place the mapped tree in milliseconds.
        guard        = "4000" // End a failed UI test even if a binding does not fire.
        selectSecond = `.archive.list.rows selection set 1; .archive.list.rows focus 1`
    )

    members := []string{"one/app.exe", "two with spaces/app.exe"}

    for _, action := range []struct {
        command string
        member  string
        folder  bool
    }{{
        command: `.archive.commands.cancel invoke`,
    }, {
        command: selectSecond + `; .archive.commands.folder invoke`,
        member:  members[1],
        folder:  true,
    }, {
        command: `.archive.commands.open invoke`,
        member:  members[0],
    }, {
        //A background Tk test needs key focus for synthetic key delivery.
        //Inspect the actual initial focus target before activating the test window.
        command: selectSecond + `; set ::archiveInitial [focus -lastfor .archive]; focus -force .archive.list.rows; event generate .archive.list.rows <Return> -when tail`,
        member:  members[1],
    }} {
        timer := call("after", guard, "set ::archiveChoice timeout")

        call("after", ready, action.command)

        name, folder, err := SelectArchive("warp4", "Demo files.zip", members)

        call("after", "cancel", timer)

        if err != nil || name != action.member || folder != action.folder {
            return fmt.Errorf("archive selection %q returned %q, folder %t, %v", action.command, name, folder, err)
        }
    }

    if initial := call("set", "::archiveInitial"); initial != ".archive.list.rows" {
        return fmt.Errorf("initial archive focus on %q", initial)
    }

    return nil
}
