package pm

import "strings"

// countryUS and the other country numbers select OS/2 NLS tables.
// The format flags below are fields in the packed COUNTRYINFO record.
const (
    countryUS = 1
    countryCH = 41
    countryAT = 43
    countryGB = 44
    countryDE = 49

    monthFirst    = 0 // fsDateFmt, month/day/year.
    dayFirst      = 1 // fsDateFmt, day/month/year.
    clock24       = 1 // fsTimeFmt, 24-hour time.
    currencyAfter = 1 // fsCurrencyFmt bit 0, currency follows the amount.
    currencySpace = 2 // fsCurrencyFmt bit 1, space between currency and amount.
)

// regionalLocale selects a supported OS/2 country by region, even when
// the host's display language differs. C and unknown regions retain the
// US fallback. A codeset suffix never changes the OS/2 process code page.
func regionalLocale(identifier string) *guestLocale {
    name, _, _ := strings.Cut(identifier, "@")
    name, _, _ = strings.Cut(name, ".")
    name = strings.ReplaceAll(name, "-", "_")

    if loc := makeGuestLocale(name); loc != nil {
        return loc
    }

    const regionLetters = 2 // ISO 3166-1 alpha-2 region, following the language or script.

    _, suffix, _ := strings.Cut(name, "_")

    for _, part := range strings.Split(suffix, "_") {
        if len(part) < regionLetters {
            break
        }

        if len(part) == regionLetters {
            for _, code := range countryLocales {
                if strings.EqualFold(part, code[len(code) - regionLetters:]) {
                    return makeGuestLocale(code)
                }
            }

            break
        }
    }

    return makeGuestLocale(countryLocales[countryUS])
}

// countryName resolves the system selector once per machine and preserves
// explicitly requested countries, including an explicit United States table.
func (m *Machine) countryName(country int) string {
    if country == defaultPMCountry {
        return m.localeFor(nullHandle).name
    }

    return countryLocales[country]
}

// dateSeparator supplies the OS/2 separator used by both NLS interfaces.
func (loc *guestLocale) dateSeparator() string {
    if loc.german {
        return "."
    }

    return "/"
}

// countryInfoBytes is the packed 32-bit COUNTRYINFO size in OS2BASE.
const countryInfoBytes = 44

// countryInfo packs the guest country record, including reserved space
// before szDataSeparator. Currency falls back to its ISO code if the
// requested single-byte character set cannot represent the symbol.
func (loc *guestLocale) countryInfo(cp int, table *pmBytePage) [countryInfoBytes]byte {
    const (
        currencyBytes  = 5 // szCurrency includes a NUL.
        separatorBytes = 2 // A single character and a NUL per separator.
        reservedWords  = 2 // abReserved1 contains two USHORTs.
        page           = dwordBytes
        order          = page + dwordBytes
        currency       = order + dwordBytes
        thousands      = currency + currencyBytes
        decimal        = thousands + separatorBytes
        date           = decimal + separatorBytes
        clock          = date + separatorBytes
        position       = clock + separatorBytes
        decimals       = position + 1
        timeFormat     = decimals + 1
        list           = timeFormat + 1 + reservedWords * wordBytes
        cents          = 2 // All supported currencies have two fractional digits.
    )

    data := [countryInfoBytes]byte{
        order:     monthFirst,
        thousands: loc.thousands[0],
        decimal:   loc.decimal[0],
        date:      loc.dateSeparator()[0],
        clock:     ':',
        decimals:  cents,
        list:      ',',
    }

    le.PutUint32(data[:], uint32(loc.country))
    le.PutUint32(data[page:], uint32(cp))

    if loc.country != countryUS {
        data[order] = dayFirst
        data[timeFormat] = clock24
    }

    if loc.german {
        data[list] = ';'
        data[position] = currencySpace

        if loc.country != countryCH {
            data[position] |= currencyAfter
        }
    }

    for i, symbol := range []rune(loc.symbol) {
        encoded, ok := table.encode[symbol]

        if !ok {
            copy(data[currency:thousands], loc.currency)

            break
        }

        data[currency + i] = encoded
    }

    return data
}

// dosQueryCtryInfo returns the requested prefix of the OS/2 country record.
// A zero country or code page selects the corresponding process default.
func (m *Machine) dosQueryCtryInfo(p params) int {
    const (
        codeBytes = 2 * dwordBytes // COUNTRYCODE.country and codepage.
        prefix    = 3 * dwordBytes // Required country, code page and date order.
    )

    if p[0] < prefix {
        return rcBufferOverflow
    }

    n := min(p[0], countryInfoBytes)
    country, cp := defaultPMCountry, defaultCodePage

    if p[1] != nullPointer {
        if !m.guestBuffer(p[1], codeBytes, readAccess) {
            return rcInvalidParameter
        }

        country, cp = m.word(p[1]), m.word(p[1] + dwordBytes)
    }

    if cp == defaultCodePage {
        cp = m.processCodePage()
    }

    name, table := m.countryName(country), m.upperPage(cp)

    if name == "" || table == nil {
        return rcNLSNoCtryCode
    }

    if !m.guestBuffer(p[2], n, writeAccess) ||
        !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidParameter
    }

    data := makeGuestLocale(name).countryInfo(cp, table)

    m.write(p[2], data[:n])
    m.words(p[3], n)

    return rcOK
}
