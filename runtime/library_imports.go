package pm

import (
    "strings"
    "sync"
)

// systemLibraryNames collects the flat and segmented OS/2 namespaces once
// the ordinal registries have initialized. A shared DLL cannot shadow them.
var systemLibraryNames = sync.OnceValue(collectSystemLibraries)

// collectSystemLibraries combines built-in module names and both export tables.
func collectSystemLibraries() map[string]bool {
    names := make(map[string]bool)

    for handle, name := range systemModules {
        //a linked utility provider owns its exports
        if !utilityModule(handle) {
            names[name] = true
        }
    }

    for key := range exports.byOrdinal {
        name, _, _ := strings.Cut(key, ".")
        names[name] = true
    }

    for key := range segmented {
        name, _, _ := strings.Cut(key, ".")
        names[name] = true
    }

    return names
}

// LibraryImports lists application DLL leaf names from an LX import table
// without mapping code or starting the CPU. Invalid tables return an error.
// System modules and path-qualified names never initiate host file lookup.
func LibraryImports(data []byte) ([]string, error) {
    return libraryImports(data, nil)
}

// libraryImports lets an installed guest select an interpreter from its
// own LIBPATH. Host dependency discovery never supplies a resolver.
func libraryImports(data []byte, provider func(string) string) (names []string, err error) {
    defer fault(&err)

    system := systemLibraryNames()

    for _, module := range lxModules(lxHeader(data)) {
        stem := guestModuleKey(module)

        if stem == "" || stem == "." || stem == ".." || strings.ContainsAny(stem, "\\/:\x00") {
            continue
        }

        if system[stem] {
            if provider == nil || rexxSymbols[stem] == nil {
                continue
            }

            stem = provider(stem)

            if stem == "" {
                continue
            }
        }

        names = append(names, stem + ".DLL")
    }

    return names, nil
}
