package main

import (
    "testing"

    pm "pmanywhere/runtime"
)

// TestBrowserMediaSettings exercises opt-in controller delays on a real
// WASM runtime. The switch cannot attach devices to an ordinary guest.
func TestBrowserMediaSettings(t *testing.T) {
    t.Setenv("PMANYWHERE_FILESYSTEM", pm.HPFS)
    t.Setenv("PMANYWHERE_PACE_MEDIA", "")

    m := &pm.Machine{Drive: pm.NewDrive(), Profile: pm.BenchmarkProfile()}

    if err := configureStorage(m); err != nil || m.Profile.PaceMedia {
        t.Fatal("default browser run paced media", err)
    }

    t.Setenv("PMANYWHERE_PACE_MEDIA", "1")

    if err := configureStorage(m); err != nil || !m.Profile.PaceMedia {
        t.Fatal("explicit media pacing not applied", err)
    }

    m.Profile = pm.LaunchProfile{}

    if err := configureStorage(m); err != nil || m.Profile.PaceMedia || m.Profile.VirtualMedia {
        t.Fatal("browser switch granted virtual devices", err)
    }
}
