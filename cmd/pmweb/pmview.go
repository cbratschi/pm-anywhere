package main

import (
    "bytes"
    "image/png"
    "log"
    "net/http"
    "os"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// withPMView exposes the verified local trial and its help to the loopback desktop.
// The static web build never contains the trial or its artwork. A missing
// or modified installer disables this launcher without blocking other apps.
func withPMView(next http.Handler, host, path string) http.Handler {
    archive, err := program.ReadFile(path)

    if err != nil {
        if !os.IsNotExist(err) {
            log.Println("PMView unavailable", err)
        }

        return next
    }

    _, data, err := program.Decode(program.PMViewInstaller, archive, "")

    if err != nil {
        log.Println("PMView unavailable", err)

        return next
    }

    tips, err := program.PMViewTips(archive)

    if err != nil {
        log.Println("PMView tips unavailable", err)

        return next
    }

    help, err := program.PMViewHelp(archive)

    if err != nil {
        log.Println("PMView help unavailable", err)

        return next
    }

    source, err := pm.Load(data)

    if err != nil {
        log.Println("PMView unavailable", err)

        return next
    }

    icon := source.Icon(1)

    var image bytes.Buffer

    if icon == nil || png.Encode(&image, icon) != nil {
        log.Println("PMView icon unavailable")

        return next
    }

    return trialHandler{
        next:    next,
        host:    host,
        program: data,
        tips:    tips,
        help:    help,
        icon:    image.Bytes(),
    }
}

// trialHandler serves local trial resources to the local desktop. Only a
// same-origin session with an explicit request header can load the program,
// tips or compiled help.
type trialHandler struct {
    next    http.Handler
    host    string
    program []byte
    tips    []byte
    help    []byte
    icon    []byte
}

// ServeHTTP advertises the trial and rejects cross-site requests for private assets.
func (h trialHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.Host != h.host || (r.Method != "GET" && r.Method != "HEAD") {
        http.Error(w, "Forbidden", http.StatusForbidden)

        return
    }

    var data []byte

    switch r.URL.Path {
        case "/local/pmview", "/local/pmview.tip", "/local/pmview.hlp":
            origin := r.Header.Get("Origin")

            if r.Header.Get("X-PM-Guest") != "PMView" ||
                (origin != "" && origin != "http://" + h.host) {
                http.Error(w, "Forbidden", http.StatusForbidden)

                return
            }

            switch r.URL.Path {
                case "/local/pmview.tip":
                    data = h.tips

                case "/local/pmview.hlp":
                    data = h.help

                default:
                    data = h.program
            }

            w.Header().Set("Content-Type", "application/octet-stream")

        case "/demos/launcher/pmview.png":
            data = h.icon

            w.Header().Set("Content-Type", "image/png")

        default:
            if r.URL.Path == "/demos/index.json" {
                w.Header().Set("X-PM-View", "1")
            }

            h.next.ServeHTTP(w, r)

            return
    }

    if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
        http.Error(w, "Forbidden", http.StatusForbidden)

        return
    }

    w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
    w.Header().Set("Cache-Control", "no-store")
    w.Header().Set("X-Content-Type-Options", "nosniff")

    if r.Method == "GET" {
        _, _ = w.Write(data)
    }
}
