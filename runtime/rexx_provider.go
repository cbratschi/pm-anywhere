package pm

import "strings"

// reginaLibrary identifies the optional guest interpreter. Resolve the
// SAA entry points only in an explicitly linked 32-bit OS/2 DLL.
const (
    rexxLibrary       = "REXX"
    reginaLibrary     = "REGINA"
    rexxStartName     = "RexxStart"
    rexxUnreadable    = -3                             // REXX Reference, error 3, program unreadable.
    reginaImageHeader = "Regina's Internal Format\r\n" // Prefix written by the OS/2 interpreter.
)

// rexxSymbols records the REXX.LIB ordinals from IBM's OS/2 4.5 Toolkit.
// Regina exports these procedures by name, with a different ordinal table.
var rexxSymbols = map[string]map[int]string{
    rexxLibrary: {
        1: rexxStartName,
        2: "RexxVariablePool",
        3: "RexxSetHalt",
        4: "RexxSetTrace",
        5: "RexxResetTrace",
    },
    "REXXAPI": {
        1:  "RexxCreateQueue",
        2:  "RexxDeleteQueue",
        3:  "RexxAddQueue",
        4:  "RexxPullQueue",
        5:  "RexxQueryQueue",
        6:  "RexxRegisterSubcomDll",
        7:  "RexxRegisterSubcomExe",
        8:  "RexxQuerySubcom",
        9:  "RexxDeregisterSubcom",
        10: "RexxLoadSubcom",
        11: "RexxRegisterExitDll",
        12: "RexxRegisterExitExe",
        13: "RexxDeregisterExit",
        14: "RexxQueryExit",
        15: "RexxCallExit",
        16: "RexxCallSubcom",
        17: "RexxRegisterFunctionDll",
        18: "RexxRegisterFunctionExe",
        19: "RexxDeregisterFunction",
        20: "RexxQueryFunction",
        21: "RexxCallFunction",
        22: "RexxAddMacro",
        23: "RexxDropMacro",
        24: "RexxClearMacroSpace",
        25: "RexxLoadMacroSpace",
        26: "RexxQueryMacro",
        27: "RexxReorderMacro",
        28: "RexxSaveMacroSpace",
        29: "RexxExecuteMacroFunction",
    },
}

// rexxSymbol returns the published SAA spelling, excluding private
// interpreter exports and procedures belonging to the other module.
func rexxSymbol(module string, ordinal int, name string) string {
    table := rexxSymbols[module]

    if ordinal != lookupByName {
        return table[ordinal]
    }

    for _, symbol := range table {
        if strings.EqualFold(name, symbol) {
            return symbol
        }
    }

    return ""
}

// rexxProcedure returns only a flat, executable guest entry point. A
// data export, missing image or missing name cannot supply an SAA procedure.
func (im *Image) rexxProcedure(symbol string) int {
    if im == nil || symbol == "" {
        return nullPointer
    }

    ordinal := im.names[symbol]

    if ordinal <= lookupByName || ordinal > len(im.entries) {
        return nullPointer
    }

    entry := im.entries[ordinal - 1]

    if entry.gate || entry.object <= nullHandle || entry.object > len(im.objects) {
        return nullPointer
    }

    obj := im.objects[entry.object - 1]

    if obj.flags & (bigObject | executeAccess) != bigObject | executeAccess ||
        entry.offset < 0 || entry.offset >= len(obj.data) {
        return nullPointer
    }

    return obj.addr + entry.offset
}

// linkedInterpreter matches the complete DLL filename in the guest's
// linked module list, including libraries loaded by guest path.
func (m *Machine) linkedInterpreter(stem string) *Image {
    if m.Image != nil {
        for _, lib := range m.Image.libraries {
            if lib.name[strings.LastIndexByte(lib.name, '\\') + 1:] == stem + ".DLL" {
                return lib.image
            }
        }
    }

    return nil
}

// rexxProvider returns Regina only when this guest uses its SAA adapter.
// OS/2 REXX.DLL resolves its own exports directly through the LX loader.
func (m *Machine) rexxProvider() *Image {
    if m.linkedInterpreter(rexxLibrary) != nil {
        return nil
    }

    return m.linkedInterpreter(reginaLibrary)
}

// useREXXServices exposes process-local SAA services to an OS/2 interpreter
// that has no separate REXXAPI.DLL. Regina has its own registration tables.
func (m *Machine) useREXXServices(handle int) bool {
    return handle == rexxAPIModule && m.linkedInterpreter(rexxLibrary) != nil &&
        m.linkedInterpreter(systemModules[rexxAPIModule]) == nil
}

// rexxQuery resolves an OS/2 module handle and an ordinal or procedure
// name. The guest receives the same code address as a static LX import.
func (m *Machine) rexxQuery(p params) int {
    provider := m.rexxProvider()

    if provider == nil {
        return nullPointer
    }

    name := ""

    if p[1] == lookupByName {
        name = m.text(p[2])
    }

    return provider.rexxProcedure(rexxSymbol(systemModules[p[0]], p[1], name))
}

// rexxStart dispatches SAA programs to the linked guest interpreter. A
// tokenized image belongs to the interpreter that produced it. Regina can
// return success without executing a foreign image. Report error 3 when
// there is no source, or request a new image from the supplied source.
// A pair of NULL strings retains the SAA macrospace lookup convention.
func (m *Machine) rexxStart(p params) int {
    const (
        inStore           = 3                   // Fourth argument points to two consecutive RXSTRINGs.
        stringPointer     = dwordBytes          // RXSTRING.strptr follows ULONG strlength.
        inStoreBytes      = 2 * rexxStringBytes // Source followed by tokenized image.
        emptyStringLength = 0                   // Discard an incompatible token buffer without freeing caller storage.
    )

    provider := m.rexxProvider()

    if provider == nil {
        return m.unsupportedImport(p)
    }

    entry := provider.rexxProcedure(rexxStartName)

    if entry == nullPointer {
        return rcProcNotFound
    }

    if pair := p[inStore]; pair != nullPointer {
        if !m.guestBuffer(pair, inStoreBytes, readAccess) {
            return rcInvalidAddress
        }

        image := pair + rexxStringBytes
        tokens := m.word(image + stringPointer)

        if tokens != nullPointer && !m.reginaTokens(tokens, m.word(image)) {
            if m.word(pair + stringPointer) == nullPointer {
                return rexxUnreadable
            }

            if !m.guestBuffer(image, rexxStringBytes, writeAccess) {
                return rcInvalidAddress
            }

            m.words(image, emptyStringLength, nullPointer)
        }
    }

    //keep the original stack and thread so a script can block on PM events
    m.set(ip, entry)

    return m.reg(ax)
}

// reginaTokens recognizes the provider's image format. The interpreter
// remains responsible for verifying its version and internal structure.
func (m *Machine) reginaTokens(address, length int) bool {
    return length >= len(reginaImageHeader) &&
        m.guestBuffer(address, len(reginaImageHeader), readAccess) &&
        string(m.read(address, len(reginaImageHeader))) == reginaImageHeader
}
