package pm

import (
    "fmt"
    "strconv"
    "strings"

    "pmanywhere/internal/hostfile"
)

// bootConfig holds only guest settings used during program startup. Device
// drivers, RUN and CALL directives never cause host or guest execution.
type bootConfig struct {
    environment  []string
    desktop      string // Absolute WPS desktop directory, never a host path.
    path         string
    libpath      string
    userINI      string
    systemINI    string
    addressLimit int    // VIRTUALADDRESSLIMIT converted from MiB to an exclusive byte address.
    loader       linker // Process-local link state for late DLL requests.
}

// NewSystemDrive seeds a virtual C: with editable startup files and OS/2
// profiles. Keep the drive for successive StartProgram calls or restore a
// previously saved workspace before the first call.
func NewSystemDrive() (*Drive, error) {
    drive := NewDrive()

    if err := drive.installSystemFiles(); err != nil {
        return nil, err
    }

    return drive, nil
}

// bootSettings reads the CP850 CONFIG.SYS on the selected guest volume.
// A later SET replaces the same variable. LIBPATH is a loader directive,
// independent of an environment variable with the same name.
func (d *Drive) bootSettings() (bootConfig, error) {
    const (
        configLimit     = 64 << 10 // Bound startup parsing to a 64 KiB OS/2 text segment.
        directiveFields = 1        // A standalone kernel or loader directive.
        setFields       = 2        // SET followed by an environment variable name.
    )

    config := bootConfig{path: "C:\\", libpath: ".", userINI: userProfilePath, systemINI: systemProfilePath}

    const configPath = "C:\\CONFIG.SYS"

    if d.fileSize(configPath) > configLimit {
        return bootConfig{}, fmt.Errorf("guest CONFIG.SYS exceeds %d bytes", configLimit)
    }

    var views hostfile.Scope

    defer views.Close()

    raw, err := d.fileView(configPath, &views)

    if err != nil {
        return bootConfig{}, err
    }

    for line := range strings.SplitSeq(decode(raw), "\n") {
        key, value, present := strings.Cut(strings.TrimSpace(line), "=")

        if !present {
            continue
        }

        fields := strings.Fields(strings.ToUpper(key))
        value = strings.TrimSpace(value)

        switch {
            case len(fields) == directiveFields && fields[0] == "VIRTUALADDRESSLIMIT":
                limit, err := strconv.Atoi(value)

                if err != nil || limit < tileAddressLimit / bytesPerMiB || limit > warpAddressLimit / bytesPerMiB {
                    return bootConfig{}, fmt.Errorf("invalid guest VIRTUALADDRESSLIMIT %q", value)
                }

                config.addressLimit = min(virtualAddressLimit, limit * bytesPerMiB)

            case len(fields) == directiveFields && fields[0] == "LIBPATH":
                config.libpath = value

            case len(fields) == setFields && fields[0] == "SET":
                name := fields[1]

                switch name {
                    case "PATH":
                        config.path = value

                    case "DESKTOP":
                        const root = "C:\\" // Only the private boot volume can host WPS objects.

                        if !strings.HasPrefix(strings.ToUpper(value), root) {
                            return bootConfig{}, fmt.Errorf("expected an absolute guest desktop on C: %q", value)
                        }

                        relative := strings.ReplaceAll(strings.TrimSuffix(value[len(root):], "\\"), "\\", "/")
                        folder, err := treeName(relative, maxRelativePathUnits)

                        if err != nil {
                            return bootConfig{}, fmt.Errorf("invalid guest desktop: %w", err)
                        }

                        value = root + strings.ReplaceAll(folder, "/", "\\")
                        config.desktop = value

                    case "USER_INI", "SYSTEM_INI":
                        value = d.resolve(value)

                        if !strings.HasPrefix(value, "C:\\") || d.dirs[value] || !guestPathFits(value) {
                            return bootConfig{}, fmt.Errorf("invalid guest profile location for %s", name)
                        }

                        if name == "USER_INI" {
                            config.userINI = value
                        } else {
                            config.systemINI = value
                        }
                }

                config.environment = append(config.environment, name + "=" + value)
        }
    }

    if config.userINI == config.systemINI {
        return bootConfig{}, fmt.Errorf("user and system profiles require separate guest files")
    }

    return config, nil
}

// installedFile searches C: only. A qualified name bypasses directory
// search, and an explicit dot in LIBPATH denotes the working directory.
func (d *Drive) installedFile(name, directories string) string {
    if strings.ContainsAny(name, ":/\\") {
        key := d.resolve(name)

        if strings.HasPrefix(key, "C:\\") && d.fileSize(key) != 0 {
            return key
        }

        return ""
    }

    for folder := range strings.SplitSeq(directories, ";") {
        folder = strings.TrimSpace(folder)

        if folder == "" {
            continue
        }

        key := d.resolve(strings.TrimRight(folder, "\\/") + "\\" + name)

        if strings.HasPrefix(key, "C:\\") && d.fileSize(key) != 0 {
            return key
        }
    }

    return ""
}

// installedInterpreter selects an OS/2 interpreter before trying Regina.
// Keep its REXXAPI calls in the same provider family. If the original
// service DLL is absent, the process-local SAA registry handles them.
func (d *Drive) installedInterpreter(stem, path string) string {
    if rexxSymbols[stem] == nil {
        return ""
    }

    if d.installedFile(rexxLibrary + ".DLL", path) != "" {
        if stem == rexxLibrary || d.installedFile(stem + ".DLL", path) != "" {
            return stem
        }

        return ""
    }

    if d.installedFile(reginaLibrary + ".DLL", path) != "" {
        return reginaLibrary
    }

    return ""
}

// installedLibraries selects transitive LX dependencies in loader order.
// Only the interpreter may provide OS/2 system procedures from the
// virtual disk. All other system DLLs use the built-in registry.
func (d *Drive) installedLibraries(
    image []byte,
    path string,
    views *hostfile.Scope,
) (map[string][]byte, map[string]string, error) {
    files := make(map[string][]byte)
    locations := make(map[string]string)
    pending := [][]byte{image}
    provider := func(stem string) string {
        return d.installedInterpreter(stem, path)
    }

    for len(pending) != 0 {
        imports, err := libraryImports(pending[0], provider)

        if err != nil {
            return nil, nil, err
        }

        pending = pending[1:]

        for _, name := range imports {
            if _, seen := locations[name]; seen {
                continue
            }

            if len(locations) >= maxGuestLibraries {
                return nil, nil, fmt.Errorf("too many guest libraries")
            }

            key := d.installedFile(name, path)
            locations[name] = key

            if key != "" {
                files[name], err = d.fileView(key, views)

                if err != nil {
                    return nil, nil, err
                }

                pending = append(pending, files[name])
            }
        }
    }

    return files, locations, nil
}

// StartProgram opens an installed LX executable by guest path or PATH
// name. Close each machine before starting another on this drive. Files,
// EAs and profiles survive. Handles, the current directory and environment
// are private to this launch. No new mount or network permission is granted.
func (d *Drive) StartProgram(name, args string) (*Machine, error) {
    config, err := d.bootSettings()

    if err != nil {
        return nil, err
    }

    if !strings.HasSuffix(strings.ToUpper(name), ".EXE") {
        name += ".EXE"
    }

    program := d.installedFile(name, ".;" + config.path)

    if program == "" {
        return nil, fmt.Errorf("guest program %q not found on C:", name)
    }

    return d.startInstalled(program, args, config, config.libpath)
}

// SnapshotSystem copies the private boot drive of a completed installed
// program. Ordinary archive launches and running processes cannot supply
// a checkpoint for another application. The caller owns the returned data.
func (m *Machine) SnapshotSystem() (VolumeImage, error) {
    if m == nil || m.process.boot == nil || m.parent != nil || !m.Stopped() {
        return VolumeImage{}, fmt.Errorf("finish an installed program before saving the system drive")
    }

    if session := m.process.relatedPM; session != nil {
        //a loader context for an extracted program does not turn an archive
        //into an installed system. Its owner must have finished cleanup too.
        if session.launcher.process.boot == nil || !session.launcher.Stopped() {
            return VolumeImage{}, fmt.Errorf("finish the installed launcher before saving the system drive")
        }
    }

    return m.Drive.SnapshotVolume("C")
}

// startInstalled gives every executable a fresh loader, even for a VIO
// child inheriting its parent's boot configuration and extended LIBPATH.
func (d *Drive) startInstalled(program, args string, config bootConfig, search string) (*Machine, error) {
    var views hostfile.Scope

    defer views.Close()

    config.loader = linker{}
    image, err := d.fileView(program, &views)

    if err != nil {
        return nil, err
    }

    libraries, locations, err := d.installedLibraries(image, search, &views)

    if err != nil {
        return nil, err
    }

    m, err := d.processDrive().startImage(program, image, args, libraries, locations, &config.loader)

    if err != nil {
        return nil, err
    }

    m.process.boot = &config
    m.process.profiles.user = config.userINI
    m.process.profiles.system = config.systemINI

    if err := m.SetEnvironment(nil); err != nil {
        m.Close()

        return nil, err
    }

    return m, nil
}
