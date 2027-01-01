package main

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "strings"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/vp"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// runPrompt accepts only explicit guest inputs. Reject incompatible flags,
// including network access and workspace writes, before opening any files.
func runPrompt(executable string, builtin bool, o options, tools []string) error {
    if builtin == (executable != "") {
        return fmt.Errorf("choose either -cmd or -prompt EXE")
    }

    var invalid string

    flag.Visit(func(f *flag.Flag) {
        switch f.Name {
            case "cmd", "prompt", "cpus", "import", "mount", "env", "tool", "filesystem", "disk-limit-mib", "pace-media":
                return

            default:
                invalid = f.Name
        }
    })

    if invalid != "" {
        return fmt.Errorf("-%s cannot be used with a command prompt", invalid)
    }

    var prompt *pm.Machine
    var err error

    if builtin {
        desktop.SetApplicationName("PM Cmd")

        host, hostErr := os.Executable()

        if hostErr != nil {
            return hostErr
        }

        prompt, err = builtinPrompt(program.DataRoot(host), o, tools, flag.Args())
    } else {
        prompt, err = preparePrompt(executable, o, tools, flag.Args())
    }

    if err != nil {
        return err
    }

    defer prompt.Drive.Close()
    defer prompt.Close()

    if err := prompt.Run(); err != nil {
        return err
    }

    finishActivity := beginLaunchActivity()

    defer finishActivity()

    return desktop.RunTerminal(prompt)
}

// promptSource locates the project-owned command interpreter in a checkout
// or an extracted desktop package.
func promptSource(root string) string {
    return filepath.Join(root, "examples", "pascal", "PMCMD.PAS")
}

// localCommandProcessor builds the shared boot command from the same
// packaged VP archive used by the Pascal demos.
func localCommandProcessor(root string) ([]byte, error) {
    archive, err := program.ReadFile(filepath.Join(root, "web", "pascal", "vp21b279.zip"))

    if err != nil {
        return nil, err
    }

    return vp.CommandProcessor(archive)
}

// builtinPrompt compiles PM Cmd in a separate offline VP session. Only the
// resulting LX image reaches the prompt, without creating a host executable.
func builtinPrompt(root string, o options, tools, files []string) (*pm.Machine, error) {
    image, err := localCommandProcessor(root)

    if err != nil {
        return nil, err
    }

    prompt, err := promptMachine("PMCMD.EXE", image, o, tools, files)

    if err != nil {
        return nil, err
    }

    if err := prompt.SetCommandProcessor(image); err != nil {
        prompt.Drive.Close()
        prompt.Close()

        return nil, err
    }

    return prompt, nil
}

// preparePrompt imports selected files by base name. Only explicit DLL
// imports supply library images. No guest input can request a host read.
func preparePrompt(executable string, o options, tools, files []string) (*pm.Machine, error) {
    var views hostfile.Scope

    defer views.Close()

    image, err := views.Open(executable)

    if err != nil {
        return nil, err
    }

    name := filepath.Base(executable)

    if strings.ContainsAny(name, ":/\\") || !strings.EqualFold(filepath.Ext(name), ".exe") {
        return nil, fmt.Errorf("expected an OS/2 interpreter EXE")
    }

    return promptMachine(name, image, o, tools, files)
}

// promptMachine applies the same isolated drive and tool grants to both
// a freshly compiled interpreter and a caller-selected OS/2 executable.
func promptMachine(name string, image []byte, o options, tools, files []string) (*pm.Machine, error) {
    p, err := pm.New(name, image, "")

    if err != nil {
        return nil, err
    }

    if err := configurePrompt(p, o, tools, files); err != nil {
        p.Drive.Close()
        p.Close()

        return nil, err
    }

    return p, nil
}

// configurePrompt selects the terminal and virtual files before the first
// instruction. Guest library images are copied only from explicit inputs.
func configurePrompt(p *pm.Machine, o options, tools, files []string) error {
    if err := o.storageOptions.apply(p.Drive, ""); err != nil {
        return err
    }

    if o.processors != nil {
        if err := p.SetProcessors(*o.processors); err != nil {
            return err
        }
    }

    if err := p.EnableWindowedTerminal(); err != nil {
        return err
    }

    if err := p.EnableCommandSession(); err != nil {
        return err
    }

    if err := p.SetEnvironment(o.environment); err != nil {
        return err
    }

    p.ToolLibraries = make(map[string][]byte)

    for _, spec := range o.mounts {
        letter, folder, _ := strings.Cut(spec, "=")

        if err := mountSnapshot(p.Drive, letter, folder); err != nil {
            return err
        }
    }

    for _, file := range append(o.imports, files...) {
        name := filepath.Base(file)

        if strings.ContainsAny(name, ":/\\") || p.Drive.HasPath(name) {
            return fmt.Errorf("invalid or duplicate prompt file %q", name)
        }

        key, err := program.Import(p.Drive, file)

        if err != nil {
            return err
        }

        if strings.HasSuffix(key, ".DLL") {
            data, err := p.Drive.CopyFile(key)

            if err != nil {
                return err
            }

            p.ToolLibraries[strings.TrimPrefix(key, "C:\\")] = data
        }
    }

    for _, grant := range tools {
        caller, helper, _ := strings.Cut(grant, "=")

        if err := p.AllowTool(caller, helper); err != nil {
            return err
        }
    }

    return nil
}
