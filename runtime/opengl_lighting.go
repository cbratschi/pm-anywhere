package pm

import "math"

// IBM OpenGL 1.1 lighting and material enums from GL.H. The eight light
// sources have independent eye-space parameters and enable state.
const (
    glLightingCap           = 0x0b50
    glColorMaterialCap      = 0x0b57
    glNormalizeCap          = 0x0ba1
    glLight0                = 0x4000
    glLightCount            = 8
    glAmbient               = 0x1200
    glDiffuse               = 0x1201
    glSpecular              = 0x1202
    glPosition              = 0x1203
    glSpotDirection         = 0x1204
    glSpotExponent          = 0x1205
    glSpotCutoff            = 0x1206
    glConstantAttenuation   = 0x1207
    glLinearAttenuation     = 0x1208
    glQuadraticAttenuation  = 0x1209
    glEmission              = 0x1600
    glShininess             = 0x1601
    glAmbientAndDiffuse     = 0x1602
    glColorIndexes          = 0x1603
    glLightModelLocalViewer = 0x0b51
    glLightModelTwoSide     = 0x0b52
    glLightModelAmbient     = 0x0b53
    glMaxShininess          = 128
    glMaxSpotExponent       = 128
    glNoSpotCutoff          = 180
    glMaxSpotCutoff         = 90
    glVectorComponents      = 4
    glNormalComponents      = 3
)

// glMaterial retains one face's fixed-function material.
type glMaterial struct {
    ambient, diffuse, specular, emission glVector
    shininess                            float64
}

// glLight stores parameters captured in eye coordinates by glLight.
type glLight struct {
    enabled                                             bool
    ambient, diffuse, specular, position, spotDirection glVector
    spotExponent, spotCutoff                            float64
    constant, linear, quadratic                         float64
}

// glLightingState contains all per-context fixed-function lighting state.
type glLightingState struct {
    enabled, normalize, colorMaterial, localViewer, twoSide bool
    colorFace, colorMode                                    int
    normal, sceneAmbient                                    glVector
    front, back                                             glMaterial
    lights                                                  [glLightCount]glLight
}

// newGLLighting initializes the standard GL 1.1 defaults, including the
// first light's white diffuse/specular and inactive lighting.
func newGLLighting() glLightingState {
    material := glMaterial{
        ambient:  glVector{0.2, 0.2, 0.2, 1},
        diffuse:  glVector{0.8, 0.8, 0.8, 1},
        specular: glVector{0, 0, 0, 1},
        emission: glVector{0, 0, 0, 1},
    }
    state := glLightingState{
        normal:       glVector{0, 0, 1, 0},
        sceneAmbient: glVector{0.2, 0.2, 0.2, 1},
        front:        material, back: material,
        colorFace: glFrontAndBack, colorMode: glAmbientAndDiffuse,
    }

    for i := range state.lights {
        state.lights[i] = glLight{
            ambient:       glVector{0, 0, 0, 1},
            diffuse:       glVector{0, 0, 0, 1},
            specular:      glVector{0, 0, 0, 1},
            position:      glVector{0, 0, 1, 0},
            spotDirection: glVector{0, 0, -1, 0},
            spotCutoff:    glNoSpotCutoff, constant: 1,
        }
    }

    state.lights[0].diffuse = glVector{1, 1, 1, 1}
    state.lights[0].specular = glVector{1, 1, 1, 1}

    return state
}

// capability enables/disables a supported lighting bit and tracks current
// color immediately when GL_COLOR_MATERIAL becomes enabled.
func (s *glLightingState) capability(capability int, enabled bool, color glVector) bool {
    switch capability {
        case glLightingCap:
            s.enabled = enabled

        case glNormalizeCap:
            s.normalize = enabled

        case glColorMaterialCap:
            s.colorMaterial = enabled

            s.trackColor(color)

        default:
            index := capability - glLight0

            if index < 0 || index >= len(s.lights) {
                return false
            }

            s.lights[index].enabled = enabled
    }

    return true
}

// isEnabled returns the value and validity of a lighting capability.
func (s *glLightingState) isEnabled(capability int) (bool, bool) {
    switch capability {
        case glLightingCap:
            return s.enabled, true

        case glNormalizeCap:
            return s.normalize, true

        case glColorMaterialCap:
            return s.colorMaterial, true

        default:
            index := capability - glLight0

            if index >= 0 && index < len(s.lights) {
                return s.lights[index].enabled, true
            }
    }

    return false, false
}

// glMaterialFace accepts the GL face selectors used by material updates.
func glMaterialFace(face int) bool {
    return face == glFront || face == glBack || face == glFrontAndBack
}

// glMaterialSize determines the ABI argument width before a guest read.
// Color indexes belong to unsupported indexed visuals, not RGBA lighting.
func glMaterialSize(name int) int {
    switch name {
        case glShininess:
            return 1

        case glAmbient, glDiffuse, glSpecular, glEmission, glAmbientAndDiffuse:
            return glVectorComponents
    }

    return 0
}

// glLightSize determines the exact GLfloat count of a light parameter.
func glLightSize(name int) int {
    switch name {
        case glAmbient, glDiffuse, glSpecular, glPosition:
            return glVectorComponents

        case glSpotDirection:
            return glNormalComponents

        case glSpotExponent, glSpotCutoff, glConstantAttenuation, glLinearAttenuation, glQuadraticAttenuation:
            return 1
    }

    return 0
}

// glLightModelSize returns the parameter count for global lighting state.
func glLightModelSize(name int) int {
    switch name {
        case glLightModelAmbient:
            return glVectorComponents

        case glLightModelLocalViewer, glLightModelTwoSide:
            return 1
    }

    return 0
}

// glReadFloats validates exactly the required mapped guest words. In
// particular, a scalar at the last word of a page must not read four words.
func (m *Machine) glReadFloats(g *glContext, address, count int) (glVector, bool) {
    if count <= 0 || count > glVectorComponents {
        g.setError(glInvalidEnum)

        return glVector{}, false
    }

    if !m.guestBuffer(address, count * dwordBytes, readAccess) {
        g.setError(glInvalidValue)

        return glVector{}, false
    }

    bytes := m.read(address, count * dwordBytes)

    var v glVector

    for i := range count {
        v[i] = float64(math.Float32frombits(le.Uint32(bytes[i * dwordBytes:])))
    }

    return v, true
}

// glWriteFloats validates exactly the guest output span before writing.
func (m *Machine) glWriteFloats(g *glContext, address, count int, v glVector) {
    if !m.guestBuffer(address, count * dwordBytes, writeAccess) {
        g.setError(glInvalidValue)

        return
    }

    words := make([]int, count)

    for i := range count {
        words[i] = int(math.Float32bits(float32(v[i])))
    }

    m.words(address, words...)
}

// updateMaterial stores the selected material parameter without mixing faces.
func (material *glMaterial) updateMaterial(name int, v glVector) {
    switch name {
        case glAmbient:
            material.ambient = v

        case glDiffuse:
            material.diffuse = v

        case glAmbientAndDiffuse:
            material.ambient, material.diffuse = v, v

        case glSpecular:
            material.specular = v

        case glEmission:
            material.emission = v

        case glShininess:
            material.shininess = v[0]
    }
}

// assignMaterial applies a material parameter to the requested face(s).
func (s *glLightingState) assignMaterial(face, name int, v glVector) {
    if face != glBack {
        s.front.updateMaterial(name, v)
    }

    if face != glFront {
        s.back.updateMaterial(name, v)
    }
}

// trackColor applies GL_COLOR_MATERIAL tracking to the selected faces.
func (s *glLightingState) trackColor(v glVector) {
    if s.colorMaterial {
        s.assignMaterial(s.colorFace, s.colorMode, v)
    }
}

// glMaterialValue checks face, parameter, and shininess before applying.
// glMaterial is one of the legal calls inside glBegin/glEnd.
func (g *glContext) glMaterialValue(face, name int, v glVector) {
    if !glMaterialFace(face) || glMaterialSize(name) == 0 {
        g.setError(glInvalidEnum)

        return
    }

    if name == glShininess && !(v[0] >= 0 && v[0] <= glMaxShininess) {
        g.setError(glInvalidValue)

        return
    }

    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glCurrent(); current != nil {
            current.glMaterialValue(face, name, v)
        }
    }) {
        return
    }

    g.lighting.assignMaterial(face, name, v)
}

// glMaterialfv reads a parameter of the IBM-specified width.
func (m *Machine) glMaterialfv(p params) int {
    if g := m.glCurrent(); g != nil {
        if !glMaterialFace(p[0]) {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        if value, ok := m.glReadFloats(g, p[2], glMaterialSize(p[1])); ok {
            g.glMaterialValue(p[0], p[1], value)
        }
    }

    return unusedParam
}

// glMaterialf accepts only the scalar shininess parameter.
func (m *Machine) glMaterialf(p params) int {
    if g := m.glCurrent(); g != nil {
        if glMaterialSize(p[1]) != 1 {
            g.setError(glInvalidEnum)
        } else {
            g.glMaterialValue(p[0], p[1], glVector{glFloat(p[2])})
        }
    }

    return unusedParam
}

// glGetMaterialfv retrieves one face's material parameter.
func (m *Machine) glGetMaterialfv(p params) int {
    if g := m.glOutside(); g != nil {
        if p[0] != glFront && p[0] != glBack {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        material := g.lighting.front

        if p[0] == glBack {
            material = g.lighting.back
        }

        var value glVector

        switch p[1] {
            case glAmbient:
                value = material.ambient

            case glDiffuse:
                value = material.diffuse

            case glSpecular:
                value = material.specular

            case glEmission:
                value = material.emission

            case glShininess:
                value[0] = material.shininess

            default:
                g.setError(glInvalidEnum)

                return unusedParam
        }

        m.glWriteFloats(g, p[2], glMaterialSize(p[1]), value)
    }

    return unusedParam
}

// glColorMaterial chooses the material target controlled by subsequent color
// calls, then immediately tracks the current color if already enabled.
func (m *Machine) glColorMaterial(p params) int {
    if m.glRecordScalar(p, (*Machine).glColorMaterial) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        if !glMaterialFace(p[0]) || glMaterialSize(p[1]) != glVectorComponents {
            g.setError(glInvalidEnum)
        } else {
            g.lighting.colorFace, g.lighting.colorMode = p[0], p[1]

            g.lighting.trackColor(g.currentColor)
        }
    }

    return unusedParam
}

// glNormal3f captures a current model-space normal.
func (m *Machine) glNormal3f(p params) int {
    return m.glSetNormal(glVector{glFloat(p[0]), glFloat(p[1]), glFloat(p[2]), 0})
}

// glSetNormal stores the decoded normal, including compiled array values.
func (m *Machine) glSetNormal(v glVector) int {
    if g := m.glCurrent(); g != nil {
        if g.compiling() && g.record(func(m *Machine) { m.glSetNormal(v) }) {
            return unusedParam
        }

        //normals are directions even when decoded with a default homogeneous coordinate
        v[glNormalComponents] = 0
        g.lighting.normal = v
    }

    return unusedParam
}

// glDot computes the spatial dot product (ignoring homogeneous w).
func glDot(a, b glVector) float64 {
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
}

// glNormalTransform applies the inverse-transpose of the upper 3x3
// modelview matrix. Columns of the cofactor matrix are cross products.
func glNormalTransform(matrix glMatrix, v glVector) glVector {
    x := glVector{matrix[0], matrix[1], matrix[2], 0}
    y := glVector{matrix[4], matrix[5], matrix[6], 0}
    z := glVector{matrix[8], matrix[9], matrix[10], 0}
    a, b, c := glCross(y, z), glCross(z, x), glCross(x, y)
    det := glDot(x, a)

    if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
        return glVector{}
    }

    return glVector{
        (a[0] * v[0] + b[0] * v[1] + c[0] * v[2]) / det,
        (a[1] * v[0] + b[1] * v[1] + c[1] * v[2]) / det,
        (a[2] * v[0] + b[2] * v[1] + c[2] * v[2]) / det,
        0,
    }
}

// glLightValue stores the light position and direction at the time the
// command executes, using the current modelview irrespective of matrix mode.
func (g *glContext) glLightValue(index, name int, v glVector) {
    if g.compiling() && g.record(func(m *Machine) {
        if current := m.glOutside(); current != nil {
            current.glLightValue(index, name, v)
        }
    }) {
        return
    }

    light := &g.lighting.lights[index]
    model := g.model[len(g.model) - 1]

    switch name {
        case glAmbient:
            light.ambient = v

        case glDiffuse:
            light.diffuse = v

        case glSpecular:
            light.specular = v

        case glPosition:
            light.position = model.vector(v)

        case glSpotDirection:
            light.spotDirection = glNormalTransform(model, v)

        case glSpotExponent:
            if !(v[0] >= 0 && v[0] <= glMaxSpotExponent) {
                g.setError(glInvalidValue)

                return
            }

            light.spotExponent = v[0]

        case glSpotCutoff:
            if !(v[0] >= 0 && v[0] <= glMaxSpotCutoff || v[0] == glNoSpotCutoff) {
                g.setError(glInvalidValue)

                return
            }

            light.spotCutoff = v[0]

        case glConstantAttenuation, glLinearAttenuation, glQuadraticAttenuation:
            if !(v[0] >= 0) {
                g.setError(glInvalidValue)

                return
            }

            switch name {
                case glConstantAttenuation:
                    light.constant = v[0]

                case glLinearAttenuation:
                    light.linear = v[0]

                case glQuadraticAttenuation:
                    light.quadratic = v[0]
            }
    }
}

// glLightfv validates the light name and exact parameter width.
func (m *Machine) glLightfv(p params) int {
    if g := m.glOutside(); g != nil {
        index := p[0] - glLight0

        if index < 0 || index >= len(g.lighting.lights) {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        if v, ok := m.glReadFloats(g, p[2], glLightSize(p[1])); ok {
            g.glLightValue(index, p[1], v)
        }
    }

    return unusedParam
}

// glLightf handles the scalar light parameters only.
func (m *Machine) glLightf(p params) int {
    if g := m.glOutside(); g != nil {
        index := p[0] - glLight0

        if index < 0 || index >= len(g.lighting.lights) || glLightSize(p[1]) != 1 {
            g.setError(glInvalidEnum)
        } else {
            g.glLightValue(index, p[1], glVector{glFloat(p[2])})
        }
    }

    return unusedParam
}

// glGetLightfv copies stored eye-space light parameters to the guest.
func (m *Machine) glGetLightfv(p params) int {
    if g := m.glOutside(); g != nil {
        index := p[0] - glLight0

        if index < 0 || index >= len(g.lighting.lights) {
            g.setError(glInvalidEnum)

            return unusedParam
        }

        light := g.lighting.lights[index]

        var v glVector

        switch p[1] {
            case glAmbient:
                v = light.ambient

            case glDiffuse:
                v = light.diffuse

            case glSpecular:
                v = light.specular

            case glPosition:
                v = light.position

            case glSpotDirection:
                v = light.spotDirection

            case glSpotExponent:
                v[0] = light.spotExponent

            case glSpotCutoff:
                v[0] = light.spotCutoff

            case glConstantAttenuation:
                v[0] = light.constant

            case glLinearAttenuation:
                v[0] = light.linear

            case glQuadraticAttenuation:
                v[0] = light.quadratic

            default:
                g.setError(glInvalidEnum)

                return unusedParam
        }

        m.glWriteFloats(g, p[2], glLightSize(p[1]), v)
    }

    return unusedParam
}

// glLightModelValue sets global lighting environment parameters.
func (s *glLightingState) glLightModelValue(name int, v glVector) {
    switch name {
        case glLightModelAmbient:
            s.sceneAmbient = v

        case glLightModelLocalViewer:
            s.localViewer = v[0] != 0

        case glLightModelTwoSide:
            s.twoSide = v[0] != 0
    }
}

// glLightModelf applies a scalar lighting model attribute.
func (m *Machine) glLightModelf(p params) int {
    if g := m.glOutside(); g != nil {
        if glLightModelSize(p[0]) != 1 {
            g.setError(glInvalidEnum)
        } else {
            m.glSetLightModel(p[0], glVector{glFloat(p[1])})
        }
    }

    return unusedParam
}

// glLightModelfv reads either RGBA ambient or a single lighting model float.
func (m *Machine) glLightModelfv(p params) int {
    if g := m.glOutside(); g != nil {
        if v, ok := m.glReadFloats(g, p[1], glLightModelSize(p[0])); ok {
            m.glSetLightModel(p[0], v)
        }
    }

    return unusedParam
}

// glSetLightModel retains a decoded light-model parameter for list replay.
func (m *Machine) glSetLightModel(name int, v glVector) {
    if g := m.glOutside(); g != nil {
        if g.compiling() && g.record(func(m *Machine) { m.glSetLightModel(name, v) }) {
            return
        }

        g.lighting.glLightModelValue(name, v)
    }
}

// glSpatial converts homogeneous eye-space position into spatial coordinates.
func glSpatial(p glVector) glVector {
    if p[3] != 0 {
        return glVector{p[0] / p[3], p[1] / p[3], p[2] / p[3], 0}
    }

    return p
}

// direction finds the eye-space light vector and attenuation
// at a vertex. Directional lights bypass spot/distance calculations.
func (light *glLight) direction(eye glVector) (glVector, float64) {
    if light.position[3] == 0 {
        return glUnit(light.position), 1
    }

    origin := glSpatial(light.position)
    direction := glVector{origin[0] - eye[0], origin[1] - eye[1], origin[2] - eye[2], 0}
    distance := math.Sqrt(glDot(direction, direction))
    unit := glUnit(direction)
    denominator := light.constant + light.linear * distance + light.quadratic * distance * distance

    if denominator <= 0 || math.IsNaN(denominator) || math.IsInf(denominator, 0) {
        return unit, 0
    }

    attenuation := 1 / denominator

    if light.spotCutoff != glNoSpotCutoff {
        const halfTurn = 180

        directionFromLight := glVector{-unit[0], -unit[1], -unit[2], 0}
        dot := glDot(glUnit(light.spotDirection), directionFromLight)

        if dot < math.Cos(light.spotCutoff * math.Pi / halfTurn) || dot < 0 {
            return unit, 0
        }

        attenuation *= math.Pow(dot, light.spotExponent)
    }

    return unit, attenuation
}

// illuminate computes fixed-function per-vertex ambient/diffuse/specular
// lighting in eye coordinates and preserves the material's diffuse alpha.
func (s *glLightingState) illuminate(material glMaterial, eye, normal glVector) glVector {
    result := glVector{0, 0, 0, glClamp(material.diffuse[3])}
    viewer := glVector{0, 0, 1, 0}

    if s.localViewer {
        viewer = glUnit(glVector{-eye[0], -eye[1], -eye[2], 0})
    }

    for i := range rgbPixelBytes {
        result[i] = material.emission[i] + s.sceneAmbient[i] * material.ambient[i]
    }

    //read in place so disabled lights cost only an enable check per vertex
    for index := range s.lights {
        light := &s.lights[index]

        if !light.enabled {
            continue
        }

        direction, attenuation := light.direction(eye)
        diffuse := max(0, glDot(normal, direction))
        specular := 0.0

        if diffuse > 0 {
            half := glUnit(glVector{direction[0] + viewer[0], direction[1] + viewer[1], direction[2] + viewer[2], 0})
            specular = math.Pow(max(0, glDot(normal, half)), material.shininess)
        }

        for i := range rgbPixelBytes {
            result[i] += attenuation * (material.ambient[i] * light.ambient[i] +
                diffuse * material.diffuse[i] * light.diffuse[i] + specular * material.specular[i] * light.specular[i])
        }
    }

    for i := range rgbPixelBytes {
        result[i] = glClamp(result[i])
    }

    return result
}

// vertexColor calculates front/back colors during vertex submission, so
// later changes to lights/materials do not retroactively alter earlier
// vertices. Points and lines use the front color.
func (s *glLightingState) vertexColor(eye glVector, model glMatrix, current glVector) (glVector, glVector) {
    if !s.enabled {
        //clamp generated vertex colors before interpolation, preserving GL_CURRENT_COLOR
        for i, channel := range current {
            current[i] = glClamp(channel)
        }

        return current, current
    }

    normal := glNormalTransform(model, s.normal)

    if s.normalize {
        normal = glUnit(normal)
    }

    eye = glSpatial(eye)
    front := s.illuminate(s.front, eye, normal)
    back := front

    if s.twoSide {
        back = s.illuminate(s.back, eye, glVector{-normal[0], -normal[1], -normal[2], 0})
    }

    return front, back
}
