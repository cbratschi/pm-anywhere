package pm

import "testing"

// TestOpenGLTextureNames checks nonzero GL 1.1 name reservations without
// charging texture storage or confusing object zero with a guest name.
func TestOpenGLTextureNames(t *testing.T) {
    const (
        table    = rasterPage
        oneName  = 1
        fontBank = 512 // Two full 8-bit character sets after an earlier bind.
        boundary = table + fontBank * dwordBytes
        marker   = 0x12345678 // Must survive a rejected output request.
        noLevel  = -1         // Count all allocated levels.
    )

    m := newAPIMachine(t)

    glTestContext(t, m)

    state := &m.glCurrent().texture
    original := state.objects[glDefaultTexture]

    glTestCall(t, m, "glBindTexture", glTexture2D, glFirstTexture)
    glTestCall(t, m, "glGenTextures", fontBank, table)

    if err := glTestCall(t, m, "glGetError"); err != glNoError {
        t.Fatalf("name bank failed with GL error %#x", err)
    }

    seen := make(map[int]bool)

    for i := range fontBank {
        name := m.word(table + i * dwordBytes)
        object, reserved := state.objects[name]

        if name == glDefaultTexture || name == glFirstTexture || seen[name] || !reserved || object != nil {
            t.Fatal("name reused or object allocated before binding", name)
        }

        seen[name] = true
    }

    if state.glTexturePixels(noLevel) != 0 {
        t.Fatal("unused names consumed texels")
    }

    glTestCall(t, m, "glGenTextures", state.availableNames(), boundary)

    name := m.word(table)

    m.words(boundary, marker)
    glTestCall(t, m, "glGenTextures", oneName, boundary)

    if glTestCall(t, m, "glGetError") != glOutOfMemory || m.word(boundary) != marker {
        t.Fatal("exhausted registry accepted another name or wrote partial output")
    }

    glTestCall(t, m, "glBindTexture", glTexture2D, name)

    if state.bound != name || state.objects[name] == nil || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("previously reserved name could not bind at capacity")
    }

    glTestCall(t, m, "glDeleteTextures", oneName, table)
    glTestCall(t, m, "glGenTextures", oneName, boundary)

    if state.bound != glDefaultTexture || state.objects[glDefaultTexture] != original ||
        m.word(boundary) == marker || glTestCall(t, m, "glGetError") != glNoError {
        t.Fatal("deletion lost the default binding or failed to release the reservation")
    }
}
