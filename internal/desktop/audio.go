package desktop

import (
    "fmt"
    "time"

    pm "pmanywhere/runtime"
)

// playBackground pumps a PM object window until the program exits or
// creates a frame. It uses the regular host output and mixer without
// opening an empty Tk window. Completion still runs in the guest.
func playBackground(m *pm.Machine) error {
    var mixer nativeMixer
    var output audioOutput

    defer output.close()

    for m.AudioOnly() {
        mixer.sync(m)
        output.play(m.TakeAudio())

        delay := m.WakeDelay()

        if delay <= 0 {
            return fmt.Errorf("background player has no pending audio or PM timer")
        }

        time.Sleep(time.Duration(delay) * time.Millisecond)

        if _, err := m.WakeWorker(); err != nil {
            return err
        }
    }

    return nil
}

// audioQueueLimit bounds native playback backlog to the maximum number
// of buffers accepted in a single virtual DART submission.
const audioQueueLimit = 32

// pcmSink accepts complete signed 16-bit PCM frames without waiting for
// playback. A false result requests a fresh device. close discards pending
// samples and releases the host device.
type pcmSink interface {
    write([]int16) bool
    close()
}

// audioTrack remembers the format and limits reconnect attempts while
// the host has no usable playback device.
type audioTrack struct {
    sink           pcmSink
    rate, channels int
    nextOpen       time.Time
}

// audioOutput keeps effects and music on independent host timelines.
// All documents in a native session use the same pair of streams.
type audioOutput struct {
    mixer          nativeMixer
    effects, music audioTrack
}

// play delivers independent packets and resets to the current devices.
// The host mixer combines simultaneous tracks at the system volume.
func (out *audioOutput) play(packets []pm.AudioPacket) {
    for _, packet := range packets {
        track := &out.effects

        if packet.Music {
            track = &out.music
        }

        if packet.Reset {
            track.close()

            continue
        }

        if len(packet.Samples) == 0 {
            continue
        }

        track.submit(packet, time.Now(), openPCM)
    }
}

// submit reopens a failed stream on the next available packet, retrying
// the current packet once if a previously healthy stream disconnected.
func (track *audioTrack) submit(packet pm.AudioPacket, now time.Time, open func(int, int) pcmSink) {
    const retry = time.Second / 2 // Bound repeated device probes during route changes.

    if track.rate != packet.Rate || track.channels != packet.Channels {
        track.close()

        track.rate, track.channels = packet.Rate, packet.Channels
    }

    if track.sink != nil {
        if track.sink.write(packet.Samples) {
            return
        }

        track.sink.close()

        track.sink = nil
    }

    if now.Before(track.nextOpen) {
        return
    }

    track.nextOpen = now.Add(retry)
    track.sink = open(track.rate, track.channels)

    if track.sink != nil && !track.sink.write(packet.Samples) {
        track.sink.close()

        track.sink = nil
    }
}

// close releases one stream, including a failed open, before reuse.
func (track *audioTrack) close() {
    if track.sink != nil {
        track.sink.close()
    }

    *track = audioTrack{}
}

// close stops both sound devices when the owning guest exits.
func (out *audioOutput) close() {
    out.effects.close()
    out.music.close()
}
