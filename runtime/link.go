package pm

import (
    "fmt"
    "maps"
    "slices"
    "strings"
)

// library represents one imported module. No native library names or host
// pointers are derived from the LX tables.
type library struct {
    name   string
    image  *Image
    handle int
}

// linker shares selectors, import stubs and address allocation across
// the executable and the DLLs explicitly supplied for this process.
type linker struct {
    files  map[string][]byte
    loaded map[string]*Image

    libraries        []library
    aliases          map[int]int
    imports          []string
    addresses        map[string]int
    budget, nextBase int
}

// link shares a bounded import table and address space across LX modules.
func link(data []byte, files map[string][]byte) (im *Image, err error) {
    const (
        maxModuleFixups   = 250_000 // Shared relocation budget for the complete LX process.
        maxGuestLibraries = 32      // Bound recursive module loading and retained images.
    )

    defer fault(&err)

    l := linker{
        files:     map[string][]byte{},
        loaded:    map[string]*Image{},
        aliases:   map[int]int{},
        addresses: map[string]int{},
        budget:    maxModuleFixups,
    }

    check(len(files) <= maxGuestLibraries, "too many guest libraries")

    for name, b := range files {
        key, ok := strings.CutSuffix(strings.ToUpper(name), ".DLL")

        check(
            ok && len(key) > 0 && !strings.ContainsAny(key, "\\/:\x00") && len(b) > 0 && len(b) <= maxFile,
            "invalid guest library %q",
            name,
        )
        check(l.files[key] == nil, "duplicate guest library %q", name)

        l.files[key] = b
    }

    im = l.decode(data, false)

    // Explicit side modules can also be opened by DosLoadModule. They
    // are prelinked here in stable order, without consulting any host path.
    for _, name := range slices.Sorted(maps.Keys(l.files)) {
        l.loadLibrary(name)
    }

    im.libraries = l.libraries
    im.Imports = l.imports

    for _, lib := range im.libraries {
        im.objects = append(im.objects, lib.image.objects...)
        im.portIO = im.portIO || lib.image.portIO
    }

    return im, nil
}

// firstDLLHandle follows the executable's reserved process module handle.
const firstDLLHandle = mainModule + 1

// resolve binds a DLL ordinal directly to emulated code. System APIs use
// two-byte import stubs, with a single slot per symbol across all modules.
func (l *linker) resolve(module, key string, ord int) int {
    //DOSCALLS exports the global and thread information selectors as absolute values
    if key == "DOSCALLS.217" {
        return gis >> tileSelectorShift
    }

    if key == "DOSCALLS.419" {
        return threadInfoSelector
    }

    if addr := l.addresses[key]; addr != 0 {
        return addr
    }

    if l.files[module] != nil {
        im := l.loadLibrary(module)

        if ord == lookupByName {
            ord = im.names[strings.TrimPrefix(key, module + ".")]
        }

        addr := im.export(ord)

        check(addr != 0, "missing or unsupported guest DLL export %s", key)

        l.addresses[key] = addr
    } else {
        check(len(l.imports) < maxFlatImports, "too many imports")

        l.imports = append(l.imports, key)
        l.addresses[key] = trapAddress(len(l.imports) - 1)
    }

    return l.addresses[key]
}

// loadLibrary walks imports before assigning a module handle. A nil
// placeholder marks a recursive reference in a dependency cycle.
func (l *linker) loadLibrary(name string) *Image {
    if im, ok := l.loaded[name]; ok {
        check(im != nil, "cyclic guest DLL dependency at %s", name)

        return im
    }

    l.loaded[name] = nil
    im := l.decode(l.files[name], true)
    l.loaded[name] = im
    l.libraries = append(l.libraries, library{"C:\\" + name + ".DLL", im, len(l.libraries) + firstDLLHandle})

    return im
}

// export resolves a one-based ordinal to a guest address.
func (im *Image) export(ord int) int {
    if ord <= 0 || ord > len(im.entries) {
        return 0
    }

    e := im.entries[ord - 1]

    if e.object == 0 || e.gate {
        return 0
    }

    return im.obj(e.object, e.offset).addr + e.offset
}

// readNames reads length-prefixed LX export names and their ordinals.
func (im *Image) readNames(r reader) {
    for n := r.u8(); n != 0; n = r.u8() {
        name := string(r.take(n))

        if ord := r.u16(); ord != 0 {
            check(len(im.names) < wordMask, "too many LX export names")

            im.names[name] = ord
        }
    }
}

// initLibraries calls each guest DLL's initialization routine on the
// process stack before dispatching the executable's first instruction.
func (m *Machine) initLibraries() {
    for _, lib := range m.Image.libraries {
        if lib.image.entry == 0 {
            continue
        }

        if m.Trace != nil {
            fmt.Fprintf(m.Trace, "Initialize %s handle %d\n", lib.name, lib.handle)
        }

        check(m.invoke(lib.image.entry, lib.handle, 0) != 0, "initializing %s failed", lib.name)
    }
}
