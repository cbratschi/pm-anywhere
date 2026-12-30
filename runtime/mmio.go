package pm

import (
    "bytes"
    "encoding/binary"

    "pmanywhere/internal/midi"
)

// MMIO uses its own errors and return convention for byte counts.
const (
    mmioError           = -1         // MMIO_ERROR
    mmioBadHandle       = 6504       // MMIOERR_INVALID_HANDLE
    mmioBadParameter    = 6505       // MMIOERR_INVALID_PARAMETER
    mmioBadLength       = 6510       // MMIOERR_INVALID_BUFFER_LENGTH
    mmioDefaultAccess   = 0          // No access flag defaults to MMIO_READ.
    mmioReadOnly        = 0x0004     // MMIO_READ
    mmioWriteOnly       = 0x0008     // MMIO_WRITE
    mmioReadWrite       = 0x0010     // MMIO_READWRITE
    mmioCreate          = 0x0001     // MMIO_CREATE replaces the existing file.
    mmioDelete          = 0x0800     // MMIO_DELETE removes an element instead of opening it.
    mmioAppend          = 0x20000    // MMIO_APPEND would start at EOF.
    mmioReserved        = 0          // Both trailing header arguments must be zero.
    mmioNoChild         = 0          // A direct storage system has no child IOProc.
    mmioNoTranslation   = 0          // MMIO_NOTRANSLATE
    mmioMEM             = 0x204d454d // FOURCC_MEM, memory storage system.
    mmioMIDI            = 0x4944494d // Standard MIDI file IOProc.
    mmioTranslateData   = 0x0001
    mmioTranslateHeader = 0x0002
    maxMediaStreams     = 16 // Limit outstanding guest MMIO associations.
)

// MMIOINFO stores flat guest pointers and 32-bit scalar fields. The first
// two storage-specific words describe growth and initial EOF for FOURCC_MEM.
const (
    mmioFormatOffset    = dwordBytes                       // fccIOProc
    mmioCallbackOffset  = mmioFormatOffset + dwordBytes    // pIOProc
    mmioCapacityOffset  = 4 * dwordBytes                   // cchBuffer
    mmioBufferOffset    = mmioCapacityOffset + dwordBytes  // pchBuffer
    mmioGrowthOffset    = 11 * dwordBytes                  // adwInfo[0]
    mmioEOFOffset       = mmioGrowthOffset + dwordBytes    // adwInfo[1]
    mmioTranslateOffset = 16 * dwordBytes                  // ulTranslate
    mmioChildOffset     = mmioTranslateOffset + dwordBytes // fccChildIOProc
    mmioOpenBytes       = mmioChildOffset + dwordBytes     // Through the last field accessed.
)

// MIDIHEADER is packed on a byte boundary in the OS/2 multimedia toolkit.
// A Standard MIDI File stores its header in network byte order.
const (
    midiHeaderTag        = "MThd"
    midiHeaderBody       = 3 * wordBytes // Format, track count and division.
    midiChunkPrefix      = len(midiHeaderTag) + dwordBytes
    midiFileHeader       = midiChunkPrefix + midiHeaderBody
    midiTypeOffset       = 2 * dwordBytes                                 // MMMIDIHEADER.ulMediaType follows length and content.
    midiHeaderOffset     = midiTypeOffset + dwordBytes                    // Length, content type and media type.
    midiTranslatedHeader = midiHeaderOffset + midiFileHeader + dwordBytes // Last field is a null guest pointer.
    midiMediaType        = 0x0004                                         // MMIO_MEDIATYPE_MIDI
    midiUnknownContent   = 0                                              // MMIO_MIDI_UNKNOWN
)

// mediaStream holds either a read-only MIDI snapshot or a fixed guest MEM
// buffer. The position and logical EOF count bytes in the exposed format.
type mediaStream struct {
    header   []byte // Nil when the caller opened a storage system directly.
    data     []byte
    position int
    memory   int // Guest address for a direct MEM file, otherwise null.
    end      int // Logical EOF, never past the backing buffer.
    access   int // Allowed readAccess and writeAccess directions.
}

// mmioOpen associates a fixed guest memory file or a MIDI view of one.
// No filename, plug-in address or codec from the guest is opened on the host.
func (m *Machine) mmioOpen(p params) int {
    info, flags := p[1], p[2]

    if len(m.streams) >= maxMediaStreams || !m.guestBuffer(info, mmioOpenBytes, readAccess) ||
        m.word(info + mmioCallbackOffset) != nullPointer {
        return nullHandle
    }

    length := m.word(info + mmioCapacityOffset)
    at := m.word(info + mmioBufferOffset)
    lengthBudget := maxFile

    for _, stream := range m.streams {
        lengthBudget -= stream.end
    }

    if length <= 0 || length > lengthBudget {
        return nullHandle
    }

    var stream *mediaStream

    switch m.word(info + mmioFormatOffset) {
        case mmioMEM:
            if p[0] != nullPointer || m.word(info + mmioChildOffset) != mmioNoChild ||
                m.word(info + mmioTranslateOffset) != mmioNoTranslation {
                return nullHandle
            }

            stream = m.openMemoryFile(info, flags, at, length)

        case mmioMIDI:
            const changeFile = mmioWriteOnly | mmioReadWrite | mmioCreate | mmioDelete | mmioAppend

            translate := m.word(info + mmioTranslateOffset)

            if flags & changeFile != 0 || m.word(info + mmioChildOffset) != mmioMEM ||
                translate &^ (mmioTranslateHeader | mmioTranslateData) != 0 {
                return nullHandle
            }

            stream = m.openMIDIFile(at, length, translate, lengthBudget)
    }

    if stream == nil {
        return nullHandle
    }

    if m.streams == nil {
        m.streams = make(map[int]*mediaStream)
    }

    id := m.next()
    m.streams[id] = stream

    return id
}

// openMemoryFile accepts existing caller-owned buffers only. No expansion
// is possible and a zero adwInfo[1] means the whole buffer contains data.
func (m *Machine) openMemoryFile(info, flags, at, length int) *mediaStream {
    const (
        noGrowth   = 0 // A caller-supplied buffer cannot be reallocated by MMIO.
        fullBuffer = 0 // Default EOF for an existing file without MMIO_CREATE.
    )

    var access int

    switch flags {
        case mmioDefaultAccess, mmioReadOnly:
            access = readAccess

        case mmioWriteOnly:
            access = writeAccess

        case mmioReadWrite:
            access = dataPermissions

        default:
            return nil
    }

    end := m.word(info + mmioEOFOffset)

    if end == fullBuffer {
        end = length
    }

    if end > length || m.word(info + mmioGrowthOffset) != noGrowth ||
        !m.guestBuffer(at, length, access) {
        return nil
    }

    return &mediaStream{memory: at, end: end, access: access}
}

// openMIDIFile validates a Standard MIDI File header before translating the
// optional timed event stream within the remaining process byte budget.
func (m *Machine) openMIDIFile(at, length, translate, budget int) *mediaStream {
    if length < midiFileHeader || !m.guestBuffer(at, length, readAccess) {
        return nil
    }

    raw := m.read(at, length)

    if string(raw[:len(midiHeaderTag)]) != midiHeaderTag ||
        binary.BigEndian.Uint32(raw[len(midiHeaderTag):]) != midiHeaderBody {
        return nil
    }

    data := raw

    if translate & mmioTranslateData != 0 {
        timed, ok := midi.Translate(raw)

        if !ok || len(timed) > budget {
            return nil
        }

        data = timed
    }

    return &mediaStream{
        header: midiStreamHeader(raw, translate),
        data:   data,
        end:    len(data),
        access: readAccess,
    }
}

// midiStreamHeader builds a native file header or a packed guest-order
// MMMIDIHEADER. Keep a separate byte array so a translated stream can
// release its source and a native transfer only passes byte storage to C.
func midiStreamHeader(raw []byte, translate int) []byte {
    if translate & mmioTranslateHeader == 0 {
        return bytes.Clone(raw[:midiFileHeader])
    }

    header := make([]byte, midiTranslatedHeader)

    le.PutUint32(header, uint32(midiTranslatedHeader))
    le.PutUint32(header[dwordBytes:], midiUnknownContent)
    le.PutUint32(header[midiTypeOffset:], midiMediaType)
    copy(header[midiHeaderOffset:], midiHeaderTag)
    le.PutUint32(header[midiHeaderOffset + len(midiHeaderTag):], midiHeaderBody)

    for field := midiChunkPrefix; field < midiFileHeader; field += wordBytes {
        le.PutUint16(header[midiHeaderOffset + field:], binary.BigEndian.Uint16(raw[field:]))
    }

    return header
}

// mmioQueryHeaderLength writes a LONG byte count for the selected header
// representation without consuming input or changing output on failure.
func (m *Machine) mmioQueryHeaderLength(p params) int {
    stream := m.streams[p[0]]

    if stream == nil {
        return mmioBadHandle
    }

    if p[2] != mmioReserved || p[3] != mmioReserved || !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return mmioBadParameter
    }

    if stream.header == nil {
        return mmioError
    }

    m.words(p[1], len(stream.header))

    return rcOK
}

// mmioGetHeader copies the native or translated header and its byte count.
// Reading the header does not consume any bytes of the translated stream.
func (m *Machine) mmioGetHeader(p params) int {
    stream := m.streams[p[0]]

    if stream == nil {
        return mmioBadHandle
    }

    if p[1] == nullPointer || p[3] == nullPointer || p[4] != mmioReserved || p[5] != mmioReserved {
        return mmioBadParameter
    }

    if stream.header == nil {
        return mmioError
    }

    size := len(stream.header)

    if int(int32(p[2])) < size {
        return mmioBadLength
    }

    if !m.guestBuffer(p[1], size, writeAccess) || !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return mmioBadParameter
    }

    m.write(p[1], stream.header)
    m.words(p[3], size)

    return rcOK
}

// mmioRead transfers a bounded number of bytes and reports zero at EOF.
func (m *Machine) mmioRead(p params) int {
    return m.transferMedia(p, readAccess)
}

// mmioWrite overwrites an existing caller-owned MEM file up to its EOF.
// It returns the actual byte count or MMIO_ERROR without partial failures.
func (m *Machine) mmioWrite(p params) int {
    return m.transferMedia(p, writeAccess)
}

// transferMedia shares one cursor between reads and writes. Check current
// permissions before either transfer and stage overlapping guest buffers.
func (m *Machine) transferMedia(p params, access int) int {
    stream := m.streams[p[0]]
    buffer, requested := p[1], int(int32(p[2])) // cBytes is a signed LONG.

    if stream == nil || stream.access & access == 0 || buffer == nullPointer ||
        requested < 0 || stream.position > stream.end {
        return mmioError
    }

    length := min(stream.end - stream.position, requested)

    if length == 0 {
        return length
    }

    if stream.memory != nullPointer {
        source, target := stream.memory + stream.position, buffer

        if access == writeAccess {
            source, target = target, source
        }

        if !m.guestBuffer(source, length, readAccess) || !m.guestBuffer(target, length, writeAccess) {
            return mmioError
        }

        m.write(target, m.read(source, length))
    } else {
        if !m.guestBuffer(buffer, length, writeAccess) {
            return mmioError
        }

        m.write(buffer, stream.data[stream.position:stream.position + length])
    }

    stream.position += length

    return length
}

// mmioClose releases the private association without freeing guest data.
func (m *Machine) mmioClose(p params) int {
    if m.streams[p[0]] == nil {
        return mmioBadHandle
    }

    delete(m.streams, p[0])

    return rcOK
}
