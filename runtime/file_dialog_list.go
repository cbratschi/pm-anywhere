package pm

import "slices"

// The packed FILEDLG fields after szFullFile contain a 32-bit PAPSZ and a
// 32-bit item count. PMSTDDLG.H leaves the optional coordinates after them.
const (
    fileListOffset        = filePathOffset + guestPathBytes // papszFQFilename
    fileCountOffset       = fileListOffset + dwordBytes     // ulFQFCount
    fileListEnd           = fileCountOffset + dwordBytes
    fdsMultipleSel        = 0x0400 // FDS_MULTIPLESEL
    fdsNoError            = 0      // Successful FILEDLG.lSRC.
    fdsErrOutOfMemory     = 7      // FDS_ERR_OUT_OF_MEMORY
    fdsErrPathTooLong     = 8      // FDS_ERR_PATH_TOO_LONG
    fdsErrInvalidPathFile = 6      // FDS_ERR_INVALID_PATHFILE
)

// selectedFiles resolves list rows in display order. Typed names take the
// separate szFullFile path. Recheck every file against the virtual drive
// in case the directory changed while the dialog was open.
func (p *filePicker) selectedFiles() ([]string, bool) {
    if !p.multiple || p.files == nil || p.files.selection == litNone {
        return nil, true
    }

    rows := p.files.listState().rows
    paths := make([]string, 0, len(rows))
    documents := p.Documents()

    for _, row := range rows {
        if row < 0 || row >= len(p.files.items) {
            return nil, false
        }

        file := p.path(p.files.items[row])

        if _, found := slices.BinarySearch(documents, file); file == "" || !found {
            return nil, false
        }

        paths = append(paths, file)
    }

    return paths, true
}

// fileDialogList allocates one private block for both the NULL-terminated
// pointer array and its ASCIIZ names. Guest edits to pointers cannot alter
// what WinFreeFileDlgList will free. The returned code is FILEDLG.lSRC.
func (m *Machine) fileDialogList(paths []string) (int, int) {
    const terminator = 1 // Final NULL pointer in a PAPSZ table.

    table := make([]byte, (len(paths) + terminator) * dwordBytes)
    codec := m.fileEncoding()

    for i, path := range paths {
        name, ok := codec.encode(path)

        if !ok {
            return nullPointer, fdsErrInvalidPathFile
        }

        if len(name) >= guestPathBytes {
            return nullPointer, fdsErrPathTooLong
        }

        le.PutUint32(table[i * dwordBytes:], uint32(len(table)))

        table = append(table, name...)
        table = append(table, stringTerminator)
    }

    address := m.allocatePMBlock(len(table))

    if address == nullPointer {
        return nullPointer, fdsErrOutOfMemory
    }

    for i := range paths {
        entry := table[i * dwordBytes:]

        le.PutUint32(entry, uint32(address) + le.Uint32(entry))
    }

    m.write(address, table)

    if m.fileDialogLists == nil {
        m.fileDialogLists = make(map[int]bool)
    }

    m.fileDialogLists[address] = true

    return address, fdsNoError
}

// finishFileDialog returns the first selected path inline and the complete
// selection in a separately owned list. Cancel preserves the original path.
// An entry-field result has no list, even in a multiple-selection dialog.
func (m *Machine) finishFileDialog(dialog, result int, multiple bool, path string, files []string) bool {
    if multiple {
        address, code := nullPointer, fdsNoError

        if result == didOK && len(files) != 0 {
            address, code = m.fileDialogList(files)

            if code != fdsNoError {
                m.words(dialog + fileListOffset, nullPointer, 0)
                m.words(dialog + fileResultOffset, dialogError, code)

                return false
            }

            path = files[0]
        }

        m.words(dialog + fileListOffset, address, len(files))
    }

    if result == didOK {
        _, rc := m.writePath(dialog + filePathOffset, guestPathBytes, path)

        if rc != rcOK {
            reason := fdsErrInvalidPathFile

            if rc == rcBufferOverflow {
                reason = fdsErrPathTooLong
            }

            m.words(dialog + fileResultOffset, dialogError, reason)

            return false
        }
    }

    m.words(dialog + fileResultOffset, result, fdsNoError)

    return true
}

// winFreeFileDlgList frees only a live PAPSZ table returned by WinFileDlg.
// The lookup excludes interior addresses and unrelated guest allocations.
func (m *Machine) winFreeFileDlgList(p params) int {
    address := p[0]

    return guestBool(m.fileDialogLists[address] && m.freePages(address) == rcOK)
}
