package pm

// GL 1.1 polygon rasterization modes.
const (
    glPointMode = 0x1b00
    glLineMode  = 0x1b01
    glFill      = 0x1b02
)

// glPolygonMode selects rasterization independently for front and back faces.
func (m *Machine) glPolygonMode(p params) int {
    if m.glRecordScalar(p, (*Machine).glPolygonMode) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        face, mode := p[0], p[1]

        if !glMaterialFace(face) || mode < glPointMode || mode > glFill {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        if face != glBack {
            g.frontPolygonMode = mode
        }

        if face != glFront {
            g.backPolygonMode = mode
        }
    }

    return unusedParam
}

// drawNonFillPolygon renders the clipped boundary (not triangulation edges)
// for GL_LINE or GL_POINT, honoring face orientation, culling, and flat color.
// It returns false if the polygon should use the existing filled path.
func (g *glContext) drawNonFillPolygon(vertices []glVertex, provoking glVertex) bool {
    if g.frontPolygonMode == glFill && g.backPolygonMode == glFill {
        return false
    }

    for _, v := range vertices {
        if !glFinite(v) {
            return true
        }
    }

    polygon := glClipPolygon(vertices)

    if len(polygon) < 3 {
        return true
    }

    first, ok := g.screen(polygon[0])

    if !ok {
        return true
    }

    area := 0.0

    for i := 2; i < len(polygon); i++ {
        b, validB := g.screen(polygon[i - 1])
        c, validC := g.screen(polygon[i])

        if validB && validC {
            area += glEdge(first, b, c.x, c.y)
        }
    }

    if area == 0 {
        return true
    }

    front := area < 0

    if g.frontFace == glCW {
        front = !front
    }

    if g.cullEnabled && (g.cullFace == glFrontAndBack || front && g.cullFace == glFront || !front && g.cullFace == glBack) {
        return true
    }

    mode := g.frontPolygonMode

    if !front {
        mode = g.backPolygonMode
    }

    if mode == glFill {
        return false
    }

    for i := range polygon {
        if g.shadeModel == glFlat {
            polygon[i].color, polygon[i].backColor = provoking.color, provoking.backColor
        }

        if !front && g.lighting.enabled && g.lighting.twoSide {
            polygon[i].color = polygon[i].backColor
        }
    }

    for i, v := range polygon {
        if mode == glPointMode {
            g.drawPoint(v)
        } else {
            g.drawLine(v, polygon[(i + 1) % len(polygon)])
        }
    }

    return true
}
