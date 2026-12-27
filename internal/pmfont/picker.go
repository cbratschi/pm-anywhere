package pmfont

import (
    "slices"
    "strings"
    "sync"

    "golang.org/x/image/font/gofont/gobold"
    "golang.org/x/image/font/gofont/gobolditalic"
    "golang.org/x/image/font/gofont/goitalic"
    "golang.org/x/image/font/gofont/gomono"
    "golang.org/x/image/font/gofont/gomonobold"
    "golang.org/x/image/font/gofont/gomonobolditalic"
    "golang.org/x/image/font/gofont/gomonoitalic"
    "golang.org/x/image/font/gofont/goregular"
    "golang.org/x/image/font/gofont/gosmallcaps"
    "golang.org/x/image/font/gofont/gosmallcapsitalic"
    "golang.org/x/text/encoding/charmap"
)

// PickerFace describes a physical screen face. A system face keeps a private
// loader instead of holding an entire font collection open during the dialog.
type PickerFace struct {
    Family, Style       string
    Fixed, Bold, Italic bool
    Bitmap              bool // True for an OS/2 screen strike without a scalable outline.
    load                func() *userFace
}

// Face opens the selected face at the requested logical em size. A missing
// or changed system font cannot silently substitute a different family.
func (p PickerFace) Face(em int) (Face, bool) {
    if p.load == nil {
        return Face{}, false
    }

    face := p.load()

    if face == nil {
        return Face{}, false
    }

    return Face{
        Name:     p.Family,
        Em:       em,
        Mono:     p.Fixed,
        Bold:     p.Bold,
        Italic:   p.Italic,
        selected: face,
    }, true
}

// pickerFace exposes the actual family, weight and slant of a loaded font.
func pickerFace(face *userFace) PickerFace {
    entry := PickerFace{
        Family: face.family,
        Fixed:  face.fixedPitch,
        Style:  face.style,
        Bold:   face.bold,
        Italic: face.italic,
        Bitmap: face.screen != nil,
        load:   func() *userFace { return face },
    }

    if face.screen != nil {
        entry.Fixed = face.screen.Fixed
    }

    if entry.Style == "" {
        switch {
            case entry.Bold && entry.Italic:
                entry.Style = "Bold Italic"

            case entry.Bold:
                entry.Style = "Bold"

            case entry.Italic:
                entry.Style = "Italic"

            default:
                entry.Style = "Regular"
        }
    }

    return entry
}

// bundledPickerFaces parses the public fonts once, including the real italic
// and bold outlines. No personal font is embedded in the browser module.
var bundledPickerFaces = sync.OnceValue(func() []PickerFace {
    set := new(fontSet)

    for _, data := range [][]byte{
        normalTTF, boldTTF,
        goregular.TTF, goitalic.TTF, gobold.TTF, gobolditalic.TTF,
        gomono.TTF, gomonoitalic.TTF, gomonobold.TTF, gomonobolditalic.TTF,
        gosmallcaps.TTF, gosmallcapsitalic.TTF,
    } {
        if err := set.add(data); err != nil {
            panic(err)
        }
    }

    var faces []PickerFace

    for _, face := range set.faces {
        faces = append(faces, pickerFace(face))
    }

    return faces
})

// PickerFaces returns the current dialog catalog, preferring explicit session
// fonts over bundled and local system faces. Only family names representable
// in a guest FATTRS can be selected and passed back without truncation.
func PickerFaces() []PickerFace {
    const familyBytes = 32 // FATTRS.szFacename includes the CP850 terminator.

    var candidates []PickerFace

    if set := active.Load(); set != nil {
        for _, face := range set.faces {
            candidates = append(candidates, pickerFace(face))
        }

        if set.warp[0] != nil {
            //the two DPI strikes per weight share one family and style
            for _, metrics := range set.warp {
                candidates = append(candidates, pickerFace(&userFace{
                    family: "WarpSans",
                    full:   metrics.Source,
                    screen: metrics,
                    bold:   metrics.Bold,
                }))
            }
        }
    }

    candidates = append(candidates, bundledPickerFaces()...)
    candidates = append(candidates, systemPickerFaces()...)

    seen := make(map[string]bool)
    result := candidates[:0]

    for _, item := range candidates {
        name, err := charmap.CodePage850.NewEncoder().String(item.Family)
        key := strings.ToLower(item.Family + "\x00" + item.Style)

        if err != nil || name == "" || len(name) >= familyBytes || seen[key] {
            continue
        }

        seen[key] = true
        result = append(result, item)
    }

    slices.SortStableFunc(result, func(a, b PickerFace) int {
        return strings.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family))
    })

    return result
}
