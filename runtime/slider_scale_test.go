package pm

import (
    "testing"
    "time"
)

// TestSliderControlData checks the live SLDCDATA update used when a
// slideshow loads. MPARAM1 contains both tick index and size or capacity.
func TestSliderControlData(t *testing.T) {
    const (
        paramsAt    = rasterPage
        data        = paramsAt + wndCtlData + dwordBytes
        text        = data + sliderDataSize
        ticks       = 51 // Count represented in PMView's sample controller.
        spacing     = 4  // Logical pels between increments.
        secondary   = 2  // A second scale with just its endpoints.
        scale       = ticks | spacing << wordBits
        selected    = 10 // An interior tick on the primary scale.
        length      = 6  // Explicit length in logical pels.
        uniform     = 2  // Shorter marks replace all previous lengths.
        shortBuffer = 3  // Two CP850 bytes plus a terminating NUL.
        label       = "März"
        labelBytes  = 4
        hiddenTick  = 0 // Zero-length ticks are not painted.
        emptyLabel  = 0 // No bytes returned by the text length query.
    )

    m := newAPIMachine(t)
    h := m.next()
    send := func(msg, a, b int) int {
        t.Helper()

        value, handled := m.defaultSliderMessage(params{h, msg, a, b})

        if !handled {
            t.Fatalf("unhandled slider message %#x", msg)
        }

        return value
    }

    m.words(paramsAt, wpmCtlData)
    m.words(paramsAt + wndCbCtlData, sliderDataSize, data)
    m.words(data, sliderDataSize, scale, secondary)

    if send(wmSetWindowParams, paramsAt, nullPointer) != pmTrue {
        t.Fatal("rejected complete SLDCDATA")
    }

    m.write(data, make([]byte, sliderDataSize))

    if send(wmQueryWindowParams, paramsAt, nullPointer) != pmTrue ||
        m.word(data) != sliderDataSize || m.word(data + dwordBytes) != scale ||
        m.word(data + 2 * dwordBytes) != secondary {
        t.Fatal("slider scale did not round-trip")
    }

    m.putText(text, label, labelBytes + 1)

    if send(slmSetScaleText, selected, text) != pmTrue ||
        send(slmQueryScaleText, selected, nullPointer) != labelBytes ||
        send(slmQueryScaleText, selected | shortBuffer << wordBits, text) != shortBuffer - 1 ||
        m.text(text) != "Mä" {
        t.Fatal("slider lost the scale label or exceeded the CP850 buffer")
    }

    if send(slmQueryTickSize, selected, nullPointer) != hiddenTick ||
        send(slmSetTickSize, selected | length << wordBits, nullPointer) != pmTrue ||
        send(slmQueryTickSize, selected, nullPointer) != length ||
        send(slmSetTickSize, smaSetAllTicks | uniform << wordBits, nullPointer) != pmTrue ||
        send(slmQueryTickSize, selected, nullPointer) != uniform {
        t.Fatal("slider tick lengths ignored the packed MPARAM1")
    }

    m.words(data, sliderDataSize - 1)

    if send(wmSetWindowParams, paramsAt, nullPointer) != pmFalse ||
        send(slmQueryTickSize, selected, nullPointer) != uniform {
        t.Fatal("truncated SLDCDATA changed the existing scale")
    }

    m.words(data, sliderDataSize)

    if send(wmSetWindowParams, paramsAt, nullPointer) != pmTrue ||
        send(slmQueryTickSize, selected, nullPointer) != hiddenTick ||
        send(slmQueryScaleText, selected, nullPointer) != emptyLabel {
        t.Fatal("replacement scale inherited stale labels or ticks")
    }
}

// TestObjectTimerOrdering checks input priority, missed intervals and
// cancellation without relying on the speed of the host or a wall clock.
func TestObjectTimerOrdering(t *testing.T) {
    const (
        timerID = 17 // Application-owned identifier on an HWND_OBJECT child.
        period  = 250 * time.Millisecond
        missed  = 3 // Additional complete intervals before the queue drains.
    )

    m := newAPIMachine(t)
    window := m.next()
    key := pair{window, timerID}
    deadline := time.Now()
    late := deadline.Add(missed * period + period / 2)
    input := event{m.clientHWND, wmChar}

    m.windowTimers = map[pair]windowTimer{
        key: {next: deadline, interval: period},
    }

    m.parents[window] = hwndObject

    m.post(input)

    get := func() int {
        return callOrdinal(t, m, queueGet, pmAnchor, queueQMSG, nullHandle, unusedParam, unusedParam)
    }

    if get() != pmTrue || m.word(queueID) != wmChar || m.windowTimers[key].next != deadline {
        t.Fatal("timer overtook pending input")
    }

    if !m.windowTimers[key].nextDeadline(late).Equal(late.Add(period / 2)) {
        t.Fatal("missed timer periods changed the phase")
    }

    if get() != pmTrue || m.word(queueID) != wmTimer || m.word(queueQMSG) != window ||
        m.word(queueMP1) != timerID || !m.windowTimers[key].next.After(deadline) ||
        len(m.queue) != 0 {
        t.Fatal("the timer did not advance exactly once after pending input")
    }

    m.winStopTimer(params{nullHandle, window, timerID})

    if len(m.queue) != 0 || m.WakeDelay() != noWake {
        t.Fatal("a stopped timer woke the host")
    }
}
