package pm

import (
    "bytes"
    "fmt"
    "path"
    "slices"
    "strings"
    "unicode"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/hostfile"
)

// STARTDATA uses USHORT fields for the session type and inheritance mode.
const (
    ssfTypeDefault   = 0 // SSF_TYPE_DEFAULT
    ssfInheritShell  = 0 // SSF_INHERTOPT_SHELL
    ssfInheritParent = 1 // SSF_INHERTOPT_PARENT
)

// SetSessionPrograms takes a private snapshot of sibling EXEs supplied by
// the original package reader. Call before the first Run. A guest cannot
// add launch targets by writing to C: or changing directories. Programs
// without DosStartSession do not need to read any additional images.
func (m *Machine) SetSessionPrograms(images func() map[string][]byte) {
    if m.process.source == nil || images == nil || m.Calls != 0 || m.process.programs != nil {
        return
    }

    source := m.process.source.Name
    folder := source[:strings.LastIndexByte(source, '\\') + 1]
    nameLimit := maxRelativePathUnits - (drivequota.PathUnits(folder) - len("C:\\"))
    programs := make(map[string][]byte)
    remaining := maxFile

    for leaf, image := range images() {
        name, err := treeName(leaf, nameLimit)

        if err != nil || strings.Contains(name, "/") || !strings.HasSuffix(name, ".EXE") ||
            len(image) == 0 || len(image) > remaining {
            return
        }

        key := folder + name

        if protectedFileName(key) {
            continue
        }

        if programs[key] != nil || key == source {
            return
        }

        programs[key] = slices.Clone(image)
        remaining -= len(image)
    }

    m.process.programs = programs
}

// programImage reads an icon or checks a program type without adding a
// launch target. A local file or directory always hides a packaged sibling.
// The caller keeps views open until the last use of the returned bytes.
func (m *Machine) programImage(key string, views *hostfile.Scope) ([]byte, error) {
    if m.Drive.HasPath(key) || m.Drive.systemImages[key] != nil {
        return m.Drive.fileView(key, views)
    }

    return m.process.programs[key], nil
}

// searchableFile checks names without loading images. A virtual directory
// shadows a packaged sibling. The built-in viewer has no LX bytes.
func (m *Machine) searchableFile(key string) bool {
    if m.Drive.dirs[key] {
        return false
    }

    _, file := m.Drive.files[key]

    _, service := m.systemResource(key)

    return file || m.process.programs[key] != nil || service
}

// packagedProgram accepts only the original executable or an authorized
// sibling at its exact virtual path. A bare leaf must already have resolved
// to this path in the guest's current directory.
func (m *Machine) packagedProgram(program, name string) bool {
    if name != m.process.source.Name && m.process.programs[name] == nil {
        return false
    }

    leaf := name[strings.LastIndexByte(name, '\\') + 1:]

    return strings.EqualFold(program, name) || strings.EqualFold(program, leaf)
}

// NewSessionImage opens an authorized program in its original virtual
// directory. The browser hands over a path relative to C:, while native
// sessions retain the complete C: path. Neither form names a host file.
func NewSessionImage(name string, image []byte, args string, libraries map[string][]byte) (*Machine, error) {
    if strings.Contains(name, "/") {
        return nil, fmt.Errorf("invalid session image path %q", name)
    }

    relative := strings.ReplaceAll(strings.TrimPrefix(name, "C:\\"), "\\", "/")
    canonical, err := treeName(relative, maxRelativePathUnits)

    if err != nil {
        return nil, err
    }

    folder, leaf := path.Split(canonical)

    return newMachineInFolder(leaf, image, args, libraries, nil, strings.TrimSuffix(folder, "/"))
}

// sessionInheritance accepts only guest state the chosen launch can
// reproduce. An installed session can inherit virtual file descriptions,
// its current directory and the guest environment. Pipes stay private.
func (m *Machine) sessionInheritance(mode int) bool {
    switch mode {
        case ssfInheritShell:
            return true

        case ssfInheritParent:
            if m.desktop != nil {
                return m.process.boot != nil && len(m.pipes) == 0
            }

            return len(m.Drive.handles) == 0 && m.Drive.current == 'C' &&
                m.Drive.resolve(".") == parentDir(m.process.source.Name) &&
                m.guestBuffer(env, len(initialEnvironment), readAccess) &&
                string(m.read(env, len(initialEnvironment))) == initialEnvironment

        default:
            return false
    }
}

// sessionText reads a complete CP850 ASCIIZ value without probing a page
// beyond the terminator. Reject truncated or inaccessible STARTDATA inputs.
func (m *Machine) sessionText(address int) (string, bool) {
    if address <= wordMask {
        return "", false
    }

    var data []byte

    for len(data) < maxGuestText {
        size := min(page - address % page, maxGuestText - len(data))

        if !m.guestBuffer(address, size, readAccess) {
            return "", false
        }

        part := m.read(address, size)

        if end := bytes.IndexByte(part, stringTerminator); end >= 0 {
            return decode(append(data, part[:end]...)), true
        }

        data = append(data, part...)
        address += size
    }

    return "", false
}

// sessionInput copies guest arguments for a packaged sibling. They are
// passed to the child's private command block without shell interpretation.
// A repeat launch retains the existing single-document contract.
func (m *Machine) sessionInput(start *SessionStart, input int, sibling bool) bool {
    if input == nullPointer {
        return true
    }

    argument, ok := m.sessionText(input)

    if !ok || strings.IndexFunc(argument, unicode.IsControl) >= 0 {
        return false
    }

    if sibling {
        start.arguments = argument

        return true
    }

    const quotes = 2 // Matching double quotes around one document path.

    if len(argument) >= quotes && argument[0] == '"' && argument[len(argument) - 1] == '"' {
        argument = argument[1 : len(argument) - 1]
    }

    document := m.Drive.resolve(argument)
    _, present := m.Drive.files[document]

    if !present || !m.sessionFile(document) || !strings.EqualFold(argument, document) || strings.Contains(argument, "\"") {
        return false
    }

    start.Document = document

    return true
}

// PopupClickStarts reserves child sessions only for a click inside a live
// guest popup. A stale click or outside dismissal keeps its ordinary meaning.
func (m *Machine) PopupClickStarts(handle, x, y, firstID, slots int) ([]*SessionStart, error) {
    size := m.sizes[handle]

    if !m.popupTarget(handle) || x < 0 || y < 0 || x >= size[0] || y >= size[1] {
        return nil, m.PopupClickAt(handle, x, y)
    }

    dispatch := func(h int) error {
        return m.PopupClickAt(h, x, y)
    }

    return m.startFromControl(dispatch, handle, firstID, slots)
}

// KeyStarts delivers a keyboard event. Return in a live popup can activate
// a program just like a pointer click. Other keys cannot launch a session.
func (m *Machine) KeyStarts(ch rune, vk, modifiers, firstID, slots int) ([]*SessionStart, error) {
    if vk != vkEnter && vk != vkNewline || m.popupWindow() == nullHandle {
        return nil, m.Key(ch, vk, modifiers)
    }

    dispatch := func(key int) error {
        return m.Key(ch, key, modifiers)
    }

    return m.startFromControl(dispatch, vk, firstID, slots)
}

// EntryKeyStarts reserves independent guest sessions for Return in a live
// PM entry field. Other keys retain the ordinary editor path. It returns
// whether PM handled the key, any original child requests and the first error.
func (m *Machine) EntryKeyStarts(
    handle int,
    value string,
    vk, modifiers, firstID, slots int,
) (bool, []*SessionStart, error) {
    if vk != vkEnter && vk != vkNewline {
        ran, err := m.EntryKey(handle, value, vk, modifiers)

        return ran, nil, err
    }

    var ran bool

    dispatch := func(field int) error {
        var err error

        ran, err = m.EntryKey(field, value, vk, modifiers)

        return err
    }

    starts, err := m.startFromControl(dispatch, handle, firstID, slots)

    return ran, starts, err
}
