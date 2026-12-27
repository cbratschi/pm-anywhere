package pm

import (
    "strings"
    "unicode/utf16"

    "golang.org/x/text/collate"
    "golang.org/x/text/language"
)

// guestLocale describes a virtual locale. Its collator is created only when
// an application actually requests a comparison or sort key.
type guestLocale struct {
    name      string
    country   int
    german    bool
    decimal   string
    thousands string
    currency  string
    symbol    string
    collator  *collate.Collator
}

// countryLocales maps supported OS/2 country codes to locale identifiers.
var countryLocales = map[int]string{
    0:  "en_US",
    1:  "en_US",
    41: "de_CH",
    43: "de_AT",
    44: "en_GB",
    49: "de_DE",
}

// makeGuestLocale recognizes OS/2 locale names with an optional codeset
// suffix. A missing name selects the virtual machine's US English default.
func makeGuestLocale(name string) *guestLocale {
    name, _, _ = strings.Cut(name, ".")
    name = strings.ReplaceAll(name, "-", "_")

    switch strings.ToLower(name) {
        case "", "c", "posix", "en":
            name = "en_US"

        case "de":
            name = "de_DE"
    }

    loc := &guestLocale{
        decimal:   ".",
        thousands: ",",
        currency:  "USD",
        symbol:    "$",
    }

    for country, code := range countryLocales {
        if country != 0 && strings.EqualFold(name, code) {
            loc.name = code
            loc.country = country

            break
        }
    }

    switch loc.country {
        case 0:
            return nil

        case 44:
            loc.currency, loc.symbol = "GBP", "£"

        case 41:
            loc.german = true
            loc.currency, loc.symbol = "CHF", "CHF"
            loc.thousands = "'"

        case 43, 49:
            loc.german = true
            loc.currency, loc.symbol = "EUR", "€"
            loc.decimal, loc.thousands = ",", "."
    }

    return loc
}

// createLocale accepts narrow or UCS-2 OS/2 names and country tokens.
// A handle remains valid until the guest calls UniFreeLocaleObject.
func (m *Machine) createLocale(p params) int {
    if p[2] == 0 {
        return ulsInvalid
    }

    name := ""

    if p[1] != 0 {
        switch p[0] {
            case 1:
                name = countryLocales[m.word(p[1])]

                if name == "" {
                    return ulsNoMatch
                }

            case 2:
                name = m.text(p[1])

            case 3:
                name = string(utf16.Decode(m.wideString(p[1], 128)))

            default:
                return ulsInvalid
        }
    }

    locale := makeGuestLocale(name)

    if locale == nil {
        return ulsNoMatch
    }

    if len(m.nls.locales) >= 128 {
        return ulsNoMemory
    }

    if m.nls.locales == nil {
        m.nls.locales = make(map[int]*guestLocale)
    }

    handle := m.next()
    m.nls.locales[handle] = locale

    m.words(p[2], handle)

    return 0
}

// localeAPI dispatches locale creation, country mapping, collation and
// result ownership. A null locale selects the machine's default.
func (m *Machine) localeAPI(api string, p params) int {
    switch api {
        case "UniMapCtryToLocale":
            name := countryLocales[p[0]]

            if name == "" {
                return ulsNoMatch
            }

            data := wideBytes(name)

            if p[2] < len(data) / 2 {
                return ulsBufferFull
            }

            m.write(p[1], data)

            return 0

        case "UniCreateLocaleObject":
            return m.createLocale(p)

        case "UniFreeLocaleObject":
            if m.nls.locales[p[0]] == nil {
                return ulsBadHandle
            }

            delete(m.nls.locales, p[0])

            return 0

        case "UniFreeLocaleInfo", "UniFreeMem":
            info, present := m.nls.blocks[p[0]]

            if !present || info != (api == "UniFreeLocaleInfo") {
                return ulsInvalid
            }

            return m.memoryAPI("DosFreeMem", p[0], 0, 0)
    }

    locale := m.nls.locales[p[0]]

    if p[0] == 0 {
        if m.nls.fallback == nil {
            m.nls.fallback = makeGuestLocale("")
        }

        locale = m.nls.fallback
    }

    if locale == nil {
        return ulsBadHandle
    }

    switch api {
        case "UniQueryLocaleItem":
            value, found := locale.item(p[1])

            if !found {
                return ulsInvalid
            }

            return m.localeBuffer(p[2], wideBytes(value), false)

        case "UniQueryLocaleInfo":
            return m.localeBuffer(p[1], locale.conventions(), true)

        default:
            return m.collation(locale, api, p)
    }
}

// uniMapCtryToLocale writes a terminated locale name for the given country code.
func (m *Machine) uniMapCtryToLocale(p params) int {
    name := countryLocales[p[0]]

    if name == "" {
        return ulsNoMatch
    }

    data := wideBytes(name)

    if p[2] < len(data) / wordBytes {
        return ulsBufferFull
    }

    m.write(p[1], data)

    return rcOK
}

// uniCreateLocaleObject creates an isolated locale from the selected guest
// representation.
func (m *Machine) uniCreateLocaleObject(p params) int {
    return m.createLocale(p)
}

// uniFreeLocaleObject releases one locale handle and rejects unknown objects.
func (m *Machine) uniFreeLocaleObject(p params) int {
    if m.nls.locales[p[0]] == nil {
        return ulsBadHandle
    }

    delete(m.nls.locales, p[0])

    return rcOK
}

// uniFreeLocaleInfo releases only a packed UniLconv previously returned by the guest
// locale service.
func (m *Machine) uniFreeLocaleInfo(p params) int {
    return m.freeLocaleBuffer(p[0], true)
}

// uniFreeMem releases an allocated locale string and rejects convention records.
func (m *Machine) uniFreeMem(p params) int {
    return m.freeLocaleBuffer(p[0], false)
}

// freeLocaleBuffer checks the kind of a locale allocation before freeing its pages.
func (m *Machine) freeLocaleBuffer(address int, conventions bool) int {
    info, present := m.nls.blocks[address]

    if !present || info != conventions {
        return ulsInvalid
    }

    return m.freePages(address)
}

// localeFor returns an explicit locale or the guest default for a null locale handle.
func (m *Machine) localeFor(handle int) *guestLocale {
    if handle != nullHandle {
        return m.nls.locales[handle]
    }

    if m.nls.fallback == nil {
        m.nls.fallback = makeGuestLocale("")
    }

    return m.nls.fallback
}

// uniQueryLocaleItem returns a single locale string in a guest-owned allocation.
func (m *Machine) uniQueryLocaleItem(p params) int {
    locale := m.localeFor(p[0])

    if locale == nil {
        return ulsBadHandle
    }

    value, found := locale.item(p[1])

    if !found {
        return ulsInvalid
    }

    return m.localeBuffer(p[2], wideBytes(value), false)
}

// uniQueryLocaleInfo packs numeric and monetary conventions into a guest UniLconv.
func (m *Machine) uniQueryLocaleInfo(p params) int {
    locale := m.localeFor(p[0])

    if locale == nil {
        return ulsBadHandle
    }

    return m.localeBuffer(p[1], locale.conventions(), true)
}

// localeBuffer transfers a variable-length result to the caller. A UniLconv
// uses guest pointers into the same allocation as its header.
func (m *Machine) localeBuffer(out int, data []byte, info bool) int {
    if out == 0 {
        return ulsInvalid
    }

    address := m.allocatePMBlock(len(data))

    if address == 0 {
        return ulsNoMemory
    }

    if info {
        for _, offset := range []int{0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 60, 64, 68, 72} {
            le.PutUint32(data[offset:], le.Uint32(data[offset:]) + uint32(address))
        }
    }

    if m.nls.blocks == nil {
        m.nls.blocks = make(map[int]bool)
    }

    m.nls.blocks[address] = info

    m.write(address, data)
    m.words(out, address)

    return 0
}

// conventions packs the OS/2 UniLconv with ten short numeric fields and
// fourteen strings. String offsets are relocated when copied to the guest.
func (loc *guestLocale) conventions() []byte {
    data := make([]byte, 76)
    fields := []string{
        loc.decimal, loc.thousands, "\x03", loc.currency + " ", loc.symbol,
        loc.decimal, loc.thousands, "\x03", "", "-", "DB", "CR", "(", ")",
    }

    for i, field := range fields {
        offset := 4 * i

        if i >= 10 {
            offset += 20
        }

        le.PutUint32(data[offset:], uint32(len(data)))

        data = append(data, wideBytes(field)...)
    }

    data[40], data[42] = 2, 2
    data[52], data[54] = 1, 1

    if loc.german && loc.country != 41 {
        data[46], data[50] = 1, 1
    } else {
        data[44], data[48] = 1, 1
    }

    return data
}

// collation encodes each collation byte as a nonzero UCS-2 unit. Embedded
// zero weights then compare correctly using UniStrncmp on transformed keys.
func (m *Machine) collation(loc *guestLocale, api string, p params) int {
    if loc.collator == nil {
        tag := language.English

        if loc.german {
            tag = language.German
        }

        loc.collator = collate.New(tag)
    }

    source := string(utf16.Decode(m.wideString(p[2], 65536)))

    if api == "UniStrcoll" {
        left := string(utf16.Decode(m.wideString(p[1], 65536)))

        return loc.collator.CompareString(left, source)
    }

    var buffer collate.Buffer

    key := loc.collator.KeyFromString(&buffer, source)

    if p[3] > 0 && p[1] != 0 {
        length := min(len(key), p[3] - 1)
        data := make([]byte, (length + 1) * 2)

        for i, value := range key[:length] {
            le.PutUint16(data[2 * i:], uint16(value) + 1)
        }

        m.write(p[1], data)
    }

    return len(key)
}

// item returns the locale strings requested through the OS/2 LOCI constants.
// Day numbering begins on Sunday in both languages.
func (loc *guestLocale) item(id int) (string, bool) {
    if id >= 6 && id <= 43 {
        days := "Sunday Monday Tuesday Wednesday Thursday Friday Saturday"
        months := "January February March April May June July August September October November December"

        if loc.german {
            days = "Sonntag Montag Dienstag Mittwoch Donnerstag Freitag Samstag"
            months = "Januar Februar März April Mai Juni Juli August September Oktober November Dezember"
        }

        if id < 20 {
            day := strings.Fields(days)[(id - 6) % 7]

            if id < 13 {
                if loc.german {
                    return day[:2], true
                }

                return day[:3], true
            }

            return day, true
        }

        month := strings.Fields(months)[(id - 20) % 12]

        if id < 32 {
            return string([]rune(month)[:3]), true
        }

        return month, true
    }

    switch id {
        case 44, 66:
            return loc.decimal, true

        case 45, 67:
            return loc.thousands, true

        case 48:
            return loc.symbol, true

        case 49:
            return "IBM-850", true

        case 64:
            return ":", true

        case 68, 69:
            return "3", true

        case 87:
            return loc.currency, true

        case 92:
            return "", true

        case 93:
            return "-", true

        case 94:
            return "(", true

        case 95:
            return ")", true

        case 100:
            return loc.name, true

        case 101:
            return loc.name[:2], true

        case 102:
            return loc.name[3:], true
    }

    localized := map[int][2]string{
        1:   {"%a %b %d %H:%M:%S %Y", "%a %d %b %Y %H:%M:%S"},
        2:   {"%m/%d/%Y", "%d.%m.%Y"},
        3:   {"%I:%M:%S %p", "%H:%M:%S"},
        4:   {"AM", ""},
        5:   {"PM", ""},
        46:  {"yes", "ja"},
        47:  {"no", "nein"},
        63:  {"/", "."},
        65:  {",", ";"},
        88:  {"ENU", "DEU"},
        103: {"English", "German"},
        104: {"English", "Deutsch"},
    }
    values, ok := localized[id]

    if loc.german {
        return values[1], ok
    }

    return values[0], ok
}
