package pm

import "slices"

// ediFirstTabItem and the other EDI values are the WinEnumDlgItem selectors.
// The first four enumerate tab stops. The rest enumerate adjacent siblings.
const (
    ediFirstTabItem   = 0 // EDI_FIRSTTABITEM
    ediLastTabItem    = 1 // EDI_LASTTABITEM
    ediNextTabItem    = 2 // EDI_NEXTTABITEM
    ediPrevTabItem    = 3 // EDI_PREVTABITEM
    ediFirstGroupItem = 4 // EDI_FIRSTGROUPITEM
    ediLastGroupItem  = 5 // EDI_LASTGROUPITEM
    ediNextGroupItem  = 6 // EDI_NEXTGROUPITEM
    ediPrevGroupItem  = 7 // EDI_PREVGROUPITEM
)

// stackTemplate gives each dialog item its position behind the preceding
// sibling. Collect the lists before assigning ranks, so nested templates
// and repeated static IDs keep their order without a sort per insertion.
func (p *Presentation) stackTemplate(items []dialogItem) {
    groups := make(map[int][]int)

    for _, item := range items {
        parent := p.windowParent(item.Handle)
        groups[parent] = append(groups[parent], item.Handle)
    }

    for _, children := range groups {
        slices.Reverse(children)
        p.rankWindows(children)
    }
}

// dialogGroup selects the siblings between WS_GROUP boundaries. A hidden
// control can start a group even when it cannot receive the keyboard focus.
func (p *Presentation) dialogGroup(siblings []int, current int) []int {
    i := slices.Index(siblings, current)

    if i < 0 {
        return siblings
    }

    first, last := i, i + 1

    for first > 0 && p.values[pair{siblings[first], qwlStyle}] & wsGroup == 0 {
        first--
    }

    for last < len(siblings) && p.values[pair{siblings[last], qwlStyle}] & wsGroup == 0 {
        last++
    }

    return siblings[first:last]
}

// dialogChild follows a descendant up to the immediate child of parent.
// A stale HWND, a cycle or a handle outside this subtree has no such child.
func (p *Presentation) dialogChild(parent, current int) int {
    for range maxWindowDepth {
        if current == parent || !p.liveWindow(current) {
            break
        }

        ancestor := p.windowParent(current)

        if ancestor == parent {
            return current
        }

        current = ancestor
    }

    return nullHandle
}

// enumDialogItem enumerates immediate siblings in the dialog's PM order.
// A bad dialog reports PMERR_INVALID_HWND. A bad child selects the first
// child, even if that window is not a tab stop. Both directions wrap.
func (m *Machine) enumDialogItem(parent, current, code int) int {
    if code < ediFirstTabItem || code > ediPrevGroupItem {
        return nullHandle
    }

    view := m.messageFrame(parent)

    if !view.liveWindow(parent) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    items := view.childChain(parent)

    if len(items) == 0 {
        return nullHandle
    }

    if code != ediFirstTabItem && code != ediLastTabItem {
        current = view.dialogChild(parent, current)

        if current == nullHandle {
            return items[0]
        }
    }

    group := code >= ediFirstGroupItem

    if group {
        items = view.dialogGroup(items, current)
    }

    pos := slices.Index(items, current)
    reverse := code == ediLastTabItem || code == ediLastGroupItem ||
        code == ediPrevTabItem || code == ediPrevGroupItem

    switch code {
        case ediFirstTabItem, ediFirstGroupItem:
            pos = len(items) - 1

        case ediLastTabItem, ediLastGroupItem:
            pos = 0
    }

    radios := make(map[int]int)

    for range items {
        if reverse {
            pos = (pos + len(items) - 1) % len(items)
        } else {
            pos = (pos + 1) % len(items)
        }

        h := items[pos]

        if group {
            return h
        }

        style := view.values[pair{h, qwlStyle}]

        if style & (wsVisible | wsDisabled | wsTabStop) != wsVisible | wsTabStop || view.Disabled[h] {
            continue
        }

        if c := view.controls[h]; c == nil || !c.radioButton() ||
            view.radioTabStop(h, nullHandle, radios) == h {
            return h
        }
    }

    return nullHandle
}
