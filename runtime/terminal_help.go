package pm

import (
    "strings"

    "pmanywhere/internal/hostfile"
)

// systemViewerAvailable accepts only the virtual IPF reader in this session.
func (m *Machine) systemViewerAvailable(path string) bool {
    _, available := m.systemResource(path)

    return available && path == systemViewer
}

// guestFilePath searches the current directory and then the named guest
// path lists for a bare name. Explicit paths never fall back to another file.
func (m *Machine) guestFilePath(name string, lists ...string) string {
    path := m.Drive.resolve(name)

    if m.searchableFile(path) {
        return path
    }

    return m.searchGuestLists(name, lists...)
}

// searchGuestLists searches only the named guest environment lists. A
// drive-qualified or relative path never falls back to a different file.
func (m *Machine) searchGuestLists(name string, lists ...string) string {
    if name == "" || strings.ContainsAny(name, "\\/:") {
        return ""
    }

    for _, list := range lists {
        for dir := range strings.SplitSeq(m.text(m.environmentValue(list)), ";") {
            if dir == "" {
                continue
            }

            path := m.Drive.resolve(strings.TrimRight(dir, "\\/") + "\\" + name)

            if m.searchableFile(path) {
                return path
            }
        }
    }

    return ""
}

// applicationPath applies the OS/2 default executable extension and PATH
// search. Both DosQueryAppType and WinStartApp use this lookup.
func (m *Machine) applicationPath(name string) (string, int) {
    base := name[strings.LastIndexAny(name, "\\/:") + 1:]

    if base == "" {
        return "", rcInvalidName
    }

    if diskettePath(name) {
        return "", rcNotReady
    }

    if !strings.Contains(base, ".") {
        name += ".EXE"
    }

    path := m.guestFilePath(name, "PATH")

    if path == "" {
        return "", rcFileNotFound
    }

    return path, rcOK
}

// TerminalHelp is an immutable snapshot of a guest-selected IPF book and
// its optional lookup term. Only the leaf name is needed by a new reader.
type TerminalHelp struct {
    views   hostfile.Scope // Private mapping for larger native help files.
    Name    string
    Data    []byte
    Keyword string
}

// Close releases the pending book once the reader has copied its data.
func (h *TerminalHelp) Close() {
    h.views.Close()

    h.Data = nil
}

// TakeTerminalHelp transfers a pending VIEW request to a separate PM
// reader. The calling terminal and its working directory remain intact.
func (m *Machine) TakeTerminalHelp() *TerminalHelp {
    m = m.ActiveTerminal()

    if m.term == nil {
        return nil
    }

    book := m.term.help
    m.term.help = nil

    return book
}

// viewBook splits VIEW's book list from its optional search text. A plus
// joins reference volumes. Use the first installed volume, even when an
// optional system reference is absent. No shell expansion is performed.
func (m *Machine) viewBook(line string) *TerminalHelp {
    line = strings.TrimSpace(line)
    end := len(line)
    quoted := false

    for i, ch := range line {
        if ch == '"' {
            quoted = !quoted
        } else if !quoted && (ch == ' ' || ch == '\t') {
            end = i

            break
        }
    }

    if quoted {
        return nil
    }

    keyword := strings.Trim(strings.TrimSpace(line[end:]), "\"")

    for volume := range strings.SplitSeq(line[:end], "+") {
        name := strings.Trim(volume, "\"")
        leaf := name[strings.LastIndexAny(name, "\\/:") + 1:]

        if leaf == "" {
            continue
        }

        if !strings.Contains(leaf, ".") {
            name += ".INF"
        }

        switch strings.ToUpper(name[strings.LastIndexByte(name, '.'):]) {
            case ".INF", ".HLP":
                path := m.guestFilePath(name, "BOOKSHELF", "HELP", "DPATH")

                if path == "" {
                    continue
                }

                book := &TerminalHelp{
                    Name:    path[strings.LastIndexByte(path, '\\') + 1:],
                    Keyword: keyword,
                }
                data, err := m.Drive.SnapshotFileIn(path, &book.views)

                if err != nil {
                    book.Close()

                    return nil
                }

                book.Data = data

                return book
        }
    }

    return nil
}

// winStartApp reads the 32-bit PROGDETAILS prefix and dispatches the
// virtual VIEW command. Unrelated programs cannot launch a host process.
func (m *Machine) winStartApp(p params) int {
    const (
        executableAt = 4 * dwordBytes // Length, PROGTYPE and pszTitle precede pszExecutable.
        parametersAt = executableAt + dwordBytes
        detailsBytes = 9 * dwordBytes + swpBytes // Fixed fields up to and including swpInitial.
    )

    details := p[1]

    if !m.WindowedTerminal() || m.term.help != nil || p[3] != nullPointer ||
        !m.guestBuffer(details, detailsBytes, readAccess) || m.word(details) < detailsBytes {
        return nullHandle
    }

    program, ok := m.sessionText(m.word(details + executableAt))

    if !ok {
        return nullHandle
    }

    path, rc := m.applicationPath(program)

    if rc != rcOK || !m.systemViewerAvailable(path) {
        return nullHandle
    }

    var args []string

    for _, pointer := range []int{m.word(details + parametersAt), p[2]} {
        if pointer != nullPointer {
            arg, ok := m.sessionText(pointer)

            if !ok {
                return nullHandle
            }

            args = append(args, arg)
        }
    }

    m.term.help = m.viewBook(strings.Join(args, " "))

    if m.term.help == nil {
        return nullHandle
    }

    return m.next()
}
