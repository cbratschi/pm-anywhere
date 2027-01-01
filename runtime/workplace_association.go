package pm

import (
    "path"
    "strings"

    "pmanywhere/internal/drivequota"
)

// associates checks the file name and the guest .TYPE attribute. A
// registration can supply several filters and types separated by commas.
func (obj *workplaceObject) associates(document string, types []string) bool {
    for filter := range strings.SplitSeq(obj.properties["ASSOCFILTER"], ",") {
        mask := strings.ReplaceAll(drivequota.PathKey(strings.TrimSpace(filter)), "[", "[[]")

        if mask == "*.*" {
            mask = "*"
        }

        if ok, _ := path.Match(mask, fileLeaf(document)); ok {
            return true
        }
    }

    for name := range strings.SplitSeq(obj.properties["ASSOCTYPE"], ",") {
        for _, t := range types {
            if t != "" && strings.EqualFold(strings.TrimSpace(name), t) {
                return true
            }
        }
    }

    return false
}

// workplaceTypes decodes only the standard .TYPE FEA2 for associations.
// A malformed value leaves the filename filters usable.
func (d *Drive) workplaceTypes(document string) []string {
    attributes, offset := unpackAttributes(d.ea[document], false)

    if offset == eaValid {
        for _, a := range attributes {
            if a.key() == ".TYPE" {
                return attributeTypes(a.value)
            }
        }
    }

    return nil
}

// attributeTypes reads EAT_ASCII and its multi-value variants from BSEDOS.H.
// A list has a code page and count, followed by a shared type (MVST) or
// a type per value (MVMT). Only complete character strings can match.
func attributeTypes(value []byte) []string {
    const (
        asciiType   = 0xfffd        // EAT_ASCII.
        multiType   = 0xffdf        // EAT_MVMT.
        singleType  = 0xffde        // EAT_MVST.
        listPrefix  = 3 * wordBytes // Type, code page and count.
        countAt     = 2 * wordBytes
        scalarCount = 1
    )

    if len(value) < wordBytes {
        return nil
    }

    kind := le.Uint16(value)
    count := scalarCount
    item := kind
    data := value[wordBytes:]

    if kind == multiType || kind == singleType {
        if len(value) < listPrefix {
            return nil
        }

        count = int(le.Uint16(value[countAt:]))
        data = value[listPrefix:]

        if kind == singleType {
            if len(data) < wordBytes {
                return nil
            }

            item = le.Uint16(data)
            data = data[wordBytes:]
        }
    }

    var names []string

    for range count {
        if kind == multiType {
            if len(data) < wordBytes {
                return nil
            }

            item = le.Uint16(data)
            data = data[wordBytes:]
        }

        if item != asciiType || len(data) < wordBytes {
            return nil
        }

        size := int(le.Uint16(data))
        data = data[wordBytes:]

        if size > len(data) {
            return nil
        }

        names = append(names, decode(data[:size]))
        data = data[size:]
    }

    if len(data) != 0 {
        return nil
    }

    return names
}

// workplaceArguments expands one guest document according to the WPS
// program parameter conventions. A single percent suppresses the default
// file argument. Never invoke a shell or substitute host environment values.
func workplaceArguments(template, document string) (string, bool) {
    if strings.TrimSpace(template) == "%" {
        return "", true
    }

    if strings.ContainsAny(template, "\r\n\x00") || strings.Contains(template, "%[") {
        return "", false
    }

    var stem, extension, drive, dir, file string

    if document != "" {
        drive, _, _ = strings.Cut(document, ":")
        drive += ":"
        dir = strings.TrimSuffix(parentDir(document), "\\")
        file = fileLeaf(document)
        extension = path.Ext(file)
        stem = strings.TrimSuffix(file, extension)
        extension = strings.TrimPrefix(extension, ".")
    }

    var result strings.Builder

    quoted := false
    inserted := false

    for template != "" {
        if template[0] == '"' {
            quoted = !quoted
        }

        if !strings.HasPrefix(template, "%*") {
            result.WriteByte(template[0])

            template = template[1:]

            continue
        }

        const (
            whole = "%*"
            part  = "%**"
        )

        value := document

        if strings.HasPrefix(template, part) {
            template = template[len(part):]

            if template == "" {
                return "", false
            }

            switch template[0] {
                case 'D', 'd':
                    value = drive

                case 'P', 'p':
                    value = dir

                case 'F', 'f':
                    value = file

                case 'N', 'n':
                    value = stem

                case 'E', 'e':
                    value = extension

                default:
                    return "", false
            }

            template = template[1:]
        } else {
            template = template[len(whole):]
        }

        result.WriteString(workplaceOperand(value, quoted))

        inserted = true
    }

    if !inserted && document != "" {
        if result.Len() != 0 {
            result.WriteByte(' ')
        }

        result.WriteString(workplaceOperand(document, false))
    }

    return result.String(), true
}

// workplaceOperand keeps a long guest name with spaces in one argument.
func workplaceOperand(value string, quoted bool) string {
    if !quoted && strings.ContainsAny(value, " \t") {
        return "\"" + value + "\""
    }

    return value
}
