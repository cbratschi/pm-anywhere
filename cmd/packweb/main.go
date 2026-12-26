// Command packweb stages static browser dependencies and optional guest files.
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

    write(dir+"/pmview", data)
    write(dir+"/pmview.tip", tips)
    write(dir+"/pmview.hlp", help)
    write(dir+"/pmview.png", image.Bytes())
}

// demoManifest records only the programs staged by the current build.
type demoManifest struct {
    BitmapViewer bool `json:"bitmapViewer"`
    FileBrowser  bool `json:"fileBrowser"`
    Editor       bool `json:"editor"`
    Mixomat      bool `json:"mixomat"`
    Sysbench     bool `json:"sysbench"`
}

// stageProgram extracts a launcher icon from the original executable without
// running it. Optional archives can be omitted from a local demo build.
func stageProgram(name, archive, member string, id int, optional bool) bool {
    path := "apps/" + archive

    if _, err := os.Stat(path); optional && os.IsNotExist(err) {
        return false
    }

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

    write("web/demos/launcher/"+name+".png", image.Bytes())

    if optional {
        write("web/demos/launcher/"+archive, read(path))
    }

    return true
}

// main verifies the CPU backend and pairs Go's support script with its compiler.
func main() {
    demo := flag.Bool("demo", false, "stage local PM applications and launcher icons")
    trial := flag.String("private-trial", "", "extract the verified local trial for an offline test")

    flag.Parse()

    if *trial != "" {
        stageTrial(*trial)

        return
    }

    // Ship the source license and separate notices with static builds.
    write("web/vendor/pm-anywhere.txt", read("LICENSE"))
    write("web/vendor/unicorn-gpl.txt", read("third_party/unicorn/COPYING"))
    write("web/vendor/go-fonts.txt", read("third_party/go-fonts.txt"))
    write("web/vendor/go-license.txt", read(filepath.Join(runtime.GOROOT(), "LICENSE")))
    write("web/vendor/workplace-sans.txt", read("internal/pmfont/workplace/wpsu.txt"))

    engine := read("web/vendor/unicorn_x86.js")
    loader, cpu, err := splitCPU(engine)

    if err != nil {
        log.Fatal(err)
    }

    write("web/vendor/cpu.js", loader)
    write("web/vendor/cpu.wasm", cpu)
    write("web/vendor/wasm_exec.js", read(filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js")))

    var manifest demoManifest

    if *demo {
        spiral, julia := read("apps/SPIRAL.BMP"), read("apps/JULIA.BMP")

        if _, err := program.BitmapArray(spiral, julia); err != nil {
            log.Fatal(err)
        }

        manifest.BitmapViewer = stageProgram("bitmapViewer", "bitmap.zip", "", 100, false)
        manifest.FileBrowser = stageProgram("fileBrowser", "fbrowser.zip", "FBROWSER.EXE", 1000, false)
        manifest.Editor = stageProgram("editor", "edp101b2.zip", "", 1000, true)
        manifest.Sysbench = stageProgram("sysbench", "sysb095d.zip", "SYSBENCH.EXE", 5000, true)
        manifest.Mixomat = stageProgram("mixomat", "mixom200.zip", "MIXOMAT.EXE", 1000, true)

        write("web/demos/file-browser/fbrowser.zip", read("apps/fbrowser.zip"))
        write("web/demos/file-browser/hello.xml", read("examples/hello.xml"))
        write("web/demos/file-browser/notes.txt", read("examples/NOTES.TXT"))
        write("web/demos/bitmap-viewer/bitmap.zip", read("apps/bitmap.zip"))
        write("web/demos/bitmap-viewer/spiral.bmp", spiral)
        write("web/demos/bitmap-viewer/julia.bmp", julia)
    }

    data, err := json.Marshal(manifest)

    if err != nil {
        log.Fatal(err)
    }

    write("web/demos/index.json", append(data, '\n'))
    fmt.Println("Browser files ready in web/")
}
