package pm

import "strings"

// somClasses tracks single-inheritance SOM classes and their guest method
// tables. Lookups distinguish a class object from its ordinary instances.
type somClasses struct {
    object, meta, manager *somClass
    managerSlot           int // The SOMClassMgrObject data export holds the live manager.

    byObject  map[int]*somClass
    byTable   map[int]*somClass
    byName    map[string]*somClass
    parents   map[int]*somClass
    members   map[int]somMember // Instance member tokens returned by somGetMemberToken.
    dynamic   map[int]bool      // Methods added through the name-based API.
    instances map[int]int       // Owned object addresses and their storage sizes.
    available map[int][]int     // Freed records partitioned by allocation size.
    building  map[int]bool      // Class data currently being initialized.
}

// somMember identifies a field within data introduced by one ancestor.
type somMember struct {
    class  *somClass
    offset int // Byte offset from the start of this class's introduced data.
}

// somClass records the public method table prefix, the static class data
// address and the offsets of the instance data introduced at this level.
type somClass struct {
    object, name, data, auxiliary int
    table, parentList             int
    major, minor                  int
    parent                        *somClass
    offset, size                  int
    methods                       map[int]int    // Method token to implementation, including overrides.
    memberTokens                  map[int]int    // Field offset to opaque token.
    names                         map[string]int // Method name or descriptor to token.
}

// somTableWords describes the public 32-bit prefix of somMethodTab in
// SOMAPI.H. Methods are resolved through SOM tokens, not native pointers.
const (
    somTableWords   = 9
    somObjectHeader = dwordBytes // Pointer to the class method table.
    somNoData       = 0          // No bytes of instance data.
    somNameByte     = 1          // First byte of a NUL-terminated class name.
    somAlignment    = dwordBytes // Single-inheritance OS/2 C data alignment.
    somCoreMajor    = 1          // SOMObject, SOMClass and SOMClassMgr in the 4.5 Toolkit.
    somCoreMinor    = 5
)

// somRoots constructs the three bootstrap classes once. The class of
// SOMClass is SOMClass itself. The class manager is an ordinary instance.
func (m *Machine) somRoots() *somClasses {
    classes := &m.somState().classes

    if classes.object != nil {
        return classes
    }

    classes.byObject = make(map[int]*somClass)
    classes.byTable = make(map[int]*somClass)
    classes.byName = make(map[string]*somClass)
    classes.parents = make(map[int]*somClass)
    classes.members = make(map[int]somMember)
    classes.dynamic = make(map[int]bool)
    classes.instances = make(map[int]int)
    classes.available = make(map[int][]int)
    classes.building = make(map[int]bool)

    classes.object = m.somBaseClass("SOMObject", nil, somObjectMethods())
    classes.meta = m.somBaseClass("SOMClass", classes.object, somClassMethods())
    classes.manager = m.somBaseClass("SOMClassMgr", classes.object, somManagerMethods())

    for _, class := range []*somClass{classes.object, classes.meta, classes.manager} {
        m.words(class.object, classes.meta.table)
        m.somRegisterClass(class)
    }

    classes.managerSlot = m.somStorage(dwordBytes)
    manager := m.somStorage(somObjectHeader)

    m.words(manager, classes.manager.table)
    m.words(classes.managerSlot, manager)

    return classes
}

// somBaseClass publishes the class object followed by the method tokens
// at their specified SOM Toolkit ClassData field positions.
func (m *Machine) somBaseClass(name string, parent *somClass, methods []somMethod) *somClass {
    const (
        classPointer   = 1 // First cell of the class data vector.
        auxiliaryWords = 8 // Parent, instance token and SOMObject's six varargs wrappers.
    )

    address := m.somStorage(somObjectHeader)
    label := m.somString([]byte(name))
    class := m.somDefineClass(address, label, parent, somNoData, somCoreMajor, somCoreMinor)
    class.data = m.somStorage((classPointer + len(methods)) * dwordBytes)
    class.auxiliary = m.somStorage(auxiliaryWords * dwordBytes)

    m.words(class.data, address)
    m.words(class.auxiliary, class.parentList, class.table)

    for field, method := range methods {
        if method.call == nil {
            continue
        }

        implementation := m.somProcedure(name + "." + method.name, method.call)
        token := m.somInstallMethod(class, method.name, "", implementation)

        m.words(class.data + (classPointer + field) * dwordBytes, token)
    }

    return class
}

// somDefineClass installs a class object with one optional parent and
// computes the storage inherited from it. Class data is supplied later.
func (m *Machine) somDefineClass(address, name int, parent *somClass, introduced, major, minor int) *somClass {
    const (
        tableBytes  = somTableWords * dwordBytes
        parentWords = 2 // somMethodTabList contains a table and a successor.
    )

    classes := &m.somState().classes
    offset := somObjectHeader
    parentList := nullPointer

    if parent != nil {
        offset = (parent.size + somAlignment - 1) & -somAlignment
        parentList = m.somStorage(parentWords * dwordBytes)
        classes.parents[parentList] = parent

        m.words(parentList, parent.table, parent.parentList)
    }

    check(introduced >= 0 && introduced <= maxAllocationBytes - offset, "invalid SOM instance size")

    class := &somClass{
        object:       address,
        name:         name,
        table:        m.somStorage(tableBytes),
        parent:       parent,
        parentList:   parentList,
        offset:       offset,
        size:         offset + introduced,
        major:        major,
        minor:        minor,
        methods:      make(map[int]int),
        memberTokens: make(map[int]int),
        names:        make(map[string]int),
    }
    classes.byObject[address] = class
    classes.byTable[class.table] = class

    m.words(class.table, address, nullPointer, name, class.size, somAlignment, tableBytes)

    return class
}

// somMatch checks an implementation against the requested interface version.
// Major zero permits the current implementation.
func (class *somClass) somMatch(major, minor int) bool {
    const anyVersion = 0

    return class != nil && (major == anyVersion || major == class.major && minor <= class.minor)
}

// somAncestor reports whether class derives from or equals ancestor.
func (class *somClass) somAncestor(ancestor *somClass) bool {
    for current := class; current != nil; current = current.parent {
        if current == ancestor {
            return true
        }
    }

    return false
}

// somInstanceClass follows the first guest word to a known method table.
func (m *Machine) somInstanceClass(object int) *somClass {
    if !m.guestBuffer(object, somObjectHeader, readAccess) {
        return nil
    }

    return m.somRoots().byTable[m.word(object)]
}

// somRegisterClass makes a completed class available by name.
func (m *Machine) somRegisterClass(class *somClass) {
    name := strings.ToUpper(m.text(class.name))

    m.somState().classes.byName[name] = class
}

// somClassClassData returns SOMClass's static method-token vector.
func (m *Machine) somClassClassData(_ params) int {
    return m.somRoots().meta.data
}

// somClassCClassData returns SOMClass's auxiliary data.
func (m *Machine) somClassCClassData(_ params) int {
    return m.somRoots().meta.auxiliary
}

// somClassMgrClassData returns the class manager's method-token vector.
func (m *Machine) somClassMgrClassData(_ params) int {
    return m.somRoots().manager.data
}

// somClassMgrCClassData returns the class manager's auxiliary data.
func (m *Machine) somClassMgrCClassData(_ params) int {
    return m.somRoots().manager.auxiliary
}

// somClassMgrObject returns the address of the manager pointer.
func (m *Machine) somClassMgrObject(_ params) int {
    return m.somRoots().managerSlot
}

// somObjectClassData returns SOMObject's static method-token vector.
func (m *Machine) somObjectClassData(_ params) int {
    return m.somRoots().object.data
}

// somObjectCClassData returns SOMObject's auxiliary data.
func (m *Machine) somObjectCClassData(_ params) int {
    return m.somRoots().object.auxiliary
}

// somEnvironmentNew initializes the process class environment and returns
// the current manager object, rather than the address of its export.
func (m *Machine) somEnvironmentNew(_ params) int {
    return m.word(m.somRoots().managerSlot)
}

// somClassMgrNewClass returns the manager class if the requested version fits.
func (m *Machine) somClassMgrNewClass(p params) int {
    return m.somCoreClass(m.somRoots().manager, p)
}

// somClassNewClass returns the metaclass for a compatible SOM interface.
func (m *Machine) somClassNewClass(p params) int {
    return m.somCoreClass(m.somRoots().meta, p)
}

// somObjectNewClass returns the root class for a compatible SOM interface.
func (m *Machine) somObjectNewClass(p params) int {
    return m.somCoreClass(m.somRoots().object, p)
}

// somCoreClass checks the requested major and minimum minor version.
func (m *Machine) somCoreClass(class *somClass, p params) int {
    if class.somMatch(p[0], p[1]) {
        return class.object
    }

    return nullPointer
}

// somConstructClass invokes an older single-inheritance class initializer
// once per class-data location. The guest publishes its own class object.
func (m *Machine) somConstructClass(p params) int {
    classes := m.somRoots()
    entry, parent, meta, data := p[0], p[1], p[2], p[3]

    if !m.guestBuffer(data, dwordBytes, dataPermissions) || classes.building[data] ||
        m.word(data) != nullPointer || !m.guestBuffer(entry, entryProbeBytes, executeAccess) {
        return rcOK
    }

    classes.building[data] = true

    defer delete(classes.building, data)

    m.invoke(entry, parent, meta)

    return rcOK
}
