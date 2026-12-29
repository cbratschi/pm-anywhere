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
        name := segmented[key].name

        if spec := exports.resolve(key); spec != nil {
            name = spec.name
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
    Dynamic   []*Import         `json:"dynamic,omitempty"` // Late slots in first-resolution order.
    Messages  map[string]uint64 `json:"messages,omitempty"`
    Lookups   map[string]uint64 `json:"lookups,omitempty"`
    Truncated bool              `json:"truncated,omitempty"` // The guest exceeded the distinct event limit.
}

// ObserveImports starts fresh instrumentation for a stopped machine.
// Existing static and late slots switch to new counters. Earlier snapshots
// remain readable and late resolutions cannot invalidate existing counters.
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

    m.audit = stats

    for index := range m.imports {
        slot := &m.imports[index]

        if index < len(m.Image.Imports) {
            slot.counter = entries[m.Image.Imports[index]]
        } else {
            slot.counter = stats.addDynamic(slot.flatExport)
        }
    }

    return stats
}

// addDynamic keeps late imports separate from the executable's inventory.
// The per-process trap limit bounds the number of distinct counters.
func (stats *Observations) addDynamic(spec *flatExport) *Import {
    entry := &Import{Key: spec.key, Name: spec.name}
    stats.Dynamic = append(stats.Dynamic, entry)

    return entry
}

// maxAuditEvents caps distinct guest-controlled labels in each map while
// allowing repeated messages and lookups to keep counting after saturation.
const maxAuditEvents = 4096

// count bounds guest-controlled cardinality while retaining existing counters.
func (stats *Observations) count(events map[string]uint64, key string) {
    if len(events) >= maxAuditEvents && events[key] == 0 {
        stats.Truncated = true

        return
    }

    events[key]++
}

// observe counts every attempted call, including failed or suspended calls.
// Record lookup results as OS/2 return codes without exposing host addresses.
func (stats *Observations) observe(m *Machine, slot *boundImport, p params) int {
    slot.counter.Calls++

    switch {
        case slot.flags & messageCall != 0:
            stats.count(stats.Messages, fmt.Sprintf("%s %#x", slot.name, p[1]))

        case slot.flags & itemMessageCall != 0:
            stats.count(stats.Messages, fmt.Sprintf("%s %#x", slot.name, p[2]))

        case slot.flags & (moduleLookup | moduleHandleLookup | procedureLookup) != 0:
            request := m.lookupLabel(slot.flatExport, p)
            code := slot.call(m, p)

            stats.count(stats.Lookups, fmt.Sprintf("%s rc=%d", request, code))

            return code
    }

    return slot.call(m, p)
}

// lookupLabel describes a requested guest module or export. Probing a bad
// optional name pointer must not change how the real API handles the request.
func (m *Machine) lookupLabel(spec *flatExport, p params) (label string) {
    api := spec.name
    label = api + " <unreadable>"

    defer func() {
        _ = recover()
    }()

    if spec.flags & moduleHandleLookup != 0 {
        return api + " " + strconv.QuoteToASCII(m.text(p[0]))
    }

    if spec.flags & moduleLookup != 0 {
        return api + " " + strconv.QuoteToASCII(m.text(p[2]))
    }

    module := fmt.Sprintf("handle=%#x", p[0])

    if p[0] >= firstDLLHandle && p[0] - firstDLLHandle < len(m.Image.libraries) {
        module = m.Image.libraries[p[0] - firstDLLHandle].name
    } else if name := systemModules[p[0]]; name != "" {
        module = name
    }

    if p[1] != 0 {
        return fmt.Sprintf("%s %s.%d", api, module, p[1])
    }

    return api + " " + module + "." + strconv.QuoteToASCII(m.text(p[2]))
}
