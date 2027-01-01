// Package vpcli runs the native Virtual Pascal command for either host entry point.
// Compilation and execution are separate explicit operations.
package vpcli

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "strings"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/vp"
    "pmanywhere/program"
)

// Run opens the original IDE or builds a source file from args. A successful
// compiler exit is required before exporting a new file. The caller owns the
// startup OS thread and decides how to present errors.
func Run(args []string) error {
    flags := flag.NewFlagSet("vpc", flag.ContinueOnError)
    exe, err := os.Executable()

    if err != nil {
        return err
    }

    pack := flags.String("pack", "", "VP archive or output path for -prepare")
    out := flags.String("o", "", "new OS/2 EXE (default next to the source)")
    prepare := flags.String(
        "prepare",
        "",
        "prepare a private kit from the VP ZIP or extracted files",
    )
    pmapp := flags.String("pmapp", "", "override the bundled PMApp source tree")
    saveSource := flags.String(
        "save-source",
        "",
        "on IDE close, export the last saved MAIN.PAS to a new UTF-8 file",
    )
    ide := flags.Bool("ide", false, "open source in the original VP2 IDE")
    includeIDE := flags.Bool("include-ide", false, "also prepare VP2 and its support DLL")

    if err := flags.Parse(args); err != nil {
        if err == flag.ErrHelp {
            return nil
        }

        return err
    }

    if *prepare != "" {
        if flags.NArg() != 0 {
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

    if flags.NArg() != 1 {
        return fmt.Errorf("usage: vpc [-o NEW.EXE] FILE.PAS")
    }

    source := flags.Arg(0)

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

        desktop.SetApplicationName("Virtual Pascal")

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

    const success = 0 // OS/2 compiler exit status for an executable result.

    if result.Code != success {
        return fmt.Errorf("OS/2 VPC exited with code %d", result.Code)
    }

    return save(*out, result.EXE)
}

// save never accepts a guest-chosen path or overwrites a host file.
func save(path string, data []byte) error {
    const privateFile = 0o600 // Only the caller can read or write the exported program.

    f, err := os.OpenFile(path, os.O_CREATE | os.O_EXCL | os.O_WRONLY, privateFile)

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
