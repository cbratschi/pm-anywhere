package pm

import (
    "bytes"
    "fmt"
)

// StartCommandPrompt opens an independent, windowed CMD.EXE on this drive.
// The host supplies the trusted command interpreter, keeps d open, and
// serializes guest turns. Files and sharing modes stay live. Handles and
// current directories are independent. The shell cannot start host programs.
func (d *Drive) StartCommandPrompt(image []byte) (*Machine, error) {
    if !commandProcessorImage(image) || d.HasPath(systemCommand) {
        return nil, fmt.Errorf("expected a protected OS/2 VIO command interpreter")
    }

    config, err := d.bootSettings()

    if err != nil {
        return nil, err
    }

    view := d.processDrive()

    view.supplySystemImage(systemCommand, bytes.Clone(image))

    shell, err := view.startInstalled(systemCommand, "", config, config.libpath)

    if err != nil {
        return nil, err
    }

    if err := d.attachProcess(shell, nullHandle); err != nil {
        shell.Close()

        return nil, err
    }

    if err := shell.EnableWindowedTerminal(); err != nil {
        shell.Close()

        return nil, err
    }

    if err := shell.EnableCommandSession(); err != nil {
        shell.Close()

        return nil, err
    }

    shell.command.hosted = true

    return shell, nil
}

// CloseCommandPrompt ends an idle host-supplied CMD.EXE window. Only an
// orderly close can checkpoint a system drive. A suspended guest or a
// running command must exit or be explicitly interrupted by its host.
func (m *Machine) CloseCommandPrompt() bool {
    if m == nil || m.command == nil || !m.command.hosted || m.Busy() ||
        m.command.foreground != nil || m.Stopped() {
        return false
    }

    m.Close()

    m.ExitCode = rcOK

    return true
}

// attachProcess registers a borrowed volume view for the lifetime of a
// process. A private workspace needs file sharing without publishing PM
// windows to a live desktop. Only the original host owns the backing files.
func (d *Drive) attachProcess(child *Machine, parent int) error {
    if d.desktop != nil {
        return d.desktop.volume.joinDesktop(child, parent)
    }

    if d.peers == nil {
        d.peers = map[*Drive]struct{}{d: {}}
    }

    child.Drive.borrowed = true
    child.Drive.peers = d.peers
    d.peers[child.Drive] = struct{}{}

    return nil
}

// foregroundCommand keeps EXEC_SYNC suspended at the original import until
// the PM window closes or a VIO program exits. The next turn consumes the result.
type foregroundCommand struct {
    program *Machine
    reason  int
    status  int
}

// waitForeground reserves a foreground PID and yields only this interpreter.
// The child gets its own message queue and no command or network authority.
func (m *Machine) waitForeground(child *Machine) int {
    if m.toolSlotTaken(presentationSlot) {
        child.Close()

        return rcAccessDenied
    }

    child.parent = nil

    parent := m.word(pib)

    if err := m.Drive.attachProcess(child, parent); err != nil {
        child.Close()

        return rcAccessDenied
    }

    if child.desktop == nil {
        child.words(pib, firstChildPID + presentationSlot, parent)
        child.refreshLocalInfo()
    }

    if child.WindowedTerminal() {
        child.takeScreen(m)

        if m.interactive.enabled {
            child.EnableInteractiveScheduling()
        }
    }

    m.command.foreground = &foregroundCommand{program: child}

    return wait
}

// foregroundGuest returns the child at the interrupted DosExecPgm import.
func (m *Machine) foregroundGuest() *Machine {
    if m.command == nil || m.command.foreground == nil {
        return nil
    }

    return m.command.foreground.program
}

// ActiveTerminal returns the process currently handling VIO input. A
// synchronous text program occupies the calling shell's window until exit.
func (m *Machine) ActiveTerminal() *Machine {
    if child := m.foregroundGuest(); child != nil && child.WindowedTerminal() {
        return child
    }

    return m
}

// takeScreen transfers only the visible console, queued keys and scrollback.
// Each process retains its own 16-bit thunks, input mode and monitor hooks.
func (m *Machine) takeScreen(from *Machine) {
    to, source := m.term, from.term
    to.history, to.display = source.history, source.display
    to.cursor, to.hidden, to.cursorType = source.cursor, source.hidden, source.cursorType
    to.key, to.keys = source.key, source.keys
    source.key, source.keys = noQueuedKey, nil

    m.write(video, from.read(video, textBytes))
}

// ForegroundProgram returns the PM application awaiting presentation for a
// synchronous guest command, or nil. The prompt owns the child until the
// host finishes it or closes the prompt.
func (m *Machine) ForegroundProgram() *Machine {
    if child := m.foregroundGuest(); child != nil && !child.WindowedTerminal() {
        return child
    }

    return nil
}

// FinishForeground releases the pending child and resumes DosExecPgm once.
// Pass interrupted for a failed startup or a forced end. Closing a window
// normally returns the guest exit code, or success for a host-handled close.
func (m *Machine) FinishForeground(interrupted bool) error {
    child := m.ForegroundProgram()

    if child == nil || m.Stopped() {
        return fmt.Errorf("no pending foreground command")
    }

    m.completeForeground(child, interrupted)

    return m.TerminalKey(noQueuedKey)
}

// completeForeground retains the guest result before releasing its CPU.
func (m *Machine) completeForeground(child *Machine, interrupted bool) {
    result := m.command.foreground
    result.program = nil
    result.reason = child.process.exitReason
    result.status = max(rcOK, child.ExitCode)

    if interrupted {
        result.status = exitPending
    }

    child.Close()
}

// finishTerminalInput services a foreground text command in the same
// window. A child that blocks for input yields to the host. A completed
// command returns its display and result to the suspended shell.
func (m *Machine) finishTerminalInput(target *Machine, err error) error {
    for {
        if target != m {
            if err == nil && !target.Stopped() {
                return nil
            }

            if err == nil {
                m.takeScreen(target)
            }

            m.completeForeground(target, err != nil)

            err = m.terminalKey(noQueuedKey)
        }

        if err != nil || m.Stopped() {
            return err
        }

        target = m.ActiveTerminal()

        if target == m {
            return nil
        }

        err = target.terminalKey(noQueuedKey)
    }
}

// collectForeground completes the suspended import without reopening the
// executable. The process may have renamed or removed it while running.
func (m *Machine) collectForeground(address int) int {
    result := m.command.foreground

    if result.program != nil {
        return wait
    }

    m.command.foreground = nil

    if result.status == exitPending {
        return rcInterrupt
    }

    m.words(address, result.reason, result.status)

    return rcOK
}
