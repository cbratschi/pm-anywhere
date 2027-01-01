package nls

import (
    "regexp"
    "slices"
    "strings"
    "testing"
)

// TestCatalogParity verifies the installer and PM dictionaries independently
// of the UI. Translators may move a mnemonic but must preserve its presence
// and the type and order of arguments supplied to a format string.
func TestCatalogParity(t *testing.T) {
    const allMatches = -1 // Compare every placeholder, including repeated substitutions.

    fields := regexp.MustCompile("%[a-zA-Z0-9%]")
    english := languages[defaultLanguage].messages

    for tag, dict := range languages {
        if len(dict.messages) != len(english) {
            t.Errorf("%s has %d keys, English has %d", tag, len(dict.messages), len(english))
        }

        for key, template := range english {
            value := dict.messages[key]

            if strings.TrimSpace(value) == "" {
                t.Errorf("%s has no text for %s", tag, key)
            }

            if strings.Count(value, "~") != strings.Count(template, "~") ||
                !slices.Equal(fields.FindAllString(template, allMatches), fields.FindAllString(value, allMatches)) {
                t.Errorf("%s changed a mnemonic or placeholder in %s", tag, key)
            }

            if tag == "de" && strings.ContainsAny(value, "\u00df\u1e9e") {
                t.Errorf("%s does not use Swiss spelling", key)
            }
        }
    }
}

// TestResourceSelection checks regional locale fallback and keeps
// guest-provided captions out of the host translation table.
func TestResourceSelection(t *testing.T) {
    const (
        ignore  = "button.ignore"
        unknown = "guest.unknown"
        missing = "zz-ZZ"
        caption = "Virtual drive"
    )

    for _, tag := range []string{"de", "de-CH", "DE_ch.UTF-8"} {
        if Text(tag, ignore) != "~Ignorieren" || Caption(tag, caption) != "Virtuelles Laufwerk" ||
            !HasCaptions(tag) || Caption(tag, "~Ignore") != "" {
            t.Errorf("unexpected German resources for %s", tag)
        }
    }

    if Text(missing, ignore) != "~Ignore" || Lookup("de", unknown) != "" ||
        Text("en", unknown) != unknown || HasCaptions(missing) {
        t.Fatal("dictionary fallback changed an unknown resource or caption")
    }
}
