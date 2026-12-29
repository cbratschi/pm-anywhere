package pm

import (
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// lxModuleName returns the optional first resident name of an LX module.
// Zero is the special name-table ordinal reserved for the module itself.
func lxModuleName(table reader) string {
    const moduleOrdinal = 0

    size := table.u8()

    if size == 0 {
        return ""
    }

    name := table.take(size)

    if table.u16() != moduleOrdinal {
        return ""
    }

    return string(name)
}

// moduleAddress identifies a 32-bit address inside a loaded LX object.
// Object numbers and offsets are both zero based in DosQueryModFromEIP.
type moduleAddress struct {
    handle, index, offset int
    name                  string // Short module name in guest bytes, without a terminating NUL.
}

// addressInModule checks mapped object ranges, including their zero-filled
// tails. A module without an internal name falls back to its virtual file stem.
func (im *Image) addressInModule(address, handle int, path string) (moduleAddress, bool) {
    for index, obj := range im.objects {
        offset := address - obj.addr

        if offset < 0 || offset >= len(obj.data) {
            continue
        }

        name := im.residentName

        if name == "" {
            leaf := path[strings.LastIndexAny(path, "\\/:") + 1:]

            if ext := strings.LastIndexByte(leaf, '.'); ext >= 0 {
                leaf = leaf[:ext]
            }

            var err error

            name, err = charmap.CodePage850.NewEncoder().String(leaf)

            if err != nil {
                return moduleAddress{}, false
            }
        }

        return moduleAddress{handle: handle, index: index, offset: offset, name: name}, true
    }

    return moduleAddress{}, false
}

// loadedAddress looks in each DLL before the executable because the linker
// appends the DLL mappings to the executable's CPU initialization list.
func (m *Machine) loadedAddress(address int) (moduleAddress, bool) {
    for _, lib := range m.Image.libraries {
        if lib.image == nil {
            continue
        }

        if found, ok := lib.image.addressInModule(address, lib.handle, lib.name); ok {
            return found, true
        }
    }

    return m.Image.addressInModule(address, mainModule, m.Name)
}

// dosQueryModFromEIP reports the HMODULE, local object number, short name
// and object-relative offset for a guest address. Validate all destinations
// before writing any part of the result.
func (m *Machine) dosQueryModFromEIP(p params) int {
    found, ok := m.loadedAddress(p[5])

    if !ok {
        return rcInvalidAddress
    }

    if p[2] <= len(found.name) ||
        !m.guestBuffer(p[0], dwordBytes, writeAccess) ||
        !m.guestBuffer(p[1], dwordBytes, writeAccess) ||
        !m.guestBuffer(p[3], len(found.name) + 1, writeAccess) ||
        !m.guestBuffer(p[4], dwordBytes, writeAccess) {
        return rcInvalidParameter
    }

    m.words(p[0], found.handle)
    m.words(p[1], found.index)
    m.write(p[3], append([]byte(found.name), stringTerminator))
    m.words(p[4], found.offset)

    return rcOK
}
