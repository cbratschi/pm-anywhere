package pm

import (
    "image"
    "math"
    "testing"
)

// TestOpenGLClipBoundary crosses each plane with an edge whose intersection
// parameter 29/35 cannot be represented exactly in binary. The interpolated
// vertex must still lie on the plane, even when traversing the negative side.
func TestOpenGLClipBoundary(t *testing.T) {
    const (
        spatialAxes  = 3 // The canonical clip volume has x, y and z bounds.
        clippedCount = 4 // Clipping one corner off a triangle adds a vertex.
        crossings    = 2 // Each edge sharing the removed vertex intersects this plane.
        weight       = 3 // When clipping from 32 to -3 this gives t = 29/35.
        beyond       = 32
    )

    for axis := range spatialAxes {
        for _, sign := range []float64{-1, 1} {
            outside := glVertex{p: glVector{0, 0, 0, weight}}
            inside := outside
            other := outside
            outside.p[axis] = sign * beyond
            inside.p[axis] = -sign * weight
            other.p[(axis + 1) % spatialAxes] = 1

            polygon := glClipPolygon([]glVertex{outside, inside, other})

            if len(polygon) != clippedCount {
                t.Fatalf("axis %d, side %g: got %d vertices", axis, sign, len(polygon))
            }

            //the two intersections precede the two surviving input vertices
            for _, v := range polygon[:crossings] {
                if v.p[axis] != sign * v.p[3] {
                    t.Fatalf("axis %d, side %g: off-plane intersection %v", axis, sign, v.p)
                }
            }
        }
    }
}

// TestOpenGLViewportBoundary checks that perspective division maps -w
// exactly to the viewport origin without snapping nearby interior points.
func TestOpenGLViewportBoundary(t *testing.T) {
    const (
        extent = 32 // Square drawable in pixels.
        weight = 49 // The rounded reciprocal times 49 falls short of unity.
    )

    g := &glContext{}

    g.resize(image.Pt(extent, extent))

    edge, ok := g.screen(glVertex{p: glVector{-weight, -weight, 0, weight}})

    if !ok || edge.x != 0 || edge.y != extent {
        t.Fatalf("lower left at (%g, %g), valid %v", edge.x, edge.y, ok)
    }

    near := math.Nextafter(-weight, 0)
    inside, ok := g.screen(glVertex{p: glVector{near, 0, 0, weight}})

    if !ok || inside.x <= 0 {
        t.Fatalf("interior point at x=%g, valid %v", inside.x, ok)
    }
}

// TestOpenGLLineCoverage exercises horizontal and vertical spans in both
// directions. Multiplying the rounded fraction 15/22 by 22 loses column 15.
func TestOpenGLLineCoverage(t *testing.T) {
    const (
        extent      = 22
        center      = extent / 2
        spanSamples = extent + 1 // Include the endpoint on the far boundary.
    )

    cases := []struct {
        name     string
        from, to glVector
        vertical bool
    }{{
        name: "right",
        from: glVector{-1, 0, 0, 1},
        to:   glVector{1, 0, 0, 1},
    }, {
        name: "left",
        from: glVector{1, 0, 0, 1},
        to:   glVector{-1, 0, 0, 1},
    }, {
        name:     "down",
        from:     glVector{0, 1, 0, 1},
        to:       glVector{0, -1, 0, 1},
        vertical: true,
    }, {
        name:     "up",
        from:     glVector{0, -1, 0, 1},
        to:       glVector{0, 1, 0, 1},
        vertical: true,
    }, {
        //the crossing at t = 15/23 must not produce an extra raster step
        name: "clipped",
        from: glVector{-19, 0, 0, 4},
        to:   glVector{4, 0, 0, 4},
    }}

    for _, test := range cases {
        g := &glContext{rasterWork: spanSamples}
        white := glVector{1, 1, 1, 1}

        g.resize(image.Pt(extent, extent))
        g.drawLine(glVertex{p: test.from, color: white}, glVertex{p: test.to, color: white})

        if g.error != glNoError || g.rasterWork != 0 {
            t.Fatalf("%s: GL error %#x, %d samples left", test.name, g.error, g.rasterWork)
        }

        for y := range extent {
            for x := range extent {
                want := y == center

                if test.vertical {
                    want = x == center
                }

                if painted := g.buffer.NRGBAAt(x, y).A != 0; painted != want {
                    t.Fatalf("%s: pixel (%d,%d) painted %v", test.name, x, y, painted)
                }
            }
        }
    }
}

// TestOpenGLLineEndpoint checks that a fractional minor-axis increment
// cannot move the last fragment to the preceding column.
func TestOpenGLLineEndpoint(t *testing.T) {
    const (
        lastX = 15 // The rounded step 15/22 would put the end one column short.
        lastY = 22
    )

    g := &glContext{}
    white := glVector{1, 1, 1, 1}
    first := glScreenVertex{invW: 1, color: white}
    last := glScreenVertex{x: lastX, y: lastY, invW: 1, color: white}

    g.resize(image.Pt(lastX + 1, lastY + 1))
    g.rasterLine(first, last)

    if g.buffer.NRGBAAt(lastX, lastY).A == 0 || g.buffer.NRGBAAt(lastX - 1, lastY).A != 0 {
        t.Fatal("the line missed its final pixel")
    }
}
