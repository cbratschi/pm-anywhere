package pm

import (
    "bytes"
    "image"
    "image/color"
    "testing"

    "golang.org/x/image/bmp"

    "pmanywhere/program"
)

// paletteBMP builds a 256-color BMP with a different index in each column.
// PMView enables palette editing only for images with an indexed color table.
func paletteBMP(t *testing.T) []byte {
    t.Helper()

    colors := make(color.Palette, 256)

    for i := range colors {
        colors[i] = color.RGBA{
            R: uint8((i >> 5) * 255 / 7),
            G: uint8((i >> 2 & 7) * 255 / 7),
            B: uint8((i & 3) * 85),
            A: 255,
        }
    }

    picture := image.NewPaletted(image.Rect(0, 0, 256, 256), colors)

    for i := range picture.Pix {
        picture.Pix[i] = byte(i)
    }

    var buffer bytes.Buffer

    if err := bmp.Encode(&buffer, picture); err != nil {
        t.Fatal(err)
    }

    return buffer.Bytes()
}

// TestPMViewPaletteDrag verifies continuous SLN_SLIDERTRACK updates and the
// final palette change in the guest's image after pressing OK.
func TestPMViewPaletteDrag(t *testing.T) {
    m := loadTest(t, program.PMViewInstaller, "", "C:\\PAL.BMP")

    if _, err := m.Drive.Put("PAL.BMP", paletteBMP(t)); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Drawing == nil || packedRGB(m.Drawing.Image.At(0, 0)) != 0 {
        t.Fatal("expected an indexed image with a black first column")
    }

    if err := m.Command(1088); err != nil {
        t.Fatal(err)
    }

    var red dialogItem

    for _, item := range m.dialogItems {
        if item.Class == 38 && item.ID == 267 {
            red = item

            break
        }
    }

    if red.Handle == 0 || len(m.marks[red.Handle]) == 0 {
        t.Fatal("missing owner-drawn color slider")
    }

    layout := m.layoutSlider(red)
    x := red.X + red.W / 2
    bottom := m.Canvas().Height - 1 - red.Y

    m.PressButton(x, bottom - layout.low)

    if moved, err := m.TrackControl(x, bottom - layout.position(122)); err != nil || !moved {
        t.Fatalf("initial drag returned %v, %v", moved, err)
    }

    requireDialogLabel(t, m, "HTML color: 7A0000")

    //continue tracking outside the slider until the button is released
    if moved, err := m.TrackControl(x, bottom - red.H - 5); err != nil || !moved {
        t.Fatalf("drag beyond the top returned %v, %v", moved, err)
    }

    requireDialogLabel(t, m, "HTML color: FF0000")

    if err := m.Click(x, bottom - red.H - 5); err != nil {
        t.Fatal(err)
    }

    clickPMViewLabel(t, m, "OK")

    if m.Modal() || m.sliderDrag != 0 || m.Drawing == nil {
        t.Fatal("owner did not resume after editing the palette")
    }

    if got := packedRGB(m.Drawing.Image.At(0, 0)); got != 0xff0000 {
        t.Fatalf("edited palette entry is %#06x", got)
    }

    if got := packedRGB(m.Drawing.Image.At(1, 0)); got != 0x55 {
        t.Fatalf("unrelated palette entry changed to %#06x", got)
    }
}
