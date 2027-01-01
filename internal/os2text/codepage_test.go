package os2text

import (
    "testing"

    "golang.org/x/text/encoding/charmap"
)

// TestEuroTable compares every guest byte against the pre-FixPak table.
// Only the code assigned to the Euro changed in the multilingual page.
func TestEuroTable(t *testing.T) {
    const (
        pageSize = 256  // Single-byte encoding.
        euro     = 0xd5 // Euro in OS/2 CP850 after Warp 4 FixPak 6.
    )

    for index := range pageSize {
        code := byte(index)
        want := charmap.CodePage850.DecodeByte(code)

        if code == euro {
            want = '€'
        }

        got := Page850.DecodeByte(code)
        encoded, ok := Page850.EncodeRune(want)

        if got != want || !ok || encoded != code {
            t.Fatalf("CP850 %02x decoded to %U, encoding %U returned %02x (%t)", code, got, want, encoded, ok)
        }
    }

    if _, ok := Page850.EncodeRune('ı'); ok {
        t.Fatal("dotless i would overwrite a Euro sign")
    }
}
