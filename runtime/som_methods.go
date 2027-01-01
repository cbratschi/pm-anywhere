package pm

import "strings"

// somMethod pairs a SOM Toolkit method with its system implementation.
// ClassData indexes below are zero-based after the leading class object.
// Gaps preserve the OS/2 4.5 Toolkit field order for unsupported methods.
type somMethod struct {
    name string
    call importHandler
}

// somObjectMethods lists the supported fields in SOMObjectClassData.
func somObjectMethods() []somMethod {
    const slots = 32 // SOMOBJ.H through somDefaultConstVAssign.

    return []somMethod{
        0:         {"somInit", (*Machine).somRootInit},
        1:         {"somUninit", (*Machine).somRootUninit},
        2:         {"somFree", (*Machine).somFreeObject},
        4:         {"somGetClassName", (*Machine).somGetClassName},
        5:         {"somGetClass", (*Machine).somGetClass},
        6:         {"somIsA", (*Machine).somIsA},
        7:         {"somRespondsTo", (*Machine).somRespondsTo},
        8:         {"somIsInstanceOf", (*Machine).somIsInstanceOf},
        9:         {"somGetSize", (*Machine).somGetSize},
        slots - 1: {},
    }
}

// somClassMethods lists the supported fields in SOMClassClassData.
func somClassMethods() []somMethod {
    const slots = 76 // SOMCLS.H through somcPrivate25.

    return []somMethod{
        0:         {"somNew", (*Machine).somNew},
        2:         {"somInitClass", (*Machine).somInitClass},
        3:         {"somClassReady", (*Machine).somClassReady},
        4:         {"somGetName", (*Machine).somGetName},
        5:         {"somGetParent", (*Machine).somGetParent},
        6:         {"somDescendedFrom", (*Machine).somDescendedFrom},
        7:         {"somCheckVersion", (*Machine).somCheckVersion},
        8:         {"somFindMethod", (*Machine).somFindMethod},
        9:         {"somFindMethodOk", (*Machine).somFindMethodOK},
        10:        {"somSupportsMethod", (*Machine).somSupportsMethod},
        12:        {"somGetInstanceSize", (*Machine).somGetInstanceSize},
        13:        {"somGetInstanceOffset", (*Machine).somGetInstanceOffset},
        14:        {"somGetInstancePartSize", (*Machine).somGetInstancePartSize},
        17:        {"somGetPClsMtab", (*Machine).somGetParentTable},
        18:        {"somGetClassMtab", (*Machine).somGetClassTable},
        19:        {"somAddStaticMethod", (*Machine).somAddStaticMethod},
        20:        {"somOverrideSMethod", (*Machine).somOverrideMethod},
        21:        {"somAddDynamicMethod", (*Machine).somAddDynamicMethod},
        24:        {"somFindSMethod", (*Machine).somFindStaticMethod},
        25:        {"somFindSMethodOk", (*Machine).somFindStaticMethodOK},
        28:        {"somSetClassData", (*Machine).somSetClassData},
        29:        {"somGetClassData", (*Machine).somGetClassData},
        30:        {"somNewNoInit", (*Machine).somNewNoInit},
        32:        {"somGetInstanceToken", (*Machine).somGetClassTable},
        33:        {"somGetMemberToken", (*Machine).somGetMemberToken},
        37:        {"somGetMethodToken", (*Machine).somGetMethodToken},
        39:        {"somGetPClsMtabs", (*Machine).somGetParentTable},
        slots - 1: {},
    }
}

// somManagerMethods lists the supported fields in SOMClassMgrClassData.
func somManagerMethods() []somMethod {
    const slots = 22 // SOMCM.H through somUnregisterClassLibrary.

    return []somMethod{
        1:         {"somFindClass", (*Machine).somFindClass},
        2:         {"somClassFromId", (*Machine).somClassFromID},
        3:         {"somRegisterClass", (*Machine).somManagerRegister},
        4:         {"somUnregisterClass", (*Machine).somUnregisterClass},
        slots - 1: {},
    }
}

// somInstallMethod associates an opaque token with a concrete procedure.
// Overrides reuse the introducing class's token even across several levels.
func (m *Machine) somInstallMethod(class *somClass, name, descriptor string, implementation int) int {
    token := m.somStorage(dwordBytes)
    class.methods[token] = implementation
    class.names[strings.ToUpper(name)] = token

    if descriptor != "" {
        class.names[strings.ToUpper(descriptor)] = token
    }

    m.words(token, implementation)

    return token
}

// token searches for a method ID or a qualified descriptor inherited
// from a parent. A qualified name must match its introducing class.
func (class *somClass) token(name string) int {
    name = strings.ToUpper(name)

    for current := class; current != nil; current = current.parent {
        if token := current.names[name]; token != nullPointer {
            return token
        }
    }

    return nullPointer
}

// resolve selects the most specific implementation of a method token.
func (class *somClass) resolve(token int) int {
    for current := class; current != nil; current = current.parent {
        if entry := current.methods[token]; entry != nullPointer {
            return entry
        }
    }

    return nullPointer
}

// somResolve finds the implementation for an object and a method token.
func (m *Machine) somResolve(p params) int {
    return m.somInstanceClass(p[0]).resolve(p[1])
}

// somParentResolve starts lookup with the class named by the parent list.
func (m *Machine) somParentResolve(p params) int {
    return m.somRoots().parents[p[0]].resolve(p[1])
}

// somClassResolve looks up a method on a specific class's instances.
func (m *Machine) somClassResolve(p params) int {
    return m.somRoots().byObject[p[0]].resolve(p[1])
}

// somGetMemberToken returns a stable token for a byte offset within
// the instance data of the class identified by the supplied token.
func (m *Machine) somGetMemberToken(p params) int {
    classes := m.somRoots()
    offset, class := p[1], classes.byTable[p[2]]

    if class == nil || offset < 0 || offset >= class.size - class.offset ||
        !classes.byObject[p[0]].somAncestor(class) {
        return nullPointer
    }

    if token := class.memberTokens[offset]; token != nullPointer {
        return token
    }

    token := m.somStorage(dwordBytes)
    class.memberTokens[offset] = token
    classes.members[token] = somMember{class: class, offset: offset}

    return token
}

// somDataResolve adds a class or member offset to a compatible instance.
func (m *Machine) somDataResolve(p params) int {
    classes := m.somRoots()
    member, found := classes.members[p[1]]

    if !found {
        member.class = classes.byTable[p[1]]
    }

    if !m.somInstanceClass(p[0]).somAncestor(member.class) {
        return nullPointer
    }

    return p[0] + member.class.offset + member.offset
}

// somMethodName reads a normalized SOM identifier in the guest's code page.
func (m *Machine) somMethodName(id int) string {
    return m.text(m.somStringFromId(params{id}))
}

// somAddStaticMethod adds a named guest method and returns its new token.
func (m *Machine) somAddStaticMethod(p params) int {
    class := m.somRoots().byObject[p[0]]
    name := m.somMethodName(p[1])
    descriptor := m.somMethodName(p[2])

    if class == nil || name == "" || p[3] == nullPointer {
        return nullPointer
    }

    return m.somInstallMethod(class, name, descriptor, p[3])
}

// somOverrideMethod replaces an inherited procedure on this class only.
func (m *Machine) somOverrideMethod(p params) int {
    class := m.somRoots().byObject[p[0]]
    name := m.somMethodName(p[1])
    token := class.token(name)

    check(token != nullPointer && p[2] != nullPointer, "unknown SOM override %q", name)

    class.methods[token] = p[2]

    return rcOK
}

// somGetMethodToken finds a method's original, stable token.
func (m *Machine) somGetMethodToken(p params) int {
    return m.somRoots().byObject[p[0]].token(m.somMethodName(p[1]))
}

// somAddDynamicMethod adds a name-based implementation or overrides an
// inherited entry. An override of a static method keeps the static token.
func (m *Machine) somAddDynamicMethod(p params) int {
    class := m.somRoots().byObject[p[0]]
    name := m.somMethodName(p[1])

    if token := class.token(name); token != nullPointer {
        class.methods[token] = p[3]
    } else if token := m.somAddStaticMethod(p); token != nullPointer {
        m.somRoots().dynamic[token] = true
    }

    return rcOK
}

// somFindMethod writes the selected implementation or NULL. The boolean
// result denotes a static method, not the success of the name search.
func (m *Machine) somFindMethod(p params) int {
    if !m.guestBuffer(p[2], dwordBytes, writeAccess) {
        return pmFalse
    }

    classes := m.somRoots()
    token := m.somGetMethodToken(p)
    entry := classes.byObject[p[0]].resolve(token)

    m.words(p[2], entry)

    if entry != nullPointer && !classes.dynamic[token] {
        return pmTrue
    }

    return pmFalse
}

// somFindMethodOK requires a valid implementation for this identifier.
func (m *Machine) somFindMethodOK(p params) int {
    result := m.somFindMethod(p)

    check(m.word(p[2]) != nullPointer, "unknown SOM method %q", m.somMethodName(p[1]))

    return result
}

// somFindStaticMethod looks up an implementation by ID on the given class.
func (m *Machine) somFindStaticMethod(p params) int {
    token := m.somGetMethodToken(p)

    if m.somRoots().dynamic[token] {
        return nullPointer
    }

    return m.somRoots().byObject[p[0]].resolve(token)
}

// somFindStaticMethodOK requires that the method is present and static.
func (m *Machine) somFindStaticMethodOK(p params) int {
    entry := m.somFindStaticMethod(p)

    check(entry != nullPointer, "unknown static SOM method %q", m.somMethodName(p[1]))

    return entry
}

// somSupportsMethod checks if a class or any ancestor introduces the method.
func (m *Machine) somSupportsMethod(p params) int {
    if m.somGetMethodToken(p) != nullPointer {
        return pmTrue
    }

    return pmFalse
}
