package chrome

import (
    "image"
    "image/color"
    "math"
)

// ecsControl supersamples the silver rim, concave face and ink separately at
// the final size. A transparent margin keeps the full square available to clicks.
func ecsControl(kind string, size int, down bool) *image.NRGBA {
    const samples = 6

    im := image.NewNRGBA(image.Rect(0, 0, size, size))
    step := 24 / float64(size * samples)

    for y := range size {
        for x := range size {
            var total float64

            hits := 0

            for sy := range samples {
                for sx := range samples {
                    u := (float64(x * samples + sx) + 0.5) * step - 12
                    v := (float64(y * samples + sy) + 0.5) * step - 12

                    if value, ok := metalSample(kind, u, v, down); ok {
                        total += value

                        hits++
                    }
                }
            }

            if hits == 0 {
                continue
            }

            value := uint8(math.Round(total / float64(hits)))
            alpha := uint8((255 * hits + samples * samples / 2) / (samples * samples))

            im.SetNRGBA(x, y, color.NRGBA{value, value, uint8(min(int(value) + 3, 255)), alpha})
        }
    }

    return im
}

// metalSample works in a 24-unit square with the light above and to the left.
func metalSample(kind string, x, y float64, down bool) (float64, bool) {
    radius := math.Hypot(x, y)

    if radius > 10.35 {
        return 0, false
    }

    light := -(x * 0.55 + y * 0.83)

    if down {
        light = -light
    }

    switch {
        case radius > 9.55:
            return 87 + light * 3, true

        case radius > 8:
            return min(252, 181 + light * 8), true

        case radius > 7.45:
            return 145 - light * 7, true
    }

    shade := min(253, 224 + light * 3.8)

    if down {
        shade -= 24
        y -= 0.7
    }

    if ecsMark(kind, x, y) {
        return 27, true
    }

    return shade, true
}

// ecsMark describes the eComStation X, small and large boxes and restore pair.
func ecsMark(kind string, x, y float64) bool {
    box := func(x, y, width float64) bool {
        edge := max(math.Abs(x), math.Abs(y))

        return edge <= width && edge >= width - 1.55
    }

    switch kind {
        case "close":
            return math.Abs(math.Abs(x) - math.Abs(y)) < 1.35 && math.Abs(x) + math.Abs(y) < 7.4

        case "min":
            return box(x, y, 2.55)

        case "max":
            return box(x, y, 4.45)

        case "restore":
            if x < 2.1 && y > -2.1 {
                return box(x + 1.2, y - 1.2, 3.3)
            }

            return box(x - 1.2, y + 1.2, 3.3)
    }

    return false
}
