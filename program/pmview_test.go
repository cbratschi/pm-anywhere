package program

import (
    "bytes"
    "errors"
    "os"
    "path/filepath"
    "testing"
)

// TestPMViewIntegrity rejects other binaries renamed to the trial's filename.
func TestPMViewIntegrity(t *testing.T) {
    _, data, err := Decode(PMViewInstaller, []byte("MZ"), "")

    if err == nil || len(data) != 0 {
        t.Fatal("accepted an unverified installer")
    }
}

// TestUnpackPMViewRejectsBadInput ensures an invalid archive cannot seed a
// session cache, even after another test has loaded the real executable.
func TestUnpackPMViewRejectsBadInput(t *testing.T) {
    files, err := UnpackPMView([]byte("MZ"))

    if err == nil || files.Executable != nil || files.Tips != nil || files.Help != nil {
        t.Fatal("invalid archive returned a partial installation")
    }

    const name = "PMView.tip"

    record := make([]byte, trialNameBytes)

    copy(record, name)

    for _, archive := range [][]byte{nil, record, append(record, 'B', 'Z')} {
        data, err := readTrialMember(archive, name, trialTipBytes)

        if err == nil || data != nil {
            t.Fatal("accepted truncated WarpIN member")
        }
    }
}

// TestUnpackPMView compares the worker payload to the regular trial loader.
// Changing the first launch must never affect a new guest's files.
func TestUnpackPMView(t *testing.T) {
    archive, err := os.ReadFile(filepath.Join("..", "apps", PMViewInstaller))

    if errors.Is(err, os.ErrNotExist) {
        t.Skip("optional English PMView trial is unavailable")
    }

    if err != nil {
        t.Fatal(err)
    }

    first, err := UnpackPMView(archive)

    if err != nil {
        t.Fatal(err)
    }

    _, executable, err := Decode(PMViewInstaller, archive, "")

    if err != nil {
        t.Fatal(err)
    }

    tips, err := PMViewTips(archive)

    if err != nil {
        t.Fatal(err)
    }

    help, err := PMViewHelp(archive)

    if err != nil {
        t.Fatal(err)
    }

    first.Executable[0]++
    first.Tips[0]++
    first.Help[0]++

    next, err := UnpackPMView(archive)

    if err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(next.Executable, executable) ||
        !bytes.Equal(next.Tips, tips) ||
        !bytes.Equal(next.Help, help) {
        t.Fatal("trial files changed between launches")
    }

    archive[0]++

    if _, err := UnpackPMView(archive); err == nil {
        t.Fatal("an earlier installation bypassed the archive checksum")
    }
}
