package pm

import (
    "image"
    "image/color"
    "math"
    "time"
)

// registerOpenGL binds the published ordinal/name pairs from the resident and
// nonresident name tables of IBM OpenGL 1.1 Gold OPENGL.DLL (1997-10-02).
// This subset is not an assertion of complete OpenGL 1.1 compliance.
func (c exportCatalog) registerOpenGL() {
    gl := c.module("OPENGL")

    gl.add(10, "glTexImage2D", (*Machine).glTexImage2D)
    gl.add(11, "glTexCoord1d", glImmediate{glTextureCoordArray, glScalarComponents, glDoubleType}.scalar)
    gl.add(12, "glTexCoord1f", glImmediate{glTextureCoordArray, glScalarComponents, glFloatType}.scalar)
    gl.add(13, "glTexCoord1i", glImmediate{glTextureCoordArray, glScalarComponents, glInt}.scalar)
    gl.add(14, "glTexCoord2d", glImmediate{glTextureCoordArray, glPairComponents, glDoubleType}.scalar)
    gl.add(15, "glTexCoord2f", (*Machine).glTexCoord2f)
    gl.add(16, "glTexCoord2i", glImmediate{glTextureCoordArray, glPairComponents, glInt}.scalar)
    gl.add(17, "glTexCoord1s", glImmediate{glTextureCoordArray, glScalarComponents, glShort}.scalar)
    gl.add(18, "glTexCoord3d", glImmediate{glTextureCoordArray, glTripleComponents, glDoubleType}.scalar)
    gl.add(19, "glTexCoord3f", glImmediate{glTextureCoordArray, glTripleComponents, glFloatType}.scalar)
    gl.add(20, "glTexCoord3i", glImmediate{glTextureCoordArray, glTripleComponents, glInt}.scalar)
    gl.add(21, "glTexCoord2s", glImmediate{glTextureCoordArray, glPairComponents, glShort}.scalar)
    gl.add(22, "glTexCoord4d", glImmediate{glTextureCoordArray, glVectorComponents, glDoubleType}.scalar)
    gl.add(23, "glTexCoord4f", glImmediate{glTextureCoordArray, glVectorComponents, glFloatType}.scalar)
    gl.add(24, "glTexCoord4i", glImmediate{glTextureCoordArray, glVectorComponents, glInt}.scalar)
    gl.add(25, "glTexCoord3s", glImmediate{glTextureCoordArray, glTripleComponents, glShort}.scalar)
    gl.add(28, "glTexCoord4s", glImmediate{glTextureCoordArray, glVectorComponents, glShort}.scalar)
    gl.add(31, "glAlphaFunc", (*Machine).glAlphaFunc)
    gl.add(32, "glIsEnabled", (*Machine).glIsEnabled)
    gl.add(33, "glBlendFunc", (*Machine).glBlendFunc)
    gl.add(34, "glNormal3bv", glImmediate{glNormalArray, glNormalComponents, glByte}.vector)
    gl.add(35, "glNormal3dv", glImmediate{glNormalArray, glNormalComponents, glDoubleType}.vector)
    gl.add(36, "glDepthFunc", (*Machine).glDepthFunc)
    gl.add(38, "glNormal3fv", glImmediate{glNormalArray, glNormalComponents, glFloatType}.vector)
    gl.add(40, "glNormal3iv", glImmediate{glNormalArray, glNormalComponents, glInt}.vector)
    gl.add(42, "glFrontFace", (*Machine).glFrontFace)
    gl.add(43, "glTexCoord1dv", glImmediate{glTextureCoordArray, glScalarComponents, glDoubleType}.vector)
    gl.add(44, "glTexCoord1fv", glImmediate{glTextureCoordArray, glScalarComponents, glFloatType}.vector)
    gl.add(45, "glTexCoord1iv", glImmediate{glTextureCoordArray, glScalarComponents, glInt}.vector)
    gl.add(46, "glTexCoord2dv", glImmediate{glTextureCoordArray, glPairComponents, glDoubleType}.vector)
    gl.add(47, "glTexCoord2fv", glImmediate{glTextureCoordArray, glPairComponents, glFloatType}.vector)
    gl.add(48, "glTexCoord2iv", glImmediate{glTextureCoordArray, glPairComponents, glInt}.vector)
    gl.add(49, "glTexCoord1sv", glImmediate{glTextureCoordArray, glScalarComponents, glShort}.vector)
    gl.add(50, "glTexCoord3dv", glImmediate{glTextureCoordArray, glTripleComponents, glDoubleType}.vector)
    gl.add(51, "glDepthMask", (*Machine).glDepthMask)
    gl.add(52, "glTexCoord3fv", glImmediate{glTextureCoordArray, glTripleComponents, glFloatType}.vector)
    gl.add(53, "glTexCoord3iv", glImmediate{glTextureCoordArray, glTripleComponents, glInt}.vector)
    gl.add(55, "glTexCoord2sv", glImmediate{glTextureCoordArray, glPairComponents, glShort}.vector)
    gl.add(56, "glNormal3sv", glImmediate{glNormalArray, glNormalComponents, glShort}.vector)
    gl.add(57, "glTexCoord4dv", glImmediate{glTextureCoordArray, glVectorComponents, glDoubleType}.vector)
    gl.add(58, "glTexCoord4fv", glImmediate{glTextureCoordArray, glVectorComponents, glFloatType}.vector)
    gl.add(59, "glTexCoord4iv", glImmediate{glTextureCoordArray, glVectorComponents, glInt}.vector)
    gl.add(60, "glTexCoord3sv", glImmediate{glTextureCoordArray, glTripleComponents, glShort}.vector)
    gl.add(62, "glTexCoord4sv", glImmediate{glTextureCoordArray, glVectorComponents, glShort}.vector)
    gl.add(63, "glMaterialf", (*Machine).glMaterialf)
    gl.add(66, "glShadeModel", (*Machine).glShadeModel)
    gl.add(71, "glColor3ubv", glImmediate{glColorArray, glTripleComponents, glUnsignedByte}.vector)
    gl.add(72, "glColor4ubv", glImmediate{glColorArray, glVectorComponents, glUnsignedByte}.vector)
    gl.add(73, "glVertex2dv", glImmediate{glVertexArray, glPairComponents, glDoubleType}.vector)
    gl.add(74, "glVertex3dv", glImmediate{glVertexArray, glTripleComponents, glDoubleType}.vector)
    gl.add(75, "glVertex4dv", glImmediate{glVertexArray, glVectorComponents, glDoubleType}.vector)
    gl.add(76, "glGetDoublev", (*Machine).glGetDoublev)
    gl.add(77, "glVertex2fv", glImmediate{glVertexArray, glPairComponents, glFloatType}.vector)
    gl.add(78, "glVertex3fv", glImmediate{glVertexArray, glTripleComponents, glFloatType}.vector)
    gl.add(81, "glVertex4fv", glImmediate{glVertexArray, glVectorComponents, glFloatType}.vector)
    gl.add(82, "glColor3uiv", glImmediate{glColorArray, glTripleComponents, glUnsignedInt}.vector)
    gl.add(83, "glColor4uiv", glImmediate{glColorArray, glVectorComponents, glUnsignedInt}.vector)
    gl.add(84, "glVertex2iv", glImmediate{glVertexArray, glPairComponents, glInt}.vector)
    gl.add(85, "glVertex3iv", glImmediate{glVertexArray, glTripleComponents, glInt}.vector)
    gl.add(87, "glVertex4iv", glImmediate{glVertexArray, glVectorComponents, glInt}.vector)
    gl.add(89, "glGetString", (*Machine).glGetString)
    gl.add(91, "glClearAccum", (*Machine).glClearAccum)
    gl.add(92, "glGetLightfv", (*Machine).glGetLightfv)
    gl.add(93, "glGetFloatv", (*Machine).glGetFloatv)
    gl.add(96, "glClearColor", (*Machine).glClearColor)
    gl.add(98, "glColor3usv", glImmediate{glColorArray, glTripleComponents, glUnsignedShort}.vector)
    gl.add(100, "glColor4usv", glImmediate{glColorArray, glVectorComponents, glUnsignedShort}.vector)
    gl.add(101, "glPopMatrix", (*Machine).glPopMatrix)
    gl.add(103, "glVertex2sv", glImmediate{glVertexArray, glPairComponents, glShort}.vector)
    gl.add(104, "glVertex3sv", glImmediate{glVertexArray, glTripleComponents, glShort}.vector)
    gl.add(105, "glVertex4sv", glImmediate{glVertexArray, glVectorComponents, glShort}.vector)
    gl.add(106, "glDrawArrays", (*Machine).glDrawArrays)
    gl.add(109, "glMatrixMode", (*Machine).glMatrixMode)
    gl.add(110, "glMaterialfv", (*Machine).glMaterialfv)
    gl.add(113, "glClearDepth", (*Machine).glClearDepth)
    gl.add(122, "glReadPixels", (*Machine).glReadPixels)
    gl.add(126, "glTranslated", (*Machine).glTranslated)
    gl.add(127, "glTranslatef", (*Machine).glTranslatef)
    gl.add(128, "glPushMatrix", (*Machine).glPushMatrix)
    gl.add(130, "glGetBooleanv", (*Machine).glGetBooleanv)
    gl.add(133, "glGetIntegerv", (*Machine).glGetIntegerv)
    gl.add(136, "glLightModelf", (*Machine).glLightModelf)
    gl.add(138, "glGetTexGendv", (*Machine).glGetTexGendv)
    gl.add(140, "glGetTexGenfv", (*Machine).glGetTexGenfv)
    gl.add(141, "glGetTexGeniv", (*Machine).glGetTexGeniv)
    gl.add(142, "glLoadMatrixd", (*Machine).glLoadMatrixd)
    gl.add(143, "glLoadMatrixf", (*Machine).glLoadMatrixf)
    gl.add(144, "pglIsIndirect", (*Machine).pglIsIndirect)
    gl.add(149, "glDeleteLists", (*Machine).glDeleteLists)
    gl.add(161, "glGenTextures", (*Machine).glGenTextures)
    gl.add(162, "glMultMatrixd", (*Machine).glMultMatrixd)
    gl.add(163, "glPolygonMode", (*Machine).glPolygonMode)
    gl.add(164, "glMultMatrixf", (*Machine).glMultMatrixf)
    gl.add(167, "glBindTexture", (*Machine).glBindTexture)
    gl.add(173, "glPixelStorei", (*Machine).glPixelStorei)
    gl.add(187, "glDrawElements", (*Machine).glDrawElements)
    gl.add(192, "glLightModelfv", (*Machine).glLightModelfv)
    gl.add(193, "pglSwapBuffers", (*Machine).pglSwapBuffers)
    gl.add(195, "glArrayElement", (*Machine).glArrayElement)
    gl.add(196, "glGetTexLevelParameteriv", (*Machine).glGetTexLevelParameteriv)
    gl.add(197, "glColorPointer", (*Machine).glColorPointer)
    gl.add(198, "pglMakeCurrent", (*Machine).pglMakeCurrent)
    gl.add(200, "glLoadIdentity", (*Machine).glLoadIdentity)
    gl.add(215, "gluPerspective", (*Machine).gluPerspective)
    gl.add(219, "glEnd", (*Machine).glEnd)
    gl.add(226, "glColorMaterial", (*Machine).glColorMaterial)
    gl.add(227, "glFogf", (*Machine).glFogf)
    gl.add(228, "glTexParameterf", (*Machine).glTexParameterf)
    gl.add(229, "glFogi", (*Machine).glFogi)
    gl.add(230, "glGetMaterialfv", (*Machine).glGetMaterialfv)
    gl.add(231, "glTexParameteri", (*Machine).glTexParameteri)
    gl.add(232, "pglChooseConfig", (*Machine).pglChooseConfig)
    gl.add(235, "glNormalPointer", (*Machine).glNormalPointer)
    gl.add(237, "glHint", (*Machine).glHint)
    gl.add(245, "pglCreateContext", (*Machine).pglCreateContext)
    gl.add(246, "pglQueryConfigs", (*Machine).pglQueryConfigs)
    gl.add(248, "glVertexPointer", (*Machine).glVertexPointer)
    gl.add(252, "glDeleteTextures", (*Machine).glDeleteTextures)
    gl.add(262, "pglDestroyContext", (*Machine).pglDestroyContext)
    gl.add(266, "glTexCoordPointer", (*Machine).glTexCoordPointer)
    gl.add(275, "glBegin", (*Machine).glBegin)
    gl.add(276, "glClear", (*Machine).glClear)
    gl.add(277, "glAccum", (*Machine).glAccum)
    gl.add(279, "pglQueryCapability", (*Machine).pglQueryCapability)
    gl.add(281, "glFlush", (*Machine).glFlush)
    gl.add(282, "glEnable", (*Machine).glEnable)
    gl.add(284, "glFogfv", (*Machine).glFogfv)
    gl.add(286, "glFogiv", (*Machine).glFogiv)
    gl.add(289, "glOrtho", (*Machine).glOrtho)
    gl.add(290, "glScaled", (*Machine).glScaled)
    gl.add(291, "glScalef", (*Machine).glScalef)
    gl.add(293, "glFinish", (*Machine).glFinish)
    gl.add(299, "glDisable", (*Machine).glDisable)
    gl.add(301, "glLightf", (*Machine).glLightf)
    gl.add(303, "glIsList", (*Machine).glIsList)
    gl.add(308, "glColor3b", glImmediate{glColorArray, glTripleComponents, glByte}.scalar)
    gl.add(309, "glColor4b", glImmediate{glColorArray, glVectorComponents, glByte}.scalar)
    gl.add(310, "glColor3d", glImmediate{glColorArray, glTripleComponents, glDoubleType}.scalar)
    gl.add(311, "glColor4d", glImmediate{glColorArray, glVectorComponents, glDoubleType}.scalar)
    gl.add(313, "glColor3f", (*Machine).glColor3f)
    gl.add(314, "glColor4f", (*Machine).glColor4f)
    gl.add(315, "glColor3i", glImmediate{glColorArray, glTripleComponents, glInt}.scalar)
    gl.add(316, "glEndList", (*Machine).glEndList)
    gl.add(317, "glColor4i", glImmediate{glColorArray, glVectorComponents, glInt}.scalar)
    gl.add(318, "glColor3s", glImmediate{glColorArray, glTripleComponents, glShort}.scalar)
    gl.add(319, "glColor4s", glImmediate{glColorArray, glVectorComponents, glShort}.scalar)
    gl.add(321, "glTexGend", (*Machine).glTexGend)
    gl.add(322, "glTexGenf", (*Machine).glTexGenf)
    gl.add(323, "glTexGeni", (*Machine).glTexGeni)
    gl.add(326, "glNewList", (*Machine).glNewList)
    gl.add(332, "glLightfv", (*Machine).glLightfv)
    gl.add(335, "glRotated", (*Machine).glRotated)
    gl.add(336, "glTexEnvf", (*Machine).glTexEnvf)
    gl.add(337, "glRotatef", (*Machine).glRotatef)
    gl.add(338, "glTexEnvi", (*Machine).glTexEnvi)
    gl.add(339, "glFrustum", (*Machine).glFrustum)
    gl.add(340, "gluLookAt", (*Machine).gluLookAt)
    gl.add(344, "glNormal3b", glImmediate{glNormalArray, glNormalComponents, glByte}.scalar)
    gl.add(345, "glNormal3d", glImmediate{glNormalArray, glNormalComponents, glDoubleType}.scalar)
    gl.add(347, "glNormal3f", (*Machine).glNormal3f)
    gl.add(348, "glNormal3i", glImmediate{glNormalArray, glNormalComponents, glInt}.scalar)
    gl.add(349, "glCullFace", (*Machine).glCullFace)
    gl.add(350, "glNormal3s", glImmediate{glNormalArray, glNormalComponents, glShort}.scalar)
    gl.add(351, "glEnableClientState", (*Machine).glEnableClientState)
    gl.add(352, "glColor3ub", (*Machine).glColor3ub)
    gl.add(353, "glColor4ub", glImmediate{glColorArray, glVectorComponents, glUnsignedByte}.scalar)
    gl.add(357, "glVertex2d", (*Machine).glVertex2d)
    gl.add(358, "glVertex3d", (*Machine).glVertex3d)
    gl.add(360, "glVertex4d", glImmediate{glVertexArray, glVectorComponents, glDoubleType}.scalar)
    gl.add(361, "glVertex2f", (*Machine).glVertex2f)
    gl.add(362, "glVertex3f", (*Machine).glVertex3f)
    gl.add(363, "glVertex4f", (*Machine).glVertex4f)
    gl.add(365, "glColor3ui", glImmediate{glColorArray, glTripleComponents, glUnsignedInt}.scalar)
    gl.add(366, "glColor4ui", glImmediate{glColorArray, glVectorComponents, glUnsignedInt}.scalar)
    gl.add(367, "gluOrtho2D", (*Machine).gluOrtho2D)
    gl.add(368, "glVertex2i", glImmediate{glVertexArray, glPairComponents, glInt}.scalar)
    gl.add(369, "glVertex3i", (*Machine).glVertex3i)
    gl.add(370, "glVertex4i", glImmediate{glVertexArray, glVectorComponents, glInt}.scalar)
    gl.add(371, "glColor3bv", glImmediate{glColorArray, glTripleComponents, glByte}.vector)
    gl.add(372, "glColor4bv", glImmediate{glColorArray, glVectorComponents, glByte}.vector)
    gl.add(373, "glColor3dv", glImmediate{glColorArray, glTripleComponents, glDoubleType}.vector)
    gl.add(374, "glColor4dv", glImmediate{glColorArray, glVectorComponents, glDoubleType}.vector)
    gl.add(375, "glCallList", (*Machine).glCallList)
    gl.add(376, "glColor3fv", glImmediate{glColorArray, glTripleComponents, glFloatType}.vector)
    gl.add(377, "glColor4fv", glImmediate{glColorArray, glVectorComponents, glFloatType}.vector)
    gl.add(379, "glColor3iv", glImmediate{glColorArray, glTripleComponents, glInt}.vector)
    gl.add(380, "glColor4iv", glImmediate{glColorArray, glVectorComponents, glInt}.vector)
    gl.add(381, "glColor3us", glImmediate{glColorArray, glTripleComponents, glUnsignedShort}.scalar)
    gl.add(382, "glColor4us", glImmediate{glColorArray, glVectorComponents, glUnsignedShort}.scalar)
    gl.add(384, "glGenLists", (*Machine).glGenLists)
    gl.add(385, "glVertex2s", glImmediate{glVertexArray, glPairComponents, glShort}.scalar)
    gl.add(386, "glVertex3s", glImmediate{glVertexArray, glTripleComponents, glShort}.scalar)
    gl.add(387, "glColor3sv", glImmediate{glColorArray, glTripleComponents, glShort}.vector)
    gl.add(388, "glColor4sv", glImmediate{glColorArray, glVectorComponents, glShort}.vector)
    gl.add(389, "glVertex4s", glImmediate{glVertexArray, glVectorComponents, glShort}.scalar)
    gl.add(390, "glDisableClientState", (*Machine).glDisableClientState)
    gl.add(392, "glGetError", (*Machine).glGetError)
    gl.add(393, "glTexGendv", (*Machine).glTexGendv)
    gl.add(394, "glTexGenfv", (*Machine).glTexGenfv)
    gl.add(396, "glTexGeniv", (*Machine).glTexGeniv)
    gl.add(398, "pglGetCurrentWindow", (*Machine).pglGetCurrentWindow)
    gl.add(400, "glGetTexParameteriv", (*Machine).glGetTexParameteriv)
    gl.add(408, "pglGetCurrentContext", (*Machine).pglGetCurrentContext)
    gl.add(409, "glViewport", (*Machine).glViewport)
}

// IBM pgl.h visual attributes. Flag tokens take no value; the remaining
// attributes take a signed 32-bit integer before the next token.
const (
    pglNone           = 0
    pglUseGL          = 1
    pglBufferSize     = 2
    pglLevel          = 3
    pglRGBA           = 4
    pglDoubleBuffer   = 5
    pglStereo         = 6
    pglAuxBuffers     = 7
    pglRedSize        = 8
    pglGreenSize      = 9
    pglBlueSize       = 10
    pglAlphaSize      = 11
    pglDepthSize      = 12
    pglStencilSize    = 13
    pglAccumRedSize   = 14
    pglAccumGreenSize = 15
    pglAccumBlueSize  = 16
    pglAccumAlphaSize = 17
    pglSingleBuffer   = 18
)

// The first supported visual is a 32-bit RGBA software drawable with 24-bit
// depth. There is no index, stereo, stencil, or auxiliary buffer. Accumulation is optional.
// Config structures are stable process-local guest allocations.
const (
    glColorBits         = 8
    glBufferBits        = 32
    glDepthBits         = 24
    glRedMask           = 0xff0000
    glGreenMask         = 0x00ff00
    glBlueMask          = 0x0000ff
    glVisualWords       = 22 // VISUALCONFIG holds twenty-two 32-bit fields.
    glVisualSingleID    = 1
    glVisualDoubleID    = 2
    glVisualAccumOffset = 2
    glAccumBits         = 16      // Minimum signed precision per RGBA channel, backed by float32.
    glAttributeWords    = 64      // Bound an unterminated attribute list.
    glMaxContexts       = 4       // Bound independent color/depth buffer allocations.
    glMaxVertices       = 65536   // Bound guest immediate-mode storage per primitive.
    glFrameCalls        = 200_000 // Bound an initialized GL client's immediate-mode redraw.
    glMaxViewport       = 32768   // Limit software coordinate range.
)

// glVisualKey distinguishes the two buffering modes and optional accumulation.
type glVisualKey struct {
    double, accum bool
}

// glState owns visuals, handles, and current bindings for one guest process.
type glState struct {
    visuals              map[glVisualKey]int
    visualEntries        map[int]glVisualKey // Exact guest record addresses returned by pglQueryConfigs.
    contexts             map[int]*glContext
    current              map[int]int  // Indexed by guest thread ID, not host goroutine.
    workerPause          bool         // The active GL worker will yield after the current import.
    workerIdle           bool         // A poll needs an owner turn, without starting a new frame.
    workerPresented      map[int]int  // Last yield call number for a worker that has published a frame.
    workerUnbound        map[int]bool // An explicit worker unbind suppresses legacy context fallback.
    startupBudgetGranted bool         // One bounded first-context model-loading allowance.
}

// glContext stores a first fixed-function rendering subset. State is private
// to the context and initialized before any guest instruction can use it.
type glContext struct {
    double                            bool
    accumEnabled                      bool
    accum                             []glAccumPixel
    clearAccum                        glAccumPixel
    window                            int
    error                             int
    inside                            bool
    mode                              int
    vertices                          []glVertex
    currentColor                      glVector
    lighting                          glLightingState
    texture                           glTextureState
    texgen                            glTexgenState
    blend                             glBlendState
    hints                             glHintState
    fog                               glFogState
    strings                           map[int]int
    arrays                            glClientArrays
    lists                             glDisplayLists
    clearColor                        color.NRGBA
    clearDepth                        float64
    depthEnabled                      bool
    cullEnabled                       bool
    frontFace                         int
    cullFace                          int
    shadeModel                        int
    frontPolygonMode, backPolygonMode int
    alphaEnabled                      bool
    alphaFunc                         int
    alphaRef                          float64
    rasterWork                        int
    depthWrite                        bool
    depthFunc                         int
    matrixMode                        int
    model, projection, textureStack   []glMatrix
    viewport                          image.Rectangle // In bottom-left GL coordinates.
    viewportSet                       bool
    buffer                            *image.NRGBA
    depth                             []float64
    gpuClearMask                      int // Color/depth buffers cleared without an intervening draw.
    gpuClearColor                     color.NRGBA
    gpuClearDepth                     float64
    gpu                               *glGPUFrame // Deferred compatible hardware raster commands.
    gpuReuse                          *glGPUFrame // Reusable bounded command backing.
    gpuPacked                         []glGPUVertex
    gpuDepthFrame                     *glGPUFrame // Bounded submitted geometry for an exact depth reconstruction.
    depthOnly                         bool        // Reconstruct guest depth without touching the live color buffer.
    gpuFrames, gpuFallbacks           int         // Host diagnostic counts of successful submissions and replays.
}

// glVisualRequest validates the exact IBM attribute grammar. Return false for
// unsupported requests rather than advertising capabilities without backing.
func (m *Machine) glVisualRequest(address int) (visual glVisualKey, ok bool) {
    rgba, single := false, false

    for i := 0; i < glAttributeWords; i++ {
        ptr := address + i * dwordBytes

        if !m.guestBuffer(ptr, dwordBytes, readAccess) {
            return glVisualKey{}, false
        }

        attr := m.word(ptr)

        switch attr {
            case pglNone:
                return visual, rgba && !(single && visual.double)

            case pglUseGL:
                continue

            case pglRGBA:
                rgba = true

            case pglDoubleBuffer:
                visual.double = true

            case pglSingleBuffer:
                single = true

            case pglStereo:
                return glVisualKey{}, false

            default:
                if i + 1 >= glAttributeWords || !m.guestBuffer(ptr + dwordBytes, dwordBytes, readAccess) {
                    return glVisualKey{}, false
                }

                i++

                value := int(int32(m.word(ptr + dwordBytes)))
                maximum := 0

                switch attr {
                    case pglBufferSize:
                        maximum = glBufferBits

                    case pglRedSize, pglGreenSize, pglBlueSize, pglAlphaSize:
                        maximum = glColorBits

                    case pglDepthSize:
                        maximum = glDepthBits

                    case pglAccumRedSize, pglAccumGreenSize, pglAccumBlueSize, pglAccumAlphaSize:
                        maximum = glAccumBits
                        visual.accum = visual.accum || value > 0

                    case pglLevel, pglAuxBuffers, pglStencilSize:
                        //not supported by this initial visual

                    default:
                        return glVisualKey{}, false
                }

                if value < 0 || value > maximum {
                    return glVisualKey{}, false
                }
        }
    }

    return glVisualKey{}, false
}

// pglChooseConfig returns a guest PVISUALCONFIG for a supported request.
func (m *Machine) pglChooseConfig(p params) int {
    if p[0] != pmAnchor || p[1] == nullPointer {
        return nullPointer
    }

    visual, ok := m.glVisualRequest(p[1])

    if !ok {
        return nullPointer
    }

    if existing := m.opengl.visuals[visual]; existing != nullPointer {
        return existing
    }

    pointer := m.allocatePMBlock(glVisualBytes)

    if pointer == nullPointer {
        return nullPointer
    }

    m.writeGLVisual(pointer, visual)

    if m.opengl.visuals == nil {
        m.opengl.visuals = make(map[glVisualKey]int)
    }

    m.opengl.visuals[visual] = pointer

    return pointer
}

// writeGLVisual writes one IBM PGL.H VISUALCONFIG in guest field order.
// Both configuration entry points must advertise exactly the same buffers.
func (m *Machine) writeGLVisual(pointer int, visual glVisualKey) {
    const (
        noAccumBits   = 0 // A visual without an accumulation buffer.
        noStencilBits = 0 // Stencil testing is unavailable.
        noAuxBuffers  = 0 // Color output uses the main planes only.
        mainLevel     = 0 // Neither overlay nor underlay.
    )

    id, buffering := glVisualSingleID, pmFalse

    if visual.double {
        id, buffering = glVisualDoubleID, pmTrue
    }

    accumBits := noAccumBits

    if visual.accum {
        id += glVisualAccumOffset
        accumBits = glAccumBits
    }

    //fields follow IBM VISUALCONFIG, including reserved and next pointers
    m.words(pointer, id, pmTrue, glColorBits, glColorBits, glColorBits, glColorBits,
        glRedMask, glGreenMask, glBlueMask, accumBits, accumBits, accumBits, accumBits, buffering, pmFalse,
        glBufferBits, glDepthBits, noStencilBits, noAuxBuffers, mainLevel, nullPointer, nullPointer)
}

// pglCreateContext creates an indirect rendering context. Shared object
// namespaces are not implemented and must not be reported as supported.
func (m *Machine) pglCreateContext(p params) int {
    if p[0] != pmAnchor || p[1] == nullPointer || p[2] != nullHandle ||
        len(m.opengl.contexts) >= glMaxContexts {
        return nullHandle
    }

    visual, found := m.opengl.lookupVisual(p[1])

    if !found {
        return nullHandle
    }

    if m.opengl.contexts == nil {
        m.opengl.contexts = make(map[int]*glContext)
    }

    id := m.next()
    m.opengl.contexts[id] = &glContext{
        double:           visual.double,
        accumEnabled:     visual.accum,
        currentColor:     glVector{1, 1, 1, 1},
        lighting:         newGLLighting(),
        texture:          newGLTextureState(),
        texgen:           newGLTexgenState(),
        blend:            glBlendState{source: glOne, destination: glZero},
        hints:            newGLHintState(),
        fog:              newGLFogState(),
        clearColor:       color.NRGBA{},
        clearDepth:       1,
        depthWrite:       true,
        depthFunc:        glLess,
        cullFace:         glBack,
        frontFace:        glCCW,
        shadeModel:       glSmooth,
        frontPolygonMode: glFill,
        backPolygonMode:  glFill,
        alphaFunc:        glAlways,
        matrixMode:       glModelview,
        model:            []glMatrix{glIdentity()},
        projection:       []glMatrix{glIdentity()},
        textureStack:     []glMatrix{glIdentity()},
    }

    return id
}

// glWindow returns the owning live PM presentation and bounded drawable size.
func (m *Machine) glWindow(handle int) (*Presentation, image.Point, bool) {
    if m.Presentation == nil || handle == nullHandle || handle == hwndDesktop || handle == hwndObject {
        return nil, image.Point{}, false
    }

    view := m.messageFrame(handle)
    size := view.sizes[handle]

    if !view.liveWindow(handle) || size[0] <= 0 || size[1] <= 0 ||
        size[0] > maxRasterWidth || size[1] > maxRasterHeight {
        return nil, image.Point{}, false
    }

    return view, image.Pt(size[0], size[1]), true
}

// resize allocates a straight-alpha color buffer and normalized depth
// values. The initial viewport covers the window; later resizes do not change
// caller-specified OpenGL viewport state.
func (g *glContext) resize(size image.Point) {
    if g.buffer != nil && g.buffer.Rect.Size() == size {
        return
    }

    g.discardHardware()

    g.gpuClearMask = 0

    g.discardHardwareDepth()

    g.buffer = image.NewNRGBA(image.Rectangle{Max: size})
    g.depth = make([]float64, size.X * size.Y)
    g.accum = nil

    for i := range g.depth {
        g.depth[i] = 1
    }

    if !g.viewportSet {
        g.viewport = image.Rectangle{Max: size}
        g.viewportSet = true
    }
}

// pglMakeCurrent binds a context to a guest window and the calling thread.
// The null/null form releases the caller's current binding.
func (m *Machine) pglMakeCurrent(p params) int {
    if p[0] != pmAnchor {
        return pmFalse
    }

    if p[1] == nullHandle && p[2] == nullHandle {
        delete(m.opengl.current, m.workerID)

        if m.workerID != mainThreadID {
            if m.opengl.workerUnbound == nil {
                m.opengl.workerUnbound = make(map[int]bool)
            }

            m.opengl.workerUnbound[m.workerID] = true
        }

        return pmTrue
    }

    g := m.opengl.contexts[p[1]]
    _, size, ok := m.glWindow(p[2])

    if g == nil || !ok {
        return pmFalse
    }

    for thread, handle := range m.opengl.current {
        if thread != m.workerID && handle == p[1] {
            return pmFalse
        }
    }

    if m.opengl.current == nil {
        m.opengl.current = make(map[int]int)
    }

    if g.window != p[2] {
        g.releaseHardwareStorage()

        g.gpuClearMask = 0
        g.buffer, g.depth, g.accum = nil, nil, nil
    }

    g.window = p[2]

    g.resize(size)

    m.opengl.current[m.workerID] = p[1]

    delete(m.opengl.workerUnbound, m.workerID)

    m.glStartupBudget()

    return pmTrue
}

// pglDestroyContext frees rendering storage and all its thread bindings.
func (m *Machine) pglDestroyContext(p params) int {
    if p[0] != pmAnchor || m.opengl.contexts[p[1]] == nil {
        return pmFalse
    }

    for thread, handle := range m.opengl.current {
        if handle == p[1] {
            delete(m.opengl.current, thread)
        }
    }

    delete(m.opengl.contexts, p[1])

    return pmTrue
}

// pglGetCurrentContext returns the guest thread's bound HGC.
func (m *Machine) pglGetCurrentContext(p params) int {
    if p[0] != pmAnchor {
        return nullHandle
    }

    return m.opengl.current[m.workerID]
}

// pglGetCurrentWindow returns the window associated with the calling thread.
func (m *Machine) pglGetCurrentWindow(p params) int {
    if g := m.opengl.contexts[m.pglGetCurrentContext(p)]; g != nil {
        return g.window
    }

    return nullHandle
}

// pglIsIndirect identifies the software renderer for a known context.
func (m *Machine) pglIsIndirect(p params) int {
    if p[0] != pmAnchor || m.opengl.contexts[p[1]] == nil {
        return pmFalse
    }

    return pmTrue
}

// glCurrent checks the calling thread and drawable, refreshing buffers when
// the underlying PM client changes size. Invalid or destroyed HWNDs unbind.
func (m *Machine) glCurrent() *glContext {
    handle := m.opengl.current[m.workerID]

    //IBM OpenGL 1.1 was not thread-aware: an original GLUT render worker
    //can issue GL commands after its owner binds the only process context.
    //Restrict this legacy behavior to a single unambiguous owner binding.
    if handle == nullHandle && m.workerID != mainThreadID && len(m.opengl.current) == 1 && !m.opengl.workerUnbound[m.workerID] {
        handle = m.opengl.current[mainThreadID]
    }

    g := m.opengl.contexts[handle]

    if g != nil {
        _, size, ok := m.glWindow(g.window)

        if !ok {
            for thread, id := range m.opengl.current {
                if id == handle {
                    delete(m.opengl.current, thread)
                }
            }

            return nil
        }

        g.resize(size)
    }

    return g
}

// releaseGLWindow releases bindings and buffer storage on WinDestroyWindow.
func (m *Machine) releaseGLWindow(hwnd int) {
    for id, g := range m.opengl.contexts {
        if g.window != hwnd {
            continue
        }

        g.window = nullHandle

        g.releaseHardwareStorage()

        g.gpuClearMask = 0
        g.buffer, g.depth, g.accum = nil, nil, nil

        for thread, h := range m.opengl.current {
            if h == id {
                delete(m.opengl.current, thread)
            }
        }
    }
}

// glFront returns the immutable PGL image still retained by this HWND.
// PM overpainting and window destruction remove the only owning mark.
func (p *Presentation) glFront(hwnd int) *image.RGBA {
    for _, mark := range p.marks[hwnd] {
        if mark.glFrame {
            return mark.pixels
        }
    }

    return nil
}

// presentGL publishes an immutable image to the same retained PM window path
// used by native and Web hosts. Subsequent rendering cannot change the frame.
func (m *Machine) presentGL(g *glContext) {
    view, _, ok := m.glWindow(g.window)

    if !ok || g.buffer == nil {
        return
    }

    g.finishHardware()

    next := image.NewRGBA(g.buffer.Rect)

    copy(next.Pix, g.buffer.Pix)

    for i := rgbAlphaOffset; i < len(next.Pix); i += rgbaPixelBytes {
        next.Pix[i] = glOpaqueByte
    }

    if !view.publishImage(g.window, next, true) {
        g.setError(glOutOfMemory)

        return
    }

    if m.workerID != mainThreadID && m.atThreadRoot() && m.toolUntil.IsZero() {
        if m.opengl.workerPresented == nil {
            m.opengl.workerPresented = make(map[int]int)
        }

        m.opengl.workerPresented[m.workerID] = m.Calls

        if m.process.critical.depth == 0 {
            m.opengl.workerPause = true
        }
    }
}

// pglSwapBuffers presents the calling context's current drawable. Buffer
// contents after swap are retained as permitted by the initial software visual.
func (m *Machine) pglSwapBuffers(p params) int {
    if g := m.glCurrent(); p[0] == pmAnchor && g != nil && p[1] == g.window && !g.inside {
        m.presentGL(g)
    }

    return unusedParam
}

// glFlush makes completed single-buffer operations visible to PM. A double
// buffered context remains private until pglSwapBuffers.
func (m *Machine) glFlush(_ params) int {
    if g := m.glCurrent(); g != nil && !g.inside {
        g.finishHardware()

        if !g.double {
            m.presentGL(g)
        }
    }

    return unusedParam
}

// glFloat decodes an IEEE-754 guest GLfloat from a stack word.
func glFloat(word int) float64 {
    return float64(math.Float32frombits(uint32(word)))
}

// glDouble decodes a guest GLdouble from two little-endian stack words.
func glDouble(p params, index int) float64 {
    return math.Float64frombits(uint64(uint32(p[index])) | uint64(uint32(p[index + 1])) << 32)
}

// glFinish completes all raster work synchronously, like glFlush for
// this implementation. A double-buffered drawable is still not swapped.
func (m *Machine) glFinish(p params) int {
    return m.glFlush(p)
}

// glStartupBudget allows the first actual PGL binding to load a bounded
// native OpenGL model. A 314 KiB original 3DS file uses many tiny libc
// read/seek/mutex calls. Grant once per process; subsequent binds and
// paint/input turns retain their usual limits, and the absolute job end
// and CPU/resource limits still apply.
func (m *Machine) glStartupBudget() {
    const (
        modelCalls = 600_000
        modelTime  = 20 * time.Second
    )

    if m.process.exiting || m.opengl.startupBudgetGranted || m.deadline.IsZero() {
        return
    }

    m.opengl.startupBudgetGranted = true
    m.budget = max(m.budget, modelCalls)
    extended := time.Now().Add(modelTime)

    if extended.After(m.jobEnd) {
        extended = m.jobEnd
    }

    if extended.After(m.deadline) {
        m.deadline = extended
    }
}

// OpenGLClientFrame returns the retained immutable guest raster only when
// it covers the entire plain client. Controls, other marks and overlays
// must go through the normal PM composition path. Separate text and icon
// layers are still painted on top by the host.
func (m *Machine) OpenGLClientFrame(view *ClientView) *image.RGBA {
    if view == nil || view.Dialog || view.controls || len(view.paths) != 0 ||
        len(view.Marks) != 1 || view.scroll != nil || len(view.Fields) != 0 ||
        len(view.Buttons) != 0 || len(view.scrollChildren) != 0 || len(view.Outline) != 0 ||
        view.Caret != nil ||
        view.Picture != nil || view.StatusHeight != 0 || view.Tip != nil || view.Popup != nil {
        return nil
    }

    front := m.glFront(m.clientHWND)
    mark := view.Marks[0]

    if front == nil || mark.pixels != front || mark.X != 0 || mark.Y != 0 ||
        !mark.clip.Empty() || mark.W != view.Width || mark.H != view.Height ||
        front.Bounds() != image.Rect(0, 0, view.Width, view.Height) {
        return nil
    }

    return front
}

// FocusOpenGLClient requests focus for a plain GL client on an explicit
// embedding request. Desktop and web input rely on normal PM activation.
// Retain any active guest control, popup, dialog or disabled window.
func (m *Machine) FocusOpenGLClient() error {
    if m.Busy() || m.windows.inputDisabled || m.Modal() || m.Context != nil ||
        m.popupWindow() != nullHandle || m.focus == m.clientHWND ||
        m.focus != nullHandle && m.focus != m.frameHWND ||
        m.OpenGLClientFrame(m.Canvas()) == nil || m.windowDisabled(m.clientHWND) {
        return nil
    }

    m.inputFocus = m.clientHWND

    return m.Run()
}
