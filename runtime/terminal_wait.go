package pm

// terminalWait identifies the input that can resume a far import.
type terminalWait uint8

// noInputWait is the initial worker state. Monitor and device reads use
// separate queues even when both represent the same physical action.
const (
    noInputWait terminalWait = iota
    keyboardWait
    pointerWait
    inputMonitorWait
)

// waitForInput preserves the 16-bit return frame for a blocked read. A
// nested callback cannot suspend its caller at an arbitrary instruction.
func (m *Machine) waitForInput(device terminalWait) int {
    if !m.atThreadRoot() {
        return rcInterrupt
    }

    if m.workerID == mainThreadID {
        m.console.reading = device == keyboardWait
    } else {
        m.pendingInput = device
    }

    return wait
}

// consumeKey advances a single keyboard record without dropping later
// keystrokes supplied during an asynchronous read.
func (t *terminal) consumeKey() {
    if len(t.keys) == 0 {
        t.key = noQueuedKey

        return
    }

    t.key, t.keys = t.keys[0], t.keys[1:]
}

// wakeInputReaders retries the original far call on its owning thread.
// The first reader consumes the packet. Other readers can suspend again.
func (m *Machine) wakeInputReaders() {
    t := m.console

    if t == nil || len(m.blocked) == 0 {
        return
    }

    pending := m.blocked[:0]

    for _, w := range m.blocked {
        ready := w.input == keyboardWait && t.key != noQueuedKey ||
            w.input == pointerWait && t.queued ||
            w.input == inputMonitorWait && len(t.monitor.packet) > 0

        if ready && !w.suspended {
            w.input = noInputWait
            m.workers = append(m.workers, w)
        } else {
            pending = append(pending, w)
        }
    }

    m.blocked = pending
}

// ConsoleIOWaiting reports a background operation that can release a
// redirected console thread without host keyboard or mouse input.
func (m *Machine) ConsoleIOWaiting() bool {
    consoleWait := m.Image != nil && m.Image.kind != windowAPI && (m.mainMux != nil || m.mainEvent != nil)

    return m.NetworkWaiting() || !m.stopped && consoleWait &&
        m.term == nil && m.WakeDelay() > noWake
}
