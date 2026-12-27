package pm

import (
    "slices"

    "pmanywhere/internal/pmfont"
)

// WinMessageBox encodes the button group, icon and default index in
// separate fields of flStyle. MBID values are returned to the OS/2 caller.
const (
    mbGroupMask       = 0x000f
    mbIconMask        = 0x0070
    mbDefaultMask     = 0x0300
    mbDefaultShift    = 8
    mbIconQuestion    = 0x10
    mbIconExclamation = 0x20
    mbIconAsterisk    = 0x30
    mbIconHand        = 0x40
)

// mbOK and the other MB_* groups occupy the low nibble of flStyle.
const (
    mbOK = iota
    mbOKCancel
    mbRetryCancel
    mbAbortRetryIgnore
    mbYesNo
    mbYesNoCancel
    mbCancel
    mbEnter
    mbEnterCancel
)

// mbIDOK and the other MBID_* values are WinMessageBox return codes.
const (
    mbIDOK     = 1
    mbIDCancel = 2
    mbIDAbort  = 3
    mbIDRetry  = 4
    mbIDIgnore = 5
    mbIDYes    = 6
    mbIDNo     = 7
    mbIDEnter  = 9
)

// canShowDialog limits nested PM queues to an interactive main thread.
func (m *Machine) canShowDialog() bool {
    return m.StandardDialogs && m.yieldUI != nil && m.workerID == mainThreadID
}

// dialogLabel translates system captions only. Guest text retains its own language.
func (m *Machine) dialogLabel(english, german string) string {
    if m.SystemLanguage == "de" {
        return german
    }

    return english
}

// startSystemDialog suspends the owner and creates a frame and client in PM
// coordinates. processDialog restores the owner when the handler dismisses it.
func (m *Machine) startSystemDialog(title string, width, height, cancel int, handler func(event)) {
    m.pushFrame()

    m.modal = &modalDialog{result: cancel, system: handler}
    m.parents[m.frameHWND] = hwndDesktop
    m.parents[m.clientHWND] = m.frameHWND

    for _, h := range []int{m.frameHWND, m.clientHWND} {
        m.titles[h] = title
        m.sizes[h] = pair{width, height}
    }
}

// messageButtons returns the PM button order and a safe close-box result.
// An implicit dismissal never selects an affirmative destructive action.
func messageButtons(style int) ([]int, int) {
    switch style & mbGroupMask {
        case mbOKCancel:
            return []int{mbIDOK, mbIDCancel}, mbIDCancel

        case mbRetryCancel:
            return []int{mbIDRetry, mbIDCancel}, mbIDCancel

        case mbAbortRetryIgnore:
            return []int{mbIDAbort, mbIDRetry, mbIDIgnore}, mbIDAbort

        case mbYesNo:
            return []int{mbIDYes, mbIDNo}, mbIDNo

        case mbYesNoCancel:
            return []int{mbIDYes, mbIDNo, mbIDCancel}, mbIDCancel

        case mbCancel:
            return []int{mbIDCancel}, mbIDCancel

        case mbEnter:
            return []int{mbIDEnter}, mbIDEnter

        case mbEnterCancel:
            return []int{mbIDEnter, mbIDCancel}, mbIDCancel

        default:
            return []int{mbIDOK}, mbIDOK
    }
}

// messageButtonLabel supplies the keyboard mnemonic for each supported MBID.
func (m *Machine) messageButtonLabel(id int) string {
    switch id {
        case mbIDCancel:
            return m.dialogLabel("~Cancel", "~Abbrechen")

        case mbIDYes:
            return m.dialogLabel("~Yes", "~Ja")

        case mbIDNo:
            return m.dialogLabel("~No", "~Nein")

        case mbIDAbort:
            return m.dialogLabel("~Abort", "~Abbrechen")

        case mbIDRetry:
            return m.dialogLabel("~Retry", "~Wiederholen")

        case mbIDIgnore:
            return m.dialogLabel("~Ignore", "~Ignorieren")

        case mbIDEnter:
            return m.dialogLabel("~Enter", "~Eingabe")

        default:
            return "~OK"
    }
}

// messageBox keeps the valid command IDs local to one nested message loop.
type messageBox struct {
    *Machine
    buttons []int
}

// message accepts a displayed button or the preselected safe close result.
func (b *messageBox) message(msg event) {
    switch msg[1] {
        case closeMsg:
            b.modal.done = true

        case command:
            id := msg[2] & wordMask

            if slices.Contains(b.buttons, id) {
                b.modal.result = id
                b.modal.done = true
            }
    }
}

// showMessage lays out a modal message in logical PM pixels. The text and
// buttons use the same painters and hit testing as guest dialog resources.
func (m *Machine) showMessage(message Dialog, style int) int {
    const (
        margin       = 14
        gap          = 10
        buttonWidth  = 94
        buttonHeight = 26
        rowGap       = 2
        minTextWidth = 174
        maxTextWidth = 396
        maxRows      = 20  // Keep long notices inside a standard PM desktop.
        textID       = 100 // Private child IDs, disjoint from MBID responses.
        iconID       = 101
    )

    buttons, cancel := messageButtons(style)
    box := messageBox{Machine: m, buttons: buttons}
    icon := messageIcon(style & mbIconMask)
    textX := margin

    if icon != nil {
        textX += icon.Bounds().Dx() + margin
    }

    metrics := pmfont.Default.Metrics()
    textWidth := max(minTextWidth, min(metrics.Width(message.Text), maxTextWidth))
    rowWidth := len(buttons) * (buttonWidth + gap) - gap
    width := max(textX + textWidth + margin, rowWidth + 2 * margin)
    textWidth = width - textX - margin
    lines := wrapLines(message.Text, metrics, textWidth, maxRows)
    body := max(messageIconSize, min(maxRows, len(lines)) * (metrics.Height() + rowGap))
    bottom := margin + buttonHeight + margin
    height := bottom + body + margin

    if message.Title == "" {
        message.Title = m.Title()
    }

    m.startSystemDialog(message.Title, width, height, cancel, box.message)

    if icon != nil {
        y := bottom + (body - messageIconSize) / 2

        m.addSystemControl(iconID, wcStatic, ssIcon, "", margin, y, messageIconSize, messageIconSize)

        m.dialogItems[len(m.dialogItems) - 1].icon = icon
    }

    m.addSystemControl(
        textID,
        wcStatic,
        ssText | dtWordBreak,
        message.Text,
        textX,
        bottom,
        textWidth,
        body,
    )

    index := (style & mbDefaultMask) >> mbDefaultShift

    if index >= len(buttons) {
        index = 0
    }

    for i, id := range buttons {
        x := (width - rowWidth) / 2 + i * (buttonWidth + gap)
        flags := bsPushButton

        if i == index {
            flags |= bsDefault
        }

        m.addSystemControl(
            id,
            wcButton,
            flags,
            m.messageButtonLabel(id),
            x,
            margin,
            buttonWidth,
            buttonHeight,
        )
    }

    return m.processDialog(m.clientHWND, m.modal)
}

// messageIconSize is the PM large icon extent in logical pixels.
const messageIconSize = 32
