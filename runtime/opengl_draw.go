package pm

import (
    "image"
    "image/color"
    "math"
)

// Fixed-function primitive modes and buffer mask bits from GL 1.x gl.h.
const (
    glPoints         = 0x0000
    glLines          = 0x0001
    glLineLoop       = 0x0002
    glLineStrip      = 0x0003
    glTriangles      = 0x0004
    glTriangleStrip  = 0x0005
    glTriangleFan    = 0x0006
    glQuads          = 0x0007
    glQuadStrip      = 0x0008
    glPolygon        = 0x0009
    glDepthBufferBit = 0x0100
    glColorBufferBit = 0x4000
    glDepthTest      = 0x0b71
)

// OpenGL comparison functions and error codes retain their public enum values.
const (
    glNever            = 0x0200
    glLess             = 0x0201
    glEqual            = 0x0202
    glLEqual           = 0x0203
    glGreater          = 0x0204
    glNotEqual         = 0x0205
    glGEqual           = 0x0206
    glAlways           = 0x0207
    glNoError          = 0
    glInvalidEnum      = 0x0500
    glInvalidValue     = 0x0501
    glInvalidOperation = 0x0502
    glStackOverflow    = 0x0503
    glStackUnderflow   = 0x0504
    glOutOfMemory      = 0x0505
)

// glVertex holds homogeneous clip coordinates, eye depth, texture
// coordinates and unprojected RGBA colors.
type glVertex struct {
    p, color, backColor, tex glVector
    eye                      glFogDepth
}

// glScreenVertex contains window coordinates, normalized depth and reciprocal
// clip w for perspective-correct interpolation. Fog depth is already
// weighted by reciprocal clip w.
type glScreenVertex struct {
    x, y, z, invW         float64
    color, backColor, tex glVector
    fog                   glFogDepth
}

// setError retains the first unconsumed error for a context.
func (g *glContext) setError(code int) {
    if g.error == glNoError {
        g.error = code
    }
}

// glOutside accepts commands that may not occur inside glBegin/glEnd.
func (m *Machine) glOutside() *glContext {
    if g := m.glCurrent(); g != nil {
        if g.primitiveOpen() {
            g.setError(glInvalidOperation)
        } else {
            return g
        }
    }

    return nil
}

// glGetError consumes the pending context error after a valid query.
func (m *Machine) glGetError(_ params) int {
    if g := m.glCurrent(); g != nil {
        if g.inside {
            g.setError(glInvalidOperation)

            return glNoError
        }

        errorCode := g.error
        g.error = glNoError

        return errorCode
    }

    return glNoError
}

// glClamp bounds a normalized GL component; nonfinite values cannot escape
// into integer pixel conversion or buffer addressing.
func glClamp(value float64) float64 {
    if math.IsNaN(value) {
        return 0
    }

    return min(1, max(0, value))
}

// glChannel rounds normalized values to an eight-bit color channel.
func glChannel(value float64) uint8 {
    const channelMaximum = 255

    return uint8(math.Round(glClamp(value) * channelMaximum))
}

// glRGBA retains straight (non-premultiplied) RGBA for OpenGL readback.
func glRGBA(v glVector) color.NRGBA {
    return color.NRGBA{R: glChannel(v[0]), G: glChannel(v[1]), B: glChannel(v[2]), A: glChannel(v[3])}
}

// glClearColor stores the normalized color used by buffer clearing.
func (m *Machine) glClearColor(p params) int {
    if m.glRecordScalar(p, (*Machine).glClearColor) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        g.clearColor = glRGBA(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), glFloat(p[3])})
    }

    return unusedParam
}

// glClearDepth stores the next normalized depth-clear value.
func (m *Machine) glClearDepth(p params) int {
    if m.glRecordScalar(p, (*Machine).glClearDepth) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        g.clearDepth = glQuantizeDepth(glDouble(p, 0))
    }

    return unusedParam
}

// glClear clears whole buffers independently of viewport. Stencil is absent;
// an optional accumulation buffer is cleared only for its chosen visual.
func (m *Machine) glClear(p params) int {
    if m.glRecordScalar(p, (*Machine).glClear) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] &^ (glColorBufferBit | glDepthBufferBit | glStencilBufferBit | glAccumBufferBit) != 0 {
            g.setError(glInvalidValue)

            return unusedParam
        }

        const fullClear = glColorBufferBit | glDepthBufferBit

        complete := p[0] & fullClear == fullClear && g.depthWrite

        if complete {
            //both buffers are replaced, so unpresented commands are discarded
            g.discardHardware()
        } else {
            g.finishHardware()
        }

        if p[0] & glColorBufferBit != 0 {
            fillGLColor(g.buffer, g.clearColor)

            g.gpuClearMask |= glColorBufferBit
            g.gpuClearColor = g.clearColor
        }

        if p[0] & glAccumBufferBit != 0 && g.accumEnabled {
            g.ensureAccum()

            for i := range g.accum {
                g.accum[i] = g.clearAccum
            }
        }

        if p[0] & glDepthBufferBit != 0 && g.depthWrite {
            g.discardHardwareDepth()

            for i := range g.depth {
                g.depth[i] = g.clearDepth
            }

            g.gpuClearMask |= glDepthBufferBit
            g.gpuClearDepth = g.clearDepth
        }

        if g.gpuClearMask == fullClear {
            g.startHardwareFrame()
        }
    }

    return unusedParam
}

// glCapability sets a supported fixed-function capability outside a primitive.
func (m *Machine) glCapability(p params, enable bool) int {
    if g := m.glOutside(); g != nil {
        switch p[0] {
            case glFog:
                g.fog.enabled = enable

            case glDepthTest:
                g.depthEnabled = enable

            case glCullFaceCap:
                g.cullEnabled = enable

            case glAlphaTest:
                g.alphaEnabled = enable

            case glTextureGenS, glTextureGenT, glTextureGenR, glTextureGenQ:
                g.texgen.enable(p[0], enable)

            case glTexture2D:
                g.texture.enabled = enable

            case glBlend:
                g.blend.enabled = enable

            default:
                if !g.lighting.capability(p[0], enable, g.currentColor) {
                    g.setError(glInvalidEnum)
                }
        }
    }

    return unusedParam
}

// glEnable activates a supported rendering capability.
func (m *Machine) glEnable(p params) int {
    if m.glRecordScalar(p, (*Machine).glEnable) {
        return unusedParam
    }

    return m.glCapability(p, true)
}

// glDisable deactivates a supported rendering capability.
func (m *Machine) glDisable(p params) int {
    if m.glRecordScalar(p, (*Machine).glDisable) {
        return unusedParam
    }

    return m.glCapability(p, false)
}

// glDepthMask configures writes to the depth buffer.
func (m *Machine) glDepthMask(p params) int {
    if m.glRecordScalar(p, (*Machine).glDepthMask) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        g.depthWrite = byte(p[0]) != 0
    }

    return unusedParam
}

// glDepthFunc selects the comparison operator for enabled depth testing.
func (m *Machine) glDepthFunc(p params) int {
    if m.glRecordScalar(p, (*Machine).glDepthFunc) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] >= glNever && p[0] <= glAlways {
            g.depthFunc = p[0]
        } else {
            g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glViewport accepts signed lower-left coordinates and nonnegative extents.
func (m *Machine) glViewport(p params) int {
    if m.glRecordScalar(p, (*Machine).glViewport) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        x, y := int(int32(p[0])), int(int32(p[1]))
        width, height := int(int32(p[2])), int(int32(p[3]))

        if width < 0 || height < 0 || x < -glMaxViewport || y < -glMaxViewport ||
            x > glMaxViewport || y > glMaxViewport {
            g.setError(glInvalidValue)

            return unusedParam
        }

        g.viewport = image.Rect(x, y, x + min(width, glMaxViewport), y + min(height, glMaxViewport))
        g.viewportSet = true
    }

    return unusedParam
}

// glBegin opens an immediate-mode primitive and clears previous vertices.
func (m *Machine) glBegin(p params) int {
    if g := m.glCurrent(); g != nil {
        m.glBeginContext(g, p)
    }

    return unusedParam
}

// glBeginContext uses the context already selected by an uninterrupted
// native batch or the ordinary GL entry point.
func (m *Machine) glBeginContext(g *glContext, p params) {
    if g.primitiveOpen() {
        g.setError(glInvalidOperation)
    } else if p[0] < glPoints || p[0] > glPolygon {
        g.setError(glInvalidEnum)
    } else {
        if g.compiling() {
            g.lists.inside = true

            if g.record(func(m *Machine) { m.glBegin(p) }) {
                return
            }
        }

        g.mode = p[0]
        g.inside = true
        g.vertices = g.vertices[:0]
    }
}

// glColor records normalized color even when called within a primitive.
func (m *Machine) glColor(v glVector) int {
    if g := m.glCurrent(); g != nil {
        if g.compiling() && g.record(func(m *Machine) { m.glColor(v) }) {
            return unusedParam
        }

        for i, value := range v {
            g.currentColor[i] = glClamp(value)
        }

        g.lighting.trackColor(g.currentColor)
    }

    return unusedParam
}

// glTriplet reads exactly three GLfloat components, with an implicit
// alpha of one for an RGB color or W of one for a vertex. Record values
// immediately so display lists never retain the caller's memory.
func (m *Machine) glTriplet(address int) (glVector, bool) {
    const (
        components    = 3 // Three explicit coordinates or RGB channels.
        unitComponent = 1 // Default homogeneous coordinate or opacity.
    )

    g := m.glCurrent()

    if g == nil {
        return glVector{}, false
    }

    v, ok := m.glReadFloats(g, address, components)

    if !ok {
        return glVector{}, false
    }

    v[components] = unitComponent

    return v, true
}

// glColor3fv sets RGB from a pointer to three guest floats.
func (m *Machine) glColor3fv(p params) int {
    if value, ok := m.glTriplet(p[0]); ok {
        return m.glColor(value)
    }

    return unusedParam
}

// glVertex3fv submits three guest floats using the current attributes.
func (m *Machine) glVertex3fv(p params) int {
    if value, ok := m.glTriplet(p[0]); ok {
        return m.glVertex(value)
    }

    return unusedParam
}

// glColor3f sets RGB from guest floats and alpha to one.
func (m *Machine) glColor3f(p params) int {
    return m.glColor(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), 1})
}

// glColor4f sets RGBA from four guest floats.
func (m *Machine) glColor4f(p params) int {
    return m.glColor(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), glFloat(p[3])})
}

// glColor3ub normalizes three unsigned byte channels from guest stack words.
func (m *Machine) glColor3ub(p params) int {
    const channelMaximum = 255

    return m.glColor(glVector{float64(byte(p[0])) / channelMaximum,
        float64(byte(p[1])) / channelMaximum, float64(byte(p[2])) / channelMaximum, 1})
}

// glVertex transforms a homogeneous vertex into clip space, preserving the
// current color for raster interpolation. Cap buffered primitives explicitly.
func (m *Machine) glVertex(v glVector) int {
    if g := m.glCurrent(); g != nil {
        m.glVertexContext(g, v)
    }

    return unusedParam
}

// glVertexContext emits a vertex in the selected context. For textured
// draws the texture matrix follows coordinate generation. A display list
// can supply vertices inside its caller's glBegin/glEnd pair. Record their
// coordinates before checking the primitive at execution time (GL 1.1, 5.4).
func (m *Machine) glVertexContext(g *glContext, v glVector) {
    if g.compiling() && g.record(func(m *Machine) { m.glVertex(v) }) {
        return
    }

    if !g.primitiveOpen() {
        g.setError(glInvalidOperation)
    } else if len(g.vertices) >= glMaxVertices {
        g.setError(glOutOfMemory)
    } else {
        model := g.model[len(g.model) - 1]
        projection := g.projection[len(g.projection) - 1]
        eye := model.vector(v)
        front, back := g.lighting.vertexColor(eye, model, g.currentColor)
        tex := g.texture.coord

        if g.texgen.enabled != noTexgen {
            tex = g.generatedCoords(v, eye, model)
        }

        if g.texture.enabled {
            tex = g.textureStack[len(g.textureStack) - 1].vector(tex)
        }

        g.vertices = append(g.vertices, glVertex{
            p:         projection.vector(eye),
            color:     front,
            backColor: back,
            tex:       tex,
            eye:       glFogDepth{z: eye[2], w: eye[3]},
        })
    }
}

// glVertex2f decodes the two coordinates of a flat GLfloat vertex.
func (m *Machine) glVertex2f(p params) int {
    return m.glVertex(glVector{glFloat(p[0]), glFloat(p[1]), 0, 1})
}

// glVertex3f decodes three guest GLfloat coordinates.
func (m *Machine) glVertex3f(p params) int {
    return m.glVertex(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), 1})
}

// glVertex4f decodes all homogeneous GLfloat coordinates.
func (m *Machine) glVertex4f(p params) int {
    return m.glVertex(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), glFloat(p[3])})
}

// glVertex2d decodes two GLdouble coordinates.
func (m *Machine) glVertex2d(p params) int {
    return m.glVertex(glVector{glDouble(p, 0), glDouble(p, 2), 0, 1})
}

// glVertex3d decodes three GLdouble coordinates.
func (m *Machine) glVertex3d(p params) int {
    return m.glVertex(glVector{glDouble(p, 0), glDouble(p, 2), glDouble(p, 4), 1})
}

// glVertex3i decodes three signed guest GLint coordinates.
func (m *Machine) glVertex3i(p params) int {
    return m.glVertex(glVector{float64(int32(p[0])), float64(int32(p[1])), float64(int32(p[2])), 1})
}

// glEnd rasterizes assembled primitives and closes immediate mode.
func (m *Machine) glEnd(_ params) int {
    if g := m.glCurrent(); g != nil {
        m.glEndContext(g)
    }

    return unusedParam
}

// glEndContext closes an already selected immediate-mode primitive.
func (m *Machine) glEndContext(g *glContext) {
    if !g.primitiveOpen() {
        g.setError(glInvalidOperation)

        return
    }

    if g.compiling() {
        g.lists.inside = false

        if g.record(func(m *Machine) { m.glEnd(params{}) }) {
            return
        }
    }

    g.inside = false
    g.rasterWork = glMaxRasterSamples

    g.drawPrimitives()

    g.vertices = g.vertices[:0]
}

// drawPrimitives assembles the fixed-function primitive types from vertex order.
// OpenGL requires a convex polygon. Incomplete trailing vertices are ignored.
func (g *glContext) drawPrimitives() {
    v := g.vertices

    switch g.mode {
        case glPoints:
            for _, vertex := range v {
                g.drawPoint(vertex)
            }

        case glLines:
            for i := 1; i < len(v); i += 2 {
                g.drawLine(v[i - 1], v[i])
            }

        case glLineStrip, glLineLoop:
            for i := 1; i < len(v); i++ {
                g.drawLine(v[i - 1], v[i])
            }

            if g.mode == glLineLoop && len(v) > 1 {
                g.drawLine(v[len(v) - 1], v[0])
            }

        case glTriangles:
            for i := 2; i < len(v); i += 3 {
                g.drawTriangle(v[i - 2], v[i - 1], v[i])
            }

        case glTriangleStrip:
            for i := 2; i < len(v); i++ {
                if i % 2 == 0 {
                    g.drawTriangle(v[i - 2], v[i - 1], v[i])
                } else {
                    g.drawTriangle(v[i - 1], v[i - 2], v[i])
                }
            }

        case glTriangleFan, glPolygon:
            if g.mode == glPolygon && len(v) >= 3 && g.drawNonFillPolygon(v, v[0]) {
                return
            }

            for i := 2; i < len(v); i++ {
                a, b, c := v[0], v[i - 1], v[i]

                if g.mode == glPolygon && g.shadeModel == glFlat {
                    c.color = a.color
                    c.backColor = a.backColor
                }

                g.drawTriangle(a, b, c)
            }

        case glQuads:
            for i := 3; i < len(v); i += 4 {
                a, b, c, d := v[i - 3], v[i - 2], v[i - 1], v[i]

                if g.drawNonFillPolygon([]glVertex{a, b, c, d}, d) {
                    continue
                }

                if g.shadeModel == glFlat {
                    c.color = d.color
                    c.backColor = d.backColor
                }

                g.drawTriangle(a, b, c)
                g.drawTriangle(a, c, d)
            }

        case glQuadStrip:
            for i := 3; i < len(v); i += 2 {
                a, b, c, d := v[i - 3], v[i - 2], v[i], v[i - 1]

                if g.drawNonFillPolygon([]glVertex{a, b, c, d}, c) {
                    continue
                }

                if g.shadeModel == glFlat {
                    d.color = c.color
                    d.backColor = c.backColor
                }

                g.drawTriangle(a, b, c)
                g.drawTriangle(a, c, d)
            }
    }
}

// glPlanesPerAxis counts the negative and positive clip planes for one axis.
const glPlanesPerAxis = 2

// glPlaneDistance tests one of the six homogeneous clip planes (w ± x/y/z).
func glPlaneDistance(v glVertex, plane int) float64 {
    coordinate := v.p[plane / glPlanesPerAxis]

    if plane % glPlanesPerAxis == 0 {
        return v.p[3] + coordinate
    }

    return v.p[3] - coordinate
}

// glFinite rejects NaN/Inf values before clipping or converting to pixels.
func glFinite(v glVertex) bool {
    for _, n := range v.p {
        if math.IsNaN(n) || math.IsInf(n, 0) {
            return false
        }
    }

    return true
}

// glInterpolate clips coordinates, eye depth, texture and color before division.
func glInterpolate(a, b glVertex, t float64) glVertex {
    var out glVertex

    out.eye.z = a.eye.z + (b.eye.z - a.eye.z) * t
    out.eye.w = a.eye.w + (b.eye.w - a.eye.w) * t

    for i := range glMatrixOrder {
        out.p[i] = a.p[i] + (b.p[i] - a.p[i]) * t
        out.color[i] = a.color[i] + (b.color[i] - a.color[i]) * t
        out.backColor[i] = a.backColor[i] + (b.backColor[i] - a.backColor[i]) * t
        out.tex[i] = a.tex[i] + (b.tex[i] - a.tex[i]) * t
    }

    return out
}

// glPlaneIntersection clips a crossing edge using the signed distances of
// its endpoints. Set the constrained coordinate to the exact plane value.
// A rounding error here can add a full raster step to a viewport-wide line.
func glPlaneIntersection(a, b glVertex, plane int, d1, d2 float64) glVertex {
    v := glInterpolate(a, b, d1 / (d1 - d2))
    boundary := v.p[3]

    if plane % glPlanesPerAxis == 0 {
        boundary = -boundary
    }

    v.p[plane / glPlanesPerAxis] = boundary

    return v
}

// glClipPlanes is the number of planes in the canonical homogeneous cube.
const glClipPlanes = 6

// glClipPolygon clips the tiny triangle polygon before raster conversion.
func glClipPolygon(vertices []glVertex) []glVertex {
    for plane := range glClipPlanes {
        if len(vertices) == 0 {
            break
        }

        output := make([]glVertex, 0, len(vertices) + 1)
        previous := vertices[len(vertices) - 1]
        distance := glPlaneDistance(previous, plane)

        for _, current := range vertices {
            next := glPlaneDistance(current, plane)

            if (distance >= 0) != (next >= 0) {
                output = append(output, glPlaneIntersection(previous, current, plane, distance, next))
            }

            if next >= 0 {
                output = append(output, current)
            }

            previous, distance = current, next
        }

        vertices = output
    }

    return vertices
}

// screen transforms clipped homogeneous vertices to top-left image pixels.
func (g *glContext) screen(v glVertex) (glScreenVertex, bool) {
    const minimumW = 1e-12 // Guard against division at the eye plane.

    if !glFinite(v) || v.p[3] <= minimumW || g.viewport.Empty() {
        return glScreenVertex{}, false
    }

    //divide directly so ±w maps exactly to the viewport edges
    w := v.p[3]
    inv := 1 / w
    x := float64(g.viewport.Min.X) + (v.p[0] / w + 1) * float64(g.viewport.Dx()) / 2
    y := float64(g.viewport.Min.Y) + (v.p[1] / w + 1) * float64(g.viewport.Dy()) / 2

    return glScreenVertex{
        x:         x,
        y:         float64(g.buffer.Rect.Dy()) - y,
        z:         glClamp((v.p[2] * inv + 1) / 2),
        invW:      inv,
        color:     v.color,
        backColor: v.backColor,
        tex:       v.tex,
        fog:       glFogDepth{z: v.eye.z * inv, w: v.eye.w * inv},
    }, true
}

// glCompare implements a GL comparison function for normalized buffers.
func glCompare(compare int, incoming, stored float64) bool {
    switch compare {
        case glNever:
            return false

        case glLess:
            return incoming < stored

        case glEqual:
            return incoming == stored

        case glLEqual:
            return incoming <= stored

        case glGreater:
            return incoming > stored

        case glNotEqual:
            return incoming != stored

        case glGEqual:
            return incoming >= stored

        case glAlways:
            return true
    }

    return false
}

// fragment applies texture and fog before alpha and depth testing, then
// blends the surviving fragment. Use the actual 24-bit visual precision
// to make equality comparisons deterministic.
func (g *glContext) fragment(x, y int, z float64, ink, tex glVector, fog glFogDepth) {
    if !image.Pt(x, y).In(g.buffer.Rect) {
        return
    }

    ink = g.texture.apply(ink, tex)

    if g.fog.enabled {
        ink = g.fog.apply(ink, fog)
    }

    if g.alphaEnabled && !glCompare(g.alphaFunc, glClamp(ink[3]), g.alphaRef) {
        return
    }

    if g.depthEnabled {
        if g.gpuDepthFrame != nil {
            g.materializeHardwareDepth()
        }

        i := y * g.buffer.Rect.Dx() + x
        z = glQuantizeDepth(z)

        if !glCompare(g.depthFunc, z, g.depth[i]) {
            return
        }

        if g.depthWrite {
            g.depth[i] = z
        }
    }

    if g.depthOnly {
        return
    }

    if g.blend.enabled {
        ink = g.blend.apply(ink, g.buffer.NRGBAAt(x, y))
    }

    g.buffer.SetNRGBA(x, y, glRGBA(ink))
}

// drawPoint accepts a one-pixel primitive inside all six clip planes.
func (g *glContext) drawPoint(v glVertex) {
    if !glFinite(v) {
        return
    }

    for plane := range glClipPlanes {
        if glPlaneDistance(v, plane) < 0 {
            return
        }
    }

    if p, ok := g.screen(v); ok && g.reserveRaster(1) {
        if !g.recordHardware(glGPUPoint, 1, p) {
            g.rasterPoint(p)
        }
    }
}

// rasterPoint writes the already clipped logical pixel.
func (g *glContext) rasterPoint(p glScreenVertex) {
    g.fragment(int(math.Floor(p.x)), int(math.Floor(p.y)), p.z, p.color, p.tex, p.fog)
}

// glInsideClip recognizes finite positive-w vertices inside all six clip
// planes without computing individual distances. Boundary and crossing
// primitives still use the reference clipper.
func glInsideClip(v glVertex) bool {
    w := v.p[3]

    return w > 0 && !math.IsInf(w, 0) &&
        math.Abs(v.p[0]) <= w && math.Abs(v.p[1]) <= w && math.Abs(v.p[2]) <= w
}

// drawLine clips each endpoint against the homogeneous volume, then steps
// through logical pixels with interpolated color and depth.
func (g *glContext) drawLine(a, b glVertex) {
    if g.shadeModel == glFlat {
        a.color = b.color
    }

    if !glInsideClip(a) || !glInsideClip(b) {
        if !glFinite(a) || !glFinite(b) {
            return
        }

        for plane := range glClipPlanes {
            d1, d2 := glPlaneDistance(a, plane), glPlaneDistance(b, plane)

            if d1 < 0 && d2 < 0 {
                return
            }

            if d1 < 0 {
                a = glPlaneIntersection(a, b, plane, d1, d2)
            } else if d2 < 0 {
                b = glPlaneIntersection(a, b, plane, d1, d2)
            }
        }
    }

    p, ok := g.screen(a)
    q, valid := g.screen(b)

    if !ok || !valid {
        return
    }

    steps := int(math.Ceil(max(math.Abs(q.x - p.x), math.Abs(q.y - p.y))))

    if steps == 0 {
        if !g.recordHardware(glGPUPoint, 1, p) {
            g.rasterPoint(p)
        }

        return
    }

    if !g.reserveRaster(steps + 1) {
        return
    }

    if !g.recordHardware(glGPULine, steps + 1, p, q) {
        g.rasterLine(p, q)
    }
}

// rasterLine draws an already clipped segment with the reference
// logical-pixel interpolation. The originating draw reserved its work.
func (g *glContext) rasterLine(p, q glScreenVertex) {
    steps := int(math.Ceil(max(math.Abs(q.x - p.x), math.Abs(q.y - p.y))))

    if steps == 0 {
        g.rasterPoint(p)

        return
    }

    //an integral span advances by exactly one pixel on its major axis
    dx, dy := (q.x - p.x) / float64(steps), (q.y - p.y) / float64(steps)

    for i := range steps {
        t := float64(i) / float64(steps)
        x, y := p.x + dx * float64(i), p.y + dy * float64(i)
        z := p.z + (q.z - p.z) * t
        ink := glMixColor(&p, &q, &q, 1 - t, t, 0)

        var tex glVector
        var fog glFogDepth

        if g.texture.enabled {
            tex = glMixTexture(&p, &q, &q, 1 - t, t, 0)
        }

        if g.fog.enabled {
            fog.z = p.fog.z + (q.fog.z - p.fog.z) * t
            fog.w = p.fog.w + (q.fog.w - p.fog.w) * t
        }

        g.fragment(int(math.Floor(x)), int(math.Floor(y)), z, ink, tex, fog)
    }

    //use the endpoint itself to avoid rounding its other coordinate
    g.rasterPoint(q)
}

// glEdge computes twice the signed triangle area for an oriented edge.
func glEdge(a, b glScreenVertex, x, y float64) float64 {
    return (b.x - a.x) * (y - a.y) - (b.y - a.y) * (x - a.x)
}

// glMixColor interpolates per-vertex colors with reciprocal-w weighting.
// Read vertices in place to avoid three full attribute copies per fragment.
func glMixColor(a, b, c *glScreenVertex, wa, wb, wc float64) glVector {
    aw, bw, cw := wa * a.invW, wb * b.invW, wc * c.invW
    total := aw + bw + cw

    var out glVector

    if total == 0 {
        return out
    }

    for i := range out {
        out[i] = (aw * a.color[i] + bw * b.color[i] + cw * c.color[i]) / total
    }

    return out
}

// drawTriangle clips a guest triangle and fans the resulting convex polygon.
func (g *glContext) drawTriangle(a, b, c glVertex) {
    if !glFinite(a) || !glFinite(b) || !glFinite(c) {
        return
    }

    if g.drawNonFillPolygon([]glVertex{a, b, c}, c) {
        return
    }

    if g.shadeModel == glFlat {
        a.color, b.color = c.color, c.color
        a.backColor, b.backColor = c.backColor, c.backColor
    }

    poly := glClipPolygon([]glVertex{a, b, c})

    for i := 2; i < len(poly); i++ {
        p, ok1 := g.screen(poly[0])
        q, ok2 := g.screen(poly[i - 1])
        r, ok3 := g.screen(poly[i])

        if ok1 && ok2 && ok3 {
            g.rasterTriangle(p, q, r)
        }
    }
}

// glTopLeft gives shared-edge ownership to exactly one of adjoining triangles
// in the top-left host coordinate system after positive-area normalization.
func glTopLeft(a, b glScreenVertex) bool {
    return b.y < a.y || b.y == a.y && b.x > a.x
}

// glInsideEdge applies the top-left half-open raster fill convention.
func glInsideEdge(edge float64, inclusive bool) bool {
    return edge > 0 || edge == 0 && inclusive
}

// rasterTriangle fills sample centers inside a clipped triangle. Window depth
// interpolates linearly; colors use the homogeneous interpolation weights.
func (g *glContext) rasterTriangle(a, b, c glScreenVertex) {
    area := glEdge(a, b, c.x, c.y)

    if area == 0 || math.IsNaN(area) || math.IsInf(area, 0) {
        return
    }

    //The drawable's y axis is flipped relative to OpenGL window coordinates.
    front := area < 0

    if g.frontFace == glCW {
        front = !front
    }

    if g.cullEnabled && (g.cullFace == glFrontAndBack ||
        front && g.cullFace == glFront || !front && g.cullFace == glBack) {
        return
    }

    if !front && g.lighting.enabled && g.lighting.twoSide {
        a.color, b.color, c.color = a.backColor, b.backColor, c.backColor
    }

    if area < 0 {
        b, c = c, b
        area = -area
    }

    bounds := g.triangleBounds(a, b, c)

    if !g.reserveRaster(bounds.Dx() * bounds.Dy()) {
        return
    }

    if !g.recordHardware(glGPUTriangle, bounds.Dx() * bounds.Dy(), a, b, c) {
        g.rasterTrianglePixels(a, b, c, area, bounds)
    }
}

// triangleBounds clips the projected primitive bounds to the drawable.
func (g *glContext) triangleBounds(a, b, c glScreenVertex) image.Rectangle {
    return image.Rect(int(math.Floor(min(a.x, b.x, c.x))), int(math.Floor(min(a.y, b.y, c.y))),
        int(math.Ceil(max(a.x, b.x, c.x))), int(math.Ceil(max(a.y, b.y, c.y)))).Intersect(g.buffer.Rect)
}

// rasterTrianglePixels applies the reference edge and interpolation rules to
// already clipped, oriented and budgeted triangles.
func (g *glContext) rasterTrianglePixels(a, b, c glScreenVertex, area float64, bounds image.Rectangle) {
    edgeA, edgeB, edgeC := glTopLeft(b, c), glTopLeft(c, a), glTopLeft(a, b)

    for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
        for x := bounds.Min.X; x < bounds.Max.X; x++ {
            const sampleCenter = 0.5

            sx, sy := float64(x) + sampleCenter, float64(y) + sampleCenter
            wa, wb, wc := glEdge(b, c, sx, sy), glEdge(c, a, sx, sy), glEdge(a, b, sx, sy)

            if !glInsideEdge(wa, edgeA) || !glInsideEdge(wb, edgeB) || !glInsideEdge(wc, edgeC) {
                continue
            }

            wa, wb, wc = wa / area, wb / area, wc / area
            z := wa * a.z + wb * b.z + wc * c.z

            ink := glMixColor(&a, &b, &c, wa, wb, wc)

            var tex glVector
            var fog glFogDepth

            if g.texture.enabled {
                tex = glMixTexture(&a, &b, &c, wa, wb, wc)
            }

            if g.fog.enabled {
                fog.z = wa * a.fog.z + wb * b.fog.z + wc * c.fog.z
                fog.w = wa * a.fog.w + wb * b.fog.w + wc * c.fog.w
            }

            g.fragment(x, y, z, ink, tex, fog)
        }
    }
}

// GL 1.x culling, shading and alpha-test enums and pixel buffer geometry.
const (
    glCullFaceCap      = 0x0b44
    glAlphaTest        = 0x0bc0
    glFront            = 0x0404
    glBack             = 0x0405
    glFrontAndBack     = 0x0408
    glCW               = 0x0900
    glCCW              = 0x0901
    glFlat             = 0x1d00
    glSmooth           = 0x1d01
    glRGB              = 0x1907
    glRGBAFormat       = 0x1908
    glUnsignedByte     = 0x1401
    glPackDefault      = 4 // Default GL_PACK_ALIGNMENT in bytes.
    rgbaPixelBytes     = 4
    rgbPixelBytes      = 3
    rgbAlphaOffset     = 3
    glOpaqueByte       = 255
    glStencilBufferBit = 0x0400    // No stencil planes in the configured visual.
    glAccumBufferBit   = 0x0200    // Optional accumulation planes.
    glMaxRasterSamples = 8_000_000 // Bound CPU work in one glEnd call.
)

// glQuantizeDepth rounds a normalized depth to the configured 24-bit buffer.
func glQuantizeDepth(value float64) float64 {
    const maxDepthValue = (1 << glDepthBits) - 1

    return math.Round(glClamp(value) * maxDepthValue) / maxDepthValue
}

// fillGLColor preserves straight-alpha bytes, including RGB underneath zero
// alpha; premultiplying via image/draw would destroy those guest values.
func fillGLColor(dst *image.NRGBA, ink color.NRGBA) {
    if len(dst.Pix) == 0 {
        return
    }

    for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x++ {
        dst.SetNRGBA(x, dst.Rect.Min.Y, ink)
    }

    for y := dst.Rect.Min.Y + 1; y < dst.Rect.Max.Y; y++ {
        offset := dst.PixOffset(dst.Rect.Min.X, y)

        copy(dst.Pix[offset:offset + dst.Stride], dst.Pix[:dst.Stride])
    }
}

// reserveRaster bounds software work even if a guest submits thousands of
// overlapping full-screen primitives in a single immediate-mode block.
func (g *glContext) reserveRaster(samples int) bool {
    if samples > g.rasterWork {
        g.rasterWork = 0

        g.setError(glOutOfMemory)

        return false
    }

    g.rasterWork -= samples

    return true
}

// glCullFace selects which face orientations are discarded when enabled.
func (m *Machine) glCullFace(p params) int {
    if m.glRecordScalar(p, (*Machine).glCullFace) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        switch p[0] {
            case glFront, glBack, glFrontAndBack:
                g.cullFace = p[0]

            default:
                g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glFrontFace selects the winding of front-facing polygons.
func (m *Machine) glFrontFace(p params) int {
    if m.glRecordScalar(p, (*Machine).glFrontFace) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] == glCW || p[0] == glCCW {
            g.frontFace = p[0]
        } else {
            g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glShadeModel selects smooth interpolation or flat provoking-vertex color.
func (m *Machine) glShadeModel(p params) int {
    if m.glRecordScalar(p, (*Machine).glShadeModel) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] == glFlat || p[0] == glSmooth {
            g.shadeModel = p[0]
        } else {
            g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// glAlphaFunc defines the fragment alpha comparison and clamped reference.
func (m *Machine) glAlphaFunc(p params) int {
    if m.glRecordScalar(p, (*Machine).glAlphaFunc) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if p[0] >= glNever && p[0] <= glAlways {
            g.alphaFunc, g.alphaRef = p[0], glClamp(glFloat(p[1]))
        } else {
            g.setError(glInvalidEnum)
        }
    }

    return unusedParam
}

// capabilityEnabled returns the value and validity of a server capability
// for both glIsEnabled and typed state queries.
func (g *glContext) capabilityEnabled(name int) (bool, bool) {
    switch name {
        case glFog:
            return g.fog.enabled, true

        case glDepthTest:
            return g.depthEnabled, true

        case glCullFaceCap:
            return g.cullEnabled, true

        case glAlphaTest:
            return g.alphaEnabled, true

        case glTextureGenS, glTextureGenT, glTextureGenR, glTextureGenQ:
            return g.texgen.active(name - glTextureGenS), true

        case glTexture2D:
            return g.texture.enabled, true

        case glBlend:
            return g.blend.enabled, true

        default:
            return g.lighting.isEnabled(name)
    }
}

// glIsEnabled reports only the capabilities implemented by this renderer.
func (m *Machine) glIsEnabled(p params) int {
    if g := m.glOutside(); g != nil {
        enabled, known := g.capabilityEnabled(p[0])

        if !known {
            g.setError(glInvalidEnum)
        } else if enabled {
            return pmTrue
        }
    }

    return pmFalse
}

// glColor3ubv reads RGB from the guest's byte array with bounds validation.
func (m *Machine) glColor3ubv(p params) int {
    if !m.guestBuffer(p[0], rgbPixelBytes, readAccess) {
        if g := m.glCurrent(); g != nil {
            g.setError(glInvalidValue)
        }

        return unusedParam
    }

    data := m.read(p[0], rgbPixelBytes)

    return m.glColor3ub(params{int(data[0]), int(data[1]), int(data[2])})
}

// glReadPixels copies RGB or RGBA unsigned-byte rows in bottom-left OpenGL
// order with the default pack alignment. Reject unsupported formats or ranges
// without writing any guest bytes.
func (m *Machine) glReadPixels(p params) int {
    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    g.finishHardware()

    x, y := int(int32(p[0])), int(int32(p[1]))
    width, height := int(int32(p[2])), int(int32(p[3]))

    if p[5] != glUnsignedByte || p[4] != glRGB && p[4] != glRGBAFormat {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    if x < 0 || y < 0 || width < 0 || height < 0 || x > g.buffer.Rect.Dx() ||
        y > g.buffer.Rect.Dy() || width > g.buffer.Rect.Dx() - x ||
        height > g.buffer.Rect.Dy() - y {
        g.setError(glInvalidValue)

        return unusedParam
    }

    if width == 0 || height == 0 {
        return unusedParam
    }

    channels := rgbPixelBytes

    if p[4] == glRGBAFormat {
        channels = rgbaPixelBytes
    }

    rowBytes := width * channels
    stride := (rowBytes + g.texture.pack - 1) & -g.texture.pack
    size := (height - 1) * stride + rowBytes

    if !m.guestBuffer(p[6], size, writeAccess) {
        g.setError(glInvalidValue)

        return unusedParam
    }

    //Preserve inter-row padding; the caller owns those bytes.
    for row := range height {
        data := make([]byte, rowBytes)

        for col := range width {
            ink := g.buffer.NRGBAAt(x + col, g.buffer.Rect.Dy() - 1 - y - row)
            offset := col * channels
            data[offset], data[offset + 1], data[offset + 2] = ink.R, ink.G, ink.B

            if channels == rgbaPixelBytes {
                data[offset + rgbAlphaOffset] = ink.A
            }
        }

        m.write(p[6] + row * stride, data)
    }

    return unusedParam
}

// OpenGL hint targets and quality choices from the original fixed-function
// API. Hints are advisory, and this renderer always uses perspective-correct
// interpolation.
const (
    glPerspectiveCorrectionHint = 0x0c50
    glPointSmoothHint           = 0x0c51
    glLineSmoothHint            = 0x0c52
    glPolygonSmoothHint         = 0x0c53
    glFogHint                   = 0x0c54
    glDontCare                  = 0x1100
    glFastest                   = 0x1101
    glNicest                    = 0x1102
)

// glHintState holds one preference per contiguous OpenGL 1.1 hint target.
type glHintState [glFogHint - glPerspectiveCorrectionHint + 1]int

// newGLHintState sets the initial preferences from OpenGL 1.1 table 6.18.
func newGLHintState() glHintState {
    var hints glHintState

    for i := range hints {
        hints[i] = glDontCare
    }

    return hints
}

// glHint records a queryable preference without enabling any capabilities.
// OpenGL 1.1 section 5.6 allows the rasterizer to ignore the preference.
func (m *Machine) glHint(p params) int {
    if m.glRecordScalar(p, (*Machine).glHint) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        target, mode := p[0], p[1]

        if target < glPerspectiveCorrectionHint || target > glFogHint ||
            mode < glDontCare || mode > glNicest {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        g.hints[target - glPerspectiveCorrectionHint] = mode
    }

    return unusedParam
}
