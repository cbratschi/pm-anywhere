//go:build darwin && cgo

package desktop

/*
#cgo LDFLAGS: -framework AudioToolbox
#include <AudioToolbox/AudioToolbox.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>

// The producer owns allocation and disposal. Core Audio only releases
// the slot after playing its last sample, even during a synchronous stop.
typedef struct {
    AudioQueueBufferRef buffer;
    atomic_bool queued;
} PMBuffer;

typedef struct {
    AudioQueueRef queue;
    bool started;
    UInt32 limit;
    PMBuffer slots[];
} PMOutput;

static void pmPlayed(void *data, AudioQueueRef queue, AudioQueueBufferRef buffer) {
    PMBuffer *slot = buffer->mUserData;
    atomic_store(&slot->queued, false);
}

static PMOutput *pmOpenOutput(int rate, int channels, UInt32 limit) {
    const UInt32 sampleBits = 16;
    const UInt32 framesPerPacket = 1; // Uncompressed, fixed-size PCM.
    const UInt32 queueFlags = 0; // No Audio Queue playback options.
    const UInt32 bytes = channels * sizeof(int16_t);
    AudioStreamBasicDescription format = {
        .mSampleRate = rate,
        .mFormatID = kAudioFormatLinearPCM,
        .mFormatFlags = kLinearPCMFormatFlagIsSignedInteger | kLinearPCMFormatFlagIsPacked,
        .mBytesPerPacket = bytes,
        .mFramesPerPacket = framesPerPacket,
        .mBytesPerFrame = bytes,
        .mChannelsPerFrame = channels,
        .mBitsPerChannel = sampleBits,
    };
    PMOutput *output = calloc(1, sizeof(*output) + limit * sizeof(PMBuffer));

    if (!output) {
        return NULL;
    }

    output->limit = limit;
    for (UInt32 i = 0; i < limit; ++i) {
        atomic_init(&output->slots[i].queued, false);
    }

    if (AudioQueueNewOutput(&format, pmPlayed, output, NULL, NULL, queueFlags, &output->queue) != noErr) {
        free(output);
        return NULL;
    }

    return output;
}

// Reuse submitted buffers instead of allocating on every audio tick.
static PMBuffer *pmBuffer(PMOutput *output, UInt32 bytes) {
    for (UInt32 i = 0; i < output->limit; ++i) {
        PMBuffer *slot = &output->slots[i];
        if (atomic_load(&slot->queued)) {
            continue;
        }

        if (slot->buffer && slot->buffer->mAudioDataBytesCapacity < bytes) {
            if (AudioQueueFreeBuffer(output->queue, slot->buffer) != noErr) {
                return NULL;
            }
            slot->buffer = NULL;
        }

        if (!slot->buffer) {
            if (AudioQueueAllocateBuffer(output->queue, bytes, &slot->buffer) != noErr) {
                return NULL;
            }
            slot->buffer->mUserData = slot;
        }
        return slot;
    }
    return NULL;
}

static bool pmEnqueue(PMOutput *output, const int16_t *samples, UInt32 count, bool checkRunning) {
    const UInt32 packetDescriptions = 0; // Constant-size PCM has no packet table.
    const UInt32 bytes = count * sizeof(*samples);
    PMBuffer *slot = pmBuffer(output, bytes);
    if (!slot) {
        return false;
    }

    if (output->started && checkRunning) {
        UInt32 running;
        UInt32 size = sizeof(running);
        if (AudioQueueGetProperty(output->queue, kAudioQueueProperty_IsRunning, &running, &size) != noErr) {
            return false;
        }
        output->started = running != 0;
    }

    memcpy(slot->buffer->mAudioData, samples, bytes);
    slot->buffer->mAudioDataByteSize = bytes;
    atomic_store(&slot->queued, true);

    if (AudioQueueEnqueueBuffer(output->queue, slot->buffer, packetDescriptions, NULL) != noErr) {
        atomic_store(&slot->queued, false);
        return false;
    }

    if (!output->started) {
        output->started = AudioQueueStart(output->queue, NULL) == noErr;
    }

    return output->started;
}

static void pmCloseOutput(PMOutput *output) {
    AudioQueueDispose(output->queue, true);
    free(output);
}
*/
import "C"

import (
    "time"
    "unsafe"
)

// macOutput owns one Core Audio queue. No Go pointer is retained by macOS.
type macOutput struct {
    handle *C.PMOutput
    check  time.Time // Next check for a stopped device after a gap or output change.
}

// openPCM creates a playback-only queue on the default macOS output.
func openPCM(rate, channels int) pcmSink {
    handle := C.pmOpenOutput(C.int(rate), C.int(channels), audioQueueLimit)

    if handle == nil {
        return nil
    }

    return &macOutput{handle: handle}
}

// write queues one interleaved buffer, restarting a stopped queue or
// requesting a new one when Core Audio no longer accepts playback.
func (out *macOutput) write(samples []int16) bool {
    const interval = time.Second / 4 // Allow asynchronous startup before checking the route.

    now := time.Now()
    check := !now.Before(out.check)

    if check {
        out.check = now.Add(interval)
    }

    return bool(C.pmEnqueue(
        out.handle,
        (*C.int16_t)(unsafe.Pointer(&samples[0])),
        C.UInt32(len(samples)),
        C.bool(check),
    ))
}

// close synchronously disposes the queue and its in-flight buffers.
func (out *macOutput) close() {
    C.pmCloseOutput(out.handle)
}
