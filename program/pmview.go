package program

import (
    "bytes"
    "compress/bzip2"
    "crypto/sha256"
    "fmt"
    "io"
    "sync"
)

// PMViewInstaller is the unmodified English 3.23 evaluation package on Hobbes.
// Neither the installer nor its payload is part of a PM Anywhere distribution.
const PMViewInstaller = "pmvos2e_323.exe"

// installerHash pins both the program and the optional help assets.
const installerHash = "ee4af351f3a68621e1b77ee7e8ddaf8976555287f5b1b9b9c25614516a690f80"

// PMViewTips reads the original Tip of the Day text from a verified local
// installer. It reads only the expected byte count and rejects short reads.
func PMViewTips(archive []byte) ([]byte, error) {
    return trialAsset(archive, "PMView.tip", 7902)
}

// PMViewHelp extracts the original compiled help library from a verified
// local installer. The returned bytes belong to the caller.
func PMViewHelp(archive []byte) ([]byte, error) {
    return trialAsset(archive, "PMView.HLP", 493739)
}

// PMViewFiles copies the original English trial's tips and help to the guest
// drive. It returns the first verification, extraction or write error.
func PMViewFiles(dst Destination, archive []byte) error {
    if tips, err := PMViewTips(archive); err != nil {
        return err
    } else if _, err := dst.Put("PMVIEW.TIP", tips); err != nil {
        return err
    }

    if help, err := PMViewHelp(archive); err != nil {
        return err
    } else if _, err := dst.Put("PMVIEW.HLP", help); err != nil {
        return err
    }

    return nil
}

// trialAsset reads a bounded WarpIN member from the pinned English trial.
// A mismatched archive, missing name or short payload fails the extraction.
func trialAsset(archive []byte, name string, size int) ([]byte, error) {
    if fmt.Sprintf("%x", sha256.Sum256(archive)) != installerHash {
        return nil, fmt.Errorf("unexpected %s", PMViewInstaller)
    }

    offset := bytes.Index(archive, []byte(name + "\x00"))

    if offset < 0 || offset + 265 >= len(archive) {
        return nil, fmt.Errorf("missing %s", name)
    }

    source := bzip2.NewReader(bytes.NewReader(archive[offset + 265:]))
    data, err := io.ReadAll(io.LimitReader(source, int64(size)))

    if err != nil || len(data) != size {
        return nil, fmt.Errorf("invalid %s payload", name)
    }

    return data, nil
}

// verifiedTrial holds one immutable copy of the pinned payload per process.
// The installer digest is checked for every open, including cache hits.
var verifiedTrial struct {
    sync.Mutex
    image []byte
}

// pmViewTrial reads the single PMVIEW.EXE member from the pinned WarpIN
// installer. Check both hashes so an unknown installer cannot supply a guest
// under the launcher entry. No installer code runs and no files are written.
func pmViewTrial(archive []byte) ([]byte, error) {
    const programHash = "6e7ec252d81a4ea23bb9faace5a6337aea76acbf2b29e620ac7d9e60352567e1"
    const programBytes = 2842652

    if fmt.Sprintf("%x", sha256.Sum256(archive)) != installerHash {
        return nil, fmt.Errorf(
            "unexpected %s, expected the English PMView Pro 3.23 trial from Hobbes",
            PMViewInstaller,
        )
    }

    verifiedTrial.Lock()

    defer verifiedTrial.Unlock()

    if verifiedTrial.image != nil {
        return bytes.Clone(verifiedTrial.image), nil
    }

    //the pinned WarpIN record stores a 265-byte name field before the bzip2 stream
    start := bytes.Index(archive, []byte("PMView.exe\x00"))

    if start < 0 || start + 265 >= len(archive) {
        return nil, fmt.Errorf("missing PMView executable")
    }

    source := bzip2.NewReader(bytes.NewReader(archive[start + 265:]))
    data, err := io.ReadAll(io.LimitReader(source, programBytes))
    if err != nil {
        return nil, fmt.Errorf("read PMVIEW.EXE: %w", err)
    }

    if len(data) != programBytes || fmt.Sprintf("%x", sha256.Sum256(data)) != programHash {
        return nil, fmt.Errorf("unexpected PMVIEW.EXE payload")
    }

    verifiedTrial.image = data

    return bytes.Clone(data), nil
}
