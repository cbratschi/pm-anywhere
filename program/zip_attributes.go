package program

import (
    "archive/zip"
    "bytes"
    "compress/flate"
    "encoding/binary"
    "fmt"
    "hash/crc32"
    "io"
    "math"
    "unicode/utf8"
)

// zipAttributeID identifies the Info-ZIP OS/2 extended attribute block.
// The central directory holds only the decoded size. The local copy adds
// a compression method, a CRC of the full FEA2LIST and the encoded list.
const (
    zipAttributeID      = 0x0009
    zipAttributeLimit   = 64 * 1024 // OS/2 limits a complete FEA2LIST to 64 KiB.
    zipListHeaderBytes  = 4         // ULONG cbList includes its own size.
    zipFieldLengthAt    = 2         // The extra field size follows the USHORT tag.
    zipFieldHeaderBytes = 4         // Tag and payload length, both little-endian.
    zipAttributeSize    = 4         // BSize occupies the first four payload bytes.
    zipAttributeCRCAt   = 6         // BSize followed by a USHORT method.
    zipAttributeDataAt  = 10        // The encoded list follows the ULONG CRC.
)

// WriteZIPFile adds one member and its optional full OS/2 FEA2LIST. The caller
// validates individual attributes and closes the archive. Invalid list sizes,
// unrepresentable extra fields and compression or write failures return errors.
func WriteZIPFile(archive *zip.Writer, name string, data, attributes []byte) error {
    if len(attributes) == 0 {
        member, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})

        if err != nil {
            return err
        }

        _, err = member.Write(data)

        return err
    }

    if !validZIPListSize(attributes) {
        return fmt.Errorf("invalid OS/2 FEA2LIST size")
    }

    method, encoded, err := encodeZIPBlock(attributes)

    if err != nil {
        return err
    }

    length := zipAttributeDataAt + len(encoded)

    if zipFieldHeaderBytes + length > math.MaxUint16 {
        return fmt.Errorf("OS/2 attributes exceed the ZIP extra field limit")
    }

    le := binary.LittleEndian
    extra := le.AppendUint16(nil, zipAttributeID)
    extra = le.AppendUint16(extra, uint16(length))
    extra = le.AppendUint32(extra, uint32(len(attributes)))
    extra = le.AppendUint16(extra, method)
    extra = le.AppendUint32(extra, crc32.ChecksumIEEE(attributes))
    extra = append(extra, encoded...)

    //keep ordinary file data uncompressed on the browser UI thread
    const (
        os2HPFS    = 6 << 8 // APPNOTE host system in the upper byte of version made by.
        zipVersion = 20     // ZIP 2.0 supports Deflate and Store.
        utf8Flag   = 0x0800 // General purpose bit 11 marks UTF-8 names.
    )

    header := &zip.FileHeader{
        Name:               name,
        Method:             zip.Store,
        ReaderVersion:      zipVersion,
        CreatorVersion:     os2HPFS | zipVersion,
        CRC32:              crc32.ChecksumIEEE(data),
        CompressedSize64:   uint64(len(data)),
        UncompressedSize64: uint64(len(data)),
        Extra:              extra,
    }

    if utf8.ValidString(name) && utf8.RuneCountInString(name) != len(name) {
        header.Flags |= utf8Flag
    }

    member, err := archive.CreateRaw(header)

    if err != nil {
        return err
    }

    if _, err := member.Write(data); err != nil {
        return err
    }

    //CreateRaw wrote the local bytes and retained the header for Writer.Close
    central := le.AppendUint16(nil, zipAttributeID)
    central = le.AppendUint16(central, zipAttributeSize)
    header.Extra = le.AppendUint32(central, uint32(len(attributes)))

    return nil
}

// encodeZIPBlock returns raw Deflate only when it saves space. Store preserves
// small lists and empty files without adding compression overhead.
func encodeZIPBlock(data []byte) (uint16, []byte, error) {
    var buffer bytes.Buffer

    writer, err := flate.NewWriter(&buffer, flate.DefaultCompression)

    if err != nil {
        return zip.Store, nil, err
    }

    if _, err := writer.Write(data); err != nil {
        return zip.Store, nil, err
    }

    if err := writer.Close(); err != nil {
        return zip.Store, nil, err
    }

    if buffer.Len() < len(data) {
        return zip.Deflate, buffer.Bytes(), nil
    }

    return zip.Store, data, nil
}

// validZIPListSize checks the outer FEA2LIST byte count before any nested
// attribute parsing. The runtime validates the individual FEA2 records.
func validZIPListSize(list []byte) bool {
    return len(list) >= zipListHeaderBytes && len(list) <= zipAttributeLimit &&
        binary.LittleEndian.Uint32(list) == uint32(len(list))
}

// readZIPAttributes returns an independent copy of the member's FEA2LIST,
// or nil when absent. Reject inconsistent headers and corrupt compressed data.
func readZIPAttributes(archive []byte, file *zip.File) ([]byte, error) {
    extra, err := localZIPExtra(archive, file)

    if err != nil {
        return nil, err
    }

    local, err := zipAttributeField(extra)

    if err != nil {
        return nil, err
    }

    central, err := zipAttributeField(file.Extra)

    if err != nil {
        return nil, err
    }

    if local == nil && central == nil {
        return nil, nil
    }

    if len(local) < zipAttributeDataAt || central != nil && !bytes.Equal(central, local[:zipAttributeSize]) {
        return nil, zip.ErrFormat
    }

    le := binary.LittleEndian
    size := le.Uint32(local)

    if size < zipListHeaderBytes || size > zipAttributeLimit {
        return nil, zip.ErrFormat
    }

    encoded := local[zipAttributeDataAt:]

    var list []byte

    switch le.Uint16(local[zipAttributeSize:]) {
        case zip.Store:
            list = bytes.Clone(encoded)

        case zip.Deflate:
            source := bytes.NewReader(encoded)
            reader := flate.NewReader(source)

            defer reader.Close()

            //one extra byte distinguishes an exact end from expansion past BSize
            list, err = io.ReadAll(io.LimitReader(reader, int64(size) + 1))

            if err != nil {
                return nil, err
            }

            if source.Len() != 0 {
                return nil, zip.ErrFormat
            }

        default:
            return nil, zip.ErrAlgorithm
    }

    if len(list) != int(size) || !validZIPListSize(list) {
        return nil, zip.ErrFormat
    }

    if crc32.ChecksumIEEE(list) != le.Uint32(local[zipAttributeCRCAt:]) {
        return nil, zip.ErrChecksum
    }

    return list, nil
}

// zipAttributeField extracts the unique OS/2 payload from a sequence of ZIP
// extra fields. Return nil for absence and reject truncated or duplicate tags.
func zipAttributeField(extra []byte) ([]byte, error) {
    le := binary.LittleEndian

    var found []byte

    for len(extra) != 0 {
        if len(extra) < zipFieldHeaderBytes {
            return nil, zip.ErrFormat
        }

        tag := le.Uint16(extra)
        length := int(le.Uint16(extra[zipFieldLengthAt:]))
        extra = extra[zipFieldHeaderBytes:]

        if length > len(extra) {
            return nil, zip.ErrFormat
        }

        if tag == zipAttributeID {
            if found != nil {
                return nil, zip.ErrFormat
            }

            found = extra[:length]
        }

        extra = extra[length:]
    }

    return found, nil
}

// localZIPExtra finds the local header ending at the member's DataOffset.
// Go exposes only the central extra field. Bound the search by the ZIP
// extra length and reject ambiguous signatures inside filenames or data.
func localZIPExtra(archive []byte, file *zip.File) ([]byte, error) {
    const (
        signature   = "PK\x03\x04" // APPNOTE local file header.
        nameSizeAt  = 26           // USHORT filename length.
        extraSizeAt = 28           // USHORT total extra length.
        headerBytes = 30           // Fixed size before the filename.
    )

    offset, err := file.DataOffset()

    if err != nil {
        return nil, err
    }

    //validate the offset before narrowing to a 32-bit WebAssembly index
    if len(file.Name) > math.MaxUint16 || offset < int64(headerBytes + len(file.Name)) ||
        offset > int64(len(archive)) {
        return nil, zip.ErrFormat
    }

    end := int(offset)
    latest := end - headerBytes - len(file.Name)
    first := max(0, latest - math.MaxUint16)
    candidates := archive[first : latest + len(signature)]
    le := binary.LittleEndian

    var found []byte

    for {
        index := bytes.LastIndex(candidates, []byte(signature))

        if index < 0 {
            break
        }

        candidates = candidates[:index]
        header := archive[first + index : end]
        nameEnd := headerBytes + len(file.Name)

        if int(le.Uint16(header[nameSizeAt:])) != len(file.Name) ||
            int(le.Uint16(header[extraSizeAt:])) != len(header) - nameEnd ||
            string(header[headerBytes:nameEnd]) != file.Name {
            continue
        }

        if found != nil {
            return nil, zip.ErrFormat
        }

        found = header[nameEnd:]
    }

    if found == nil {
        return nil, zip.ErrFormat
    }

    return found, nil
}
