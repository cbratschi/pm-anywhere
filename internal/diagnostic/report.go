// Package diagnostic translates launcher and runtime failures for both hosts.
package diagnostic

import (
    "fmt"
    "strings"

    "pmanywhere/internal/nls"
    pm "pmanywhere/runtime"
)

// Failure keeps the raw cause for troubleshooting. Explanations describe the
// host limitation separately from the error returned by a guest executable.
func Failure(name string, err error, lang string) string {
    if name == "" {
        name = "PM Anywhere"
    }

    why := err.Error()
    has := func(text string) bool { return strings.Contains(why, text) }
    explanation := nls.Text(lang, "error.launch")

    switch {
        case has("multiple executables"):
            explanation = nls.Text(lang, "error.archive")

        case has("unsupported OS/2 API") || has("unsupported 16-bit import"):
            explanation = nls.Text(lang, "error.api")

        case has("fixup") || has("relocation"):
            explanation = nls.Text(lang, "error.relocation")

        case has("OS/2 help"):
            explanation = nls.Text(lang, "error.help")

        case has("LX") || has("MZ header") || has("oversized EXE") || has("zip:"):
            explanation = nls.Text(lang, "error.lx")

        case has("budget"):
            explanation = nls.Text(lang, "error.limit")

        case has("memory access out of bounds") || has("JavaScript error"):
            explanation = nls.Text(lang, "error.web")

        case has("CPU stopped") || has("guest interrupt") || has("Unicorn:") || has("guest address"):
            explanation = nls.Text(lang, "error.process")
    }

    return name + "\n" + explanation + "\n\n" + why
}

// Notice distinguishes an idle but incomplete session from a fatal failure.
func Notice(m *pm.Machine, lang string) string {
    if m.DeniedThreads == 0 || m.ExitCode >= 0 {
        return ""
    }

    text := nls.Text(lang, "error.thread")

    return fmt.Sprintf("%s\nDosCreateThread × %d  (OS/2 164)", text, m.DeniedThreads)
}
