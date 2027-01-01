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
    liveSegments     map[int]int // Borrowed process selectors during DosLoadModule planning only.
    imports          []string
    farImports       []int // Flat import indexes in the order of fixed 16:16 entry points.
    addresses        map[string]int
    thunkMode        string
    budget, nextBase int
}

// maxGuestLibraries bounds the recursive DLL search and retained LX images.
const maxGuestLibraries = 32

// link shares a bounded import table and address space across LX modules.
func link(data []byte, files map[string][]byte) (*Image, error) {
    return linkProcess(data, files, nil)
}

// linkProcess optionally keeps the resolved addresses and remaining fixup
// budget for subsequent DosLoadModule calls on an installed system drive.
func linkProcess(data []byte, files map[string][]byte, state *linker) (im *Image, err error) {
    const (
        maxModuleFixups = 250_000 // Shared relocation budget for the complete LX process.
    )

    defer fault(&err)

    l := linker{
        files:     map[string][]byte{},
        loaded:    map[string]*Image{},
        aliases:   map[int]int{},
        addresses: map[string]int{},
        budget:    maxModuleFixups,
        thunkMode: apiThunkMode(),
    }

    check(len(files) <= maxGuestLibraries, "too many guest libraries")

    for name, b := range files {
        key, ok := strings.CutSuffix(strings.ToUpper(name), ".DLL")

        check(
            ok && len(key) > 0 && !strings.ContainsAny(key, "\\/:\x00") && len(b) > 0 && (nativeHeap || len(b) <= maxFile),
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
    im.farImports = l.farImports
    im.thunkMode = l.thunkMode

    for _, lib := range im.libraries {
        im.objects = append(im.objects, lib.image.objects...)
        im.portIO = im.portIO || lib.image.portIO
    }

    if state != nil {
        //all initial modules are linked, no raw file slices may outlive the input scope
        l.files = nil
        *state = l
    }

    return im, nil
}

// firstDLLHandle follows the executable's reserved process module handle.
const firstDLLHandle = mainModule + 1

// farAddress reuses a single 64 KiB selector for all references to a tile.
func (l *linker) farAddress(base, offset int) int {
    check(uint(offset) <= wordMask, "far offset too large")

    if l.aliases[base] == nullHandle {
        l.aliases[base] = freeAliasSelector(l.aliases, l.liveSegments)
    }

    return l.aliases[base] << wordBits | offset
}

// resolveFar links guest DLL entry points into virtual 16-bit segments.
// Imported call gates execute with the same virtual devices as internal
// gates. A system function instead receives one packed Pascal return stub.
func (l *linker) resolveFar(module, key string, ord int) int {
    if name := guestModuleKey(module); l.loaded[name] != nil || l.files[name] != nil {
        im := l.loadLibrary(name)

        if ord == lookupByName {
            ord = im.names[strings.TrimPrefix(key, module + ".")]
        }

        check(ord > 0 && ord <= len(im.entries), "missing guest DLL export %s", key)

        entry := im.entries[ord - 1]
        object := im.obj(entry.object, entry.offset)

        if entry.gate {
            im.portIO = true
        }

        return l.farAddress(object.addr, entry.offset)
    }

    flat := l.resolve(module, key, ord)

    if flat < traps {
        //absolute DOSCALLS selector exports have no associated procedure
        return flat << wordBits
    }

    index := (flat - trapAddress(0)) / flatStubBytes

    if insideAPIThunk(flat) {
        index = (flat - apiThunkBase) / apiThunkBytes
    }

    slot := slices.Index(l.farImports, index)

    if slot < 0 {
        slot = len(l.farImports)

        check(slot < maxFarImports, "too many segmented imports")

        l.farImports = append(l.farImports, index)
    }

    return l.farAddress(traps, farStubBase + slot * farStubBytes)
}

// resolve binds a DLL ordinal directly to emulated code. System APIs use
// two-byte import stubs, with a single slot per symbol across all modules.
func (l *linker) resolve(module, key string, ord int) int {
    //DOSCALLS exports information selectors as absolute values
    switch key {
        case "DOSCALLS.216":
            return localInfoSelector

        case "DOSCALLS.217":
            return globalInfoSelector

        case "DOSCALLS.419":
            return threadInfoSelector
    }

    if addr := l.addresses[key]; addr != 0 {
        return addr
    }

    if name := guestModuleKey(module); l.loaded[name] != nil || l.files[name] != nil {
        im := l.loadLibrary(name)

        if ord == lookupByName {
            ord = im.names[strings.TrimPrefix(key, module + ".")]
        }

        addr := im.export(ord)

        check(addr != 0, "missing or unsupported guest DLL export %s", key)

        l.addresses[key] = addr
    } else if rexxSymbols[name] != nil && l.files[rexxLibrary] == nil && l.loaded[rexxLibrary] == nil &&
        (l.files[reginaLibrary] != nil || l.loaded[reginaLibrary] != nil) {
        symbol := rexxSymbol(name, ord, strings.TrimPrefix(key, module + "."))
        provider := l.loadLibrary(reginaLibrary)
        address := provider.rexxProcedure(symbol)

        check(address != nullPointer, "missing guest REXX procedure %s", key)

        if symbol != rexxStartName {
            l.addresses[key] = address
        }
    }

    if l.addresses[key] == nullPointer {
        check(len(l.imports) < maxFlatImports, "too many imports")

        l.imports = append(l.imports, key)
        l.addresses[key] = apiEntryAddress(l.thunkMode, len(l.imports) - 1, exports.resolve(key))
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

// bigObject identifies a 32-bit default operand size in the LX object table.
const bigObject = 0x2000

// export resolves a one-based ordinal to a flat guest address. A call-gate
// bundle can point to a 32-bit object. Only a 16-bit gate requires a far call.
func (im *Image) export(ord int) int {
    if ord <= 0 || ord > len(im.entries) {
        return 0
    }

    e := im.entries[ord - 1]

    if e.object == nullHandle {
        return nullPointer
    }

    object := im.obj(e.object, e.offset)

    if e.gate && object.flags & bigObject == 0 {
        return nullPointer
    }

    return object.addr + e.offset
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

// guestModuleKey normalizes the extension-bearing LX module spelling used
// by some linkers to the explicit guest library filename stem. Keep the
// original qualified import for export name lookup/diagnostics. Never search
// host paths or apply this normalization to system API trap keys.
func guestModuleKey(module string) string {
    return strings.TrimSuffix(module, ".DLL")
}
