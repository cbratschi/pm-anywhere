package pm

import "testing"

// TestWorkplaceDesktop checks that profile, environment and PMWP calls agree
// on the desktop after loading an installed system with a customized path.
func TestWorkplaceDesktop(t *testing.T) {
    useTestEngine(t)

    const (
        settings    = "C:\\CONFIG.SYS"
        application = "C:\\TOOLS\\TEST.EXE"
        desktop     = "C:\\MY SHELL\\DESK"
        custom      = "SET DESKTOP=C:\\Unused\r\nset desktop=c:\\My Shell\\Desk\\\r\n"
        programs    = desktop + "\\INSTALLED SOFTWARE"
        oneProgram  = 1 // The registered test application.
    )

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    if _, err := drive.Put(settings, []byte(custom)); err != nil {
        t.Fatal(err)
    }

    if _, err := drive.Put(application, sessionImage("TEST", true)); err != nil {
        t.Fatal(err)
    }

    shell, err := drive.installedShell()

    if err != nil {
        t.Fatal(err)
    }

    if drive.HasPath(desktop) || drive.HasPath(desktopFolder) {
        t.Fatal("merely reading the profile created a desktop")
    }

    values, rc := shell.loadProfile(userProfilePath)
    location := values[profileName{workplaceLocations, desktopObjectID}]

    if rc != rcOK || len(location) != dwordBytes || int(le.Uint32(location)) != shell.queryObject(desktopObjectID) {
        t.Fatal("incorrect profile desktop handle", location, rc)
    }

    if err := drive.RegisterWorkplaceProgram(application, "Test"); err != nil {
        t.Fatal(err)
    }

    image, err := drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    fresh := NewDrive()

    defer fresh.Close()

    if err := fresh.RestoreWorkspace(image); err != nil {
        t.Fatal(err)
    }

    entries, err := fresh.WorkplacePrograms("")

    if err != nil || len(entries) != oneProgram || entries[0].Folder != programs {
        t.Fatal("reopened program on the wrong desktop", entries, err)
    }

    m, _, err := fresh.StartWorkplaceProgram(entries[0].Key, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.prepareGuestDirectories(); err != nil {
        t.Fatal(err)
    }

    if m.text(m.environmentValue("DESKTOP")) != desktop || m.Drive.HasPath(desktopFolder) {
        t.Fatal("desktop environment and directory disagree")
    }

    buffer := m.Image.stack - page

    for id, path := range map[string]string{desktopObjectID: desktop, "<WP_APPSFOLDER>": programs} {
        m.putText(buffer, id, guestPathBytes)

        handle := callOrdinal(t, m, "PMWP.252", buffer)

        if handle == nullHandle || callOrdinal(t, m, "PMWP.263", handle, buffer, guestPathBytes) != pmTrue ||
            m.text(buffer) != path || callOrdinal(t, m, "PMWP.251", handle) != pmFalse {
            t.Fatal("unexpected Workplace folder or deletion", id, handle, m.text(buffer))
        }
    }
}

// TestWorkplaceDesktopLimits rejects paths outside private C: and preserves
// a regular file occupying the configured desktop during a failed boot.
func TestWorkplaceDesktopLimits(t *testing.T) {
    const (
        config    = "C:\\CONFIG.SYS"
        collision = "C:\\OCCUPIED"
        original  = "preserve me"
    )

    m := newAPIMachine(t)

    for _, path := range []string{
        "C:\\",
        "C:RELATIVE",
        "D:\\DATA",
        "C:\\ONE\\..\\TWO",
        "\\\\SERVER\\SHARE",
        collision,
    } {
        if _, err := m.Drive.Put(config, []byte("SET DESKTOP=" + path + "\r\n")); err != nil {
            t.Fatal(err)
        }

        settings, err := m.Drive.bootSettings()

        if path != collision {
            if err == nil {
                t.Errorf("accepted invalid desktop %s", path)
            }

            continue
        }

        if err != nil {
            t.Fatal(err)
        }

        m.process.boot = &settings
    }

    if _, err := m.Drive.Put(collision, []byte(original)); err != nil {
        t.Fatal(err)
    }

    if err := m.prepareGuestDirectories(); err == nil || string(m.Drive.files[collision]) != original {
        t.Fatal("desktop replaced a file", err)
    }
}
