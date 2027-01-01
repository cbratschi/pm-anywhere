package pm

import (
    "strings"
    "time"

    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/midi"
)

// waveDevice is the file player's process-private device ID. Sequencer
// elements use the existing MIDI device. MCI_CUE is defined in MCIOS2.H.
const (
    waveDevice = 3
    mciCue     = 17
)

// mediaElement associates one MCI alias with a file on a guest drive.
// MIDI playback uses the existing sequencer. WAVE playback keeps its own
// clock so DART buffer completions cannot terminate the file prematurely.
type mediaElement struct {
    alias        string
    device       int
    wave         waveform
    views        hostfile.Scope // Private mapped media, released when the alias closes.
    cursor       int            // Byte offset of the next complete WAVE frame.
    next, wake   time.Time      // Playback frontier and next scheduler deadline.
    notify, user int            // Pending callback HWND and USHORT user tag.
    ready        []AudioPacket
}

// mciWords splits a bounded command, preserving spaces inside quoted names.
// MCI verbs, aliases and virtual file names are case insensitive.
func mciWords(line string) []string {
    var words []string

    for line = strings.TrimSpace(line); line != ""; line = strings.TrimSpace(line) {
        var word string

        if line[0] == '"' {
            var found bool

            word, line, found = strings.Cut(line[1:], "\"")

            if !found || len(line) != 0 && line[0] != ' ' && line[0] != '\t' {
                return nil
            }
        } else if end := strings.IndexAny(line, " \t"); end >= 0 {
            word, line = line[:end], line[end:]
        } else {
            word, line = line, ""
        }

        if word == "" {
            return nil
        }

        words = append(words, strings.ToLower(word))
    }

    return words
}

// mciSendString executes the file playback subset of MDM.2. The supported
// operations return an empty string on success. Truncated or unsupported
// commands must never turn into a different request on the host.
func (m *Machine) mciSendString(p params) int {
    const (
        maxCommand  = 1024 // Bound command parsing, including quoted guest paths.
        firstOption = 2    // The mandatory verb and device precede the options.
    )

    line := m.stringBytes(p[0], maxCommand)

    if len(line) == maxCommand {
        return mciInvalidBuffer
    }

    words := mciWords(decode(line))

    if len(words) < firstOption {
        return mciMissingParameter
    }

    rc := m.elementCommand(words[0], words[1], words[firstOption:], p[3], p[4] & wordMask)

    if rc == rcOK && p[1] != nullPointer && p[2] & wordMask != 0 {
        m.write(p[1], []byte{stringTerminator})
    }

    return rc
}

// elementCommand validates flags before operating on the aliased device.
// A synchronous play would block the PM event loop and is unsupported.
func (m *Machine) elementCommand(verb, name string, options []string, callback, user int) int {
    alias := name

    var wait, notify bool

    for len(options) > 0 {
        flag := options[0]
        options = options[1:]

        switch {
            case flag == "alias" && verb == "open" && len(options) > 0:
                alias, options = options[0], options[1:]

            case flag == "shareable" && verb == "open", flag == "output" && verb == "cue":
                //the virtual file is read-only and the device is playback-only

            case flag == "wait":
                wait = true

            case flag == "notify":
                notify = true

            default:
                return mciInvalidFlag
        }
    }

    if wait && notify {
        return mciInvalidFlag
    }

    if !notify {
        callback = nullHandle
    }

    e := &m.element

    if verb == "open" {
        if rc := m.openElement(name, alias); rc != rcOK {
            return rc
        }

        m.postMCINotify(callback, user, e.device, mciOpen, mciNotifySuccessful)

        return rcOK
    }

    if e.alias != name {
        return mciInvalidDevice
    }

    device := e.device

    var command int

    switch verb {
        case "cue":
            command = mciCue

        case "play":
            if wait {
                return mciUnsupported
            }

            m.startElement(callback, user)

            return rcOK

        case "stop", "close":
            command = mciStop

            if verb == "close" {
                command = mciClose
            }

            m.stopElement(command)

        default:
            return mciUnsupported
    }

    m.postMCINotify(callback, user, device, command, mciNotifySuccessful)

    return rcOK
}

// openElement opens a PCM WAVE or Standard MIDI File in the virtual file
// system. Never interpret a guest path as a URL or host file name.
func (m *Machine) openElement(name, alias string) int {
    if m.element.alias != "" {
        return mciAlreadyOpen
    }

    path := m.Drive.VolumeFile(name)

    if path == "" {
        return mciInvalidDevice
    }

    var views hostfile.Scope

    defer func() {
        if m.element.alias == "" {
            views.Close()
        }
    }()

    raw, err := m.Drive.fileView(path, &views)

    if err != nil {
        return mciInvalidBuffer
    }

    if len(raw) >= len(midiHeaderTag) && string(raw[:len(midiHeaderTag)]) == midiHeaderTag {
        if m.sequence.player != nil {
            return mciAlreadyOpen
        }

        stream, translated := midi.Translate(raw)

        if !translated {
            return mciInvalidBuffer
        }

        player, valid := midi.New(stream, false)

        if !valid {
            return mciInvalidBuffer
        }

        m.sequence = sequencer{player: player, volume: fullVolumePercent, reset: m.sequence.reset}
        m.element = mediaElement{alias: alias, device: sequenceDevice, views: views}

        return rcOK
    }

    read := readWave

    if hostfile.OnDisk(len(raw)) {
        //the file mapping is already immutable for the lifetime of the alias
        read = waveView
    }

    wave, valid := read(raw)

    if !valid {
        return mciBadType
    }

    m.element = mediaElement{alias: alias, device: waveDevice, wave: wave, views: views}

    return rcOK
}

// startElement schedules a new asynchronous play and supersedes any pending
// completion on the same device. The first packet is available immediately.
func (m *Machine) startElement(callback, user int) {
    now := time.Now()
    e := &m.element

    if e.device == sequenceDevice {
        m.notifySequence(mciNotifySuperseded)

        s := &m.sequence
        s.reset = s.reset || s.playing

        s.player.Rewind()

        s.notify, s.user, s.command = callback, user, mciPlay
        s.playing, s.ending, s.next, s.wake = true, false, now, now
        s.ready = nil

        m.playMusic(now)

        return
    }

    m.finishElement(mciNotifySuperseded)

    m.audio.reset = m.audio.reset || !e.wake.IsZero()
    e.notify, e.user = callback, user
    e.cursor, e.ready = 0, nil
    e.next, e.wake = now, now

    m.playElement(now)
}

// stopElement cancels outstanding audio and releases the alias on close.
// Closing an already completed stream leaves its final host packet intact.
func (m *Machine) stopElement(command int) {
    e := &m.element

    if e.device == sequenceDevice {
        m.sequenceCommand(params{sequenceDevice, command})
    } else {
        m.finishElement(mciNotifyAborted)

        m.audio.reset = m.audio.reset || !e.wake.IsZero()
        e.wake = time.Time{}
        e.ready = nil
    }

    if command == mciClose {
        e.views.Close()

        m.element = mediaElement{}
    }
}

// finishElement consumes a WAVE notification exactly once.
func (m *Machine) finishElement(reason int) {
    e := &m.element

    m.postMCINotify(e.notify, e.user, e.device, mciPlay, reason)

    e.notify = nullHandle
}

// AudioOnly reports a running MCI player hosted by an object window.
// Such programs pump PM messages without creating an on-screen frame.
func (m *Machine) AudioOnly() bool {
    return !m.stopped && m.element.alias != "" && m.parents[m.frameHWND] == nullHandle &&
        m.procs[m.clientHWND] == nullPointer && m.procs[m.frameHWND] == nullPointer
}
