package pm

import (
    "image/color"
    "os"
)

// GPU primitive IDs form the private host ABI, not guest OpenGL enum values.
const (
    glGPUPoint = iota
    glGPULine
    glGPUTriangle
)

// glGPUVertexLimit bounds retained raw and packed per-context vertices.
// glGPUSampleLimit bounds cumulative software replay between host polls.
const (
    glGPUVertexLimit = 128 * 1024
    glGPUSampleLimit = glMaxRasterSamples
)

// glGPUVertex stores Metal clip coordinates and the unmodified vertex color.
type glGPUVertex struct {
    position, color [4]float32
}

// glGPUBatch keeps consecutive primitives sharing the same fixed-function
// depth test. Compare is the Metal compare enumeration, from Never to Always.
type glGPUBatch struct {
    first, count, primitive, compare, write, blend uint32
}

// glGPUFrame records only already clipped, untextured primitives after a
// complete color/depth clear. It retains the original vertices for software
// replay if a host device or command fails.
type glGPUFrame struct {
    vertices []glScreenVertex
    batches  []glGPUBatch
    clear    color.NRGBA
    depth    float64
    samples  int // Already budgeted raster sample upper bound.
}

// glMetalRequested is true only for an explicit experiment on a working
// native GPU device. Other hosts retain the reference renderer.
func glMetalRequested() bool {
    return os.Getenv("PMANYWHERE_GL_GPU") == "metal" && glMetalAvailable()
}

// startHardwareFrame requests the opt-in Metal raster backend for a fully
// cleared drawable. The non-Metal build always uses the existing renderer.
func (g *glContext) startHardwareFrame() {
    if !glMetalRequested() {
        return
    }

    frame := g.gpuReuse

    if frame == nil {
        frame = &glGPUFrame{}
    }

    g.gpuReuse = nil
    frame.clear, frame.depth = g.gpuClearColor, g.gpuClearDepth
    g.gpu = frame
}

// recycleHardware retains numeric command backing across full redraws.
// No GPU work or guest pointed-to data remains associated with it.
func (g *glContext) recycleHardware(frame *glGPUFrame) {
    if frame != nil {
        frame.vertices = frame.vertices[:0]
        frame.batches = frame.batches[:0]
        frame.samples = 0
        g.gpuReuse = frame
    }
}

// discardHardware drops commands replaced by a full clear or resize.
func (g *glContext) discardHardware() {
    frame := g.gpu
    g.gpu = nil

    g.recycleHardware(frame)
}

// releaseHardwareStorage frees the bounded staging arrays when the context
// is moved to another drawable or its window is destroyed.
func (g *glContext) releaseHardwareStorage() {
    g.gpu, g.gpuReuse, g.gpuPacked, g.gpuDepthFrame = nil, nil, nil, nil
}

// recordHardware defers compatible clipped primitive rasterization. Unsupported
// fragment operations, including fog, finish earlier GPU work before the CPU
// applies them.
func (g *glContext) recordHardware(primitive, samples int, vertices ...glScreenVertex) bool {
    frame := g.gpu
    g.gpuClearMask = 0

    if frame == nil {
        return false
    }

    if g.texture.enabled || g.alphaEnabled || g.fog.enabled ||
        len(frame.vertices) + len(vertices) > glGPUVertexLimit ||
        samples > glGPUSampleLimit - frame.samples {
        g.finishHardware()

        return false
    }

    blend := uint32(0)

    if g.blend.enabled {
        if g.blend.source != glSrcAlpha || g.blend.destination != glOneMinusSrcAlpha {
            g.finishHardware()

            return false
        }

        blend = 1
    }

    compare, write := glAlways, uint32(0)

    if g.depthEnabled {
        compare = g.depthFunc

        if g.depthWrite {
            write = 1
        }
    }

    // Metal 32-bit depth does not guarantee OS/2's exact 24-bit equality.
    // Let the reference renderer handle those explicit comparisons.
    if compare == glEqual || compare == glNotEqual {
        g.finishHardware()

        return false
    }

    for _, v := range vertices {
        for _, channel := range v.color {
            if channel < 0 || channel > 1 || channel != channel {
                g.finishHardware()

                return false
            }
        }
    }

    frame.samples += samples
    count := uint32(len(vertices))
    batch := glGPUBatch{first: uint32(len(frame.vertices)), count: count, primitive: uint32(primitive), compare: uint32(compare - glNever), write: write, blend: blend}

    if n := len(frame.batches); n != 0 {
        prior := &frame.batches[n - 1]

        if prior.primitive == batch.primitive && prior.compare == batch.compare && prior.write == write && prior.blend == blend {
            prior.count += count
            frame.vertices = append(frame.vertices, vertices...)

            return true
        }
    }

    frame.batches = append(frame.batches, batch)
    frame.vertices = append(frame.vertices, vertices...)

    return true
}

// finishHardware materializes deferred color for PM publication and GL
// readback. The original command buffer stays available for depth replay
// until the next depth clear or software depth test.
// Failed GPU commands never modify the reference buffers; replay the original
// primitive sequence rather than returning a partial or blank picture.
func (g *glContext) finishHardware() {
    frame := g.gpu
    g.gpu = nil

    if frame == nil {
        return
    }

    if len(frame.vertices) == 0 {
        g.recycleHardware(frame)

        return
    }

    size := g.buffer.Rect.Size()

    if cap(g.gpuPacked) < len(frame.vertices) {
        g.gpuPacked = make([]glGPUVertex, len(frame.vertices))
    } else {
        g.gpuPacked = g.gpuPacked[:len(frame.vertices)]
    }

    packed := g.gpuPacked
    scaleX, scaleY := 2 / float64(size.X), 2 / float64(size.Y)

    for i, v := range frame.vertices {
        w := 1 / v.invW

        packed[i].position = [4]float32{
            float32((v.x * scaleX - 1) * w),
            float32((1 - v.y * scaleY) * w),
            float32(v.z * w),
            float32(w),
        }

        //The original command capture already validated finite unit colors.
        packed[i].color = [4]float32{float32(v.color[0]), float32(v.color[1]), float32(v.color[2]), float32(v.color[3])}
    }

    if glMetalDraw(size.X, size.Y, frame.clear, frame.depth, packed, frame.batches, g.buffer.Pix) {
        g.gpuDepthFrame = frame

        g.gpuFrames++

        return
    }

    g.gpuFallbacks++

    g.replayHardware(frame)
    g.recycleHardware(frame)
}

// discardHardwareDepth releases deferred depth commands on a depth clear
// or drawable resize. The next frame can reuse their backing arrays.
func (g *glContext) discardHardwareDepth() {
    g.recycleHardware(g.gpuDepthFrame)

    g.gpuDepthFrame = nil
}

// materializeHardwareDepth rebuilds guest depth from the same bounded
// primitive stream and unchanged clear depth. Converting Metal floats loses
// a bit near 24-bit rounding boundaries, breaking an identical GL_EQUAL pass.
// A later PM presentation or color-only clear must survive this replay.
func (g *glContext) materializeHardwareDepth() {
    frame := g.gpuDepthFrame
    g.gpuDepthFrame = nil
    g.depthOnly = true

    g.replayHardware(frame)
    g.recycleHardware(frame)

    g.depthOnly = false
}

// replayHardware executes the already reserved and clipped primitives using
// their original depth state. Restore the active caller's current state.
// Captured batches always predate any fog, alpha test or texture fallback.
func (g *glContext) replayHardware(frame *glGPUFrame) {
    depthEnabled, depthWrite, depthFunc := g.depthEnabled, g.depthWrite, g.depthFunc
    texture, blend, alpha, fog := g.texture.enabled, g.blend, g.alphaEnabled, g.fog.enabled
    g.texture.enabled, g.blend.enabled, g.alphaEnabled, g.fog.enabled = false, false, false, false

    defer func() {
        g.depthEnabled, g.depthWrite, g.depthFunc = depthEnabled, depthWrite, depthFunc
        g.texture.enabled, g.blend, g.alphaEnabled, g.fog.enabled = texture, blend, alpha, fog
    }()

    for _, batch := range frame.batches {
        if g.depthOnly && batch.write == 0 {
            continue
        }

        g.depthFunc = int(batch.compare) + glNever
        g.depthWrite = batch.write != 0
        g.depthEnabled = g.depthFunc != glAlways || g.depthWrite
        g.blend = glBlendState{enabled: batch.blend != 0, source: glSrcAlpha, destination: glOneMinusSrcAlpha}
        v := frame.vertices[batch.first : batch.first + batch.count]

        switch batch.primitive {
            case glGPUPoint:
                for _, p := range v {
                    g.rasterPoint(p)
                }

            case glGPULine:
                for i := 1; i < len(v); i += 2 {
                    g.rasterLine(v[i - 1], v[i])
                }

            case glGPUTriangle:
                for i := 2; i < len(v); i += 3 {
                    a, b, c := v[i - 2], v[i - 1], v[i]

                    g.rasterTrianglePixels(a, b, c, glEdge(a, b, c.x, c.y), g.triangleBounds(a, b, c))
                }
        }
    }
}

// OpenGLRasterStats summarizes actual native GPU submissions and unsuccessful
// GPU commands replayed by the reference renderer for the live contexts.
type OpenGLRasterStats struct {
    MetalSubmissions int
    SoftwareReplays  int
    NativeBatches    int
}

// OpenGLRasterStats reports host-only diagnostics, not new guest GL exports.
func (m *Machine) OpenGLRasterStats() OpenGLRasterStats {
    stats := OpenGLRasterStats{NativeBatches: m.glFast.batches}

    for _, g := range m.opengl.contexts {
        stats.MetalSubmissions += g.gpuFrames
        stats.SoftwareReplays += g.gpuFallbacks
    }

    return stats
}
