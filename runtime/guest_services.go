package pm

import (
    "image"
    "math"
    "strings"
)

// guestServices keeps preferences and process-wide compatibility objects
// independent of the active presentation, host and other guest machines.
// Help instances outlive any temporary presentation that displays a topic.
type guestServices struct {
    configFiles  map[int]configHandle // Process-local character devices used by DosDevIOCtl.
    adapterScan  adapterScan          // Bounded processing time for a returned adapter image.
    systemValues map[int]int
    switches     map[int][]byte // Packed SWCNTRL entries in guest handle order.
    help         map[int]*helpInstance
    rexx         map[string]rexxEntry
    metafiles    map[int][]byte
    fileIcons    map[int]*image.RGBA
    bitmapCopies map[int]int // Live WinGetSysBitmap copies indexed by HBITMAP.
    bitmapSlot   int         // Rotating slot in the bounded system bitmap range.
    volume       int         // Master volume plus one. Zero selects the initial 100 percent.
    savedVolume  int
}

// setSystemValue retains writable PM preferences within the guest. Screen
// dimensions, hardware state, hide counts and reserved indices are read-only.
func (s *guestServices) setSystemValue(p params) int {
    index := int(int32(p[1]))
    basic := index >= svSwapButton && index <= svErrorDuration &&
        (index < svReservedFirst1 || index > svReservedLast1)
    extended := index >= svExtraKeyBeep && index <= svInsertMode ||
        index >= svMenuRollDownDelay && index <= svAnimationSpeed

    if p[0] > hwndDesktop || !basic && !extended || uint(p[2]) > math.MaxInt32 {
        return pmFalse
    }

    if s.systemValues == nil {
        s.systemValues = make(map[int]int)
    }

    s.systemValues[index] = p[2]

    return pmTrue
}

// masterAudio handles MCI_MASTERAUDIO for the guest mixer. Neither queries
// nor updates change the host system volume.
func (m *Machine) masterAudio(p params) int {
    const (
        masterVolume = 0x1000
        saveSetting  = 0x2000
        querySaved   = 0x4000
        queryCurrent = 0x8000
    )

    flags, block := p[2], p[3]

    switch {
        case p[0] != 0:
            return 5001

        case p[1] != mciMasterAudio || flags & masterVolume == 0:
            return 5018

        case block == 0:
            return 5017

        case flags &^ 0xf002 != 0:
            return 5054

        case flags & queryCurrent != 0 && flags & querySaved != 0:
            return 5028
    }

    if flags & (queryCurrent | querySaved) != 0 {
        setting := m.services.volume

        if flags & querySaved != 0 {
            setting = m.services.savedVolume
        }

        if setting == volumeUnset {
            setting = fullVolumePercent + volumeBias
        }

        m.words(block + dwordBytes, setting - volumeBias)

        return 0
    }

    value := m.word(block + 8)

    if value > 100 {
        return 5026
    }

    m.sound.changed = m.sound.changed || value != m.services.masterPercent()
    m.services.volume = value + volumeBias

    if flags & saveSetting != 0 {
        m.services.savedVolume = value + volumeBias
    }

    return 0
}

// rexxEntry identifies a guest DLL and its exported REXX function by name.
// Registration never loads a native DLL or starts a script interpreter.
type rexxEntry struct {
    module string
    export string
}

// rexxDuplicate and related SAA registration codes describe the private
// function table. DLL names are guest strings, never host search targets.
const (
    rexxDuplicate   = 10
    rexxFull        = 20
    rexxMissing     = 30
    rexxBadModule   = 40
    rexxBadExport   = 50
    rexxBadName     = 70
    rexxNameBytes   = 250 // Maximum external function name in bytes.
    rexxSlots       = 256 // Bound registrations in a single guest.
    rexxExportBytes = 255 // LX length-prefixed export.
)

// rexxRegisterFunctionDll registers a validated external function name inside the
// guest.
func (m *Machine) rexxRegisterFunctionDll(p params) int {
    name := strings.ToUpper(m.text(p[0]))

    if name == "" || len(name) > rexxNameBytes {
        return rexxBadName
    }

    functions := m.services.rexx
    _, exists := functions[name]

    if exists {
        return rexxDuplicate
    }

    if len(functions) >= rexxSlots {
        return rexxFull
    }

    module, export := m.text(p[1]), m.text(p[2])

    if module == "" || len(module) > guestPathBytes {
        return rexxBadModule
    }

    if export == "" || len(export) > rexxExportBytes {
        return rexxBadExport
    }

    if functions == nil {
        functions = make(map[string]rexxEntry)
        m.services.rexx = functions
    }

    functions[name] = rexxEntry{module: module, export: export}

    return rcOK
}

// rexxDeregisterFunction removes a private function or reports a missing
// registration.
func (m *Machine) rexxDeregisterFunction(p params) int {
    name := strings.ToUpper(m.text(p[0]))

    if name == "" || len(name) > rexxNameBytes {
        return rexxBadName
    }

    functions := m.services.rexx
    _, exists := functions[name]

    if !exists {
        return rexxMissing
    }

    delete(functions, name)

    return rcOK
}
