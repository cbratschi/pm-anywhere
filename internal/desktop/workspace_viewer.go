package desktop

import (
    "bytes"
    "encoding/hex"
    "fmt"
    "image"
    _ "image/gif"
    _ "image/jpeg"
    _ "image/png"
    "strings"
    "unicode/utf8"

    _ "golang.org/x/image/bmp"
    "golang.org/x/image/draw"
    "golang.org/x/text/encoding/charmap"
)

// ViewWorkspaceFile displays an explicitly selected virtual file without
// executing it or resolving its name to a host path. Large previews are
// bounded independently of the export, which retains the complete bytes.
func ViewWorkspaceFile(name string, data []byte, theme string) error {
    const (
        previewBytes   = 64 << 10
        maxImagePixels = 4 * 1000 * 1000
        previewWidth   = 620
        previewHeight  = 420
    )

    mode, contents, artwork := "Hexadecimal", "", ""

    if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil &&
        config.Width > 0 && config.Height > 0 && config.Width <= maxImagePixels / config.Height {
        if source, _, err := image.Decode(bytes.NewReader(data)); err == nil {
            w, h := fitDisplay(source.Bounds().Dx(), source.Bounds().Dy(), previewWidth, previewHeight)
            preview := image.NewRGBA(image.Rect(0, 0, w, h))

            draw.ApproxBiLinear.Scale(preview, preview.Bounds(), source, source.Bounds(), draw.Src, nil)

            artwork = photo(preview)
            mode = "Image preview"
        }
    }

    if artwork == "" {
        limited := data[:min(len(data), previewBytes)]
        printable := true

        for _, b := range limited {
            if b < ' ' && b != '\t' && b != '\r' && b != '\n' && b != '\f' {
                printable = false

                break
            }
        }

        if printable {
            mode = "Text preview"

            if utf8.Valid(limited) {
                contents = string(limited)
            } else {
                contents, _ = charmap.CodePage850.NewDecoder().String(string(limited))
            }

            contents = strings.ReplaceAll(contents, "\r\n", "\n")
        } else {
            contents = hex.Dump(limited)
        }

        if len(limited) < len(data) {
            contents += "\n\n[Preview limited; export provides the complete file.]"
        }
    }

    art := installWorkspaceArtwork(theme, []string{"Close"})

    defer art.close()

    _, err := art.dialog(
        theme,
        ".filePreview",
        "::previewChoice",
        "workspaceFileViewer",
        theme,
        name,
        fmt.Sprintf("%d bytes", len(data)),
        mode,
        contents,
        artwork,
    )

    return err
}
