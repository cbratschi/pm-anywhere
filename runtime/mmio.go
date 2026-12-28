package pm

import (
    "encoding/binary"

    "pmanywhere/internal/midi"
)

// MMIO uses its own errors and return convention for byte counts.
const (
    mmioError           = -1         // MMIO_ERROR
    mmioBadHandle       = 6504       // MMIOERR_INVALID_HANDLE
    mmioBadParameter    = 6505       // MMIOERR_INVALID_PARAMETER
    mmioBadLength       = 6510       // MMIOERR_INVALID_BUFFER_LENGTH
    mmioReadOnly        = 0x0004     // MMIO_READ
    mmioMEM             = 0x204d454d // FOURCC_MEM, memory storage system.
    mmioMIDI            = 0x4944494d // Standard MIDI file IOProc.
    mmioTranslateData   = 0x0001
    mmioTranslateHeader = 0x0002
    maxMediaStreams     = 16 // Limit outstanding guest MMIO associations.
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

// mediaStream retains a snapshot of the guest's MEM element until mmioClose.
// The position counts bytes in the requested data representation.
type mediaStream struct {
    header    [midiFileHeader]byte
    data      []byte
    position  int
    translate int
}

// mmioOpen opens a read-only MIDI stream on a virtual memory buffer.
// No filename, plug-in address or codec from the guest is opened on the host.
func (m *Machine) mmioOpen(p params) int {
    const (
        ioProc          = dwordBytes                   // MMIOINFO.fccIOProc
        lengthOffset    = 4 * dwordBytes               // cchBuffer
        dataOffset      = lengthOffset + dwordBytes    // pchBuffer
        translateOffset = 16 * dwordBytes              // ulTranslate
        childOffset     = translateOffset + dwordBytes // fccChildIOProc
    )

    info := p[1]

    if info == nullPointer || p[2] & mmioReadOnly == 0 || len(m.streams) >= maxMediaStreams ||
        m.word(info + ioProc) != mmioMIDI || m.word(info + childOffset) != mmioMEM {
        return nullHandle
    }

    length := m.word(info + lengthOffset)
    at := m.word(info + dataOffset)

    if length < midiFileHeader || length > maxFile ||
        at == nullPointer || at > virtualAddressLimit - length {
        return nullHandle
    }

    lengthBudget := maxFile

    for _, stream := range m.streams {
        lengthBudget -= len(stream.data)

        if length > lengthBudget {
            return nullHandle
        }
    }

    raw := m.read(at, length)

    if string(raw[:len(midiHeaderTag)]) != midiHeaderTag ||
        binary.BigEndian.Uint32(raw[len(midiHeaderTag):]) != midiHeaderBody {
        return nullHandle
    }

    stream := &mediaStream{data: raw, translate: m.word(info + translateOffset)}

    copy(stream.header[:], raw)

    if stream.translate & mmioTranslateData != 0 {
        timed, ok := midi.Translate(raw)

        if !ok || len(timed) > lengthBudget {
            return nullHandle
        }

        stream.data = timed
    }

    if m.streams == nil {
        m.streams = make(map[int]*mediaStream)
    }

    id := m.next()
    m.streams[id] = stream

    return id
}

// mmioGetHeader reports the packed MMMIDIHEADER in native guest byte order.
// Reading the header does not consume any bytes of the translated stream.
func (m *Machine) mmioGetHeader(p params) int {
    stream := m.streams[p[0]]

    if stream == nil {
        return mmioBadHandle
    }

    if p[1] == nullPointer || p[3] == nullPointer {
        return mmioBadParameter
    }

    data := stream.header[:]

    if stream.translate & mmioTranslateHeader != 0 {
        header := make([]byte, midiTranslatedHeader)

        le.PutUint32(header, uint32(midiTranslatedHeader))
        le.PutUint32(header[dwordBytes:], midiUnknownContent)
        le.PutUint32(header[midiTypeOffset:], midiMediaType)
        copy(header[midiHeaderOffset:], midiHeaderTag)
        le.PutUint32(header[midiHeaderOffset + len(midiHeaderTag):], midiHeaderBody)

        for field := midiChunkPrefix; field < midiFileHeader; field += wordBytes {
            le.PutUint16(header[midiHeaderOffset + field:], binary.BigEndian.Uint16(data[field:]))
        }

        data = header
    }

    if p[2] < len(data) {
        return mmioBadLength
    }

    m.write(p[1], data)
    m.words(p[3], len(data))

    return rcOK
}

// mmioRead transfers a bounded number of bytes and reports zero at EOF.
func (m *Machine) mmioRead(p params) int {
    stream := m.streams[p[0]]

    if stream == nil || p[1] == nullPointer || int32(p[2]) < 0 {
        return mmioError
    }

    data := stream.data

    length := min(len(data) - stream.position, p[2])

    m.write(p[1], data[stream.position:stream.position + length])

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
