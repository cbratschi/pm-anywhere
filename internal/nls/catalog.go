// Package nls provides the built-in PM Anywhere language resources for
// the native and WebAssembly runtimes. It never reads a host locale file.
package nls

import (
    "embed"
    "encoding/json"
    "strconv"
    "strings"
)

// defaultLanguage names the complete fallback dictionary. Desktop keys
// also provide a reverse lookup for menus received as English captions.
const (
    defaultLanguage = "en"
    captionPrefix   = "desktop."
)

// resources contains one UTF-8 dictionary per language. Read it only at
// startup so a language change needs no file access or process restart.
//
//go:embed *.json
var resources embed.FS

// dictionary keeps host caption lookups separate from system string IDs.
// Guest-provided text never participates in general resource fallback.
type dictionary struct {
    tag      string // Normalized embedded resource name.
    messages map[string]string
    captions map[string]string
}

// languages holds immutable dictionaries shared by all running machines.
var languages = readDictionaries()

// readDictionaries validates packaged resources before the first guest
// starts. A malformed embedded file indicates an invalid host build.
func readDictionaries() map[string]dictionary {
    files, err := resources.ReadDir(".")

    if err != nil {
        panic(err)
    }

    loaded := make(map[string]dictionary)

    for _, file := range files {
        data, err := resources.ReadFile(file.Name())

        if err != nil {
            panic(err)
        }

        var entries map[string]string

        if err := json.Unmarshal(data, &entries); err != nil {
            panic(file.Name() + ": " + err.Error())
        }

        tag := strings.TrimSuffix(file.Name(), ".json")
        loaded[tag] = dictionary{tag: tag, messages: entries, captions: make(map[string]string)}
    }

    english := loaded[defaultLanguage].messages

    if len(english) == 0 {
        panic("missing English PM Anywhere resources")
    }

    for tag, dict := range loaded {
        if tag == defaultLanguage {
            continue
        }

        for key, text := range dict.messages {
            if strings.HasPrefix(key, captionPrefix) && english[key] != "" && text != "" {
                dict.captions[english[key]] = text
            }
        }
    }

    return loaded
}

// dictionaryFor accepts a language or regional locale, including de_CH.
// Locale resolution is per caller. Two windows can use different languages.
func dictionaryFor(tag string) dictionary {
    if dict, found := languages[tag]; found {
        return dict
    }

    if end := strings.IndexAny(tag, "-_."); end >= 0 {
        tag = tag[:end]
    }

    return languages[strings.ToLower(tag)]
}

// Language returns the supported resource name for a requested locale.
// Unknown tags select English, so callers can cache one image per dictionary.
func Language(tag string) string {
    if name := dictionaryFor(tag).tag; name != "" {
        return name
    }

    return defaultLanguage
}

// SystemMessages returns the numeric SYS catalog with the same English
// fallback as Lookup. Callers own the result, not the embedded dictionaries.
func SystemMessages(language string) map[int]string {
    messages := make(map[int]string)

    for key := range languages[defaultLanguage].messages {
        number, found := strings.CutPrefix(key, "system.")

        if !found {
            continue
        }

        id, err := strconv.Atoi(number)

        if err == nil {
            messages[id] = Lookup(language, key)
        }
    }

    return messages
}

// Lookup returns a localized string or its English fallback. An unknown
// key returns an empty string so callers can report missing system messages.
func Lookup(language, key string) string {
    if text := dictionaryFor(language).messages[key]; text != "" {
        return text
    }

    return languages[defaultLanguage].messages[key]
}

// Text resolves a UI resource and leaves an unknown key visible.
func Text(language, key string) string {
    if text := Lookup(language, key); text != "" {
        return text
    }

    return key
}

// Caption returns the translation of a known host caption. Empty means
// the caller should preserve the original label, including any shortcut.
func Caption(language, source string) string {
    return dictionaryFor(language).captions[source]
}

// HasCaptions reports whether the language provides a menu translation.
func HasCaptions(language string) bool {
    return len(dictionaryFor(language).captions) != 0
}
