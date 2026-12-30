# A Tk widget owns a single rectangular window. When PM exposes only part
# of it, keep one real input widget and share its canvas image among the
# visible rectangles. Each canvas scrolls to its part of the original
# text layout. Pointer positions use the same origin on both sides.
namespace eval pmClip {
    variable regions
    variable views
    variable serial 0
}

# The host supplies disjoint client rectangles at the start of each frame.
proc pmClip::begin {} {
    variable regions
    array unset regions
}

proc pmClip::expose {field args} {
    variable regions
    set regions($field) $args
}

# Unmapped combo editors are activated from their PM rectangles.
proc pmClip::contains {field x y} {
    variable regions
    if {![info exists regions($field)]} {return 1}
    foreach {left top right bottom} $regions($field) {
        if {$left <= $x && $x < $right && $top <= $y && $y < $bottom} {return 1}
    }
    return 0
}

# Keep the focused Tk input mapped at its original size when its visible
# portions are projected separately. Its native backing must stay outside
# the PM client, where it cannot intercept a covered click.
proc pmClip::position {field widget x y width height} {
    variable regions
    if {[info exists regions($field)]} {set x [expr {-$width}]}
    place $widget -x $x -y $y -width $width -height $height
}

# Retire only the windows that present the shared image.
proc pmClip::clear {source} {
    variable views
    if {![info exists views($source)]} {return}
    foreach layer $views($source) {
        if {[winfo exists $layer]} {destroy $layer}
    }
    unset views($source)
}

# Each projected canvas uses the real control's pointer and wheel bindings.
# Canvas coordinates include the offset into the original control.
# Forward integer widget coordinates to the original event handlers.
proc pmClip::layout {field source x y width height} {
    variable regions
    variable views
    variable serial
    if {![info exists regions($field)]} {
        clear $source
        return
    }
    if {![info exists views($source)]} {
        set views($source) {}
        set cleanup [list pmClip::clear $source]
        if {[string first $cleanup [bind $source <Destroy>]] < 0} {
            bind $source <Destroy> +$cleanup
        }
    }
    set active {}
    foreach {left top right bottom} $regions($field) {
        set left [expr {max($left,$x)}]
        set top [expr {max($top,$y)}]
        set right [expr {min($right,$x+$width)}]
        set bottom [expr {min($bottom,$y+$height)}]
        if {$left >= $right || $top >= $bottom} {continue}
        set layer [lindex $views($source) [llength $active]]
        if {$layer eq ""} {
            set layer [winfo parent $field].pmClip[incr serial]
            canvas $layer -borderwidth 0 -highlightthickness 0 -takefocus 0 -cursor [$source cget -cursor] \
                -confine 0 -xscrollincrement 1 -yscrollincrement 1
            set coordinates {%x {[expr {int([%W canvasx %x])}]} %y {[expr {int([%W canvasy %y])}]}}
            foreach event [bind $source] {
                if {[regexp {Button|Motion|Wheel|Scroll} $event]} {
                    bind $layer $event [string map $coordinates [bind $source $event]]
                }
            }
        }
        place $layer -x $left -y $top -width [expr {$right-$left}] -height [expr {$bottom-$top}]
        $layer xview scroll [expr {$left-$x-int([$layer canvasx 0])}] units
        $layer yview scroll [expr {$top-$y-int([$layer canvasy 0])}] units
        lappend active $layer
    }
    foreach layer [lrange $views($source) [llength $active] end] {
        destroy $layer
    }
    set views($source) $active
}

# The normal path still has one canvas for the entire input.
proc pmClip::layers {source} {
    variable views
    if {[info exists views($source)]} {return [linsert $views($source) 0 $source]}
    return [list $source]
}

# An unfocused canvas displays PM glyphs. The existing entry or text widget
# still owns keyboard input, focus, selection, composition and the clipboard.
namespace eval pmEditor {
    variable serial 0
    variable guestRange
    variable token
    variable pending
    variable composing
    variable blink
    variable box
}

# Tk removes the selection before validating a replacement. Bracket the
# class binding so PM sees one complete edit, including the old selection.
proc pmEditor::limit {field handle capacity} {
    if {![winfo exists $field] || [winfo class $field] ni {Entry TCombobox}} {return}
    set tags [bindtags $field]
    if {"PMEntryBefore" ni $tags} {
        set class [winfo class $field]
        set at [lsearch -exact $tags $class]
        if {$at >= 0} {
            bindtags $field [lreplace $tags $at $at PMEntryBefore $class PMEntryAfter]
        }
    }
    set test [list pmEditor::accept $field $handle $capacity %d %P %S]
    if {[$field cget -validatecommand] ne $test || [$field cget -validate] ne "key"} {
        $field configure -validate key -validatecommand $test
    }
}

proc pmEditor::beginEntry {field} {
    variable before
    variable overflow
    variable composing
    unset -nocomplain before($field) overflow($field)
    if {[focus] ne $field || [info exists composing($field)]} {return}
    set before($field) [list [$field get] {*}[draftRange $field]]
}

proc pmEditor::accept {field handle capacity operation text insert} {
    variable before
    variable overflow
    # Tk validation action 1 is insertion. Allow deletion to shorten a
    # value loaded before the owner lowered EM_SETTEXTLIMIT.
    set insertAction 1
    if {$operation != $insertAction || $capacity <= 0 || [string length $text] <= $capacity} {return 1}
    if {![info exists before($field)]} {return 0}
    set overflow($field) [list $handle $insert]
    return 1
}

# Do not call a guest procedure from a Tk validator. Restore the draft as
# soon as the class binding returns and send only numeric event arguments.
proc pmEditor::endEntry {field} {
    variable before
    variable overflow
    variable edits
    variable serial
    if {![info exists before($field)]} {return}
    set old $before($field)
    unset before($field)
    if {![info exists overflow($field)]} {return}
    lassign $overflow($field) handle insert
    unset overflow($field)
    set next [$field get]
    lassign $old text anchor cursor
    if {$next eq $text} {return}
    set sequence [incr serial]
    set caret [$field index insert]
    set edits($field,$sequence) [list $old [list $next $caret $caret] $insert]
    setText $field $text
    select $field $anchor $cursor
    post entryEdit $handle $sequence
}

proc pmEditor::takeEntry {field sequence} {
    variable edits
    variable submitted
    if {![info exists edits($field,$sequence)]} {return {}}
    lassign $edits($field,$sequence) prior proposal insert
    unset edits($field,$sequence)
    set expected {}
    if {[info exists submitted($field)]} {
        lassign $submitted($field) original result
        unset submitted($field)
        if {$prior eq $original} {set expected $result}
    }
    if {[focus] ne $field} {return {}}
    set current [list [$field get] {*}[draftRange $field]]
    if {$current ne $prior} {
        # A preceding queued key may just have succeeded on retry. Continue
        # only at its exact caret. Any independent owner change cancels replay.
        if {$current ne $expected} {return {}}
        lassign $current text anchor cursor
        set next [string cat [string range $text 0 $cursor-1] $insert [string range $text $cursor end]]
        incr cursor [string length $insert]
        set proposal [list $next $cursor $cursor]
    }
    if {[llength [array names edits "$field,*"]]} {
        set submitted($field) [list $prior $proposal]
    }
    return [list {*}$current {*}$proposal]
}

# Unlink a deferred token while its original widget still belongs to this
# interpreter. Never consume or replay stale text in the next dialog.
proc pmEditor::cancelInput {action id index} {
    variable edits
    variable submitted
    set field [fieldPath $id]
    if {$action eq "entryEdit"} {
        unset -nocomplain edits($field,$index)
        if {![llength [array names edits "$field,*"]]} {
            unset -nocomplain submitted($field)
        }
    } elseif {$index < 0} {
        unset -nocomplain ::pendingText($field)
    }
}

proc pmEditor::forgetEntry {field} {
    variable before
    variable overflow
    variable edits
    variable submitted
    unset -nocomplain before($field) overflow($field) submitted($field)
    array unset edits "$field,*"
}

# Tk's X11 paste inserts beside a selection. Use its regular replacement
# operation on every platform, reading the clipboard before any deletion.
proc pmEditor::pasteEntry {field} {
    variable before
    beginEntry $field
    if {![info exists before($field)] || [winfo class $field] ne "Entry" ||
        ![$field selection present]} {return 0}
    try {
        if {![catch {::tk::GetSelection $field CLIPBOARD} text]} {
            ::tk::EntryInsert $field $text
        }
    } finally {
        endEntry $field
    }
    return 1
}

foreach event {<KeyPress> <<PasteSelection>>} {
    bind PMEntryBefore $event {pmEditor::beginEntry %W}
    bind PMEntryAfter $event {pmEditor::endEntry %W}
}
bind PMEntryBefore <<Paste>> {if {[pmEditor::pasteEntry %W]} {break}}
bind PMEntryAfter <<Paste>> {pmEditor::endEntry %W}
bind PMEntryBefore <Destroy> {pmEditor::forgetEntry %W}

# Apply a guest text or EM_SETSEL change once. An ordinary repaint must
# preserve a local draft and a backward selection. A host commit echoes
# the active widget's own text with ordered bounds, so retain its direction.
proc pmEditor::applySelection {field text anchor cursor serial} {
    variable guestRange
    variable composing
    if {[info exists composing($field)]} {return}
    set state [list $anchor $cursor $serial $text]
    if {[info exists guestRange($field)]} {
        if {$guestRange($field) eq $state} {return}
        lassign $guestRange($field) oldAnchor oldCursor oldSerial oldText
        set guestRange($field) $state
        if {[focus] eq $field} {
            if {$oldText ne $text && [$field get] ne $text} {
                setText $field $text
            } elseif {$oldSerial eq $serial} {
                return
            }
        }
    }
    set guestRange($field) $state
    select $field $anchor $cursor
}

# An unchanged selection does not require a new guest call. PM records
# a sorted range even when the active editor has a backward selection.
proc pmEditor::unchanged {field} {
    variable guestRange
    if {![info exists guestRange($field)]} {return 0}
    lassign $guestRange($field) first last serial text
    if {[$field get] ne $text} {return 0}
    lassign [draftRange $field] anchor cursor
    return [expr {$first == min($anchor,$cursor) && $last == max($anchor,$cursor)}]
}

# A guest repaint, cancellation or restored session can contain text
# longer than the current user input limit. Keep it byte-for-byte intact.
proc pmEditor::setText {field text} {
    set validation [$field cget -validate]
    $field configure -validate none
    try {
        $field delete 0 end
        $field insert 0 $text
    } finally {
        $field configure -validate $validation
    }
}

# Attach once for this widget lifetime. A later HWND reuse gets a new token.
proc pmEditor::attach {field id} {
    variable serial
    variable token
    if {[info exists token($field)] && [lindex [split $token($field) .] 0] ne $id} {
        # A persistent toolbar can acquire a replacement PM entry.
        detach $field
    }
    if {"PMEditor" ni [bindtags $field]} {
        bindtags $field [linsert [bindtags $field] 0 PMEditor]
    }
    if {[info exists token($field)]} {return $token($field)}
    set token($field) $id.[incr serial]
    set layer $field.glyphs
    canvas $layer -takefocus 0 -highlightthickness 0 -borderwidth 0 -cursor xterm
    bindClientWheel $layer
    bind $layer <Button-1> [list pmEditor::pointer $field pointer %x %y 0]
    bind $layer <Shift-Button-1> [list pmEditor::pointer $field pointer %x %y 1]
    bind $layer <Double-Button-1> [list pmEditor::pointer $field word %x %y 0]
    bind $layer <Triple-Button-1> [list pmEditor::pointer $field line %x %y 0]
    bind $layer <B1-Motion> [list pmEditor::pointer $field drag %x %y 1]
    return $token($field)
}

# Retire queued work and the display when a widget disappears or changes theme.
proc pmEditor::detach {field {expected {}}} {
    variable token
    variable pending
    variable composing
    variable box
    if {![info exists token($field)] || ($expected ne "" && $token($field) ne $expected)} {return}
    hide $field
    if {[info exists pending($field)]} {after cancel $pending($field)}
    unset -nocomplain token($field) pending($field) composing($field) box($field)
    if {[winfo exists $field]} {
        bindtags $field [lsearch -all -inline -not -exact [bindtags $field] PMEditor]
        if {[winfo exists $field.glyphs]} {destroy $field.glyphs}
    }
}

# Keep posted arguments numeric apart from the fixed operation name.
# Text is read later as a Tcl value, never evaluated as a command.
proc pmEditor::notify {field action {x 0} {y 0} {extend 0}} {
    variable token
    variable composing
    if {![info exists token($field)] || [info exists composing($field)]} {return}
    set id [lindex [split $token($field) .] 0]
    set head [list editor $id $token($field) $action]
    if {$action in {drag type} && [lrange [lindex $::pending end] 0 3] eq $head} {
        set ::pending [lreplace $::pending end end]
    }
    post {*}$head $x $y $extend
}

# Allow the class binding to finish a text change before reading the draft.
proc pmEditor::queue {field action} {
    variable pending
    if {[info exists pending($field)]} {after cancel $pending($field)}
    set pending($field) [after idle [list pmEditor::deliver $field $action]]
}

proc pmEditor::deliver {field action} {
    variable pending
    unset -nocomplain pending($field)
    notify $field $action
}

proc pmEditor::pointer {field action x y extend} {
    if {[focus] ne $field} {focus $field}
    notify $field $action $x $y $extend
}

# Home and End follow the PM line in both single-line and multiline fields.
# Let Tk handle character steps, commands and modified keys. ShiftMask
# extends PM selections. The Lock modifier leaves normal navigation intact.
proc pmEditor::key {field key state} {
    variable composing
    if {[info exists composing($field)]} {return 0}
    set shiftMask 1
    set navigationMask [expr {$shiftMask | $::pmInput::lockMask | $::pmInput::extendedMask}]
    if {[winfo ismapped $field.glyphs] && !($state & ~$navigationMask)} {
        set moves {Home home End end}
        if {[winfo class $field] eq "Text"} {
            lappend moves Up up Down down Prior pageUp Next pageDown
        }
        if {[dict exists $moves $key]} {
            notify $field [dict get $moves $key] 0 0 [expr {!!($state & $shiftMask)}]
            return 1
        }
    }
    if {$key ni {Tab ISO_Left_Tab Escape}} {queue $field type}
    return 0
}

# Return only field-relative selection positions from the live widget.
proc pmEditor::selection {field} {
    variable token
    variable composing
    if {![info exists token($field)] || [info exists composing($field)]} {return {}}
    if {[focus] ne $field} {return {0 0 0}}
    return [list 1 {*}[draftRange $field]]
}

# Read the selection while editing and during the final focus-out commit.
proc pmEditor::draftRange {field} {
    if {[winfo class $field] eq "Text"} {return [multilineSelection $field]}
    set cursor [$field index insert]
    if {![$field selection present]} {return [list $cursor $cursor]}
    set first [$field index sel.first]
    set last [$field index sel.last]
    if {$cursor == $first} {return [list $last $first]}
    return [list $first $last]
}

# Preserve the anchor used by the next Shift+Left/Right class binding.
proc pmEditor::select {field anchor cursor} {
    if {[winfo class $field] eq "Text"} {
        selectMultiline $field $anchor $cursor
        if {[llength [info commands ::tk::TextAnchor]]} {
            $field mark set [::tk::TextAnchor $field] "1.0 + $anchor chars"
        }
    } else {
        $field selection clear
        if {[winfo class $field] eq "Entry"} {
            $field selection from $anchor
            $field selection to $cursor
        } elseif {$anchor != $cursor} {
            # TEntry derives its anchor from the sorted range and insert cursor.
            $field selection range [expr {min($anchor,$cursor)}] [expr {max($anchor,$cursor)}]
        }
        $field icursor $cursor
    }
}

# Hide only the painting layer while Tk owns an input-method preedit.
proc pmEditor::hide {field} {
    variable blink
    if {[info exists blink($field)]} {
        after cancel $blink($field)
        unset blink($field)
    }
    pmClip::clear $field.glyphs
    if {[winfo exists $field.glyphs]} {place forget $field.glyphs}
}

# Blink a canvas item without entering PM or transferring a glyph strip again.
proc pmEditor::flash {field on} {
    variable blink
    unset -nocomplain blink($field)
    if {![winfo exists $field.glyphs] || [focus] ne $field} {return}
    if {[winfo class $field] eq "TCombobox"} {
        # TEntry has no insertion timer options. Match the PM half-second phase.
        set delay 500
    } else {
        set delay [$field cget [expr {$on ? "-insertontime" : "-insertofftime"}]]
    }
    if {!$on && !$delay} {return}
    foreach layer [pmClip::layers $field.glyphs] {
        $layer itemconfigure insertion -state [expr {$on ? "normal" : "hidden"}]
    }
    if {$delay > 0} {
        set blink($field) [after $delay [list pmEditor::flash $field [expr {!$on}]]]
    }
}

# The PM backing image covers only visible glyphs. The canvas supplies
# exactly the same paper behind blank rows and beyond the end of each line.
proc pmEditor::paint {field image ink paper x y width height cx cy right bottom} {
    variable box
    variable blink
    set box($field) [list $x $y $width $height]
    pmClip::position $field $field {*}$box($field)
    pmClip::layout $field $field.glyphs {*}$box($field)
    place $field.glyphs -x 0 -y 0 -relwidth 1 -relheight 1
    if {[info exists blink($field)]} {
        after cancel $blink($field)
        unset blink($field)
    }
    set show [expr {$cx < $right && $cy < $bottom && [focus] eq $field}]
    foreach layer [pmClip::layers $field.glyphs] {
        $layer configure -background $paper
        if {$image ne "" || ![llength [$layer find withtag glyphs]]} {
            if {$image eq ""} {set image [$field.glyphs itemcget glyphs -image]}
            $layer delete glyphs
            $layer create image 0 0 -anchor nw -image $image -tags glyphs
        }
        $layer delete insertion
        if {$show} {
            $layer create rectangle $cx $cy $right $bottom -fill $ink -outline {} -tags insertion
        }
    }
    if {$show} {flash $field 1}
}

bind PMEditor <Destroy> {pmEditor::detach %W}
bind PMEditor <FocusIn> {pmEditor::queue %W focus}
bind PMEditor <FocusOut> {pmEditor::queue %W refresh}
bind PMEditor <KeyPress> {if {[pmEditor::key %W %K %s]} {break}}
foreach event {<<Paste>> <<Cut>> <<Clear>> <<Undo>> <<Redo>> <<SelectAll>>} {
    bind PMEditor $event {pmEditor::queue %W type}
}
bind PMEditor <<TkStartIMEMarkedText>> {
    set ::pmEditor::composing(%W) 1
    pmEditor::hide %W
}
bind PMEditor <<TkClearIMEMarkedText>> {
    unset -nocomplain ::pmEditor::composing(%W)
    pmEditor::queue %W focus
}
