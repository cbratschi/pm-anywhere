package main

import (
    "context"
    "net/http"
    "strings"

    "pmanywhere/internal/catalog"
)

// downloadHandler advertises on-demand examples without opening any archive
// or contacting the network until an explicit same-origin request.
type downloadHandler struct {
    next http.Handler
    host string
    apps string
    load func(context.Context, string, string) (catalog.Archive, error)
}

// ServeHTTP returns a verified original archive for an exact catalog route.
// It rejects navigation, cross-site requests and arbitrary targets.
// A failed download does not expose private host paths to the browser.
func (h downloadHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    name, download := strings.CutPrefix(r.URL.Path, "/local/download/")

    if !download {
        if r.Host == h.host && r.Method == http.MethodGet && r.URL.Path == "/demos/index.json" {
            w.Header().Set("X-PM-Catalog", "1")
            w.Header().Set("X-PM-Installers", "1")
        }

        h.next.ServeHTTP(w, r)

        return
    }

    w.Header().Set("Cache-Control", "no-store")

    if !catalog.KnownDownload(name) ||
        r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
        http.NotFound(w, r)

        return
    }

    origin := r.Header.Values("Origin")
    sites := r.Header.Values("Sec-Fetch-Site")
    requested := r.Header.Values("X-PM-Download")

    if r.Host != h.host ||
        r.Method != http.MethodGet ||
        len(origin) > 1 || len(origin) == 1 && origin[0] != "http://" + h.host ||
        len(sites) != 1 || sites[0] != "same-origin" ||
        len(requested) != 1 || requested[0] != "1" {
        http.Error(w, "Forbidden", http.StatusForbidden)

        return
    }

    if archive, err := h.load(r.Context(), h.apps, name); err == nil {
        serveKit(w, archive.Data)
    } else {
        http.Error(w, "Unable to retrieve a verified original archive.", http.StatusBadGateway)
    }
}
