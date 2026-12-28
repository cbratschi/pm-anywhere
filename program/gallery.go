package program

import (
    "encoding/binary"
    "fmt"
)

// BitmapArray packs standalone BMP files into one OS/2 BA chain. The offsets
// in both the array headers and the inner bitmap headers are file-relative.
// The original guest decides which image to display and how to navigate it.
func BitmapArray(files ...[]byte) ([]byte, error) {
    const arrayHeader = 14

    le := binary.LittleEndian

    if len(files) == 0 {
        return nil, fmt.Errorf("empty bitmap array")
    }

    total := 0

    for _, bmp := range files {
        if len(bmp) < 26 || string(bmp[:2]) != "BM" || len(bmp) > maxFile - total - arrayHeader {
            return nil, fmt.Errorf("invalid or oversized BMP in gallery")
        }

        total += arrayHeader + len(bmp)
    }

    data := make([]byte, total)
    offset := 0

    for i, bmp := range files {
        imageStart := offset + arrayHeader
        pixels := int(le.Uint32(bmp[10:]))
        header := int(le.Uint32(bmp[14:]))

        if header < 12 || 14 + header > pixels || pixels >= len(bmp) {
            return nil, fmt.Errorf("invalid BMP header")
        }

        next := imageStart + len(bmp)

        copy(data[offset:], "BA")
        le.PutUint32(data[offset + 2:], uint32(arrayHeader + 14 + header))

        if i + 1 < len(files) {
            le.PutUint32(data[offset + 6:], uint32(next))
        }

        copy(data[imageStart:], bmp)
        le.PutUint32(data[imageStart + 10:], uint32(imageStart + pixels))

        offset = next
    }

    return data, nil
}

// DemoGallery builds the two-image sample without writing to the host drive.
func DemoGallery(spiral, julia string) ([]byte, error) {
    first, err := ReadFile(spiral)

    if err != nil {
        return nil, err
    }

    second, err := ReadFile(julia)

    if err != nil {
        return nil, err
    }

    return BitmapArray(first, second)
}
