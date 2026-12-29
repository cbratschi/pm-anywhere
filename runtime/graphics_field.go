package pm

import (
    "image"
    "math"
)

// unboundedField represents the default infinite field across the entire
// signed LONG coordinate range exposed by the 32-bit PM API.
func unboundedField() image.Rectangle {
    return image.Rect(math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32)
}

// gpiSetGraphicsField installs inclusive page coordinates. A single row,
// column or point is valid. Reversed coordinates leave the old field intact.
func (m *Machine) gpiSetGraphicsField(p params) int {
    space := m.checkedSpace(p[0])

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if !m.guestBuffer(p[1], rectBytes, readAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    field := m.gpiRect(p[1])

    if field.Max.X < field.Min.X || field.Max.Y < field.Min.Y {
        return m.pmFailure(pmerrInvGraphicsField)
    }

    if field == unboundedField() {
        space.field = nil
    } else {
        space.field = &field
    }

    return pmTrue
}

// gpiQueryGraphicsField copies the original inclusive RECTL to the guest.
// Changing the model transform or viewport leaves these page units intact.
func (m *Machine) gpiQueryGraphicsField(p params) int {
    space := m.checkedSpace(p[0])

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if !m.guestBuffer(p[1], rectBytes, writeAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    field := unboundedField()

    if space.field != nil {
        field = *space.field
    }

    m.putGPIRect(p[1], field)

    return pmTrue
}

// fieldLimit projects one page coordinate with the same rounding as a
// transformed point. Saturation keeps very large offscreen limits ordered.
func fieldLimit(value int, scale, offset float64) int {
    limit := math.Round(float64(value) * scale + offset)

    return int(min(float64(math.MaxInt32), max(float64(math.MinInt32), limit)))
}

// deviceField maps an inclusive graphics field to a half-open device
// rectangle. The page-to-device transform has no rotation or shear.
func (s *graphicsSpace) deviceField() image.Rectangle {
    a := s.deviceTransform()
    field := s.field

    return image.Rect(
        fieldLimit(field.Min.X, a.xx, a.dx),
        fieldLimit(field.Min.Y, a.yy, a.dy),
        fieldLimit(field.Max.X, a.xx, a.dx) + 1,
        fieldLimit(field.Max.Y, a.yy, a.dy) + 1,
    )
}
