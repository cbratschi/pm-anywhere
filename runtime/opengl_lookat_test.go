package pm

import (
    "math"
    "testing"
)

// TestGLULookAtStack uses a camera looking down the negative Z axis. Its
// up vector starts inside the flat API snapshot and ends beyond that block.
func TestGLULookAtStack(t *testing.T) {
    const (
        distance = 5                   // Camera position on the positive Z axis.
        stack    = rasterPage + page / 2 // Above the visual request.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    //eye, center and up are three consecutive GLdouble triples
    var data []byte

    for _, v := range []float64{0, 0, distance, 0, 0, 0, 0, 1, 0} {
        data = le.AppendUint64(data, math.Float64bits(v))
    }

    m.set(sp, stack)
    m.write(stack + dwordBytes, data)
    m.gluLookAt(m.arguments())

    want := glTranslateMatrix(0, 0, -distance)

    if got := m.glOutside().model[0]; got != want {
        t.Fatalf("camera transform %v, want %v", got, want)
    }
}
