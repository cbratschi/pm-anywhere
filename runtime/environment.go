package pm

import (
    "bytes"
    "fmt"
    "slices"
    "strings"

    "pmanywhere/internal/os2text"
)

// prepareGuestDirectories creates the desktop and scratch folder on the final C:
// tree, including a workspace restored after the executable was loaded.
// Leave custom settings and existing contents alone. A regular file at the
// default path must never be truncated or silently replaced by a directory.
func (m *Machine) prepareGuestDirectories() error {
    if m.Drive == nil {
        return nil
    }

    for _, folder := range []string{systemLibraries, systemMessages} {
        if !m.ensureSystemFolder(folder) {
            return fmt.Errorf("cannot create guest system directory %s", folder)
        }
    }

    messages, err := bootMessages(m.SystemLanguage)

    if err != nil {
        return err
    }

    m.Drive.supplySystemImage(systemPath, messages)

    desktop := m.desktopDirectory()

    if !m.ensureSystemFolder(desktop) {
        return fmt.Errorf("cannot create guest desktop directory %s", desktop)
    }

    if m.Drive.dirs[guestTemp] {
        return nil
    }

    for _, name := range []string{"TMP", "TEMP"} {
        value := m.environmentValue(name)

        if value == nullPointer || !strings.EqualFold(m.text(value), guestTemp) {
            continue
        }

        const noAttributes = 0 // No EA list for an empty directory.

        if rc := m.createDirectory(guestTemp, noAttributes); rc != rcOK {
            return fmt.Errorf("cannot create guest temporary directory %s (OS/2 error %d)", guestTemp, rc)
        }

        break
    }

    return nil
}

// SetEnvironment builds the initial CP850 variable block from the virtual
// defaults and explicit NAME=value entries before the first guest call.
// Names are case insensitive. Later entries supersede earlier ones.
// Invalid, unrepresentable or oversized blocks leave guest memory intact.
func (m *Machine) SetEnvironment(entries []string) (err error) {
    defer fault(&err)

    if m.initialized || m.stopped {
        return fmt.Errorf("environment must be set before startup")
    }

    variables := strings.Split(strings.TrimSuffix(initialEnvironment, "\x00\x00"), "\x00")

    if m.term != nil {
        variables = append(variables, "TERM=ansi", "TERMCAP=C:\\TERMCAP.DAT")
    }

    dataPath := defaultDataPath

    //keep the program's message catalogs reachable after a change of directory
    if separator := strings.LastIndexByte(m.Name, '\\'); m.WindowedTerminal() && separator >= 0 {
        dataPath = m.Name[:separator + 1] + ";" + dataPath
    }

    variables = append(variables, "DPATH=" + dataPath)

    if m.Drive != nil && m.Drive.systemImages[systemCommand] != nil {
        variables = append(variables, "COMSPEC=" + systemCommand, "OS2_SHELL=" + systemCommand)
    }

    positions := make(map[string]int)

    for i, entry := range variables {
        name, _, _ := strings.Cut(entry, "=")
        positions[name] = i
    }

    overrides := entries

    if boot := m.process.boot; boot != nil {
        overrides = slices.Concat(boot.environment, entries)
    }

    for _, entry := range overrides {
        name, value, found := strings.Cut(entry, "=")

        if !found || name == "" || strings.ContainsAny(entry, "\x00\r\n") {
            return fmt.Errorf("expected a guest variable NAME=value")
        }

        name = strings.ToUpper(name)
        item := name + "=" + value

        if index, exists := positions[name]; exists {
            variables[index] = item
        } else {
            positions[name] = len(variables)
            variables = append(variables, item)
        }
    }

    block := strings.Join(variables, "\x00") + "\x00\x00"
    data, err := os2text.Page850.NewEncoder().Bytes([]byte(block))

    if err != nil || len(data) > page {
        return fmt.Errorf("guest environment must fit in one %d-byte CP850 page", page)
    }

    if err := m.installEnvironment(data, m.Image.stack); err != nil {
        return err
    }

    m.process.environment = slices.Clone(entries)

    return nil
}

// installEnvironment writes the OS/2 startup layout before the LX entry
// point runs. The full path immediately follows the double NUL. Both the
// PIB and the entry stack point past it to the command strings. Overlarge
// input leaves the previous block and both pointers intact.
func (c *cpu) installEnvironment(data []byte, stack int) error {
    const commandOffset = 3 * dwordBytes // PIB.pib_pchcmd follows pid, ppid and module.

    if len(data) > page || len(data) + len(c.startupTail) > envBytes {
        return fmt.Errorf("program arguments exceed the OS/2 environment segment")
    }

    var block [envBytes]byte

    copy(block[:], data)
    copy(block[len(data):], c.startupTail)
    c.write(env, block[:])

    if c.programBytes != 0 {
        command := env + len(data) + c.programBytes

        c.words(pib + commandOffset, command)
        c.words(stack - dwordBytes, command)
    }

    return nil
}

// copyToolEnvironment transfers the double-NUL-terminated DosExecPgm block
// to a new tool. A null pointer selects the parent's guest environment.
// Never copy bytes beyond the terminator or consult host variables. Reject
// an unreadable address or a block larger than the reserved guest page.
func (m *Machine) copyToolEnvironment(child *Machine, address int) int {
    const end = "\x00\x00" // Empty string following the final ASCIIZ entry.

    if address == nullPointer {
        address = env
    }

    var block [page]byte

    for copied := 0; copied < len(block); {
        start := address + copied
        count := min(page - start % page, len(block) - copied)

        if !m.guestBuffer(start, count, readAccess) {
            return rcInvalidAddress
        }

        copied += copy(block[copied:], m.read(start, count))

        if pos := bytes.Index(block[:copied], []byte(end)); pos >= 0 {
            if err := child.installEnvironment(block[:pos + len(end)], child.Image.stack); err != nil {
                return rcInvalidData
            }

            return rcOK
        }
    }

    return rcInvalidData
}
