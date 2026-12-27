package pm

import (
    "image"
    "math"
)

// affine stores the six variable coefficients of an OS/2 row-vector MATRIXLF.
// The implicit last column is (0, 0, 1). Translation is in whole page units.
type affine struct {
    xx, xy, yx, yy float64
    dx, dy         float64
}

// identityTransform leaves coordinates unchanged.
var identityTransform = affine{xx: 1, yy: 1}

// then composes two transforms in application order.
func (a affine) then(b affine) affine {
    return affine{
        xx: a.xx * b.xx + a.xy * b.yx,
        xy: a.xx * b.xy + a.xy * b.yy,
        yx: a.yx * b.xx + a.yy * b.yx,
        yy: a.yx * b.xy + a.yy * b.yy,
        dx: a.dx * b.xx + a.dy * b.yx + b.dx,
        dy: a.dx * b.xy + a.dy * b.yy + b.dy,
    }
}

// inverse returns the inverse transform or false for a collapsed axis.
func (a affine) inverse() (affine, bool) {
    det := a.xx * a.yy - a.xy * a.yx

    if det == 0 {
        return affine{}, false
    }

    return affine{
        xx: a.yy / det,
        xy: -a.xy / det,
        yx: -a.yx / det,
        yy: a.xx / det,
        dx: (a.dy * a.yx - a.dx * a.yy) / det,
        dy: (a.dx * a.xy - a.dy * a.xx) / det,
    }, true
}

// apply rounds once at the end of the conversion and rejects LONG overflow.
func (a affine) apply(p pair) (pair, bool) {
    x, y := float64(p[0]), float64(p[1])
    u := math.Round(x * a.xx + y * a.yx + a.dx)
    v := math.Round(x * a.xy + y * a.yy + a.dy)

    if u < math.MinInt32 || u > math.MaxInt32 || v < math.MinInt32 || v > math.MaxInt32 {
        return pair{}, false
    }

    return pair{int(u), int(v)}, true
}

// combineTransform implements TRANSFORM_REPLACE, TRANSFORM_ADD and TRANSFORM_PREEMPT.
func combineTransform(current, next affine, option int) (affine, bool) {
    switch option {
        case 0:
            return next, true

        case 1:
            return current.then(next), true

        case 2:
            return next.then(current), true
    }

    return affine{}, false
}

// fixedValue decodes a signed 16.16 FIXED without sign-extending a guest pointer.
func fixedValue(word int) float64 {
    return float64(int32(word)) / 65536
}

// readMatrix fills omitted trailing elements with identity coefficients.
func (m *Machine) readMatrix(addr, count int) (affine, bool) {
    if count < 0 || count > 9 || count > 0 && addr == 0 {
        return affine{}, false
    }

    v := [9]int{1 << 16, 0, 0, 0, 1 << 16, 0, 0, 0, 1}
    data := m.read(addr, count * 4)

    for i := range count {
        v[i] = int(int32(le.Uint32(data[i * 4:])))
    }

    if v[2] != 0 || v[5] != 0 || v[8] != 1 {
        return affine{}, false
    }

    return affine{
        xx: fixedValue(v[0]),
        xy: fixedValue(v[1]),
        yx: fixedValue(v[3]),
        yy: fixedValue(v[4]),
        dx: float64(v[6]),
        dy: float64(v[7]),
    }, true
}

// matrixWords checks the guest precision before writing any matrix elements.
func (a affine) matrixWords() ([9]int, bool) {
    v := [9]float64{a.xx * 65536, a.xy * 65536, 0, a.yx * 65536, a.yy * 65536, 0, a.dx, a.dy, 1}

    var words [9]int

    for i, value := range v {
        n := math.Round(value)

        if n < math.MinInt32 || n > math.MaxInt32 {
            return [9]int{}, false
        }

        words[i] = int(n)
    }

    return words, true
}

// buildTransform modifies the caller's matrix without installing it on a PS.
// Scaling and rotation leave the supplied center fixed.
func (m *Machine) buildTransform(api string, p params) int {
    if p[1] == 0 || p[2] > 2 {
        return 0
    }

    current := identityTransform

    if p[2] != 0 {
        prior, ok := m.readMatrix(p[1], 9)

        if !ok {
            return 0
        }

        current = prior
    }

    next := identityTransform

    switch api {
        case "GpiTranslate":
            if p[3] == 0 {
                return 0
            }

            move := m.gpiPoint(p[3])
            next.dx, next.dy = float64(move[0]), float64(move[1])

        case "GpiScale":
            if p[3] == 0 {
                return 0
            }

            next.xx, next.yy = fixedValue(m.word(p[3])), fixedValue(m.word(p[3] + 4))

        case "GpiRotate":
            sin, cos := math.Sincos(fixedValue(p[3]) * math.Pi / 180)
            next.xx, next.xy, next.yx, next.yy = cos, sin, -sin, cos
    }

    if api != "GpiTranslate" && p[4] != 0 {
        center := m.gpiPoint(p[4])
        x, y := float64(center[0]), float64(center[1])
        next.dx, next.dy = x - x * next.xx - y * next.yx, y - x * next.xy - y * next.yy
    }

    result, ok := combineTransform(current, next, p[2])

    if !ok {
        return 0
    }

    words, valid := result.matrixWords()

    if !valid {
        return 0
    }

    m.words(p[1], words[:]...)

    return 1
}

// matrixEntries counts fixed-point words in the guest MATRIXLF. The
// composition mode chooses replacement, pre- or post-multiplication.
const (
    matrixEntries = 9
    matrixReplace = 0 // TRANSFORM_REPLACE
    matrixPreempt = 2 // TRANSFORM_PREEMPT
)

// transformInput reads the existing matrix only for composition requests.
// The caller's output pointer must be valid even when replacing a matrix.
func (m *Machine) transformInput(out, mode int) (affine, bool) {
    if out == nullPointer || mode > matrixPreempt {
        return affine{}, false
    }

    if mode == matrixReplace {
        return identityTransform, true
    }

    return m.readMatrix(out, matrixEntries)
}

// gpiTranslate composes an integer displacement into the caller's matrix.
func (m *Machine) gpiTranslate(p params) int {
    current, ok := m.transformInput(p[1], p[2])

    if !ok {
        return pmFalse
    }

    next := identityTransform

    if p[3] == nullPointer {
        return pmFalse
    }

    move := m.gpiPoint(p[3])
    next.dx, next.dy = float64(move[0]), float64(move[1])

    return m.writeTransform(current, next, p[1], p[2], nullPointer)
}

// gpiScale scales the caller's matrix around an optional fixed center.
func (m *Machine) gpiScale(p params) int {
    current, ok := m.transformInput(p[1], p[2])

    if !ok {
        return pmFalse
    }

    next := identityTransform

    if p[3] == nullPointer {
        return pmFalse
    }

    next.xx, next.yy = fixedValue(m.word(p[3])), fixedValue(m.word(p[3] + dwordBytes))

    return m.writeTransform(current, next, p[1], p[2], p[4])
}

// gpiRotate rotates the caller's matrix by a fixed-point angle in degrees.
func (m *Machine) gpiRotate(p params) int {
    current, ok := m.transformInput(p[1], p[2])

    if !ok {
        return pmFalse
    }

    next := identityTransform

    sin, cos := math.Sincos(fixedValue(p[3]) * radiansPerDegree)
    next.xx, next.xy, next.yx, next.yy = cos, sin, -sin, cos

    return m.writeTransform(current, next, p[1], p[2], p[4])
}

// writeTransform combines and validates a caller's matrix without installing it on a
// presentation space. A nonnull center remains fixed.
func (m *Machine) writeTransform(current, next affine, out, mode, centerAddr int) int {
    if centerAddr != nullPointer {
        center := m.gpiPoint(centerAddr)
        x, y := float64(center[0]), float64(center[1])
        next.dx, next.dy = x - x * next.xx - y * next.yx, y - x * next.xy - y * next.yy
    }

    result, ok := combineTransform(current, next, mode)

    if !ok {
        return pmFalse
    }

    words, valid := result.matrixWords()

    if !valid {
        return pmFalse
    }

    m.words(out, words[:]...)

    return pmTrue
}

// modelTransform reads or changes the world-to-model mapping of a PS.
func (m *Machine) modelTransform(set bool, p params) int {
    s := m.space(p[0])

    if !set {
        if p[1] < 1 || p[1] > 9 || p[2] == 0 {
            return 0
        }

        words, ok := s.model.matrixWords()

        if !ok {
            return 0
        }

        m.words(p[2], words[:p[1]]...)

        return 1
    }

    value, ok := m.readMatrix(p[2], p[1])

    if !ok {
        return 0
    }

    result, valid := combineTransform(s.model, value, p[3])

    if !valid {
        return 0
    }

    words, fits := result.matrixWords()

    if !fits {
        return 0
    }

    //retain only the precision representable in a guest MATRIXLF
    s.model = affine{
        xx: fixedValue(words[0]),
        xy: fixedValue(words[1]),
        yx: fixedValue(words[3]),
        yy: fixedValue(words[4]),
        dx: float64(words[6]),
        dy: float64(words[7]),
    }

    return 1
}

// deviceTransform maps presentation page units into the device viewport.
func (s *graphicsSpace) deviceTransform() affine {
    if s.view.Empty() || s.size[0] == 0 || s.size[1] == 0 {
        return identityTransform
    }

    return affine{
        xx: float64(s.view.Dx()) / float64(s.size[0]),
        yy: float64(s.view.Dy()) / float64(s.size[1]),
        dx: float64(s.view.Min.X),
        dy: float64(s.view.Min.Y),
    }
}

// coordinateTransform composes only the steps between the two requested
// coordinate spaces. An unrelated singular world matrix must not block a
// conversion from device to page coordinates.
func (s *graphicsSpace) coordinateTransform(from, to int) (affine, bool) {
    if from < 1 || from > 5 || to < 1 || to > 5 {
        return affine{}, false
    }

    a := identityTransform

    if min(from, to) == 1 && from != to {
        a = s.model
    }

    if max(from, to) == 5 && from != to {
        a = a.then(s.deviceTransform())
    }

    if from > to {
        return a.inverse()
    }

    return a, true
}

// convertPoints converts a guest POINTL array in place, leaving it unchanged
// if an inverse does not exist or a point falls outside the LONG range.
func (m *Machine) convertPoints(p params) int {
    if p[3] < 0 || p[3] > 65536 || p[3] != 0 && p[4] == 0 {
        return 0
    }

    transform, ok := m.space(p[0]).coordinateTransform(p[1], p[2])

    if !ok {
        return 0
    }

    data := m.read(p[4], p[3] * 8)

    for i := range p[3] {
        point := data[i * 8:]
        v, valid := transform.apply(pointPair(point))

        if !valid {
            return 0
        }

        le.PutUint32(point, uint32(v[0]))
        le.PutUint32(point[4:], uint32(v[1]))
    }

    m.write(p[4], data)

    return 1
}

// pointPair unpacks a signed OS/2 POINTL or SIZEL from a little-endian buffer.
func pointPair(data []byte) pair {
    return pair{int(int32(le.Uint32(data))), int(int32(le.Uint32(data[4:])))}
}

// gpiPoint reads two adjacent signed LONGs from the guest.
func (m *Machine) gpiPoint(at int) pair {
    return pointPair(m.read(at, 8))
}

// gpiRect reads a RECTL without interchanging invalid or reversed bounds.
func (m *Machine) gpiRect(at int) image.Rectangle {
    data := m.read(at, rectBytes)
    a, b := pointPair(data), pointPair(data[pointBytes:])

    return image.Rectangle{Min: image.Pt(a[0], a[1]), Max: image.Pt(b[0], b[1])}
}

// putGPIRect writes lower-left and upper-right coordinates in PM order.
func (m *Machine) putGPIRect(at int, r image.Rectangle) {
    m.words(at, r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
}
