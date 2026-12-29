// Command vpc compiles a single UTF-8 source with the OS/2 VP toolchain.
// Compilation and execution are separate explicit operations.
package main

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "runtime"
    "strings"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/vp"
    "pmanywhere/program"
)

// windowed selects graphical startup error reporting in the Windows IDE launcher.
var windowed string

// main handles a Windows launch request and runs Virtual Pascal on a
// single OS thread, reporting startup or compilation errors.
func main() {
    runtime.LockOSThread()

    if windowed == "yes" && desktop.LaunchWindow() {
        return
    }

    if err := run(); err != nil {
        if windowed == "yes" {
            desktop.Alert(err.Error())
        } else {
            fmt.Fprintln(os.Stderr, "vpc:", err)
        }

        os.Exit(1)
    }
}

// run exports a new file only after a successful compiler exit.
func run() error {
    exe, err := os.Executable()

    if err != nil {
        return err
    }

    pack := flag.String("pack", "", "VP archive or output path for -prepare")
    out := flag.String("o", "", "new OS/2 EXE (default next to the source)")
    prepare := flag.String(
        "prepare",
        "",
        "prepare a private kit from the VP ZIP or extracted files",
    )
    pmapp := flag.String("pmapp", "", "override the bundled PMApp source tree")
    saveSource := flag.String(
        "save-source",
        "",
        "on IDE close, export the last saved MAIN.PAS to a new UTF-8 file",
    )
    ide := flag.Bool("ide", false, "open source in the original VP2 IDE")
    includeIDE := flag.Bool("include-ide", false, "also prepare VP2 and its support DLL")

    flag.Parse()

    if *prepare != "" {
        if flag.NArg() != 0 {
            return fmt.Errorf("use -prepare ZIP [-pack OUTPUT] [-pmapp DIR]")
        }

        if *pack == "" {
            *pack = filepath.Join(program.DataRoot(exe), "apps", "vp21-local.zip")
        }

        b, err := vp.LocalKit(*prepare, *pmapp, *includeIDE)

        if err != nil {
            return err
        }

        return save(*pack, b)
    }

    if !*ide && *saveSource != "" {
        return fmt.Errorf("-save-source requires -ide")
    }

    if flag.NArg() != 1 {
        return fmt.Errorf("usage: vpc [-o NEW.EXE] FILE.PAS")
    }

    source := flag.Arg(0)

    if !*ide && *out == "" {
        *out = strings.TrimSuffix(source, filepath.Ext(source)) + ".EXE"
    }

    data, err := program.ReadFile(source)

    if err != nil {
        return err
    }

    if *pack == "" {
        root := program.DataRoot(exe)
        cache := filepath.Join(root, "apps", "vp21-local.zip")
        *pack = filepath.Join(root, "web", "pascal", "vp21b279.zip")

        if *pmapp == "" {
            private, err := program.ReadFile(cache)

            if err == nil {
                usable, hasIDE := vp.CacheStatus(private, true)

                if usable && (!*ide || hasIDE) {
                    *pack = cache
                }
            }
        }
    }

    var kit []byte

    if *ide {
        kit, err = vp.LocalIDEKit(*pack, *pmapp)
    } else {
        kit, err = vp.LocalKit(*pack, *pmapp, false)
    }

    if err != nil {
        return fmt.Errorf("Virtual Pascal: %w", err)
    }

    if *ide {
        m, err := vp.OpenIDE(kit, string(data))

        if err != nil {
            return err
        }

        defer m.Close()

        if err = desktop.RunTerminal(m); err != nil {
            return err
        }

        if *saveSource != "" {
            b, err := m.Drive.CopyFile("MAIN.PAS")

            if err != nil {
                return err
            }

            if err = save(*saveSource, []byte(vp.DecodeSource(b))); err != nil {
                return err
            }
        }

        if *out == "" {
            return nil
        }

        b, err := m.Drive.CopyFile("MAIN.EXE")

        if err != nil {
            return err
        }

        return save(*out, b)
    }

    result, err := vp.Compile(kit, string(data))

    fmt.Print(result.Output)

    if err != nil {
        return err
    }

    if result.Code != 0 {
        return fmt.Errorf("OS/2 VPC exited with code %d", result.Code)
    }

    return save(*out, result.EXE)
}

// save never accepts a guest-chosen path or overwrites a host file.
func save(path string, data []byte) error {
    f, err := os.OpenFile(path, os.O_CREATE | os.O_EXCL | os.O_WRONLY, 0600)

    if err != nil {
        return err
    }

    _, err = f.Write(data)
    closeErr := f.Close()

    if err != nil {
        return err
    }

    if closeErr != nil {
        return closeErr
    }

    fmt.Printf("%s (%d bytes)\n", path, len(data))

    return nil
}
