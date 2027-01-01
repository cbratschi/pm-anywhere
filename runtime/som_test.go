package pm

import (
    "bytes"
    "testing"
)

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

// TestSOMClassLifecycle registers two classes through the single-inheritance
// interface, resolves overrides and releases them in dependency order.
func TestSOMClassLifecycle(t *testing.T) {
    const (
        newOffset      = dwordBytes // SOMClassClassData.somNew follows classObject.
        major          = 1          // Synthetic class version 1.0.
        minor          = 0
        firstMember    = 0 // First byte of an introduced part.
        staticMethods  = 1 // One new instance method on the base class.
        baseBytes      = 2 * dwordBytes
        derivedBytes   = wordBytes
        baseEntry      = rasterPage
        childEntry     = baseEntry + 1 // Adjacent one-byte x86 RET instructions.
        callbackBudget = 128           // Covers the class and instance callbacks, including cleanup.
    )

    m := newCallbackMachine(t, []byte{nearReturn, nearReturn})
    m.budget = callbackBudget
    manager := callOrdinal(t, m, "SOM.30")
    classData := callOrdinal(t, m, "SOM.3")
    meta := m.word(classData)
    root := callOrdinal(t, m, "SOM.22", somCoreMajor, somCoreMinor)
    newToken := m.word(classData + newOffset)
    newProc := callOrdinal(t, m, "SOM.37", meta, newToken)

    if manager == nullPointer || m.word(callOrdinal(t, m, "SOM.7")) != manager ||
        meta == nullPointer || root == nullPointer || newProc == nullPointer {
        t.Fatal("missing bootstrap class or somNew token")
    }

    base := m.invoke(newProc, meta)
    name := m.somString([]byte("Tile"))
    id := m.somIdFromString(params{name})
    method := m.somIdFromString(params{m.somString([]byte("apply"))})
    descriptor := m.somIdFromString(params{m.somString([]byte("::Tile::apply"))})

    m.somInitClass(params{base, name, root, baseBytes, staticMethods, major, minor})

    token := m.somAddStaticMethod(params{base, method, descriptor, baseEntry})

    m.somClassReady(params{base})

    if token == nullPointer || m.somFindClass(params{manager, id, major, minor}) != base ||
        m.somFindClass(params{manager, id, major, minor + 1}) != nullPointer {
        t.Fatal("class registration ignored its interface version")
    }

    child := m.invoke(newProc, meta)
    childName := m.somString([]byte("ColoredTile"))

    m.somInitClass(params{child, childName, base, derivedBytes, staticMethods, major, minor})
    m.somOverrideMethod(params{child, descriptor, childEntry})
    m.somClassReady(params{child})

    object := m.invoke(newProc, child)
    parents := m.somGetParentTable(params{child})

    if m.somGetMethodToken(params{child, method}) != token ||
        callOrdinal(t, m, "SOM.37", object, token) != childEntry ||
        callOrdinal(t, m, "SOM.33", parents, token) != baseEntry ||
        callOrdinal(t, m, "SOM.48", base, token) != baseEntry ||
        m.somIsA(params{object, base}) != pmTrue || m.somIsInstanceOf(params{object, base}) != pmFalse {
        t.Fatal("override lost its inherited token, parent implementation or class identity")
    }

    baseTable := m.somGetClassTable(params{base})
    childTable := m.somGetClassTable(params{child})
    member := m.somGetMemberToken(params{child, dwordBytes, baseTable})
    start := object + somObjectHeader

    if member == nullPointer || callOrdinal(t, m, "SOM.47", object, member) != start + dwordBytes ||
        callOrdinal(t, m, "SOM.47", object, childTable) != start + baseBytes ||
        m.somGetMemberToken(params{child, baseBytes, baseTable}) != nullPointer ||
        m.somGetMemberToken(params{base, firstMember, childTable}) != nullPointer {
        t.Fatal("member token did not respect the introducing class's data bounds")
    }

    if m.somUnregisterClass(params{manager, base}) == rcOK ||
        m.somUnregisterClass(params{manager, child}) == rcOK {
        t.Fatal("unregistered a class with descendants or live instances")
    }

    if m.somFreeObject(params{object}) != rcOK || m.somFreeObject(params{object}) != rcInvalidAddress ||
        m.somUnregisterClass(params{manager, child}) != rcOK ||
        m.somUnregisterClass(params{manager, base}) != rcOK ||
        m.somClassFromID(params{manager, id}) != nullPointer {
        t.Fatal("class manager retained a freed instance or retired class")
    }
}

// TestSOMRetiredHandles verifies that stale receivers and invalid offsets
// cannot resolve a class, mutate its data vector or escape an instance.
func TestSOMRetiredHandles(t *testing.T) {
    const (
        introduced     = page + wordBytes // Exercise the partial page in a reused object.
        outside        = -1               // Signed member offset before the first byte.
        dirty          = 0xa5             // Leave a visible marker across the full introduced part.
        callbackBudget = 64               // Covers the initializer and release callbacks.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.budget = callbackBudget
    classes := m.somRoots()
    name := m.somString([]byte("Reusable"))
    args := params{nullPointer, name, classes.object.object, introduced}

    if m.somInitClass(args) != rcInvalidHandle {
        t.Fatal("registered a class without a metaclass receiver")
    }

    args[0] = m.somNew(params{classes.meta.object})
    class := args[0]

    if m.somInitClass(args) != rcOK || m.somClassReady(args) != rcOK {
        t.Fatal("could not register the test class")
    }

    table := m.somGetClassTable(args)

    if m.somGetMemberToken(params{class, outside, table}) != nullPointer ||
        m.somGetMemberToken(params{class, introduced, nullPointer}) != nullPointer {
        t.Fatal("invalid member token")
    }

    object := m.somNew(args)
    marked := bytes.Repeat([]byte{dirty}, introduced)

    m.write(object + somObjectHeader, marked)

    if m.somFreeObject(params{object}) != rcOK || m.somGetClass(params{object}) != nullPointer ||
        m.somGetClassName(params{object}) != nullPointer || m.somGetSize(params{object}) != somNoData ||
        m.somIsInstanceOf(params{object, nullPointer}) != pmFalse {
        t.Fatal("retired object still has a class")
    }

    next := m.somNew(args)
    data := m.read(next + somObjectHeader, introduced)

    if next != object || !bytes.Equal(data, make([]byte, introduced)) {
        t.Fatal("reused object retained data from its previous lifetime")
    }

    if m.somFreeObject(params{next}) != rcOK ||
        m.somUnregisterClass(params{m.somEnvironmentNew(params{}), class}) != rcOK {
        t.Fatal("could not release the test class")
    }

    if m.somGetName(args) != nullPointer || m.somGetParent(args) != nullPointer ||
        m.somGetInstanceSize(args) != somNoData || m.somGetInstanceOffset(args) != somNoData ||
        m.somGetInstancePartSize(args) != somNoData || m.somGetParentTable(args) != nullPointer ||
        m.somGetClassTable(args) != nullPointer || m.somSetClassData(args) != rcInvalidHandle ||
        m.somGetClassData(args) != nullPointer || m.somClassReady(args) != rcInvalidHandle {
        t.Fatal("retired class still exposes class metadata")
    }
}
