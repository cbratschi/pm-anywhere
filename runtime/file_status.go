package pm

import "time"

// fileMetadata holds the three OS/2 FDATE/FTIME pairs and the DOS attributes
// of one entry. In each guest ULONG the low word is FDATE and the high word
// is FTIME. Values are local wall times, without a time zone.
type fileMetadata struct {
    created    int
    accessed   int
    written    int
    attributes int
}

// fileReadOnly and the other FILE_* attributes are shared by DosOpen,
// DosFindFirst and FILESTATUS3.
// FILE_IGNORE applies to the attribute field alone on a status update.
const (
    fileReadOnly  = 0x0001
    fileHidden    = 0x0002
    fileSystem    = 0x0004
    fileDirectory = 0x0010
    fileArchived  = 0x0020
    fileIgnore    = 0x10000
    fileMutable   = fileReadOnly | fileHidden | fileSystem | fileArchived
    mustHaveShift = byteBits // MUST_HAVE_* repeats the required bits in the high byte.
)

// filStandard and filStandardL select FILESTATUS3 records with three packed
// timestamps, two sizes and an attribute ULONG. FILESTATUS4 adds cbList.
const (
    filStandard       = 1
    filQueryFullName  = 5
    filStandardL      = 11
    filQueryEASizeL   = 12
    statusCreated     = 0 // fdateCreation and ftimeCreation.
    statusAccessed    = statusCreated + dwordBytes
    statusWritten     = statusAccessed + dwordBytes
    statusSize        = statusWritten + dwordBytes
    statusAllocated   = statusSize + dwordBytes
    statusAttributes  = statusAllocated + dwordBytes
    statusAttributesL = statusAttributes + 2 * dwordBytes // High halves of both byte counts.
    statusBytes       = statusAttributes + dwordBytes
    statusBytesL      = statusAttributesL + dwordBytes
    findStatus        = dwordBytes // oNextEntryOffset precedes FILEFINDBUF timestamps.
)

// fileEpoch starts the seven-bit year range in FDATE. FTIME uses two-second ticks.
// Zero in both words of a pair leaves that timestamp unchanged on write.
const (
    fileEpoch       = 1980
    fileMonthShift  = 5
    fileYearShift   = 9
    fileMinuteShift = 5
    fileHourShift   = 11
    fileTickSeconds = 2
    fileLastYear    = fileEpoch + (wordMask >> fileYearShift)
    fileDayMask     = 1 << fileMonthShift - 1
    fileMonthMask   = 1 << (fileYearShift - fileMonthShift) - 1
    fileTicksMask   = 1 << fileMinuteShift - 1
    fileMinuteMask  = 1 << (fileHourShift - fileMinuteShift) - 1
    unchangedStamp  = 0
)

// fileStamp encodes a wall time, dropping sub-tick precision. Out-of-range
// source dates leave the virtual file's existing time in place.
func fileStamp(t time.Time) int {
    year, month, day := t.Date()

    if year < fileEpoch || year > fileLastYear {
        return unchangedStamp
    }

    date := (year - fileEpoch) << fileYearShift | int(month) << fileMonthShift | day
    clock := t.Hour() << fileHourShift | t.Minute() << fileMinuteShift | t.Second() / fileTickSeconds

    return date | clock << wordBits
}

// validFileStamp rejects impossible civil times, including February 29 in
// non-leap years. UTC avoids changing a local time across a daylight saving gap.
func validFileStamp(stamp int) bool {
    if stamp == unchangedStamp {
        return true
    }

    date := stamp & wordMask
    clock := stamp >> wordBits & wordMask
    year := fileEpoch + (date >> fileYearShift)
    month := time.Month(date >> fileMonthShift & fileMonthMask)
    day := date & fileDayMask
    hour := clock >> fileHourShift
    minute := clock >> fileMinuteShift & fileMinuteMask
    second := (clock & fileTicksMask) * fileTickSeconds

    return fileStamp(time.Date(year, month, day, hour, minute, second, 0, time.UTC)) == stamp
}

// newFileMetadata timestamps a new entry on the private drive. The session
// clock supplies dates for generated boot scripts and files without a source date.
func newFileMetadata(attributes int) fileMetadata {
    now := fileStamp(time.Now())

    return fileMetadata{
        created:    now,
        accessed:   now,
        written:    now,
        attributes: attributes,
    }
}

// SetModified preserves the source modification time of an imported file.
// It cannot create entries or change a mounted snapshot.
func (d *Drive) SetModified(name string, modified time.Time) {
    key := d.resolve(name)
    stamp := fileStamp(modified)

    if _, ok := d.files[key]; !ok || !d.writablePath(key) || stamp == unchangedStamp {
        return
    }

    entry := d.metadata[key]
    entry.written = stamp
    d.metadata[key] = entry
}

// touchFile records successful guest data transfers. A write also marks
// the file for archiving. Read-only snapshot metadata stays immutable.
func (d *Drive) touchFile(key string, write bool) {
    if !d.writablePath(key) {
        return
    }

    entry := d.metadata[key]
    entry.accessed = fileStamp(time.Now())

    if write {
        entry.written = entry.accessed
        entry.attributes |= fileArchived
    }

    d.metadata[key] = entry
}

// matchesAttributes implements the optional and mandatory DosFindFirst
// masks. Read-only and archived files belong in a normal directory search.
func (entry fileMetadata) matchesAttributes(mask int) bool {
    const special = fileHidden | fileSystem | fileDirectory

    required := mask >> mustHaveShift & (fileMutable | fileDirectory)

    return entry.attributes & required == required && entry.attributes & special &^ mask == 0
}

// setFileStatus validates the entire guest record before committing any
// field. DosSetPathInfo and DosSetFileInfo never resize a file this way.
func (m *Machine) setFileStatus(key string, p params) int {
    size := fileStatusSize(p[1])
    address := p[2]

    if p[3] < size || address == nullPointer {
        return rcBufferOverflow
    }

    entry := m.Drive.metadata[key]
    attributes := m.word(address + size - dwordBytes)

    if attributes & fileIgnore == 0 {
        if attributes &^ (fileMutable | fileDirectory) != 0 ||
            attributes & fileDirectory != 0 && !m.Drive.dirs[key] {
            return rcInvalidParameter
        }

        entry.attributes = attributes & fileMutable | entry.attributes & fileDirectory
    }

    for i, target := range []*int{&entry.created, &entry.accessed, &entry.written} {
        stamp := m.word(address + statusCreated + i * dwordBytes)

        if !validFileStamp(stamp) {
            return rcInvalidParameter
        }

        if stamp != unchangedStamp {
            *target = stamp
        }
    }

    m.Drive.metadata[key] = entry

    return rcOK
}

// allocationUnit returns the file allocation granularity in guest bytes.
// A large host volume may need coarser counts in the FSALLOCATE report.
func (d *Drive) allocationUnit() int {
    if d.filesystem == HPFS {
        return sectorBytes
    }

    return diskBlockBytes
}

// allocatedBytes rounds a logical length up to complete data blocks.
// Empty streams need no block. Extended attributes have a separate cbList.
func (d *Drive) allocatedBytes(size int) int {
    unit := d.allocationUnit()

    return (size + unit - 1) / unit * unit
}
