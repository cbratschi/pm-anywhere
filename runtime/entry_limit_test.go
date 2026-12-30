package pm

import (
    "errors"
    "slices"
    "strings"
    "testing"
    "time"
)

// Independent PMWIN.H notification values and guest test buffer locations
// let the observer check both words of WM_CONTROL and the field handle.
const (
    limitFieldID  = 0x312            // Independent test ID, unrelated to a sample's controls.
    limitOverflow = 0x0020           // EN_OVERFLOW in PMWIN.H.
    limitChange   = 0x0004           // EN_CHANGE in PMWIN.H.
    limitInitial  = 32               // PM Programming Guide, Changing the Default Size of an Entry Field.
    limitTextAt   = rasterPage + 128 // Two independent buffers on the guest fixture page.
    limitParamsAt = rasterPage + 32
)

// entryNotice records what an owner sees during a synchronous WM_CONTROL.
type entryNotice struct {
    code int
    text string
}

// limitObserver tracks a focused stock entry with a callback owner.
// A test can inspect or mutate it before answering EN_OVERFLOW.
type limitObserver struct {
    t       *testing.T
    field   int
    notices []entryNotice
    answer  func(*Machine, int, int) int
}

// watchEntry records only text changes and overflows. Focus notifications
// still pass through the normal PM procedure.
func (o *limitObserver) watchEntry(m *Machine, p params) int {
    code := p[2] >> wordBits & wordMask

    if p[1] != wmControl || code != limitOverflow && code != limitChange {
        return m.winDefWindowProc(p)
    }

    if p[0] != m.clientHWND || p[2] & wordMask != limitFieldID || p[3] != o.field {
        o.t.Errorf("entry notification used the wrong owner, ID or handle %v", p)
    }

    o.notices = append(o.notices, entryNotice{code, m.titles[o.field]})

    if o.answer != nil {
        return o.answer(m, o.field, code)
    }

    return pmFalse
}

// limitMachine builds an actual entry control with an initially empty
// selection and a guest owner that observes each change before returning.
func limitMachine(t *testing.T, initial string) (*Machine, *limitObserver) {
    t.Helper()

    const origin = 0 // Lower left corner of the fixture's client.

    o := &limitObserver{t: t}
    m := hitTestMachine(t, o.watchEntry)
    o.field = m.addSystemControl(
        limitFieldID,
        wcEntryField,
        entryAutoScroll,
        initial,
        origin,
        origin,
        registryWidth,
        registryHeight,
    )
    m.focus = o.field

    return m, o
}

// putLimitText stores a bounded test string on the guest fixture's data page.
func putLimitText(m *Machine, text string) {
    m.write(limitTextAt, append([]byte(text), stringTerminator))
}

// TestEntryWindowOverflow compares the default limit through both API
// paths and a direct WPM_TEXT request. Only a true reply authorizes retry.
func TestEntryWindowOverflow(t *testing.T) {
    const (
        previous  = "old"
        requested = limitInitial + 1
        textOnly  = 0x0001 // WPM_TEXT in the first ULONG of WNDPARAMS.
    )

    m, o := limitMachine(t, previous)
    field := o.field
    next := strings.Repeat("x", requested)
    before := entryNotice{limitOverflow, previous}

    putLimitText(m, next)

    if m.winSetWindowText(params{field, limitTextAt}) != pmFalse || m.titles[field] != previous ||
        !slices.Equal(o.notices, []entryNotice{before}) {
        t.Fatalf("refused write changed %q, notices %v", m.titles[field], o.notices)
    }

    o.notices = nil
    o.answer = func(m *Machine, h, code int) int {
        if code == limitOverflow {
            m.send(h, emSetTextLimit, requested, unusedParam)
        }

        return pmFalse
    }

    m.words(limitParamsAt, textOnly, requested, limitTextAt)

    if m.send(field, wmSetWindowParams, limitParamsAt, unusedParam) != pmFalse ||
        m.titles[field] != previous || !slices.Equal(o.notices, []entryNotice{before}) {
        t.Fatalf("FALSE allowed a changed limit to retry, notices %v", o.notices)
    }

    m.send(field, emSetTextLimit, limitInitial, unusedParam)

    o.notices = nil
    o.answer = func(m *Machine, h, code int) int {
        if code == limitOverflow {
            return m.send(h, emSetTextLimit, requested, unusedParam)
        }

        return pmFalse
    }

    if m.winSetDlgItemText(params{m.clientHWND, limitFieldID, limitTextAt}) != pmTrue ||
        m.titles[field] != next || !slices.Equal(o.notices, []entryNotice{before, {limitChange, next}}) {
        t.Fatalf("TRUE failed to retry %q, notices %v", m.titles[field], o.notices)
    }

    o.notices = nil

    if m.winSetWindowText(params{field, limitTextAt}) != pmTrue || len(o.notices) != 0 {
        t.Fatalf("unchanged title generated %v", o.notices)
    }
}

// TestEntryDraftOverflow commits a pending CP850 change and then submits
// the rejected keystroke. A retry must report exactly one further change.
func TestEntryDraftOverflow(t *testing.T) {
    const (
        old         = "ab"
        typed       = "abü"
        proposed    = "abü!"
        capacity    = 3 // Each CP850 character consumes one byte.
        newCapacity = capacity + 1
        first       = capacity | capacity << wordBits
        last        = newCapacity | newCapacity << wordBits
    )

    for _, retry := range []bool{false, true} {
        m, o := limitMachine(t, old)
        h := o.field

        m.send(h, emSetTextLimit, capacity, unusedParam)

        o.answer = func(m *Machine, field, code int) int {
            if code == limitOverflow && retry {
                return m.send(field, emSetTextLimit, newCapacity, unusedParam)
            }

            return pmFalse
        }
        m.deadline = time.Time{} // The previous interactive turn has expired.
        before := EditorDraft{Text: typed, Anchor: capacity, Cursor: capacity}
        next := EditorDraft{Text: proposed, Anchor: newCapacity, Cursor: newCapacity}
        err := m.TryEntryEdit(h, before, next)
        want := []entryNotice{{limitChange, typed}, {limitOverflow, typed}}
        value, selection := typed, first

        if retry {
            want = append(want, entryNotice{limitChange, proposed})
            value, selection = proposed, last

            if err != nil {
                t.Fatal(err)
            }
        } else if !errors.Is(err, ErrEntryOverflow) {
            t.Fatalf("expected rejection, got %v", err)
        }

        if m.titles[h] != value || m.send(h, emQuerySel, unusedParam, unusedParam) != selection ||
            !slices.Equal(o.notices, want) {
            t.Fatalf("retry %t got %q, notifications %v, want %v", retry, m.titles[h], o.notices, want)
        }
    }
}

// TestEntryInterruptedDraft verifies that EN_CHANGE can replace, lock,
// reselect, unfocus or destroy the entry before the attempted addition.
func TestEntryInterruptedDraft(t *testing.T) {
    const (
        initial     = "a"
        prior       = "ab"
        replacement = "z"
        capacity    = len(prior)
        next        = capacity + 1
        selected    = capacity << wordBits // From the start to the end of prior.
    )

    for _, action := range []string{"replace", "lock", "select", "focus", "destroy"} {
        t.Run(action, func(t *testing.T) {
            m, o := limitMachine(t, initial)
            h := o.field

            m.send(h, emSetTextLimit, capacity, unusedParam)

            o.answer = func(m *Machine, field, code int) int {
                if code != limitChange || m.titles[field] != prior {
                    return pmFalse
                }

                switch action {
                    case "replace":
                        putLimitText(m, replacement)
                        m.winSetWindowText(params{field, limitTextAt})

                    case "lock":
                        m.send(field, emSetReadOnly, pmTrue, unusedParam)

                    case "select":
                        m.send(field, emSetSel, selected, unusedParam)

                    case "focus":
                        m.winSetFocus(params{hwndDesktop, m.clientHWND})

                    case "destroy":
                        m.winDestroyWindow(params{field})
                }

                return pmFalse
            }
            before := EditorDraft{Text: prior, Anchor: capacity, Cursor: capacity}
            proposed := EditorDraft{Text: prior + "c", Anchor: next, Cursor: next}

            if err := m.TryEntryEdit(h, before, proposed); err != nil {
                t.Fatal(err)
            }

            want := []entryNotice{{limitChange, prior}}
            value := prior

            switch action {
                case "replace":
                    want = append(want, entryNotice{limitChange, replacement})
                    value = replacement

                case "destroy":
                    if m.winIsWindow(params{pmAnchor, h}) != pmFalse {
                        t.Fatal("interrupted edit resurrected the destroyed field")
                    }
            }

            if !slices.Equal(o.notices, want) || action != "destroy" && m.titles[h] != value {
                t.Fatalf("stale proposal after %s changed %q or sent %v", action, m.titles[h], o.notices)
            }
        })
    }
}

// TestEntryPasteOverflow verifies selected text replacement, CR handling
// and ownership of CF_TEXT before an application retries the whole paste.
func TestEntryPasteOverflow(t *testing.T) {
    const (
        original  = "abc"
        result    = "aXYc"
        capacity  = len(original)
        first     = 1 // Select the single middle character.
        last      = first + 1
        selected  = first | last << wordBits
        end       = first + len("XY")
        collapsed = end | end << wordBits
        paste     = 0x0147 // EM_PASTE from PMWIN.H.
    )

    m, o := limitMachine(t, original)
    h := o.field

    m.send(h, emSetTextLimit, capacity, unusedParam)
    m.send(h, emSetSel, selected, unusedParam)
    putLimitText(m, "XY\r\nignored")

    if m.winOpenClipbrd(params{}) == pmFalse ||
        m.winSetClipbrdData(params{pmAnchor, limitTextAt, cfText, cfiPointer | cfiOwnerFree}) == pmFalse ||
        m.winCloseClipbrd(params{}) == pmFalse {
        t.Fatal("could not prepare guest clipboard")
    }

    if m.send(h, paste, unusedParam, unusedParam) != pmFalse || m.titles[h] != original ||
        m.send(h, emQuerySel, unusedParam, unusedParam) != selected ||
        !slices.Equal(o.notices, []entryNotice{{limitOverflow, original}}) {
        t.Fatalf("partial paste changed %q or sent %v", m.titles[h], o.notices)
    }

    o.notices = nil
    o.answer = func(m *Machine, field, code int) int {
        if code == limitOverflow && !m.clipboard.opened {
            return m.send(field, emSetTextLimit, len(result), unusedParam)
        }

        return pmFalse
    }

    if m.send(h, paste, unusedParam, unusedParam) != pmTrue || m.titles[h] != result ||
        m.send(h, emQuerySel, unusedParam, unusedParam) != collapsed ||
        !slices.Equal(o.notices, []entryNotice{{limitOverflow, original}, {limitChange, result}}) {
        t.Fatalf("retry pasted %q or sent %v", m.titles[h], o.notices)
    }
}

// TestEntryPasteSameText collapses a guest selection even when the
// clipboard text matches the selected text and no EN_CHANGE is due.
func TestEntryPasteSameText(t *testing.T) {
    const (
        value     = "projects.xls"
        first     = 1 // Select the three characters after p.
        last      = first + len("roj")
        selected  = first | last << wordBits
        collapsed = last | last << wordBits
    )

    m, o := limitMachine(t, value)
    h := o.field

    m.send(h, emSetSel, selected, unusedParam)
    putLimitText(m, value[first:last])

    if m.winOpenClipbrd(params{}) == pmFalse ||
        m.winSetClipbrdData(params{pmAnchor, limitTextAt, cfText, cfiPointer | cfiOwnerFree}) == pmFalse ||
        m.winCloseClipbrd(params{}) == pmFalse {
        t.Fatal("could not prepare guest clipboard")
    }

    serial := m.controls[h].selectSerial

    if m.send(h, emPaste, unusedParam, unusedParam) != pmTrue || m.titles[h] != value ||
        m.send(h, emQuerySel, unusedParam, unusedParam) != collapsed ||
        m.controls[h].selectSerial == serial || len(o.notices) != 0 {
        t.Fatalf("identical paste left %q, range %#x and notices %v", m.titles[h], m.controls[h].rangeMP, o.notices)
    }
}

// TestEntryDraftCodePage exercises characters assigned to the same
// byte position by the two supported PM queue code pages.
func TestEntryDraftCodePage(t *testing.T) {
    const (
        lineTee      = "╡" // CP437 byte B5 is a box drawing character.
        accent       = "Á" // CP850 byte B5 is a capital A with acute.
        oneCharacter = 1
    )

    m, o := limitMachine(t, "")
    h := o.field

    for _, trial := range []struct {
        page     int
        accepted string
        rejected string
    }{
        {pcCodePage, lineTee, accent},
        {guestCodePage, accent, lineTee},
    } {
        m.queuePage = trial.page

        if err := m.SetEditor(h, trial.accepted, oneCharacter, oneCharacter); err != nil {
            t.Fatalf("CP%d rejected %q: %v", trial.page, trial.accepted, err)
        }

        if err := m.SetEditor(h, trial.rejected, oneCharacter, oneCharacter); err == nil ||
            m.titles[h] != trial.accepted {
            t.Fatalf("CP%d accepted %q", trial.page, trial.rejected)
        }
    }
}

// TestEntryWaitingOverflow yields inside the synchronous EN_OVERFLOW
// callback. No text may change until the owner raises the limit on resume.
func TestEntryWaitingOverflow(t *testing.T) {
    const (
        original = "abc"
        proposed = "abcd"
    )

    m, o := limitMachine(t, original)
    h := o.field
    m.canOpenModal = true

    m.send(h, emSetTextLimit, len(original), unusedParam)

    o.answer = func(m *Machine, field, code int) int {
        if code == limitOverflow && m.yieldUI(nil) {
            return m.send(field, emSetTextLimit, len(proposed), unusedParam)
        }

        return pmFalse
    }

    if err := m.SetEditor(h, proposed, len(proposed), len(proposed)); err != nil {
        t.Fatal(err)
    }

    if m.pendingWindow != nil || m.titles[h] != original ||
        !slices.Equal(o.notices, []entryNotice{{limitOverflow, original}}) {
        t.Fatalf("premature return while waiting, text %q, notices %v", m.titles[h], o.notices)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.resume != nil || m.titles[h] != proposed ||
        !slices.Equal(o.notices, []entryNotice{{limitOverflow, original}, {limitChange, proposed}}) {
        t.Fatalf("lost continuation, text %q, notices %v", m.titles[h], o.notices)
    }
}

// TestEntryOverflowValidation checks that invalid guest records and drafts
// leave the original text and range untouched and cannot trigger overflow.
func TestEntryOverflowValidation(t *testing.T) {
    const (
        text       = "ab"
        next       = "abc"
        start      = 1
        selection  = start | len(text) << wordBits
        badAddress = rasterPage + page - 1 // Only one byte remains before an unmapped page.
        textOnly   = 0x0001                // WPM_TEXT in PMWIN.H.
    )

    m, o := limitMachine(t, text)
    h := o.field

    m.send(h, emSetTextLimit, len(text), unusedParam)
    m.send(h, emSetSel, selection, unusedParam)
    m.words(limitParamsAt, textOnly, len(next), badAddress)

    for _, address := range []int{nullPointer, badAddress, limitParamsAt} {
        if m.send(h, wmSetWindowParams, address, unusedParam) != pmFalse {
            t.Fatalf("accepted malformed WNDPARAMS at %#x", address)
        }
    }

    for _, invalid := range []string{"abc\n", "abc\x00", "abc€"} {
        if err := m.SetField(h, invalid, litNone); err == nil || errors.Is(err, ErrEntryOverflow) {
            t.Fatalf("invalid CP850 field %q returned %v", invalid, err)
        }
    }

    if m.titles[h] != text || m.send(h, emQuerySel, unusedParam, unusedParam) != selection ||
        len(o.notices) != 0 {
        t.Fatal("malformed input notified the owner or changed the field")
    }

    o.answer = func(_ *Machine, _, _ int) int {
        return pmTrue // A retry without more room must terminate.
    }

    if err := m.SetField(h, next, litNone); !errors.Is(err, ErrEntryOverflow) ||
        !slices.Equal(o.notices, []entryNotice{{limitOverflow, text}}) ||
        m.titles[h] != text || m.send(h, emQuerySel, unusedParam, unusedParam) != selection {
        t.Fatalf("insufficient retry returned %v, notices %v", err, o.notices)
    }
}

// TestEntryReducedDraft verifies that removing a CP850 character from
// an existing long value is possible after lowering EM_SETTEXTLIMIT.
func TestEntryReducedDraft(t *testing.T) {
    const (
        original  = "Zürich"
        shortened = "Züric"
        reduced   = 4 // Lower than both stored and shortened byte counts.
        end       = 6 // One CP850 byte per character, including ü.
    )

    m, o := limitMachine(t, original)
    h := o.field

    m.send(h, emSetTextLimit, reduced, unusedParam)

    before := EditorDraft{Text: original, Anchor: end, Cursor: end}
    after := EditorDraft{Text: shortened, Anchor: end - 1, Cursor: end - 1}

    if err := m.TryEntryEdit(h, before, after); err != nil {
        t.Fatal(err)
    }

    if err := m.TryEntryEdit(h, after, before); !errors.Is(err, ErrEntryOverflow) {
        t.Fatalf("accepted renewed growth after lowering the limit, err %v", err)
    }

    want := []entryNotice{{limitChange, shortened}, {limitOverflow, shortened}}

    if m.titles[h] != shortened || !slices.Equal(o.notices, want) {
        t.Fatalf("reduced entry now %q, notices %v", m.titles[h], o.notices)
    }
}

// TestEntryOverflowRewrite preserves a synchronous correction supplied by
// the owner instead of committing an edit based on the old field text.
func TestEntryOverflowRewrite(t *testing.T) {
    const (
        original   = "abc"
        proposal   = "abcd"
        correction = "ok"
    )

    m, o := limitMachine(t, original)
    h := o.field

    m.send(h, emSetTextLimit, len(original), unusedParam)

    o.answer = func(m *Machine, field, code int) int {
        if code == limitOverflow {
            m.send(field, emSetTextLimit, len(proposal), unusedParam)
            putLimitText(m, correction)

            return m.winSetWindowText(params{field, limitTextAt})
        }

        return pmFalse
    }

    err := m.SetField(h, proposal, litNone)
    want := []entryNotice{{limitOverflow, original}, {limitChange, correction}}

    if !errors.Is(err, ErrEntryOverflow) || m.titles[h] != correction || !slices.Equal(o.notices, want) {
        t.Fatalf("owner correction replaced by %q, notices %v, err %v", m.titles[h], o.notices, err)
    }
}
