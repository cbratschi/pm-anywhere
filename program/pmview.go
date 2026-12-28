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

// trialNameBytes is the width of the name field before each WarpIN bzip2
// stream. The other byte counts limit expansion to the original member sizes.
const (
    trialNameBytes = 265
    trialTipBytes  = 7902
    trialHelpBytes = 493739
    trialExeBytes  = 2842652
)

// PMViewPayload contains the three original files needed for an isolated
// trial launch. The caller owns the extracted buffers.
type PMViewPayload struct {
    Executable []byte
    Tips       []byte
    Help       []byte
}

// UnpackPMView verifies one complete English trial installer and extracts its
// executable, tips and help. No installer code runs. Any failure discards
// the partial result so the browser cannot cache an incomplete installation.
func UnpackPMView(archive []byte) (PMViewPayload, error) {
    image, err := pmViewTrial(archive)

    if err != nil {
        return PMViewPayload{}, err
    }

    tips, err := readTrialMember(archive, "PMView.tip", trialTipBytes)

    if err != nil {
        return PMViewPayload{}, err
    }

    help, err := readTrialMember(archive, "PMView.HLP", trialHelpBytes)

    if err != nil {
        return PMViewPayload{}, err
    }

    return PMViewPayload{
        Executable: image,
        Tips:       tips,
        Help:       help,
    }, nil
}

// PMViewTips reads the original Tip of the Day text from a verified local
// installer. It reads only the expected byte count and rejects short reads.
func PMViewTips(archive []byte) ([]byte, error) {
    return trialAsset(archive, "PMView.tip", trialTipBytes)
}

// PMViewHelp extracts the original compiled help library from a verified
// local installer. The returned bytes belong to the caller.
func PMViewHelp(archive []byte) ([]byte, error) {
    return trialAsset(archive, "PMView.HLP", trialHelpBytes)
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

    return readTrialMember(archive, name, size)
}

// readTrialMember extracts exactly size bytes from an already authenticated
// archive. A missing record, truncated name or short stream fails the read.
func readTrialMember(archive []byte, name string, size int) ([]byte, error) {
    offset := bytes.Index(archive, []byte(name + "\x00"))

    if offset < 0 || offset + trialNameBytes >= len(archive) {
        return nil, fmt.Errorf("missing %s", name)
    }

    source := bzip2.NewReader(bytes.NewReader(archive[offset + trialNameBytes:]))
    data := make([]byte, size)

    if _, err := io.ReadFull(source, data); err != nil {
        return nil, fmt.Errorf("invalid %s payload: %w", name, err)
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

    data, err := readTrialMember(archive, "PMView.exe", trialExeBytes)

    if err != nil {
        return nil, err
    }

    if fmt.Sprintf("%x", sha256.Sum256(data)) != programHash {
        return nil, fmt.Errorf("unexpected PMVIEW.EXE payload")
    }

    verifiedTrial.image = data

    return bytes.Clone(data), nil
}
