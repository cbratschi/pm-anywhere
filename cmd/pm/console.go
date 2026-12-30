package main

import (
    "bufio"
    "fmt"
    "io"
    "time"

    "pmanywhere/internal/vio"
    pm "pmanywhere/runtime"
)

// resumeNetwork services blocking sockets and timed mux waits before a
// console or desktop event loop starts. Workers use the ordinary PM wake timer.
func resumeNetwork(m *pm.Machine) error {
    for m.ConsoleIOWaiting() {
        time.Sleep(time.Duration(m.WakeDelay()) * time.Millisecond)

        if err := m.Run(); err != nil {
            return err
        }
    }

    return nil
}

// answerPrompts prints each pending prompt once and supplies a line of input
// only while the guest requests keys. It returns the number of UTF-8 output
// bytes already printed. The guest never receives the host input stream.
func answerPrompts(m *pm.Machine, in io.Reader, out io.Writer) (int, error) {
    lines := bufio.NewScanner(in)
    printed := 0

    for m.ConsoleWaiting() {
        transcript := m.Console()

        if _, err := io.WriteString(out, transcript[printed:]); err != nil {
            return printed, err
        }

        printed = len(transcript)

        if !lines.Scan() {
            if err := lines.Err(); err != nil {
                return printed, err
            }

            return printed, fmt.Errorf("console input ended while the guest was waiting for a key")
        }

        for _, ch := range lines.Text() + "\n" {
            if !m.ConsoleWaiting() {
                break
            }

            if err := m.ConsoleKey(ch); err != nil {
                return printed, err
            }

            if err := resumeNetwork(m); err != nil {
                return printed, err
            }
        }
    }

    return printed, nil
}

// printTerminal writes the same decoded cells shown by the native text
// display. The shell receives no guest control sequences.
func printTerminal(m *pm.Machine, out io.Writer) error {
    cells, cursor, err := m.TerminalScreen()

    if err != nil {
        return err
    }

    for _, run := range vio.Render(cells, cursor) {
        if _, err := io.WriteString(out, run.Text); err != nil {
            return err
        }
    }

    _, err = fmt.Fprintln(out)

    return err
}
