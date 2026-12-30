package pm

import "slices"

// noCheckedRadio is the signed SHORT returned by BM_QUERYCHECKINDEX for
// an empty selection or a button outside the two radio styles.
const noCheckedRadio = -1

// radioButton distinguishes a manual or automatic radio button from controls
// whose private styles use the same low bits.
func (item dialogItem) radioButton() bool {
    kind := item.Style & buttonKindMask

    return item.Class == wcButton && (kind == bsRadioButton || kind == bsAutoRadioButton)
}

// radioGroup returns all radio buttons between adjacent WS_GROUP markers
// under the same parent. BM_CLICK can reach a hidden notebook page or run
// during WM_INITDLG, so the sibling order must come from PM itself.
func (p *Presentation) radioGroup(h int) []int {
    siblings := p.childChain(p.windowParent(h))
    group := p.dialogGroup(siblings, h)
    radios := group[:0]

    for _, handle := range group {
        if c := p.controls[handle]; c != nil && c.radioButton() {
            radios = append(radios, handle)
        }
    }

    return radios
}

// checkedRadioIndex reports the zero-based selected radio in the group.
func (p *Presentation) checkedRadioIndex(item dialogItem) int {
    if item.radioButton() {
        for i, h := range p.radioGroup(item.Handle) {
            if p.checks[h] == checked {
                return i
            }
        }
    }

    return noCheckedRadio
}

// radioTabStop chooses one tab target per group and caches the answer for
// this traversal. A focused radio can differ from the checked radio under
// BS_NOCURSORSELECT. WinEnumDlgItem passes a null focus to read WS_TABSTOP.
func (p *Presentation) radioTabStop(h, focus int, targets map[int]int) int {
    if target, found := targets[h]; found {
        return target
    }

    group := p.radioGroup(h)
    target := nullHandle

    for _, candidate := range group {
        style := p.values[pair{candidate, qwlStyle}]

        if style & (wsVisible | wsDisabled) != wsVisible || p.Disabled[candidate] {
            continue
        }

        if focus == candidate {
            target = candidate

            break
        }

        if style & wsTabStop != 0 && (target == nullHandle || p.checks[candidate] == checked) {
            target = candidate
        }
    }

    for _, candidate := range group {
        targets[candidate] = target
    }

    return target
}

// radioFocus applies PM cursor selection after focus changes. A manual
// radio leaves the check state to its owner. Merely tabbing back onto a
// checked button does not click it again.
func (m *Machine) radioFocus(item dialogItem, arrow bool) {
    if item.Style & bsNoCursorSelect != 0 {
        return
    }

    if arrow || item.Style & buttonKindMask == bsAutoRadioButton && m.checks[item.Handle] != checked {
        m.postControl(m.choiceNotification(item))
    }
}

// radioArrow reports whether a virtual key selects a sibling in a radio group.
func radioArrow(vk int) bool {
    return vk == vkLeft || vk == vkUp || vk == vkRight || vk == vkDown
}

// guestRadioOwner reports whether an owner or frame has a guest
// procedure that can consume a cursor key before default processing.
// A cyclic owner chain must not bypass normal message forwarding.
func (p *Presentation) guestRadioOwner(h int) bool {
    for range maxWindowDepth {
        if h == nullHandle || h == hwndDesktop {
            return false
        }

        if p.procs[h] != nullPointer {
            return true
        }

        h = p.controlOwner(h)
    }

    return true
}

// radioKey prepares one host turn for stock buttons. Leave cursor keys
// to guest procedures when any owner can process WM_CHAR itself.
func (m *Machine) radioKey(vk int) (bool, error) {
    if !radioArrow(vk) && vk != vkSpace {
        return false, nil
    }

    c := m.controls[m.focus]

    if c == nil || !c.radioButton() || m.procs[m.focus] != nullPointer {
        return false, nil
    }

    item, ok := m.activeDialogItem(m.focus)

    if !ok || !m.dialogEnabled(item) {
        return false, nil
    }

    if vk == vkSpace {
        m.postControl(m.choiceNotification(item))

        return true, m.Run()
    }

    if m.guestRadioOwner(m.controlOwner(m.focus)) {
        return false, nil
    }

    if next := m.adjacentRadio(vk); next.Handle != nullHandle {
        m.inputFocus = next.Handle

        m.radioFocus(next, true)

        return true, m.Run()
    }

    return true, nil
}

// adjacentRadio returns the next enabled radio on the active page, wrapping
// within the current group. A zero handle means no other item can take focus.
func (p *Presentation) adjacentRadio(vk int) dialogItem {
    radios := p.radioGroup(p.focus)
    i := slices.Index(radios, p.focus)

    if i < 0 {
        return dialogItem{}
    }

    for range len(radios) - 1 {
        if vk == vkLeft || vk == vkUp {
            i = (i + len(radios) - 1) % len(radios)
        } else {
            i = (i + 1) % len(radios)
        }

        next, visible := p.activeDialogItem(radios[i])

        if visible && p.dialogEnabled(next) {
            return next
        }
    }

    return dialogItem{}
}

// moveRadio handles a WM_CHAR accepted by the default dialog or frame
// inside an existing guest turn. The new owner receives WM_CONTROL only
// after focus callbacks finish and the target still accepts selection.
func (m *Machine) moveRadio(vk int) int {
    item, ok := m.activeDialogItem(m.focus)

    if !ok || !m.dialogEnabled(item) {
        return unhandledMessage
    }

    next := m.adjacentRadio(vk)
    view := m.Presentation

    if next.Handle == nullHandle || m.transferFocus(next.Handle, fcDefault) != pmTrue ||
        m.Presentation != view || m.focus != next.Handle {
        return pmTrue
    }

    target, active := m.activeDialogItem(next.Handle)

    if active && target.radioButton() && m.dialogEnabled(target) && target.Style & bsNoCursorSelect == 0 {
        m.clickDialogButton(target)
    }

    return pmTrue
}
