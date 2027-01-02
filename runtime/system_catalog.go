package pm

import (
    "bytes"
    "fmt"
)

// systemRoot and its children name the private boot volume. They never
// resolve to host directories. Startup files and profiles remain editable.
const (
    systemRoot         = "C:\\OS2"
    systemLibraries    = systemRoot + "\\DLL"
    systemMessages     = systemRoot + "\\SYSTEM"
    systemViewer       = systemRoot + "\\VIEW.EXE"
    systemCommand      = systemRoot + "\\CMD.EXE"
    systemFile         = "OSO001.MSG"
    systemPath         = systemMessages + "\\" + systemFile
    defaultProgramPath = "C:\\;" + systemRoot + ";"
    defaultDataPath    = defaultProgramPath + systemMessages + ";"
)

// systemService describes a protected name backed by a guest API. A DLL
// names an existing system module handle. A service with no LX bytes is
// callable through its API but cannot be opened as a binary file.
type systemService struct {
    module int
    flags  int // DosQueryAppType flags, or zero for a data resource.
}

// systemLibraryPath gives the same canonical DLL name to the loader and
// to all DOS file queries.
func systemLibraryPath(module string) string {
    return systemLibraries + "\\" + module + ".DLL"
}

// systemCatalog is separate from writable drive contents and snapshots.
// REXX and REXXAPI are installable guest DLLs. Their optional adapter is
// available only to a process with a linked interpreter.
var systemCatalog = makeSystemCatalog()

// makeSystemCatalog derives the DLL namespace from the loader's allowlist.
func makeSystemCatalog() map[string]systemService {
    entries := map[string]systemService{
        systemViewer:  {flags: app32Bit | windowAPI},
        systemCommand: {},
        systemPath:    {},
    }

    for handle, module := range systemModules {
        if handle != rexxModule && handle != rexxAPIModule {
            entries[systemLibraryPath(module)] = systemService{
                module: handle,
                flags:  app32Bit | appDLL,
            }
        }
    }

    return entries
}

// systemStatus keeps services visible to ordinary DOS directory searches.
// The catalog protects their names independently of the reported attributes.
var systemStatus = newFileMetadata(fileReadOnly)

// systemDirectory identifies ancestors shared by protected entries. Reserve
// their directory type even before the first guest initializes the volume.
func systemDirectory(key string) bool {
    return key == systemRoot || key == systemLibraries || key == systemMessages
}

// protectedFileName prevents an ordinary file or packaged executable from
// occupying a service path or replacing a system directory.
func protectedFileName(key string) bool {
    return systemDirectory(key) || systemReserved(key)
}

// systemReserved guards canonical service names even before a process has
// acquired permission to use them. Ordinary siblings remain writable.
func systemReserved(key string) bool {
    _, reserved := systemCatalog[key]

    return reserved
}

// systemResource reports only services usable by this guest. Keep the
// directory view in step with module loading and the current launch mode.
func (m *Machine) systemResource(key string) (systemService, bool) {
    service, found := systemCatalog[key]

    if !found || m.Drive == nil || m.Drive.HasPath(key) {
        return systemService{}, false
    }

    switch key {
        case systemViewer:
            return service, m.WindowedTerminal()

        case systemCommand:
            return service, m.Drive.systemImages[systemCommand] != nil
    }

    return service, service.module == nullHandle || m.moduleHandle(key) == service.module
}

// SetCommandProcessor supplies a real OS/2 command interpreter to an
// authorized session. Its immutable LX image stays outside the writable
// volume. This does not grant any additional process launch permissions.
func (m *Machine) SetCommandProcessor(image []byte) error {
    if m.initialized || m.stopped || m.command == nil ||
        m.Drive.HasPath(systemCommand) || m.Drive.systemImages[systemCommand] != nil {
        return fmt.Errorf("cannot install the command processor in this session")
    }

    if !commandProcessorImage(image) {
        return fmt.Errorf("expected an OS/2 VIO command interpreter")
    }

    m.Drive.supplySystemImage(systemCommand, bytes.Clone(image))

    if err := m.SetEnvironment(m.process.environment); err != nil {
        delete(m.Drive.systemImages, systemCommand)

        return err
    }

    return nil
}

// commandProcessorImage accepts a VIO executable, excluding PM applications
// and DLLs even when the caller supplies a valid LX image.
func commandProcessorImage(image []byte) bool {
    flags, err := lxAppType(image)

    return err == nil && flags & appDLL == 0 && flags != app32Bit | windowAPI
}

// supplySystemImage adds data to a protected service without creating a
// writable entry. Each process has a private table of immutable images.
func (d *Drive) supplySystemImage(key string, data []byte) {
    if d.systemImages == nil {
        d.systemImages = make(map[string][]byte)
    }

    d.systemImages[key] = data
}

// fileData returns borrowed memory for a regular file or a read-only
// service image. Only the regular file table is ever serialized.
func (d *Drive) fileData(key string) []byte {
    if image := d.systemImages[key]; image != nil {
        return image
    }

    return d.files[key]
}
