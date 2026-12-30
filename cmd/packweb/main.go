// Command packweb stages browser dependencies and the original desktop examples.
// It runs from the repository root. No executable is embedded in source code.
package main

import (
    "bytes"
    "encoding/json"
    "flag"
    "fmt"
    "image/png"
    "log"
    "os"
    "path/filepath"
    "runtime"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// read fails the build rather than producing a partially functional demo.
func read(path string) []byte {
    data, err := os.ReadFile(path)

    if err != nil {
        log.Fatal(err)
    }

    return data
}

// goLicense locates the license for the Go SDK used to build the browser
// runtime. MacPorts places versioned SDKs under lib and their documentation
// under share/doc in the same prefix. Missing or unreadable files still fail
// the build through read.
func goLicense(root string) string {
    license := filepath.Join(root, "LICENSE")
    parent := filepath.Dir(root)

    if _, err := os.Stat(license); os.IsNotExist(err) && filepath.Base(parent) == "lib" {
        return filepath.Join(filepath.Dir(parent), "share", "doc", filepath.Base(root), "LICENSE")
    }

    return license
}

// write creates the parent directory and writes one generated asset.
func write(path string, data []byte) {
    if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
        log.Fatal(err)
    }

    if err := os.WriteFile(path, data, 0644); err != nil {
        log.Fatal(err)
    }
}

// stageTrial writes the verified trial, tips, help and icon to a private build
// directory. The public web build never includes these files.
func stageTrial(dir string) {
    archive, err := program.ReadFile("apps/" + program.PMViewInstaller)

    if err != nil {
        log.Fatal(err)
    }

    tips, err := program.PMViewTips(archive)

    if err != nil {
        log.Fatal(err)
    }

    help, err := program.PMViewHelp(archive)

    if err != nil {
        log.Fatal(err)
    }

    _, data, err := program.Decode(program.PMViewInstaller, archive, "")

    if err != nil {
        log.Fatal(err)
    }

    source, err := pm.Load(data)

    if err != nil {
        log.Fatal(err)
    }

    icon := source.Icon(1)

    if icon == nil {
        log.Fatal("missing PMView icon")
    }

    var image bytes.Buffer

    if err := png.Encode(&image, icon); err != nil {
        log.Fatal(err)
    }

    write(dir + "/pmview", data)
    write(dir + "/pmview.tip", tips)
    write(dir + "/pmview.hlp", help)
    write(dir + "/pmview.png", image.Bytes())
}

// demoManifest records only the programs staged by the current build.
type demoManifest struct {
    BitmapViewer bool `json:"bitmapViewer"`
    FileBrowser  bool `json:"fileBrowser"`
    Editor       bool `json:"editor"`
    Mixomat      bool `json:"mixomat"`
    Sysbench     bool `json:"sysbench,omitempty"`
}

// stageProgram copies an original archive and extracts one launcher icon from
// its LX resources. Missing programs or icons stop the build before publication.
func stageProgram(name, archive, member, folder string, id int) {
    path := "apps/" + archive

    _, data, err := program.Read(path, member)

    if err != nil {
        log.Fatal(err)
    }

    source, err := pm.Load(data)

    if err != nil {
        log.Fatal(err)
    }

    icon := source.Icon(id)

    if icon == nil {
        log.Fatalf("missing launcher icon in %s", archive)
    }

    var image bytes.Buffer

    if err := png.Encode(&image, icon); err != nil {
        log.Fatal(err)
    }

    write("web/demos/launcher/" + name + ".png", image.Bytes())
    write("web/demos/" + folder + "/" + archive, read(path))
}

// stageDesktop prepares the four bundled applications and their sample files.
// A local build can opt into an additional installed SysBench archive.
func stageDesktop(local bool) demoManifest {
    const (
        bitmapIcon   = 100
        pmAppIcon    = 1000
        sysbenchIcon = 5000
    )

    spiral, julia := read("apps/SPIRAL.BMP"), read("apps/JULIA.BMP")

    if _, err := program.BitmapArray(spiral, julia); err != nil {
        log.Fatal(err)
    }

    stageProgram("bitmapViewer", "bitmap.zip", "", "bitmap-viewer", bitmapIcon)
    stageProgram("fileBrowser", "fbrowser.zip", "FBROWSER.EXE", "file-browser", pmAppIcon)
    stageProgram("editor", "edp101b2.zip", "", "launcher", pmAppIcon)
    stageProgram("mixomat", "mixom200.zip", "MIXOMAT.EXE", "launcher", pmAppIcon)

    write("web/demos/file-browser/hello.xml", read("examples/hello.xml"))
    write("web/demos/file-browser/notes.txt", read("examples/NOTES.TXT"))
    write("web/demos/bitmap-viewer/spiral.bmp", spiral)
    write("web/demos/bitmap-viewer/julia.bmp", julia)

    manifest := demoManifest{
        BitmapViewer: true,
        FileBrowser:  true,
        Editor:       true,
        Mixomat:      true,
    }

    if local {
        if _, err := os.Stat("apps/sysb095d.zip"); !os.IsNotExist(err) {
            stageProgram("sysbench", "sysb095d.zip", "SYSBENCH.EXE", "launcher", sysbenchIcon)

            manifest.Sysbench = true
        }
    }

    return manifest
}

// main stages the shared PM frame definitions and, for a full build, verifies
// the CPU backend and pairs Go's support script with its compiler.
func main() {
    demo := flag.Bool("demo", false, "also stage an installed SysBench for private tests")
    trial := flag.String("private-trial", "", "extract the verified local trial for an offline test")
    frames := flag.Bool("frames-only", false, "refresh only the shared Seamless frame stylesheet")

    flag.Parse()

    if *trial != "" {
        stageTrial(*trial)

        return
    }

    write("web/vendor/frame.css", frameCSS())

    if *frames {
        return
    }

    // Ship the source license and separate notices with static builds.
    write("web/vendor/pm-anywhere.txt", read("LICENSE"))
    write("web/vendor/unicorn-gpl.txt", read("third_party/unicorn/COPYING"))
    write("web/vendor/go-fonts.txt", read("third_party/go-fonts.txt"))
    write("web/vendor/go-license.txt", read(goLicense(runtime.GOROOT())))
    write("web/vendor/workplace-sans.txt", read("internal/pmfont/workplace/wpsu.txt"))

    engine := read("web/vendor/unicorn_x86.js")
    loader, cpu, err := splitCPU(engine)

    if err != nil {
        log.Fatal(err)
    }

    write("web/vendor/cpu.js", loader)
    write("web/vendor/cpu.wasm", cpu)
    write("web/vendor/wasm_exec.js", read(filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js")))

    manifest := stageDesktop(*demo)

    if data, err := json.Marshal(manifest); err != nil {
        log.Fatal(err)
    } else {
        write("web/demos/index.json", append(data, '\n'))
    }

    fmt.Println("Browser files ready in web/")
}
