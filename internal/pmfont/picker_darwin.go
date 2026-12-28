package pmfont

import (
    "io"
    "os"
    "path/filepath"
    "strings"
    "sync"
    "weak"

    "golang.org/x/image/font/sfnt"
    "golang.org/x/image/math/fixed"
)

// systemPickerFaces indexes only macOS system collections on the first
// WinFontDlg request. Exclude private user folders, links and hidden fonts.
// Neither the list nor any font data is sent to a browser or guest process.
var systemPickerFaces = sync.OnceValue(func() []PickerFace {
    var result []PickerFace

    for _, dir := range []string{"/System/Library/Fonts", "/System/Library/Fonts/Supplemental"} {
        entries, err := os.ReadDir(dir)

        if err != nil {
            continue
        }

        for _, entry := range entries {
            if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") {
                continue
            }

            switch strings.ToLower(filepath.Ext(entry.Name())) {
                case ".ttf", ".otf", ".ttc", ".otc":
                    result = append(result, indexSystemFont(filepath.Join(dir, entry.Name()))...)
            }
        }
    }

    return result
})

// indexSystemFont inspects a file through a short-lived reader. Skip symbol
// fonts and unsupported outline formats that cannot render the PM sample.
func indexSystemFont(path string) []PickerFace {
    file, err := os.Open(path)

    if err != nil {
        return nil
    }

    defer file.Close()

    info, err := file.Stat()

    if err != nil || !info.Mode().IsRegular() || info.Size() > MaxFontBytes {
        return nil
    }

    collection, err := sfnt.ParseCollectionReaderAt(file)

    if err != nil {
        return nil
    }

    var result []PickerFace
    var buf sfnt.Buffer

    for index := range collection.NumFonts() {
        font, err := collection.Font(index)

        if err != nil {
            continue
        }

        face, err := outlineIdentity(font, &buf)

        if err != nil || strings.HasPrefix(face.family, ".") || !supportsSample(font, &buf) {
            continue
        }

        item := pickerFace(face)
        item.load = systemLoader(path, index, face.full)

        result = append(result, item)
    }

    return result
}

// supportsSample checks representative Latin glyphs and digits in the same
// outline engine used for preview and subsequent GPI text.
func supportsSample(font *sfnt.Font, buf *sfnt.Buffer) bool {
    for _, letter := range "Aa0" {
        glyph, err := font.GlyphIndex(buf, letter)

        if err != nil || glyph == missingGlyph {
            return false
        }

        path, err := font.LoadGlyph(buf, glyph, fixed.I(Default.Size()), nil)

        if err != nil || len(path) == 0 {
            return false
        }
    }

    return true
}

// systemLoader shares a selected outline with subsequent dialogs and GPI
// matches while it is in use. A preview alone must not pin an entire system
// collection for the lifetime of the catalog.
func systemLoader(path string, index int, full string) func() *userFace {
    var mu sync.Mutex
    var cached weak.Pointer[userFace]

    return func() *userFace {
        mu.Lock()

        defer mu.Unlock()

        if face := cached.Value(); face != nil {
            return face
        }

        face := loadSystemFont(path, index, full)
        cached = weak.Make(face)

        return face
    }
}

// loadSystemFont opens a selected catalog entry by its recorded location.
// The guest supplies neither the path nor an index into an arbitrary file.
func loadSystemFont(path string, index int, full string) *userFace {
    file, err := os.Open(path)

    if err != nil {
        return nil
    }

    defer file.Close()

    data, err := io.ReadAll(io.LimitReader(file, MaxFontBytes + 1))

    if err != nil || len(data) > MaxFontBytes {
        return nil
    }

    collection, err := sfnt.ParseCollection(data)

    if err != nil {
        return nil
    }

    font, err := collection.Font(index)

    if err != nil {
        return nil
    }

    face, err := outlineIdentity(font, new(sfnt.Buffer))

    if err != nil || face.full != full {
        return nil
    }

    return face
}
