// Package diagnostic translates launcher and runtime failures for both hosts.
package diagnostic

import (
    "fmt"
    pm "pmanywhere/runtime"
    "strings"
)

// local selects a host string without translating guest data or API names.
func local(lang, en, de string) string {
    if lang == "de" {
        return de
    }

    return en
}

// Failure keeps the raw cause for troubleshooting. Explanations describe the
// host limitation separately from the error returned by a guest executable.
func Failure(name string, err error, lang string) string {
    if name == "" {
        name = "PM Anywhere"
    }

    why := err.Error()
    has := func(text string) bool { return strings.Contains(why, text) }
    explanation := local(
        lang,
        "The program could not start or continue.",
        "Das Programm konnte nicht gestartet oder fortgesetzt werden.",
    )

    switch {
        case has("multiple executables"):
            explanation = local(
                lang,
                "This ZIP contains several programs. Select one with -member or open an individual OS/2 EXE.",
                "Dieses ZIP enthält mehrere Programme. Mit -member auswählen oder eine einzelne OS/2-EXE öffnen.",
            )

        case has("unsupported OS/2 API") || has("unsupported 16-bit import"):
            explanation = local(
                lang,
                "The program stopped because PM Anywhere does not implement this OS/2 call yet.",
                "Das Programm wurde angehalten. PM Anywhere unterstützt diesen OS/2-Aufruf noch nicht.",
            )

        case has("fixup") || has("relocation"):
            explanation = local(
                lang,
                "The LX loader cannot resolve this executable's imports or relocations yet.",
                "Der LX-Lader kann die Importe oder Adressanpassungen dieser EXE noch nicht verarbeiten.",
            )

        case has("OS/2 help"):
            explanation = local(
                lang,
                "Choose a compiled OS/2 Help Manager or Information Presentation Facility book (.HLP or .INF).",
                "Eine kompilierte OS/2-Hilfedatei (.HLP oder .INF) auswählen.",
            )

        case has("LX") || has("MZ header") || has("oversized EXE") || has("zip:"):
            explanation = local(
                lang,
                "Choose a 32-bit OS/2 LX executable or a ZIP containing one. Windows, DOS and 16-bit NE programs are unsupported.",
                "Eine 32-Bit-OS/2-LX-EXE oder ein ZIP mit einer solchen EXE auswählen. Windows-, DOS- und 16-Bit-NE-Programme werden nicht unterstützt.",
            )

        case has("budget"):
            explanation = local(
                lang,
                "The guest exceeded its execution limit. PM Anywhere stopped it to keep the session responsive.",
                "Das Programm hat das Ausführungslimit erreicht und wurde angehalten.",
            )

        case has("memory access out of bounds") || has("JavaScript error"):
            explanation = local(
                lang,
                "The WebAssembly CPU failed while running this program. The last OS/2 call is shown for diagnosis. Try the native launcher for broader support.",
                "Der WebAssembly-Prozessor ist beim Ausführen dieses Programms ausgefallen. Der letzte OS/2-Aufruf dient der Diagnose. Die native Version unterstützt weitere Programme.",
            )

        case has("CPU stopped") || has("guest interrupt") || has("Unicorn:") || has("guest address"):
            explanation = local(
                lang,
                "The emulated process faulted. A missing runtime feature or a program error can cause this.",
                "Fehler im emulierten Prozess. Mögliche Ursachen sind eine fehlende Laufzeitfunktion oder ein Programmfehler.",
            )
    }

    return name + "\n" + explanation + "\n\n" + why
}

// Notice distinguishes an idle but incomplete session from a fatal failure.
func Notice(m *pm.Machine, lang string) string {
    if m.DeniedThreads == 0 || m.ExitCode >= 0 {
        return ""
    }

    text := local(
        lang,
        "A worker could not start. Some actions may be unavailable.",
        "Ein Arbeitsthread konnte nicht gestartet werden. Einige Funktionen sind möglicherweise nicht verfügbar.",
    )

    return fmt.Sprintf("%s\nDosCreateThread × %d  (OS/2 164)", text, m.DeniedThreads)
}
