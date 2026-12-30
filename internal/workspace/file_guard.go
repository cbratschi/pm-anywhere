package workspace

import (
    "bytes"
    "crypto/sha256"
    "database/sql"
    "encoding/binary"
    "encoding/hex"
    "fmt"
    "maps"
    "os"
    "slices"

    "pmanywhere/internal/drivequota"
)

// fileGuards binds a writable snapshot to the exact entries read at mount
// time. Keys are canonical guest paths. The opaque proofs include the real
// host spelling, so a case-only host rename is a change too. Only unfinished
// operations need a persistent copy. Host attribute data stays on the host.
type fileGuards map[string]string

// entryProof covers the stable host identity, type, permissions and the
// metadata a replacement would have to preserve. Directory modification
// times change as individual children are committed and cannot identify a
// directory across recovery. File contents have their own journal digest.
func entryProof(name, id string, mode os.FileMode, metadata replacementMetadata) string {
    hash := sha256.New()

    //length prefixes keep variable-length names and binary attributes distinct
    put := func(data []byte) {
        hash.Write(binary.LittleEndian.AppendUint64(nil, uint64(len(data))))
        hash.Write(data)
    }

    put([]byte(name))
    put([]byte(id))
    put(binary.LittleEndian.AppendUint32(nil, uint32(mode)))
    put([]byte(metadata.access))

    for _, key := range slices.Sorted(maps.Keys(metadata.attributes)) {
        put([]byte(key))
        put(metadata.attributes[key])
    }

    return hex.EncodeToString(hash.Sum(nil))
}

// record collects evidence from the handle used to snapshot each entry.
// Files whose permissions or metadata cannot be reproduced remain readable.
// Files and directories require a complete metadata read before removal.
func (files fileGuards) record(name string, file *os.File, info os.FileInfo) error {
    id := hostFileIdentity(file, info)

    if id == "" {
        return fmt.Errorf("cannot verify host entry %q", name)
    }

    metadata, err := readEntryMetadata(file, info)

    if err != nil {
        metadata = replacementMetadata{access: "unsupported"}
    }

    key := drivequota.PathKey(name)

    if _, duplicate := files[key]; duplicate {
        return fmt.Errorf("conflicting host entry %q", name)
    }

    files[key] = entryProof(name, id, info.Mode(), metadata)

    return nil
}

// accepts permits a completed operation or a verified partial replay. An
// unchanged data fork alone cannot authorize a write to a replacement file.
// Check every surviving baseline entry before applying even the first change.
func (p *Pending) accepts(current map[string][]byte, sources fileGuards) bool {
    if sameTree(current, p.Desired) {
        return true
    }

    if !sameTree(current, p.Base) && !p.canResume(current) {
        return false
    }

    actual := canonicalTree(current)

    for name, data := range canonicalTree(p.Base) {
        if found, exists := actual[name]; exists && bytes.Equal(found, data) {
            if sources[name] == "" || sources[name] != p.Guards[name] {
                return false
            }
        }
    }

    return true
}

// baselineDigest binds a journal's original files and their identity proofs
// to the transaction. Older journals without proofs remain available for
// preview and export. They cannot authorize changes to existing entries.
func (p *Pending) baselineDigest() []byte {
    base := treeDigest(p.Base)

    if len(p.Guards) == 0 {
        return base
    }

    encoded := make(map[string][]byte, len(p.Guards))

    for name, signature := range p.Guards {
        encoded[name] = []byte(signature)
    }

    hash := sha256.New()

    hash.Write(base)
    hash.Write(treeDigest(encoded))

    return hash.Sum(nil)
}

// writeFileGuards persists only the baseline proofs for an unfinished save.
// All guards are part of the same transaction as the journal and its hashes.
func (p *Pending) writeFileGuards(tx *sql.Tx, volume string) error {
    for name, signature := range p.Guards {
        if _, err := tx.Exec("INSERT INTO file_guard VALUES (?, ?, ?)", volume, name, signature); err != nil {
            return err
        }
    }

    return nil
}

// readFileGuards accepts an older database with no file_guard table. The
// baseline digest distinguishes a legacy journal from lost guard records.
func (p *Profile) readFileGuards(guards map[string]volumeGuard) error {
    var exists bool

    err := p.database.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='file_guard')").Scan(&exists)

    if err != nil || !exists {
        return err
    }

    rows, err := p.database.Query("SELECT volume, name, signature FROM file_guard")

    if err != nil {
        return err
    }

    defer rows.Close()

    for rows.Next() {
        var volume, name, signature string

        if err = rows.Scan(&volume, &name, &signature); err != nil {
            return err
        }

        guard, ok := guards[volume]

        if !ok || guard.baseHash == nil || name == "" || drivequota.PathKey(name) != name ||
            len(signature) != hex.EncodedLen(sha256.Size) {
            return fmt.Errorf("invalid recovery entry guard")
        }

        if guard.files == nil {
            guard.files = make(fileGuards)
        }

        guard.files[name] = signature
        guards[volume] = guard
    }

    return rows.Err()
}
