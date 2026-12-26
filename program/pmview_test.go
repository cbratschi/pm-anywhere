package program

import "testing"

// TestPMViewIntegrity rejects other binaries renamed to the trial's filename.
func TestPMViewIntegrity(t *testing.T) {
    _, data, err := Decode(PMViewInstaller, []byte("MZ"), "")

    if err == nil || len(data) != 0 {
        t.Fatal("accepted an unverified installer")
    }
}
