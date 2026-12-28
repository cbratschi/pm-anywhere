package pmfont

import (
    "bytes"
    "os"
    "path/filepath"
    "strings"
    "testing"

    "golang.org/x/image/font/gofont/gobold"
    "golang.org/x/image/font/gofont/goitalic"
    "golang.org/x/image/font/gofont/gomono"
    "golang.org/x/image/font/gofont/goregular"
)

// TestFontSelection checks that the host and Wasm payloads resolve the same
// family, named alternative, weight, slant, metrics and final raster.
func TestFontSelection(t *testing.T) {
    defer Install(nil)

    dir := t.TempDir()

    var opts Options

    for i, ttf := range [][]byte{goregular.TTF, gobold.TTF, goitalic.TTF, gomono.TTF} {
        path := filepath.Join(dir, string(rune('a' + i)) + ".ttf")

        if err := os.WriteFile(path, ttf, 0600); err != nil {
            t.Fatal(err)
        }

        opts.paths = append(opts.paths, path)
    }

    data, err := opts.Load()

    if err != nil {
        t.Fatal(err)
    }

    regular := Default.Metrics()
    bold := Caption.Metrics()
    italic := (Face{Italic: true}).Metrics()
    mono := (Face{Name: "go MONO"}).Metrics()

    if regular.Bold ||
        regular.Italic ||
        !bold.Bold ||
        !italic.Italic ||
        !mono.Fixed ||
        !strings.HasPrefix(regular.Source, "Go") {
        t.Fatalf("wrong faces %q %q %q %q", regular.Source, bold.Source, italic.Source, mono.Source)
    }

    if (Face{Name: "GO BOLD"}).Metrics() != bold || Default.Metrics() != regular {
        t.Fatal("named matching or cache reuse failed")
    }

    if (Face{Em: 24}).Metrics().Height() <= regular.Height() {
        t.Fatal("size change ignored")
    }

    if (Face{BoxWidth: 24}).Metrics().Width("Größer") <= regular.Width("Größer") {
        t.Fatal("horizontal box ignored")
    }

    var p Painter

    paint := func() []byte { return p.Draw(Caption, "Größer", 0x123456, 144, 400).Pix }
    pixels := paint()

    if err := Install(data[:len(data) - 1]); err == nil || Default.Metrics() != regular {
        t.Fatal("accepted partial selection")
    }

    if err := Install(data); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(pixels, paint()) || bytes.Equal(pixels, make([]byte, len(pixels))) {
        t.Fatal("outline rendering changed on transfer")
    }

    if err := Install(gomono.TTF); err != nil || !Default.Metrics().Fixed {
        t.Fatal("raw font", err)
    }

    if err := Install([]byte("garbage")); err == nil || !Default.Metrics().Fixed {
        t.Fatal("invalid data replaced current face")
    }
}
