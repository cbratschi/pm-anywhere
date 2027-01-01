package pm

import "strings"

// somNewNoInit allocates an instance, clears its storage and installs the
// method table. Released objects can be reused by classes of the same size.
func (m *Machine) somNewNoInit(p params) int {
    classes := m.somRoots()
    class := classes.byObject[p[0]]

    if class == nil {
        return nullPointer
    }

    available := classes.available[class.size]

    var object int

    if last := len(available) - 1; last >= 0 {
        object = available[last]
        classes.available[class.size] = available[:last]

        if !m.guestBuffer(object, class.size, dataPermissions) {
            return nullPointer
        }

        //clear reused storage without a matching object-sized host allocation
        zeros := make([]byte, min(class.size, page))

        for offset := 0; offset < class.size; offset += len(zeros) {
            m.write(object + offset, zeros[:min(len(zeros), class.size - offset)])
        }
    } else {
        object = m.somStorage(class.size)
    }

    classes.instances[object] = class.size

    m.words(object, class.table)

    return object
}

// somNew runs the most specific legacy initializer after allocating the object.
func (m *Machine) somNew(p params) int {
    object := m.somNewNoInit(p)

    if object != nullPointer {
        class := m.somInstanceClass(object)

        m.invoke(class.resolve(class.token("somInit")), object)
    }

    return object
}

// somRootInit validates the table of the newly initialized root object.
// SOMObject introduces no additional instance fields.
func (m *Machine) somRootInit(p params) int {
    check(m.somInstanceClass(p[0]) != nil, "invalid SOM object initialization")

    return rcOK
}

// somRootUninit checks the final ancestor in an explicit uninitialization
// chain. Storage remains valid until the caller frees the object.
func (m *Machine) somRootUninit(p params) int {
    check(m.somInstanceClass(p[0]) != nil, "invalid SOM object release")

    return rcOK
}

// somFreeObject runs the guest's uninitializer once and releases the object
// without allowing nested calls to recycle its storage during the callback.
func (m *Machine) somFreeObject(p params) int {
    classes := m.somRoots()
    object := p[0]
    size, owned := classes.instances[object]
    class := m.somInstanceClass(object)

    if !owned || class == nil || classes.byObject[object] != nil {
        return rcInvalidAddress
    }

    delete(classes.instances, object)
    m.invoke(class.resolve(class.token("somUninit")), object)
    m.words(object, nullPointer)

    classes.available[size] = append(classes.available[size], object)

    return rcOK
}

// somGetClassName returns the instance's class name in guest memory.
func (m *Machine) somGetClassName(p params) int {
    if class := m.somInstanceClass(p[0]); class != nil {
        return class.name
    }

    return nullPointer
}

// somGetClass returns the class object of a live instance.
func (m *Machine) somGetClass(p params) int {
    if class := m.somInstanceClass(p[0]); class != nil {
        return class.object
    }

    return nullPointer
}

// somIsA includes indirect instances of the requested ancestor.
func (m *Machine) somIsA(p params) int {
    if m.somInstanceClass(p[0]).somAncestor(m.somRoots().byObject[p[1]]) {
        return pmTrue
    }

    return pmFalse
}

// somIsInstanceOf tests only the immediate class.
func (m *Machine) somIsInstanceOf(p params) int {
    if p[1] != nullPointer && m.somGetClass(p) == p[1] {
        return pmTrue
    }

    return pmFalse
}

// somRespondsTo checks the instance's method dictionary by identifier.
func (m *Machine) somRespondsTo(p params) int {
    if m.somInstanceClass(p[0]).token(m.somMethodName(p[1])) != nullPointer {
        return pmTrue
    }

    return pmFalse
}

// somGetSize returns the size of the whole object, including its table pointer.
func (m *Machine) somGetSize(p params) int {
    if class := m.somInstanceClass(p[0]); class != nil {
        return class.size
    }

    return somNoData
}

// somInitClass initializes a metaclass instance from the single-inheritance
// ABI. The static method capacity is advisory because the dictionary grows.
func (m *Machine) somInitClass(p params) int {
    const (
        self = iota
        name
        parent
        introducedBytes
        capacity
        major
        minor
    )

    classes := m.somRoots()
    base := classes.byObject[p[parent]]

    if base == nil || classes.byObject[p[self]] != nil ||
        !m.somInstanceClass(p[self]).somAncestor(classes.meta) {
        return rcInvalidHandle
    }

    if !m.guestBuffer(p[name], somNameByte, readAccess) || m.text(p[name]) == "" {
        return rcInvalidAddress
    }

    m.somDefineClass(p[self], p[name], base, p[introducedBytes], p[major], p[minor])

    return rcOK
}

// somClassReady makes a completed class definition visible to the manager.
func (m *Machine) somClassReady(p params) int {
    class := m.somRoots().byObject[p[0]]

    if class == nil {
        return rcInvalidHandle
    }

    m.somRegisterClass(class)

    return rcOK
}

// somGetName returns a class's persistent name.
func (m *Machine) somGetName(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.name
    }

    return nullPointer
}

// somGetParent returns the immediate parent's class object or NULL at the root.
func (m *Machine) somGetParent(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil && class.parent != nil {
        return class.parent.object
    }

    return nullPointer
}

// somDescendedFrom follows the single-inheritance chain by class identity.
func (m *Machine) somDescendedFrom(p params) int {
    classes := m.somRoots()

    if classes.byObject[p[0]].somAncestor(classes.byObject[p[1]]) {
        return pmTrue
    }

    return pmFalse
}

// somCheckVersion compares the class implementation with the requested ABI.
func (m *Machine) somCheckVersion(p params) int {
    if m.somRoots().byObject[p[0]].somMatch(p[1], p[2]) {
        return pmTrue
    }

    return pmFalse
}

// somGetInstanceSize returns the total allocated size in bytes.
func (m *Machine) somGetInstanceSize(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.size
    }

    return somNoData
}

// somGetInstanceOffset returns the byte offset introduced by this class.
func (m *Machine) somGetInstanceOffset(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.offset
    }

    return somNoData
}

// somGetInstancePartSize returns this class's own data size in bytes.
func (m *Machine) somGetInstancePartSize(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.size - class.offset
    }

    return somNoData
}

// somGetParentTable returns the method-table list used by somParentResolve.
func (m *Machine) somGetParentTable(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.parentList
    }

    return nullPointer
}

// somGetClassTable returns the guest table used for this class's instances.
func (m *Machine) somGetClassTable(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.table
    }

    return nullPointer
}

// somSetClassData associates the class with its caller-owned static vector.
func (m *Machine) somSetClassData(p params) int {
    class := m.somRoots().byObject[p[0]]

    if class == nil {
        return rcInvalidHandle
    }

    class.data = p[1]

    return rcOK
}

// somGetClassData returns the static vector associated with the class.
func (m *Machine) somGetClassData(p params) int {
    if class := m.somRoots().byObject[p[0]]; class != nil {
        return class.data
    }

    return nullPointer
}

// somManagerRegister registers a class on behalf of the class manager.
func (m *Machine) somManagerRegister(p params) int {
    class := m.somRoots().byObject[p[1]]

    if class == nil {
        return rcInvalidHandle
    }

    m.somRegisterClass(class)

    return rcOK
}

// somUnregisterClass releases a registered class created by a guest.
// Live descendants and instances retain their superclass and metaclass.
// The three bootstrap classes live until the process closes.
func (m *Machine) somUnregisterClass(p params) int {
    const inUse = 1 // SOMClassMgr reports a nonzero result on failure.

    classes := m.somRoots()
    class := classes.byObject[p[1]]

    if class == nil || class == classes.object || class == classes.meta || class == classes.manager {
        return rcInvalidHandle
    }

    name := strings.ToUpper(m.text(class.name))

    if classes.byName[name] != class {
        return rcInvalidHandle
    }

    for _, other := range classes.byObject {
        if other.parent == class {
            return inUse
        }
    }

    for object := range classes.instances {
        if m.somInstanceClass(object) == class {
            return inUse
        }
    }

    delete(classes.byName, name)
    delete(classes.byObject, class.object)
    delete(classes.byTable, class.table)
    delete(classes.parents, class.parentList)

    for _, token := range class.memberTokens {
        delete(classes.members, token)
    }

    for _, token := range class.names {
        delete(classes.dynamic, token)
    }

    if class.data != nullPointer && m.guestBuffer(class.data, dwordBytes, dataPermissions) &&
        m.word(class.data) == class.object {
        m.words(class.data, nullPointer)
    }

    return m.somFreeObject(params{class.object})
}

// somClassFromID looks up a previously registered class by identifier.
func (m *Machine) somClassFromID(p params) int {
    name := strings.ToUpper(m.somMethodName(p[1]))

    if class := m.somRoots().byName[name]; class != nil {
        return class.object
    }

    return nullPointer
}

// somFindClass looks up a registered class implementing the given version.
func (m *Machine) somFindClass(p params) int {
    class := m.somClassFromID(p)

    if m.somRoots().byObject[class].somMatch(p[2], p[3]) {
        return class
    }

    return nullPointer
}
