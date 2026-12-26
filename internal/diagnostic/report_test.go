package diagnostic

import (
    "errors"
    pm "pmanywhere/runtime"
    "strings"
    "testing"
)

// TestReports guards against silent or misleading failures in either language.
func TestReports(t *testing.T) {
    m := &pm.Machine{Name: "C:\\FBROWSER.EXE", ExitCode: -1, DeniedThreads: 3}

    for _, lang := range []string{"en", "de"} {
        if s := Notice(m, lang); !strings.Contains(s, "DosCreateThread × 3") {
            t.Fatal(s)
        }

        for _, reason := range []string{
            "unsupported OS/2 API: PMWIN.798",
            "CPU stopped at 0x4567",
            "short LX header",
            "execution budget exceeded",
        } {
            text := Failure("PROGRAM", errors.New(reason), lang)

            if !strings.Contains(text, reason) ||
                !strings.Contains(text, "PROGRAM") ||
                !strings.Contains(text, "\n\n") {
                t.Fatal(text)
            }
        }
    }

    m.DeniedThreads = 0

    if s := Notice(m, "en"); s != "" {
        t.Fatal(s)
    }
}
