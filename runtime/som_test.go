package pm

import "testing"

// TestSOMIdentifiers exercises the SOMTK.LIB entry points with the same
// static char ** and allocated IDs as the original OS/2 SOM library.
func TestSOMIdentifiers(t *testing.T) {
    const (
        static    = rasterPage
        other     = static + dwordBytes
        duplicate = other + dwordBytes
        firstName = "Window"
        distinct  = 2 // Window and Width, independent of case and cell ownership.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    name := m.somString([]byte(firstName))
    width := m.somString([]byte("Width"))

    m.words(static, name, width, m.somString([]byte("window")))
    callOrdinal(t, m, "SOM.24")

    if got := callOrdinal(t, m, "SOM.26", static); got != static || m.word(static) == name {
        t.Fatalf("static ID %#x was not normalized in place", got)
    }

    owned := callOrdinal(t, m, "SOM.31", name)

    callOrdinal(t, m, "SOM.29")

    if owned == nullPointer || owned == static ||
        callOrdinal(t, m, "SOM.27", owned, duplicate) != pmTrue ||
        callOrdinal(t, m, "SOM.44", duplicate) != m.word(static) ||
        callOrdinal(t, m, "SOM.40", duplicate) != name {
        t.Fatal("IDs did not share the persistent first spelling")
    }

    if callOrdinal(t, m, "SOM.36", other) != pmTrue ||
        callOrdinal(t, m, "SOM.36", other) != pmFalse ||
        callOrdinal(t, m, "SOM.27", static, other) != pmFalse ||
        callOrdinal(t, m, "SOM.43") != distinct {
        t.Fatal("repeated or unrelated identifiers changed the unique count")
    }

    m.write(width, []byte("Depth"))

    if got := m.text(callOrdinal(t, m, "SOM.40", other)); got != "Width" {
        t.Fatal("temporary name was retained by reference", got)
    }

    hook := callOrdinal(t, m, "SOM.10")

    m.invoke(m.word(hook), owned)

    if m.word(owned) != nullPointer || m.text(callOrdinal(t, m, "SOM.40", static)) != firstName ||
        callOrdinal(t, m, "SOM.26", nullPointer) != nullPointer {
        t.Fatal("releasing an ID changed the shared record")
    }
}
