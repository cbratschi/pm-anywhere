package pm

// prfOpenProfile returns a null handle because the sandbox has no persistent INI
// files.
func (m *Machine) prfOpenProfile(_ params) int {
    return nullHandle
}

// prfCloseProfile returns false for the unavailable persistent profile.
func (m *Machine) prfCloseProfile(_ params) int {
    return pmFalse
}

// prfQueryProfileData reports that no private binary profile value is available.
func (m *Machine) prfQueryProfileData(_ params) int {
    return pmFalse
}

// prfQueryProfileSize clears the size and reports that the requested value is absent.
func (m *Machine) prfQueryProfileSize(p params) int {
    m.words(p[3], 0)

    return pmFalse
}

// prfWriteProfileData rejects persistence of binary data across sessions.
func (m *Machine) prfWriteProfileData(_ params) int {
    return pmFalse
}

// prfWriteProfileString rejects persistence of strings across sessions.
func (m *Machine) prfWriteProfileString(_ params) int {
    return pmFalse
}

// prfQueryProfileInt returns the supplied default integer.
func (m *Machine) prfQueryProfileInt(p params) int {
    return p[3]
}

// prfQueryProfileString copies the supplied default string and counts the terminator.
func (m *Machine) prfQueryProfileString(p params) int {
    return m.putText(p[4], m.text(p[3]), p[5]) + 1
}
