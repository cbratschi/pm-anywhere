package main

import (
    "encoding/base64"
    "encoding/binary"
    "syscall/js"

    pm "pmanywhere/runtime"
)

// readMixer imports a fixed-size control snapshot from this desktop.
// Live desktop processes share a heap but apply the levels independently.
func readMixer() {
    if guest == nil || !guest.UsesMixer() {
        return
    }

    store := js.Global().Get("pmMixer")

    if store.Type() != js.TypeObject {
        return
    }

    var levels pm.MixerLevels

    value := store.Get("levels")

    if value.Type() != js.TypeString {
        return
    }

    text := value.String()

    if len(text) != base64.StdEncoding.EncodedLen(len(levels)) {
        return
    }

    data, err := base64.StdEncoding.DecodeString(text)

    if err == nil && len(data) == len(levels) {
        copy(levels[:], data)

        guest.SetMixerLevels(levels)
    }
}

// writeMixer makes guest slider changes available to other applications in
// this desktop. A string can cross realms without sharing a typed array.
func writeMixer() {
    if guest == nil {
        return
    }

    if levels, changed := guest.TakeMixerChange(); changed {
        store := js.Global().Get("pmMixer")

        if store.Type() == js.TypeObject {
            store.Set("levels", base64.StdEncoding.EncodeToString(levels[:]))
        }
    }
}

// audioPackets copies signed interleaved PCM before the Wasm heap can grow.
// The receiver decodes the byte order explicitly, including in other frames.
func audioPackets() []any {
    const sampleBytes = 2 // Signed 16-bit little-endian PCM.

    var packets []any

    for _, packet := range guest.TakeAudio() {
        data := make([]byte, len(packet.Samples) * sampleBytes)

        for i, sample := range packet.Samples {
            binary.LittleEndian.PutUint16(data[i * sampleBytes:], uint16(sample))
        }

        packets = append(packets, map[string]any{
            "music":    packet.Music,
            "reset":    packet.Reset,
            "rate":     packet.Rate,
            "channels": packet.Channels,
            "pcm":      browserBytes(data),
        })
    }

    return packets
}
