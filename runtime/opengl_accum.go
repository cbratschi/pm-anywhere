package pm

import "math"

// OpenGL 1.1 accumulation buffer operations. Storage is signed, and the
// color framebuffer remains unsigned normalized RGBA.
const (
    glAccumOperation  = 0x0100
    glLoadOperation   = 0x0101
    glReturnOperation = 0x0102
    glMultOperation   = 0x0103
    glAddOperation    = 0x0104
)

// glAccumPixel stores signed normalized RGBA values using float32 per channel.
type glAccumPixel [rgbaPixelBytes]float32

// ensureAccum lazily allocates one pixel per bounded drawable pixel.
func (g *glContext) ensureAccum() {
    if g.accum == nil {
        g.accum = make([]glAccumPixel, g.buffer.Rect.Dx() * g.buffer.Rect.Dy())
    }
}

// glClearAccum sets the signed normalized clear value.
func (m *Machine) glClearAccum(p params) int {
    if m.glRecordScalar(p, (*Machine).glClearAccum) {
        return unusedParam
    }

    if g := m.glOutside(); g != nil {
        for i := range g.clearAccum {
            g.clearAccum[i] = float32(glAccumClamp(glFloat(p[i])))
        }
    }

    return unusedParam
}

// glAccumClamp bounds signed finite accumulation values.
func glAccumClamp(v float64) float64 {
    if math.IsNaN(v) {
        return 0
    }

    return max(-1, min(1, v))
}

// glAccum applies the requested operation across the current drawable. In
// this software visual reads and writes target the same active color buffer.
func (m *Machine) glAccum(p params) int {
    if m.glRecordScalar(p, (*Machine).glAccum) {
        return unusedParam
    }

    g := m.glOutside()

    if g == nil {
        return unusedParam
    }

    if !g.accumEnabled {
        g.setError(glInvalidOperation)

        return unusedParam
    }

    op, value := p[0], glFloat(p[1])

    if op < glAccumOperation || op > glAddOperation {
        g.setError(glInvalidEnum)

        return unusedParam
    }

    g.finishHardware()

    g.gpuClearMask = 0

    g.ensureAccum()

    for i, pixel := range g.accum {
        offset := i * rgbaPixelBytes

        for channel, previous := range pixel {
            v := float64(previous)

            switch op {
                case glAccumOperation:
                    v += float64(g.buffer.Pix[offset + channel]) / float64(glOpaqueByte) * value

                case glLoadOperation:
                    v = float64(g.buffer.Pix[offset + channel]) / float64(glOpaqueByte) * value

                case glReturnOperation:
                    g.buffer.Pix[offset + channel] = glChannel(v * value)

                    continue

                case glMultOperation:
                    v *= value

                case glAddOperation:
                    v += value
            }

            g.accum[i][channel] = float32(glAccumClamp(v))
        }
    }

    return unusedParam
}
