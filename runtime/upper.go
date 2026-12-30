package pm

// westernCasePage preserves the Windows-1252 case conversion accepted by
// the existing DOS and PM case functions. PM translation has its own CP1004.
var westernCasePage = newPMBytePage(singleBytePages[windowsWestern], nil, nil)

// defaultCodePage asks for the process default instead of an explicit table.
const defaultCodePage = 0

// upperPage selects the process default or an explicit single-byte table.
// The Toolkit lists additional translation pages that do not need to be
// installed as keyboard code pages. Their case mappings are independent
// of the country on the supported Western and Central European pages.
func (m *Machine) upperPage(cp int) *pmBytePage {
    switch cp {
        case defaultCodePage:
            return pmTextPages[m.processCodePage()]

        case windowsWestern:
            return westernCasePage
    }

    return pmTextPages[cp]
}

// upperBytes applies the same in-place SBCS translation to PM and DOS data.
func upperBytes(data []byte, table *pmBytePage) {
    for i, b := range data {
        data[i] = table.upper[b]
    }
}

// winUpper translates a terminated string in place and returns its byte
// length excluding the terminator. Validate all pages before changing any.
func (m *Machine) winUpper(p params) int {
    table := m.upperPage(p[1])

    if table == nil {
        return m.pmFailure(pmerrInvCodepage)
    }

    address := p[3]
    raw, terminated, ok := m.unicodeUnits(address, maxPMTextBytes, singleUnit)

    if !ok || !terminated {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    text := raw[:len(raw) - singleUnit]

    if len(text) != 0 {
        if !m.guestBuffer(address, len(text), writeAccess) {
            return m.pmFailure(pmerrInvalidStringParm)
        }

        upperBytes(text, table)
        m.write(address, text)
    }

    return len(text)
}

// winUpperChar translates one guest byte without accepting a truncated
// multibyte character. A missing table sets PMERR_INV_CODEPAGE.
func (m *Machine) winUpperChar(p params) int {
    table := m.upperPage(p[1])

    if table == nil {
        return m.pmFailure(pmerrInvCodepage)
    }

    if p[3] &^ byteMask != 0 {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    return int(table.upper[p[3]])
}
