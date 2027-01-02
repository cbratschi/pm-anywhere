// Command pmweb serves the local browser build on a loopback-only port.
// Guest execution stays in Wasm. Only selected assets and the optional
// local screen font cache can be read. A local Start menu launch may also
// request the user's private Virtual Pascal kit or a pinned guest archive.
package main

import (
    "encoding/json"
    "flag"
    "fmt"
    "log"
    "net"
    "net/http"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"
    "time"

    "pmanywhere/internal/catalog"
    "pmanywhere/internal/pmfont"
    "pmanywhere/internal/vp"
    "pmanywhere/program"
)

// assets restricts the server to the files consumed by this build. In
// particular a package cache, repository files and imported EXEs stay private.
var assets = map[string]string{
    "pascal/vp21b279.zip":             "application/zip",
    "pascal/PMAPP-LICENSE.txt":        "text/plain; charset=utf-8",
    "pascal/VP-LICENCE.txt":           "text/plain; charset=utf-8",
    "demos/pascal/COAST.EXE":          "application/octet-stream",
    "playground/index.html":           "text/html; charset=utf-8",
    "playground/editor.css":           "text/css; charset=utf-8",
    "playground/editor.js":            "text/javascript",
    "playground/compiler.js":          "text/javascript",
    "demos/pascal/COAST.PAS":          "text/plain; charset=utf-8",
    "demos/pascal/HELLO.PAS":          "text/plain; charset=utf-8",
    "demos/pascal/UTF8.PAS":           "text/plain; charset=utf-8",
    "demos/pascal/LIFE.PAS":           "text/plain; charset=utf-8",
    "demos/pascal/CONTROLS.PAS":       "text/plain; charset=utf-8",
    "demos/pascal/CONSOLE.PAS":        "text/plain; charset=utf-8",
    "vendor/pm-anywhere.txt":          "text/plain; charset=utf-8",
    "vendor/unicorn-gpl.txt":          "text/plain; charset=utf-8",
    "vendor/go-fonts.txt":             "text/plain; charset=utf-8",
    "vendor/go-license.txt":           "text/plain; charset=utf-8",
    "vendor/workplace-sans.txt":       "text/plain; charset=utf-8",
    "client.js":                       "text/javascript",
    "file-browser.js":                 "text/javascript",
    "demos/file-browser/fbrowser.zip": "application/zip",
    "demos/file-browser/notes.txt":    "text/plain; charset=utf-8",
    "demos/file-browser/hello.xml":    "application/xml",
    "session.html":                    "text/html; charset=utf-8",
    "keyboard.css":                    "text/css",
    "keyboard.js":                     "text/javascript",
    "touch.js":                        "text/javascript",
    "vio.js":                          "text/javascript",
    "vp-launcher.js":                  "text/javascript",
    "vp-window.js":                    "text/javascript",
    "vp.svg":                          "image/svg+xml",
    "transport.js":                    "text/javascript",
    "wasm.js":                         "text/javascript",
    "x86-decode.js":                   "text/javascript",
    "x86.js":                          "text/javascript",
    "x86-wasm.js":                     "text/javascript",
    "processors.js":                   "text/javascript",
    "cpu-worker.js":                   "text/javascript",
    "audio.js":                        "text/javascript",
    "unpack.js":                       "text/javascript",
    "downloads.js":                    "text/javascript",
    "icons/doom.png":                  "image/png",
    "icons/pmview.png":                "image/png",
    "icons/sysbench.png":              "image/png",
    "workplace.js":                    "text/javascript",
    "desktop.js":                      "text/javascript",
    "desktop.css":                     "text/css; charset=utf-8",
    "dialog.css":                      "text/css; charset=utf-8",
    "logo.svg":                        "image/svg+xml",
    "demos/launcher/bitmapViewer.png": "image/png",
    "demos/launcher/fileBrowser.png":  "image/png",
    "demos/launcher/editor.png":       "image/png",
    "demos/launcher/sysbench.png":     "image/png",
    "demos/launcher/sysb095d.zip":     "application/zip",
    "demos/launcher/mixomat.png":      "image/png",
    "demos/launcher/edp101b2.zip":     "application/zip",
    "demos/launcher/mixom200.zip":     "application/zip",
    "index.html":                      "text/html; charset=utf-8",
    "style.css":                       "text/css; charset=utf-8",
    "app.js":                          "text/javascript",
    "menus.js":                        "text/javascript",
    "center.js":                       "text/javascript",
    "chrome.js":                       "text/javascript",
    "vendor/frame.css":                "text/css; charset=utf-8",
    "vendor/cpu.wasm":                 "application/wasm",
    "vendor/cpu.js":                   "text/javascript",
    "vendor/wasm_exec.js":             "text/javascript",
    "vendor/pm.wasm":                  "application/wasm",
    "demos/index.json":                "application/json",
    "demos/bitmap-viewer/bitmap.zip":  "application/zip",
    "demos/bitmap-viewer/spiral.bmp":  "image/bmp",
    "demos/bitmap-viewer/julia.bmp":   "image/bmp",
}

// demoSet enables only the guest archives staged by the current build.
type demoSet struct {
    BitmapViewer bool
    FileBrowser  bool
    Editor       bool
    Mixomat      bool
    Sysbench     bool
}

// allows reports whether the named asset belongs to an enabled demo or a shared web path.
func (d demoSet) allows(name string) bool {
    switch {
        case name == "demos/launcher/editor.png", name == "demos/launcher/edp101b2.zip":
            return d.Editor

        case name == "demos/launcher/sysbench.png", name == "demos/launcher/sysb095d.zip":
            return d.Sysbench

        case name == "demos/launcher/mixomat.png", name == "demos/launcher/mixom200.zip":
            return d.Mixomat

        case name == "demos/launcher/bitmapViewer.png", strings.HasPrefix(name, "demos/bitmap-viewer/"):
            return d.BitmapViewer

        case name == "demos/launcher/fileBrowser.png", strings.HasPrefix(name, "demos/file-browser/"):
            return d.FileBrowser

        default:
            return true
    }
}

// handler prevents foreign sites from accessing the server via alternate hosts.
// It supports GET/HEAD only and never accepts file submissions.
func handler(root *os.Root, host string, demos demoSet, localFont []byte) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.Host != host || (r.Method != "GET" && r.Method != "HEAD") {
            http.Error(w, "Forbidden", http.StatusForbidden)

            return
        }

        path := r.URL.Path

        if path == "/playground/" {
            path = "/playground/index.html"
        }

        if path == "/" {
            path = "/index.html"
        }

        if len(path) == 0 {
            http.NotFound(w, r)

            return
        }

        name := path[1:]

        if len(localFont) != 0 {
            if name == "demos/index.json" {
                w.Header().Set("X-PM-Fonts", "1")
            }

            if name == "local/fonts" {
                // Browser callers must use a same-origin fetch. No CORS preflight
                // is allowed, and a direct navigation cannot request this asset.
                site := r.Header.Get("Sec-Fetch-Site")

                if r.Header.Get("X-PM-Font") != "1" || (site != "" && site != "same-origin") {
                    http.Error(w, "Forbidden", http.StatusForbidden)

                    return
                }

                w.Header().Set("Content-Type", "application/octet-stream")
                w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
                w.Header().Set("Cache-Control", "no-store")
                w.Header().Set("X-Content-Type-Options", "nosniff")

                if r.Method == "GET" {
                    _, _ = w.Write(localFont)
                }

                return
            }
        }

        kind, ok := assets[name]

        if !ok || !demos.allows(name) {
            http.NotFound(w, r)

            return
        }

        w.Header().Set("Content-Type", kind)
        w.Header().Set("X-Content-Type-Options", "nosniff")
        w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")

        if name == "session.html" {
            //only the local desktop and playground can frame a PM session
            w.Header().Set("X-Frame-Options", "SAMEORIGIN")
        } else {
            w.Header().Set("X-Frame-Options", "DENY")
        }

        w.Header().Set("Cache-Control", "no-cache")
        http.ServeFileFS(w, r, root.FS(), name)
    })
}

// browse hands only a URL produced from the loopback listener to the OS.
func browse(url string) error {
    switch runtime.GOOS {
        case "windows":
            return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()

        case "darwin":
            return exec.Command("open", url).Start()

        default:
            return exec.Command("xdg-open", url).Start()
    }
}

// main resolves the website relative to the launcher, independent of cwd.
func main() {
    exe, err := os.Executable()

    if err != nil {
        log.Fatal(err)
    }

    folder := flag.String("dir", filepath.Join(program.DataRoot(exe), "web"), "web build directory")
    port := flag.Int("port", 0, "loopback port, 0 picks an available port")
    open := flag.Bool("open", true, "launch the default browser")
    pascal := flag.Bool("playground", false, "open the local Virtual Pascal playground")
    browser := flag.Bool("file-browser", false, "open the File Browser sample")

    var fonts pmfont.Options

    fonts.Flags(flag.CommandLine)
    flag.Parse()

    localFont, err := fonts.Load()

    if err != nil {
        if fonts.Explicit() {
            log.Fatal("Font selection: ", err)
        }

        log.Println("Cannot load WarpSans, using Workplace Sans:", err)
    }

    fmt.Println("PM screen font:", pmfont.Default.Metrics().Source)

    root, err := os.OpenRoot(*folder)

    if err != nil {
        log.Fatal(err)
    }

    defer root.Close()

    manifest, err := root.ReadFile("demos/index.json")

    if err != nil {
        log.Fatal("Run scripts/build-web.ps1 first. ", err)
    }

    var demos demoSet

    if err := json.Unmarshal(manifest, &demos); err != nil {
        log.Fatal(err)
    }

    if *browser && !demos.FileBrowser {
        log.Fatal("Rebuild with scripts/build-web.ps1 to use File Browser.")
    }

    ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))

    if err != nil {
        log.Fatal(err)
    }

    host := ln.Addr().String()
    url := "http://" + host + "/"
    serve := handler(root, host, demos, localFont)
    serve = downloadHandler{
        next: serve,
        host: host,
        apps: filepath.Join(program.DataRoot(exe), "apps"),
        load: catalog.Download,
    }

    if demos.BitmapViewer && *folder == filepath.Join(program.DataRoot(exe), "web") {
        path := filepath.Join(program.DataRoot(exe), "apps", program.PMViewInstaller)

        serve = withPMView(serve, host, path)
    }

    if *pascal || *folder == filepath.Join(program.DataRoot(exe), "web") {
        path := filepath.Join(program.DataRoot(exe), "apps", "vp21-local.zip")
        pack, err := program.ReadFile(path)

        if err == nil {
            usable, hasIDE := vp.CacheStatus(pack, true)

            if *pascal && usable {
                serve = playground(serve, host, pack)
            }

            if hasIDE {
                serve = ideHandler{
                    next: serve,
                    host: host,
                    pack: pack,
                }
            }
        }
    }

    if *pascal {
        url += "playground/"
    } else if *browser {
        url += "#file-browser"
    }

    fmt.Println("PM Anywhere", url, "\nClose this console or press Ctrl+C to stop the local server.")

    if *open {
        if err := browse(url); err != nil {
            log.Println(err)
        }
    }

    server := http.Server{
        Handler:           serve,
        ReadHeaderTimeout: 5 * time.Second,
        IdleTimeout:       30 * time.Second,
    }

    log.Fatal(server.Serve(ln))
}

// playground serves the optional private toolchain only to a same-origin
// fetch on the explicitly enabled loopback launcher. It has no upload route.
func playground(next http.Handler, host string, pack []byte) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path != "/local/vp" {
            next.ServeHTTP(w, r)

            return
        }

        site := r.Header.Get("Sec-Fetch-Site")

        if r.Host != host ||
            r.Method != "GET" ||
            r.Header.Get("X-PM-Compiler") != "1" ||
            (site != "" && site != "same-origin") {
            http.Error(w, "Forbidden", http.StatusForbidden)

            return
        }

        serveKit(w, pack)
    })
}

// serveKit sends an archive to the local page without allowing browser caching.
func serveKit(w http.ResponseWriter, pack []byte) {
    w.Header().Set("Content-Type", "application/octet-stream")
    w.Header().Set("X-Content-Type-Options", "nosniff")
    w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
    w.Header().Set("Cache-Control", "no-store")

    _, _ = w.Write(pack)
}

// ideHandler advertises a validated installation without making its private
// archive part of the static web assets. The pack is shared across launches.
type ideHandler struct {
    next http.Handler
    host string
    pack []byte
}

// ServeHTTP supplies VP2 to the desktop on a same-origin request. Older
// playground links can still retrieve the kit with their original POST.
func (h ideHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.Host == h.host && r.URL.Path == "/demos/index.json" {
        w.Header().Set("X-PM-VP", "VP2")
    }

    operation := r.Header.Get("X-PM-Compiler")
    read := r.Method == http.MethodGet && operation == "VP2"

    if r.URL.Path != "/local/vp" || (!read && r.Method != http.MethodPost) {
        h.next.ServeHTTP(w, r)

        return
    }

    origin := r.Header.Get("Origin")
    sameOrigin := origin == "http://" + h.host || (read && origin == "")

    if r.Host != h.host ||
        r.Header.Get("Sec-Fetch-Site") != "same-origin" ||
        !sameOrigin ||
        (!read && operation != "install") {
        http.Error(w, "Forbidden", http.StatusForbidden)

        return
    }

    serveKit(w, h.pack)
}
