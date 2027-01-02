package pm

import (
    "bytes"
    "fmt"
    "maps"
    "strings"

    "pmanywhere/internal/hostfile"
)

// commandSession records the launcher's explicit authorization for a
// guest interpreter to run programs from its virtual C:.
// Only the selected root gets this authority. A child receives the named
// helper images for its original bytes and cannot start arbitrary files.
type commandSession struct {
    views      hostfile.Scope // Pinned original images, independent of writable C:.
    images     map[string][]byte
    tools      map[string]map[string][]byte
    related    int  // Active background sessions with a termination queue.
    hosted     bool // The host can service foreground PM windows and interactive VIO tools.
    foreground *foregroundCommand
}

// EnableCommandSession grants an unstarted VIO root or installed PM root
// access to guest commands on virtual C:. Only the selected program owns the
// grant. It cannot be inherited by helpers or used to run host commands.
func (m *Machine) EnableCommandSession() error {
    installedPM := m.process.boot != nil && m.process.relatedPM == nil && m.Image != nil && m.Image.kind == windowAPI

    if m.initialized || m.stopped || m.parent != nil || m.command != nil || m.term == nil && !installedPM {
        return fmt.Errorf("select an unstarted VIO session or installed PM program for commands")
    }

    m.command = &commandSession{
        images: make(map[string][]byte),
        tools:  make(map[string]map[string][]byte),
    }

    return nil
}

// AllowTool pins the current bytes of two explicitly supplied C: programs.
// The grant belongs to that caller only. A later replacement with the same
// name cannot inherit permission or supply different code to an existing grant.
func (m *Machine) AllowTool(caller, helper string) error {
    if m.command == nil || m.initialized {
        return fmt.Errorf("authorize tools before starting the command session")
    }

    names := []string{caller, helper}

    for i, name := range names {
        if strings.ContainsAny(name, ":/\\") || !strings.HasSuffix(strings.ToUpper(name), ".EXE") {
            return fmt.Errorf("expected an imported EXE base name, got %q", name)
        }

        key := m.Drive.resolve("C:\\" + name)
        data, err := m.Drive.SnapshotFileIn(key, &m.command.views)

        if err != nil {
            return err
        }

        if original, exists := m.command.images[key]; exists && !bytes.Equal(original, data) {
            return fmt.Errorf("program changed during setup: %s", name)
        }

        m.command.images[key] = data
        names[i] = key
    }

    parent, child := names[0], names[1]

    if m.command.tools[parent] == nil {
        m.command.tools[parent] = make(map[string][]byte)
    }

    m.command.tools[parent][child] = m.command.images[child]

    return nil
}

// matchesTool compares an authorized image to the current guest file.
// A missing file, an I/O error or changed bytes revoke the grant.
func (d *Drive) matchesTool(key string, image []byte) bool {
    if file := d.large[key]; file != nil {
        same, err := hostfile.Equal(file.stream, image)

        return err == nil && same
    }

    data, exists := d.files[key]

    return exists && len(image) > 0 && bytes.Equal(data, image)
}

// permitted returns the original helpers still present on the virtual drive.
// An executable the user built or imported has no implicit child privileges.
func (m *Machine) permitted(name string) map[string][]byte {
    if m.command.tools[name] == nil || !m.Drive.matchesTool(name, m.command.images[name]) {
        return nil
    }

    tools := make(map[string][]byte)

    for key, image := range m.command.tools[name] {
        if m.Drive.matchesTool(key, image) {
            tools[key] = image
        }
    }

    return tools
}

// processDrive shares virtual files and metadata with a new guest. The
// working directories and handles remain private to each invocation.
func (d *Drive) processDrive() *Drive {
    if d.ea == nil {
        d.ea = make(map[string][]byte)
    }

    drive := *d
    drive.handles = make(map[int]*file)
    drive.cwd = maps.Clone(d.cwd)
    drive.systemImages = maps.Clone(d.systemImages)

    return &drive
}

// sessionProgram supplies a synchronous OS/2 EXE from the user's virtual
// drive. Command selection and parsing remain inside the guest interpreter.
func (m *Machine) sessionProgram(name string) *ChildProgram {
    key := m.Drive.resolve(name)

    if !strings.HasPrefix(key, "C:\\") || !strings.HasSuffix(key, ".EXE") ||
        key == m.Name || m.Drive.fileSize(key) == 0 {
        return nil
    }

    return &ChildProgram{
        Name:      key,
        Image:     m.Drive.fileData(key),
        Libraries: m.ToolLibraries,
    }
}

// grantSessionTools grants only reviewed helper images to a child and
// delegates at most one additional level through the existing tool table.
func (m *Machine) grantSessionTools(child *Machine, name string) {
    child.Tools = m.permitted(name)
    child.ToolChildren = make(map[string]map[string][]byte)

    for helper := range child.Tools {
        child.ToolChildren[helper] = m.permitted(helper)
    }
}
