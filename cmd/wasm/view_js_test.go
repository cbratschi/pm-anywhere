package main

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "syscall/js"
    "testing"

    pm "pmanywhere/runtime"
)

// TestPackedPixels checks that full-width crops expose only their visible
// rows and can be uploaded without allocating a second Go image.
func TestPackedPixels(t *testing.T) {
    bounds := image.Rect(5, 2, 8, 6)
    crop := image.Rect(5, 3, 8, 5)
    rgba := image.NewRGBA(bounds)
    nrgba := image.NewNRGBA(bounds)

    draw.Draw(rgba, bounds, image.White, image.Point{}, draw.Src)
    nrgba.SetNRGBA(5, 3, color.NRGBA{R: 7, G: 35, B: 22, A: 0})

    packed := rgba.SubImage(crop).(*image.RGBA)
    straight := nrgba.SubImage(crop).(*image.NRGBA)

    opaquePixels := straightPixels(packed, true)
    alphaPixels := straightPixels(straight, false)

    if len(opaquePixels) != 24 || len(alphaPixels) != 24 ||
        cap(opaquePixels) != 24 || cap(alphaPixels) != 24 {
        t.Fatalf(
            "unexpected crop sizes %d/%d and %d/%d",
            len(opaquePixels),
            cap(opaquePixels),
            len(alphaPixels),
            cap(alphaPixels),
        )
    }

    if &opaquePixels[0] != &packed.Pix[0] || &alphaPixels[0] != &straight.Pix[0] {
        t.Fatal("packed upload copied the source")
    }

    if !bytes.Equal(alphaPixels[:4], []byte{7, 35, 22, 0}) {
        t.Fatalf("transparent source pixel changed to %v", alphaPixels[:4])
    }
}

// TestConvertedPixels compares padded rows, premultiplied alpha and other
// color models with the standard library's straight-alpha conversion.
func TestConvertedPixels(t *testing.T) {
    bounds := image.Rect(2, 3, 6, 6)
    crop := image.Rect(3, 4, 5, 6)
    rgba := image.NewRGBA(bounds)
    nrgba := image.NewNRGBA(bounds)
    gray := image.NewGray(bounds)

    draw.Draw(rgba, bounds, image.White, image.Point{}, draw.Src)
    rgba.SetRGBA(4, 5, color.RGBA{R: 37, A: 255})
    draw.Draw(nrgba, bounds, image.Black, image.Point{}, draw.Src)
    nrgba.SetNRGBA(4, 5, color.NRGBA{B: 45, A: 83})
    gray.SetGray(2, 3, color.Gray{Y: 51})

    alpha := image.NewRGBA(bounds)

    draw.Draw(alpha, bounds, rgba, bounds.Min, draw.Src)
    alpha.SetRGBA(5, 5, color.RGBA{G: 64, A: 128})

    for _, src := range []image.Image{rgba.SubImage(crop), nrgba.SubImage(crop), alpha, gray} {
        want := image.NewNRGBA(image.Rectangle{Max: src.Bounds().Size()})

        draw.Draw(want, want.Bounds(), src, src.Bounds().Min, draw.Src)

        got := straightPixels(src, false)

        if !bytes.Equal(got, want.Pix) {
            t.Fatalf("%T at %v produced %v, want %v", src, src.Bounds(), got, want.Pix)
        }
    }
}

// TestBrowserUpload verifies that the browser keeps its own copy after
// the guest replaces a frame and that the dimensions exclude hidden rows.
func TestBrowserUpload(t *testing.T) {
    frame := image.NewRGBA(image.Rect(3, 4, 5, 7))

    draw.Draw(frame, frame.Bounds(), image.White, image.Point{}, draw.Src)

    uploaded := pixels(frame.SubImage(image.Rect(3, 4, 5, 5)))

    clear(frame.Pix)

    if uploaded["width"] != 2 || uploaded["height"] != 1 {
        t.Fatalf("unexpected dimensions %v × %v", uploaded["width"], uploaded["height"])
    }

    data := uploaded["data"].(js.Value)
    got := make([]byte, data.Length())

    js.CopyBytesToGo(got, data)

    if !bytes.Equal(got, bytes.Repeat([]byte{255}, 8)) {
        t.Fatalf("browser retained %v, want two opaque white pixels", got)
    }
}

// TestMenuSnapshot checks reuse during video updates, in-place changes,
// reparenting and removal without altering an older browser snapshot.
func TestMenuSnapshot(t *testing.T) {
    const (
        parent = 10 // Synthetic menu resource with a single default action.
        action = 11
        empty  = 0
    )

    old := guest
    guest = &pm.Machine{Presentation: &pm.Presentation{}}

    defer func() {
        guest = old
    }()

    var snapshot menuSnapshot

    items := []pm.Menu{{
        ID:       parent,
        Label:    "~File",
        Children: []pm.Menu{{ID: action, Label: "~Open"}},
    }}

    original := snapshot.export(items)

    if !snapshot.export(items).Equal(original) {
        t.Fatal("an unchanged frame recreated the menu")
    }

    items[0].Children[0].Label = "~Close"

    changed := snapshot.export(items)

    if changed.Equal(original) ||
        original.Index(0).Get("children").Index(0).Get("label").String() != "~Open" ||
        changed.Index(0).Get("children").Index(0).Get("label").String() != "~Close" {
        t.Fatal("a nested caption change altered the wrong snapshot")
    }

    items[0].DefaultID = action

    if got := snapshot.export(items).Index(0).Get("defaultID").Int(); got != action {
        t.Fatal("a new default action was ignored")
    }

    items = append(items, items[0].Children...)
    items[0].Children = nil

    if snapshot.export(items).Length() != len(items) || snapshot.export(nil).Length() != empty {
        t.Fatal("the number of top-level menus did not follow the guest")
    }
}

// TestControlClips verifies that an empty clip remains an explicit array
// in JavaScript. An absent property would expose a covered capture target.
func TestControlClips(t *testing.T) {
    const (
        width     = 37 // Logical PM pels of one button with a central obstruction.
        height    = 25
        leftEnd   = 9
        rightAt   = 21
        edgeCount = 4 // Left, top, right and bottom in host order.
    )

    empty := js.ValueOf(controlClips([]image.Rectangle{}))
    array := js.Global().Get("Array")

    if !array.Call("isArray", empty).Bool() || empty.Length() != 0 {
        t.Fatal("covered toolbar button lost its explicit empty clip")
    }

    source := []image.Rectangle{
        image.Rect(0, 0, leftEnd, height),
        image.Rect(rightAt, 0, width, height),
    }
    clips := js.ValueOf(controlClips(source))

    if clips.Length() != len(source) {
        t.Fatal("disjoint parts were combined")
    }

    for i, part := range source {
        item := clips.Index(i)
        edges := [edgeCount]int{part.Min.X, part.Min.Y, part.Max.X, part.Max.Y}

        if item.Length() != edgeCount {
            t.Fatal("invalid number of edges", item.Length())
        }

        for j, edge := range edges {
            if item.Index(j).Int() != edge {
                t.Fatal("changed clipping edge", i, j, edge)
            }
        }
    }
}
