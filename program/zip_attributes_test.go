package program

import (
    "archive/zip"
    "bytes"
    "encoding/binary"
    "io"
    "math/rand/v2"
    "testing"
)

// zipListFixture is one FEA2 named A with a binary value containing NULs.
// The local fixtures include the Info-ZIP headers, an independent IEEE CRC
// and either the stored bytes or a raw zlib-generated Deflate stream.
const (
    zipListFixture    = "\x12\x00\x00\x00\x00\x00\x00\x00\x00\x01\x04\x00A\x00\x00\x00\x01\xff"
    zipCentralFixture = "\x09\x00\x04\x00\x12\x00\x00\x00"
    zipStoredFixture  = "\x09\x00\x1c\x00\x12\x00\x00\x00\x00\x00\x6a\xe5\x40\x2f" + zipListFixture
    zipDeflateFixture = "\x09\x00\x16\x00\x12\x00\x00\x00\x08\x00\x6a\xe5\x40\x2f" +
        "\x13\x62\x80\x02\x46\x16\x06\x47\x10\xf5\x1f\x00"
)

// zipAttributeFixture wraps arbitrary extra records in an empty ZIP member.
// This bypasses the production encoder, including its compression policy.
func zipAttributeFixture(t *testing.T, local, central string) ([]byte, *zip.File) {
    t.Helper()

    var buffer bytes.Buffer

    writer := zip.NewWriter(&buffer)
    header := &zip.FileHeader{Name: "A", Extra: []byte(local)}

    if _, err := writer.CreateRaw(header); err != nil {
        t.Fatal(err)
    }

    header.Extra = []byte(central)

    if err := writer.Close(); err != nil {
        t.Fatal(err)
    }

    raw := buffer.Bytes()
    archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

    if err != nil {
        t.Fatal(err)
    }

    return raw, archive.File[0]
}

// TestZIPAttributeFixtures checks the two Info-ZIP methods and a local-only
// record. A signature in a neighboring field must not shadow the real header.
func TestZIPAttributeFixtures(t *testing.T) {
    const other = "\x34\x12\x04\x00PK\x03\x04" // Unknown field containing a header signature.

    for _, local := range []string{zipStoredFixture, zipDeflateFixture} {
        for _, central := range []string{other, other + zipCentralFixture} {
            raw, file := zipAttributeFixture(t, other + local + other, central)
            got, err := readZIPAttributes(raw, file)

            if err != nil || string(got) != zipListFixture {
                t.Fatalf("decoded list %x, error %v", got, err)
            }

            clear(raw)

            if string(got) != zipListFixture {
                t.Fatal("returned list aliases the archive")
            }
        }
    }
}

// TestZIPAttributeErrors rejects unsupported or damaged records, including
// inconsistent local and central sizes and surplus bytes after Deflate.
func TestZIPAttributeErrors(t *testing.T) {
    type invalidField struct {
        name    string
        local   string
        central string
    }

    const (
        badCRC      = "\x09\x00\x1c\x00\x12\x00\x00\x00\x00\x00\x00\x00\x00\x00" + zipListFixture
        badMethod   = "\x09\x00\x0a\x00\x12\x00\x00\x00\x07\x00\x00\x00\x00\x00"
        hugeSize    = "\x09\x00\x0a\x00\xff\xff\xff\xff\x00\x00\x00\x00\x00\x00"
        shortStream = "\x09\x00\x0b\x00\x12\x00\x00\x00\x08\x00\x6a\xe5\x40\x2f\x13"
        shortHeader = "\x09\x00\x00"
        badSize     = "\x09\x00\x04\x00\x11\x00\x00\x00"
    )

    trailing := []byte(zipDeflateFixture + "x")

    trailing[zipFieldLengthAt]++

    expansion := []byte(zipDeflateFixture)

    expansion[zipFieldHeaderBytes]--

    cases := []invalidField{
        {"missing local", "", zipCentralFixture},
        {"short local", zipCentralFixture, zipCentralFixture},
        {"short header", shortHeader, ""},
        {"truncated field", zipStoredFixture[:len(zipStoredFixture) - 1], zipCentralFixture},
        {"short central", zipStoredFixture, shortHeader},
        {"local duplicate", zipStoredFixture + zipDeflateFixture, zipCentralFixture},
        {"central duplicate", zipStoredFixture, zipCentralFixture + zipCentralFixture},
        {"size disagreement", zipStoredFixture, badSize},
        {"invalid CRC", badCRC, zipCentralFixture},
        {"unsupported method", badMethod, zipCentralFixture},
        {"oversized", hugeSize, ""},
        {"truncated stream", shortStream, zipCentralFixture},
        {"bytes after stream", string(trailing), zipCentralFixture},
        {"oversized expansion", string(expansion), badSize},
    }

    for _, tc := range cases {
        raw, file := zipAttributeFixture(t, tc.local, tc.central)

        if got, err := readZIPAttributes(raw, file); err == nil || got != nil {
            t.Errorf("%s returned %x, error %v", tc.name, got, err)
        }
    }
}

// TestZIPAttributeLocation checks the exact local name, end offset and
// uniqueness of the local header even when another header looks plausible.
func TestZIPAttributeLocation(t *testing.T) {
    const (
        nameAt = 30 // APPNOTE local filename follows the fixed header.
        fake   = "PK\x03\x04" + "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
            "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x00A"
        other = "\x34\x12\x1f\x00" + fake // A second header ending at the same body.
    )

    raw, file := zipAttributeFixture(t, zipStoredFixture, zipCentralFixture)

    if _, err := readZIPAttributes(raw[:nameAt], file); err == nil {
        t.Error("accepted a body offset outside the archive")
    }

    raw[nameAt] = 'B'

    if _, err := readZIPAttributes(raw, file); err == nil {
        t.Error("accepted another member's name")
    }

    raw, file = zipAttributeFixture(t, zipStoredFixture + other, zipCentralFixture)

    if _, err := readZIPAttributes(raw, file); err == nil {
        t.Error("accepted an ambiguous local header")
    }
}

// TestWriteZIPFile covers separate central records, compressed lists at the
// OS/2 limit, ordinary members, and decoding each file with archive/zip.
func TestWriteZIPFile(t *testing.T) {
    const (
        limit       = 65536 // Independent OS/2 maximum including cbList.
        valueLength = 10    // USHORT cbValue inside the first FEA2.
        valueAt     = 14    // The value follows a one-letter name and NUL.
    )

    large := make([]byte, limit)
    le := binary.LittleEndian

    copy(large, zipListFixture)
    le.PutUint32(large, limit)
    le.PutUint16(large[valueLength:], limit - valueAt)

    type member struct {
        name string
        data []byte
        list []byte
    }

    members := []member{
        {"docs/Grüsse", []byte("stored"), []byte(zipListFixture)},
        {"ordinary", []byte("no attributes"), nil},
        {"large", bytes.Repeat([]byte("compressible"), limit), large},
        {"empty", nil, []byte("\x04\x00\x00\x00")},
    }

    var buffer bytes.Buffer

    writer := zip.NewWriter(&buffer)

    for _, item := range members {
        if err := WriteZIPFile(writer, item.name, item.data, item.list); err != nil {
            t.Fatal(err)
        }
    }

    if err := writer.Close(); err != nil {
        t.Fatal(err)
    }

    raw := buffer.Bytes()
    reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))

    if err != nil || len(reader.File) != len(members) {
        t.Fatalf("opening archive with %d members: %v", len(members), err)
    }

    if string(reader.File[0].Extra) != zipCentralFixture {
        t.Fatalf("unexpected central attribute field: %x", reader.File[0].Extra)
    }

    for i, file := range reader.File {
        item := members[i]
        got, err := readZIPAttributes(raw, file)

        if err != nil || !bytes.Equal(got, item.list) || item.list == nil && got != nil {
            t.Fatalf("%s decoded %d attribute bytes, error %v", file.Name, len(got), err)
        }

        body, err := reader.Open(file.Name)

        if err != nil {
            t.Fatal(err)
        }

        data, err := io.ReadAll(body)
        closeErr := body.Close()

        if err != nil || closeErr != nil || file.Name != item.name || !bytes.Equal(data, item.data) {
            t.Fatalf("member %q failed, read %v, close %v", file.Name, err, closeErr)
        }
    }

    //fixed PCG seeds reproduce a list that cannot fit the 16-bit extra field
    const (
        seedHigh = 42
        seedLow  = 73
    )

    rng := rand.New(rand.NewPCG(seedHigh, seedLow))

    for i := range large[valueAt:] {
        large[valueAt + i] = byte(rng.Uint32())
    }

    rejected := zip.NewWriter(io.Discard)

    for _, list := range [][]byte{large, append(large, 0), []byte("bad list")} {
        if err := WriteZIPFile(rejected, "item", nil, list); err == nil {
            t.Errorf("accepted an invalid or unrepresentable list of %d bytes", len(list))
        }
    }

    if err := rejected.Close(); err != nil {
        t.Fatal(err)
    }
}
