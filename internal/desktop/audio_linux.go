//go:build linux && cgo

package desktop

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

// The installed PulseAudio or PipeWire Pulse service chooses the output.
// Keep the desktop usable on systems without libpulse-simple.
typedef struct {
    void *library;
    void *stream;
    int (*write)(void *, const void *, size_t, int *);
    void (*release)(void *);
} PMOutput;

// Playback-only subset of the public pa_simple API.
typedef struct {
    int format;
    uint32_t rate;
    uint8_t channels;
} PMSampleSpec;

typedef struct {
    uint32_t maxlength, tlength, prebuf, minreq, fragsize;
} PMBufferAttr;

static void pmCloseOutput(PMOutput *output) {
    if (output->stream) {
        output->release(output->stream);
    }

    if (output->library) {
        dlclose(output->library);
    }

    free(output);
}

static PMOutput *pmOpenOutput(int rate, int channels) {
    const int playback = 1; // PA_STREAM_PLAYBACK
    const int signedLE = 3; // PA_SAMPLE_S16LE on both Linux release architectures
    const uint32_t automatic = UINT32_MAX;
    const uint32_t buffersPerSecond = 25; // Queue up to 40 ms to absorb scheduling jitter.
    const uint32_t buffer = (rate / buffersPerSecond) * channels * sizeof(int16_t);
    PMSampleSpec spec = {signedLE, rate, channels};
    PMBufferAttr attributes = {automatic, buffer, automatic, automatic, automatic};
    PMOutput *output = calloc(1, sizeof(*output));

    if (!output) {
        return NULL;
    }

    output->library = dlopen("libpulse-simple.so.0", RTLD_NOW | RTLD_LOCAL);

    if (output->library) {
        void *(*create)(const char *, const char *, int, const char *, const char *,
            const PMSampleSpec *, const void *, const PMBufferAttr *, int *);
        create = dlsym(output->library, "pa_simple_new");
        output->write = dlsym(output->library, "pa_simple_write");
        output->release = dlsym(output->library, "pa_simple_free");

        if (create && output->write && output->release) {
            output->stream = create(NULL, "PM Anywhere", playback, NULL, "OS/2",
                &spec, NULL, &attributes, NULL);
        }
    }

    if (!output->stream) {
        pmCloseOutput(output);
        return NULL;
    }

    return output;
}

static int pmWrite(PMOutput *output, const int16_t *samples, size_t count) {
    return output->write(output->stream, samples, count * sizeof(*samples), NULL);
}
*/
import "C"

import "unsafe"

// pulseOutput keeps a potentially blocking server connection off the Tk thread.
type pulseOutput struct {
    queue chan []int16
    done  chan struct{}
    ended chan struct{} // Closed by the writer, including on connection failure.
}

// openPCM starts one bounded asynchronous writer for this PCM format.
func openPCM(rate, channels int) pcmSink {
    out := &pulseOutput{
        queue: make(chan []int16, audioQueueLimit),
        done:  make(chan struct{}),
        ended: make(chan struct{}),
    }

    go out.run(rate, channels)

    return out
}

// run owns the PulseAudio stream from its creation to its final release.
func (out *pulseOutput) run(rate, channels int) {
    const pulseOK = 0 // pa_simple_write returns a negative value on failure.

    defer close(out.ended)

    handle := C.pmOpenOutput(C.int(rate), C.int(channels))

    if handle == nil {
        return
    }

    defer C.pmCloseOutput(handle)

    for {
        select {
        case <-out.done:
            return

        case samples := <-out.queue:
            if C.pmWrite(
                handle,
                (*C.int16_t)(unsafe.Pointer(&samples[0])),
                C.size_t(len(samples)),
            ) < pulseOK {
                return
            }
        }
    }
}

// write requests reconnection after a failed server connection. Keep
// dropping excess packets while the current writer is still in a host call.
func (out *pulseOutput) write(samples []int16) bool {
    select {
    case <-out.ended:
        return false

    default:
    }

    select {
    case out.queue <- samples:

    default:
    }

    return true
}

// close tells the writer to discard remaining samples and free the stream.
func (out *pulseOutput) close() {
    close(out.done)
}
