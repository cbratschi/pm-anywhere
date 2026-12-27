package pm

import (
    "fmt"
    "slices"
    "strconv"
)

// Import describes a distinct host entry point referenced by LX fixups.
// Name is empty for an unmapped identifier. A name does not guarantee that
// every flag, message or control is supported.
type Import struct {
    Key   string `json:"key"` // Module and ordinal or name from the executable.
    Name  string `json:"name,omitempty"`
    Calls uint64 `json:"calls"` // Dispatch attempts, including failed calls and retries.
}

// StaticImports links the requested guest modules without starting a CPU.
// Guest-to-guest DLL calls resolve inside the image. The returned entries
// describe only the distinct imports left for the host to handle.
func StaticImports(data []byte, libraries map[string][]byte) ([]Import, error) {
    im, err := link(data, libraries)
    if err != nil {
        return nil, err
    }

    return importList(im.Imports), nil
}

// importList sorts a copy so the live CPU's trap indexes remain unchanged.
func importList(keys []string) []Import {
    ordered := slices.Clone(keys)
    result := make([]Import, len(keys))

    slices.Sort(ordered)

    for i, key := range ordered {
        name := ordinals[key]

        if name == "" {
            name = segmented[key].name
        }

        result[i] = Import{
            Key:  key,
            Name: name,
        }
    }

    return result
}

// Observations records the APIs and PM messages reached during one run.
// Read the counters only while the guest is stopped or suspended.
type Observations struct {
    Imports   []Import          `json:"imports"`
    Messages  map[string]uint64 `json:"messages,omitempty"`
    Lookups   map[string]uint64 `json:"lookups,omitempty"`
    Truncated bool              `json:"truncated,omitempty"` // The guest exceeded the distinct event limit.
}

// ObserveImports instruments a fresh machine before Run. Only this instance
// pays for the counters. Starting another observation replaces the old one.
func (m *Machine) ObserveImports() *Observations {
    stats := &Observations{
        Imports:  importList(m.Image.Imports),
        Messages: make(map[string]uint64),
        Lookups:  make(map[string]uint64),
    }

    entries := make(map[string]*Import, len(stats.Imports))

    for i := range stats.Imports {
        entry := &stats.Imports[i]
        entries[entry.Key] = entry
    }

    m.farCounters = entries

    for i, key := range m.Image.Imports {
        m.handlers[i] = stats.observer(entries[key], handlerFor(m.imports[i]))
    }

    return stats
}

// maxAuditEvents caps distinct guest-controlled labels in each map while
// allowing repeated messages and lookups to keep counting after saturation.
const maxAuditEvents = 4096

// count bounds guest-controlled cardinality while retaining existing counters.
func (stats *Observations) count(events map[string]uint64, key string) {
    if len(events) >= 4096 && events[key] == 0 {
        stats.Truncated = true

        return
    }

    events[key]++
}

// observer counts the attempted call before forwarding it, including calls
// that terminate a guest. Lookup results are OS/2 return codes, not addresses.
func (stats *Observations) observer(entry *Import, next importHandler) importHandler {
    return func(m *Machine, api string, p params) int {
        entry.Calls++

        switch api {
            case "WinSendMsg", "WinPostMsg":
                stats.count(stats.Messages, fmt.Sprintf("%s %#x", api, p[1]))

            case "WinSendDlgItemMsg":
                stats.count(stats.Messages, fmt.Sprintf("%s %#x", api, p[2]))

            case "DosLoadModule", "DosQueryProcAddr":
                request := m.lookupLabel(api, p)
                code := next(m, api, p)

                stats.count(stats.Lookups, fmt.Sprintf("%s rc=%d", request, code))

                return code
        }

        return next(m, api, p)
    }
}

// lookupLabel describes a requested guest module or export. Probing a bad
// optional name pointer must not change how the real API handles the request.
func (m *Machine) lookupLabel(api string, p params) (label string) {
    label = api + " <unreadable>"

    defer func() {
        _ = recover()
    }()

    if api == "DosLoadModule" {
        return api + " " + strconv.QuoteToASCII(m.text(p[2]))
    }

    module := fmt.Sprintf("handle=%#x", p[0])

    if p[0] >= 2 && p[0] - 2 < len(m.Image.libraries) {
        module = m.Image.libraries[p[0] - 2].name
    } else if name := systemModules[p[0]]; name != "" {
        module = name
    }

    if p[1] != 0 {
        return fmt.Sprintf("%s %s.%d", api, module, p[1])
    }

    return api + " " + module + "." + strconv.QuoteToASCII(m.text(p[2]))
}
