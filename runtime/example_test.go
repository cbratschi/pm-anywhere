package pm_test

import (
    "fmt"
    "log"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// ExampleNew shows the first idle boundary of an interactive guest.
func ExampleNew() {
    name, data, err := program.Read("apps/bitmap.zip", "")

    if err != nil {
        log.Fatal(err)
    }

    m, err := pm.New(name, data, "")

    if err != nil {
        log.Fatal(err)
    }

    defer m.Drive.Close()
    defer m.Close()

    if err := m.Run(); err != nil {
        log.Print(err)

        return
    }

    if m.ExitCode < 0 {
        fmt.Println(m.Title())

        if err := m.Quit(); err != nil {
            log.Print(err)
        }
    }
}

// ExampleDrive_Put demonstrates that the returned name is a guest path.
func ExampleDrive_Put() {
    drive := pm.NewDrive()

    defer drive.Close()

    name, err := drive.Put("docs/Grüße.txt", []byte("Hello"))

    if err != nil {
        log.Fatal(err)
    }

    fmt.Println(name)
    // Output: C:\DOCS\GRÜßE.TXT
}
