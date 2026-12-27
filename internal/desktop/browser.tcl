# PMApp supplies a toolbar, a status bar and an owner-drawn browser pane.
# Keep the address in its own entry so paths containing spaces remain literal.
proc browserTools {drives add x y w h right labelX labelW} {
    if {"browserFont" ni [font names]} {
        font create browserFont -family Arial
    }

    # A preceding PM dialog can leave the font or status bar in this interpreter.
    if {![winfo exists .fileStatus]} {
        canvas .fileStatus -background $::face -height [px 20] -highlightthickness 0
    }

    if {![winfo exists .pmPopup]} {
        canvas .pmPopup -highlightthickness 0 -background $::face -takefocus 1

        # The File Browser menu accepts VK_ENTER for both Return keys.
        foreach key {Escape space Left Up Right Down Return KP_Enter} {
            set symbol [expr {$key eq "Return" ? "KP_Enter" : $key}]
            set vk [dict get $::pmVirtualKeys $symbol]

            bind .pmPopup <$key> "post popupKey $vk; break"
        }

        bind . <ButtonPress-1> {
            if {[winfo exists .pmPopup] && [winfo ismapped .pmPopup] &&
                ![string match .pmParent* "%W"] && "%W" ni {.pmPopup .tools.gpi .paper.view}} {
                post dismissPopup
            }
        }
    }
    # Layout changes can add PM buttons without recreating the frame.
    if {[winfo exists .tools.address]} {
        place configure .tools.address -x [px $x] -y [px $y] -width [px $w] -height [px $h]
        set ::dropRegion [list [px [expr {$x+$w}]] [px $y] [px $right] [px [expr {$y+$h}]]]
        return
    }
    font configure browserFont -size -[px 12]
    .paper.view configure -background $::face
    enableResizeZone .fileStatus
    .fileStatus configure -height [px 20]
    canvas .tools.gpi -highlightthickness 0 -background $::face
    place .tools.gpi -bordermode outside -x 0 -y 0 -relwidth 1 -relheight 1
    lower .tools.gpi
    pack forget .fileStatus
    pack .fileStatus -side bottom -fill x
    # Host-only actions belong to the system menu. Leave the app toolbar intact.
    .system insert 4 command -label $drives -command {post drives}
    .system insert 5 command -label $add -command {post import}
    .system insert 6 separator
    # Only WC_ENTRYFIELD is editable. Its parent paints the frame and arrow.
    entry .tools.address -font browserFont -relief flat -highlightthickness 0 -borderwidth 0 -background white
    set ::dropRegion [list [px [expr {$x+$w}]] [px $y] [px $right] [px [expr {$y+$h}]]]
    set ::labelRegion [list [px $labelX] [px [expr {$labelX+$labelW}]]]
    bind .tools.gpi <Button-3> {
        lassign $::labelRegion l r
        if {%x >= $l && %x < $r} {
            post context [expr {int(%x/$::scale)}] [expr {int((%Y-[winfo rooty .paper.view])/$::scale)}]
        }
        break
    }
    bind .tools.gpi <Motion> {
        post move [expr {int(%x/$::scale)}] [expr {int((%y-[winfo height .tools.gpi])/$::scale)}]
    }
    bind .tools.gpi <Leave> {post move -1 -1}
    foreach view {.paper.view .tools.gpi} {
        bind $view <ButtonPress-1> {browserPress %X %Y %s}
        bind $view <B1-Motion> {browserDrag %X %Y 0}
    }
    bind .tools.gpi <ButtonRelease-1> {
        if {[browserDrag %X %Y 1]} {break}
        lassign $::labelRegion left right
        if {%x >= $left && %x < $right} {post bookmarks;break}
        lassign $::dropRegion l t r b
        if {%x >= $l && %x < $r && %y >= $t && %y < $b} {post history}
    }
    bind .tools.address <Alt-Down> {post history; break}
    bind .tools.address <F4> {post history; break}
    place .tools.address -bordermode outside -x [px $x] -y [px $y] -width [px $w] -height [px $h]
    bind .tools.address <Return> {post address; break}
    bind .tools.address <Escape> {setBrowserAddress $::browserAddress; break}
    bind . <Alt-Left> {post command 102; break}
    bind . <Alt-Right> {post command 103; break}
    bind . <F5> {post command 105; break}
    bind . <Prior> {post scroll up page; break}
    bind . <Next> {post scroll down page; break}
    bind .paper.view <MouseWheel> {post scroll [expr {%D<0 ? "down" : "up"}] line}
    bind .paper.view <Button-4> {post scroll up line}
    bind .paper.view <Button-5> {post scroll down line}
    bindClientMotion
    bind .fileStatus <Button-3> {
        post context [expr {int(%x/$::scale)}] [expr {int((%Y-[winfo rooty .paper.view])/$::scale)}]
        break
    }
    bind .paper.view <Button-3> {
        post context [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
        break
    }
    if {[tk windowingsystem] ne "win32"} {
        catch {bind . <Button-8> {post navigate 102;break}}
        catch {bind . <Button-9> {post navigate 103;break}}
    }
    bind .paper.view <ButtonRelease-1> {
        if {[browserDrag %X %Y 1]} {break}
        focus .paper.view
        set flags [expr {(%s & 1 ? 8 : 0) | (%s & 4 ? 16 : 0) | (%s & 0x20008 ? 32 : 0)}]
        post click [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}] $flags
    }
    .paper.view bind link <Enter> {.paper.view configure -cursor hand2}
    .paper.view bind link <Leave> {.paper.view configure -cursor {}}
    unset -nocomplain ::browserAddress ::statusCells
}

# Coalesce uncaptured motion on a PM client. Cancel an old sample before
# a button press or a change of surface can target a different window.
proc cancelClientMotion {} {
    if {[info exists ::clientTimer]} {
        after cancel $::clientTimer
        unset ::clientTimer
    }
}

proc bindClientMotion {} {
    bind .paper.view <Motion> {
        set ::clientPoint [list [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]]
        if {![info exists ::clientTimer]} {
            set ::clientTimer [after 20 {unset ::clientTimer;post move {*}$::clientPoint}]
        }
    }
    bind .paper.view <Leave> {
        cancelClientMotion
        post move -1 -1
    }
}

# Keep at most one timer per captured arrow or shaft. The runtime decides
# when to pause a repeat, including when the slider reaches the pointer.
proc armScroll {delay {left {}}} {
    if {$left ne ""} {
        set ::frameScrollLeft $left
    }
    if {$delay > 0 && [info exists ::dragOrigin] && $::dragging} {
        if {![info exists ::scrollTask]} {
            set ::scrollTask [after $delay {unset ::scrollTask; post repeatScroll}]
        }
    } elseif {[info exists ::scrollTask]} {
        after cancel $::scrollTask
        unset ::scrollTask
    }
}

# A menu or a focus change can take the release away from the client.
# Complete a captured gesture at its last position without inventing a click.
proc finishClientPress {} {
    cancelClientMotion

    if {[info exists ::dialogPress]} {
        unset ::dialogPress
        post press -1 -1
    }

    if {![info exists ::dragOrigin]} {return}

    if {$::dragging} {
        post drag {*}$::dragLast 1
    }

    unset ::dragOrigin ::dragLast
    armScroll 0
}

# Coordinates relative to the client stay valid across child boundaries.
proc browserPress {x y state} {
    finishClientPress
    set ::dragOrigin [list [expr {int(($x-[winfo rootx .paper.view])/$::scale)}] \
        [expr {int(($y-[winfo rooty .paper.view])/$::scale)}] \
        [expr {($state & 1 ? 8 : 0) | ($state & 4 ? 16 : 0) | ($state & 0x20008 ? 32 : 0)}]]
    set ::dragging 0
    lassign $::dragOrigin sx sy
    set ::dragLast [list $sx $sy]

    if {[info exists ::frameScrollWidth] && $::frameScrollWidth > 0 &&
        [info exists ::frameScrollLeft] && $sx >= $::frameScrollLeft && $sy >= 0} {
        set ::dragging 1
        post beginDrag {*}$::dragOrigin
    }
}

proc browserDrag {x y done} {
    # A press outside an open menu closes it. Its release can reach this pane.
    if {![info exists ::dragOrigin]} {return $done}

    set x [expr {int(($x-[winfo rootx .paper.view])/$::scale)}]
    set y [expr {int(($y-[winfo rooty .paper.view])/$::scale)}]
    lassign $::dragOrigin sx sy
    if {!$::dragging && (abs($x-$sx) >= 3 || abs($y-$sy) >= 3)} {
        set ::dragging 1
        post beginDrag {*}$::dragOrigin
    }

    set ::dragLast [list $x $y]

    if {$::dragging} {post drag $x $y $done}

    if {$done} {
        unset ::dragOrigin ::dragLast
        armScroll 0
    }

    return $::dragging
}

proc browserCursor {shape} {
    set cursor {}
    if {$shape eq "ew-resize"} {set cursor sb_h_double_arrow}
    if {$shape eq "ns-resize"} {set cursor sb_v_double_arrow}
    foreach view {.tools.gpi .paper.view} {
        if {$cursor ne "" || [$view cget -cursor] in {sb_h_double_arrow sb_v_double_arrow}} {
            $view configure -cursor $cursor
        }
    }
}

proc setBrowserAddress {path} {
    set ::browserAddress $path
    .tools.address delete 0 end
    .tools.address insert 0 $path
    .tools.address xview end
}

# Render the current snapshot only. All hit testing is delegated to the EXE.
proc browserPaint {path} {
    if {![info exists ::browserAddress] || $path ne $::browserAddress} {
        setBrowserAddress $path
    }
    .paper.view delete guest
    set ::formFields {}
    .fileStatus delete all
    .tools.gpi delete all
}

# One vector transfer per canvas. PM colours and extents are already resolved.
proc paintMarks {c args} {
    foreach {x y w h ink dots} $args {
        set x1 [px $x]
        set y1 [px $y]
        set x2 [px [expr {$x+$w}]]
        set y2 [px [expr {$y+$h}]]
        if {$dots} {
            # Tk dash lengths are physical pixels. Round each PM dot on
            # the same logical grid as its expansion box at fractional DPI.
            for {set i 0} {$i < max($w,$h)} {incr i 2} {
                set dx [expr {$x+($w>1 ? $i : 0)}]
                set dy [expr {$y+($h>1 ? $i : 0)}]
                $c create rectangle [px $dx] [px $dy] [px [expr {$dx+1}]] [px [expr {$dy+1}]] -fill $ink -outline {} -tags guest
            }
        } else {
            $c create rectangle $x1 $y1 $x2 $y2 -fill $ink -outline {} -tags guest
        }
    }
}

# Re-arm only after a new guest timer request or a delivered tick.
proc pointerTimer {handle serial delay} {
    if {[info exists ::pointerSerial] && $serial == $::pointerSerial} {return}
    if {[info exists ::pointerTask]} {after cancel $::pointerTask}
    set ::pointerSerial $serial
    if {$serial} {set ::pointerTask [after $delay [list post pointerTimeout $handle $serial]]}
}

proc popupMotion {widget handle x y} {
    set ::popupPoint [list $handle [expr {int($x/$::scale)}] [expr {int([$widget canvasy $y]/$::scale)}]]
    if {![info exists ::moveTimer]} {
        set ::moveTimer [after 16 {unset ::moveTimer;post popupMove {*}$::popupPoint}]
    }
    if {[info exists ::edgeTask]} {after cancel $::edgeTask}
    set delta [expr {$y < 12 ? -1 : ($y > [winfo height $widget]-12 ? 1 : 0)}]
    if {$delta && [winfo ismapped $widget] && [$widget yview] ne "0.0 1.0"} {
        set old [$widget yview]
        $widget yview scroll $delta units
        if {$old ne [$widget yview]} {
            set ::edgeTask [after 80 [list popupMotion $widget $handle $x $y]]
        }
    }
}

proc positionMenu {widget handle x y w h} {
    set width [winfo width .paper.view]
    set height [winfo height .paper.view]
    set left [expr {max(0, min([px $x],$width-[px $w]))}]
    set top [expr {max(-[px 8], min([px $y],$height-[px $h]))}]
    set bounds [list $handle $left $top [px $w] [px $h] $height]
    set newlyMapped [expr {[winfo manager $widget] eq ""}]
    if {!$newlyMapped && [info exists ::menuBounds($widget)] && $::menuBounds($widget) eq $bounds} {
        return
    }
    set ::menuBounds($widget) $bounds
    $widget configure -scrollregion [list 0 0 [px $w] [px $h]] -yscrollincrement [px 8]
    if {![info exists ::level($widget)] || $::level($widget) != $handle} {
        set ::level($widget) $handle
        $widget yview moveto 0
    }
    bind $widget <Motion> [list popupMotion %W $handle %x %y]
    bind $widget <Leave> {if {[info exists ::edgeTask]} {after cancel $::edgeTask}}
    bind $widget <ButtonRelease-1> [list popupPress popupClickAt %W $handle %x %y]
    bind $widget <Button-3> [list popupPress popupContextAt %W $handle %x %y]
    bind $widget <MouseWheel> {%W yview scroll [expr {%D > 0 ? -3 : 3}] units;break}
    place $widget -in .paper.view -x $left -y $top -width [px $w] -height [expr {min([px $h],$height-$top)}]
    if {$newlyMapped} {raise $widget}
}

# Cancel deferred motion before the guest replaces the layer under the pointer.
# Both buttons use the logical position in the full, potentially scrolled menu.
proc popupPress {action widget handle x y} {
    if {[info exists ::moveTimer]} {
        after cancel $::moveTimer
        unset ::moveTimer
    }

    if {[info exists ::edgeTask]} {
        after cancel $::edgeTask
        unset ::edgeTask
    }

    post $action $handle [expr {int($x/$::scale)}] [expr {int([$widget canvasy $y]/$::scale)}]
}

# Match the popup to the PM desktop child, including the small overlap with
# its toolbar. The guest controls which entry has the selection highlight.
proc popupLevel {name x y w h handle} {
    if {![winfo exists $name]} {
        canvas $name -highlightthickness 0 -background $::face
    }
    positionMenu $name $handle $x $y $w $h
}

# Replace the pixels of a single retained item in one operation. The
# viewport and its scroll offset survive hover updates and cascades.
proc paintPopup {name data} {
    set img popupPhoto$name
    if {![llength [info commands $img]]} {
        image create photo $img
    }
    $img configure -data $data -format png
    if {[$name find withtag layer] eq ""} {
        $name delete all
        $name create image 0 0 -anchor nw -image $img -tags layer
    }
}

proc trimPopups {count} {
    if {[info exists ::popupCount]} {
        for {set i $count} {$i < $::popupCount} {incr i} {
            set widget [expr {$i ? ".pmParent$i" : ".pmPopup"}]
            if {[winfo exists $widget]} {place forget $widget}
            unset -nocomplain ::level($widget) ::menuBounds($widget)
        }
    }
    set ::popupCount $count
}

proc placePopup {count handle serial delay} {
    set opening [expr {![info exists ::popupCount] || !$::popupCount}]
    trimPopups $count
    if {![info exists ::popupSerial] || $serial != $::popupSerial || $handle != $::popupHandle} {
        if {[info exists ::popupTimer]} {after cancel $::popupTimer}
        set ::popupHandle $handle
        set ::popupSerial $serial
        if {$serial} {set ::popupTimer [after $delay [list post popupTimeout $handle $serial]]}
    }
    if {$opening} {focus .pmPopup}
}

proc hidePopup {} {
    if {[info exists ::edgeTask]} {after cancel $::edgeTask}
    if {[info exists ::moveTimer]} {after cancel $::moveTimer; unset ::moveTimer}
    if {[info exists ::popupTimer]} {after cancel $::popupTimer}
    unset -nocomplain ::popupSerial ::popupHandle
    trimPopups 0
    if {[focus] eq ".pmPopup"} {focus .tools.address}
}

# Standard PM frames share one host surface and remain selectable by handle.
proc frameEntry {handle index title} {
    if {$index == 1} {
        set ::activeFrame $handle
        .system insert end separator
    }
    .system insert end radiobutton -label "$index   $title" -variable ::activeFrame \
        -value $handle -command [list post activateFrame $handle]
}

# Drop-down menus are created from the live WinLoadMenu instance.
proc beginContext {handle} {
    if {[info exists ::contextHandle] && $::contextHandle == $handle} {return 0}
    set ::contextHandle $handle
    destroy .pmContext
    array unset ::itemState
    menu .pmContext -tearoff 0
    return 1
}

proc unmapContext {handle} {
    if {[info exists ::contextHandle] && $::contextHandle == $handle} {
        unset ::contextHandle
        after idle [list post dismissContext $handle]
    }
}

proc showContext {x y handle} {
    set left [expr {[winfo rootx .paper.view]+[px $x]}]
    set top [expr {[winfo rooty .paper.view]+[px $y]}]
    if {$::native} {
        bind .pmContext <Unmap> [list unmapContext $handle]
        tk_popup .pmContext $left $top
    } else {
        pmMenu::contextAt $handle $left $top
    }
}

# Retain edit widgets and focus across guest paints. Only numeric handles
# are put on the event queue. Go reads the text using literal Tcl arguments.
proc browserField {id x y w h text selected combo listboxMode painted editable readOnly args} {
    set field .paper.view.f$id
    lappend ::formFields $field
    if {![winfo exists $field]} {
        if {$listboxMode} {
            listbox $field -font browserFont -exportselection 0 -highlightthickness 0 -borderwidth 1
            bind $field <<ListboxSelect>> [list chooseRow $field $id]
        } elseif {$combo} {
            ttk::combobox $field -font browserFont
            bind $field <<ComboboxSelected>> [list chooseField $field $id]
        } else {
            entry $field -font browserFont -relief sunken -borderwidth 1 -highlightthickness 0 -readonlybackground white
        }

        if {$painted && !$listboxMode} {
            bind $field <FocusOut> [list after idle [list finishEditor $field $id]]
            bind $field <Escape> {cancelEditor %W; break}
            bind $field <Return> {focus .; break}
        } elseif {!$combo} {
            bind $field <FocusOut> [list post field $id -1]
            bind $field <Return> [list post field $id -1]
        }
    }

    if {$listboxMode} {
        $field configure -relief sunken -background white -foreground black \
            -selectbackground $::blue -selectforeground white -selectborderwidth 0 -activestyle dotbox
        if {[$field get 0 end] ne $args} {
            $field delete 0 end
            $field insert end {*}$args
        }
        $field selection clear 0 end
        if {$selected >= 0} {
            $field selection set $selected
            $field see $selected
        }
    } elseif {$combo} {
        $field configure -values $args -state [expr {$editable && !$readOnly ? "normal" : "readonly"}]
        if {$readOnly || [focus] ne $field} {
            if {$selected >= 0 && $selected < [llength $args] && [lindex $args $selected] eq $text} {
                $field current $selected
            } else {
                $field set $text
            }
        }
    } else {
        # Guest text can still change after the user has selected a protected entry.
        if {($readOnly || [focus] ne $field) && [$field get] ne $text} {
            $field configure -state normal
            $field delete 0 end
            $field insert 0 $text
        }
        $field configure -state [expr {$readOnly ? "readonly" : "normal"}]
    }

    if {$painted && !$listboxMode} {
        dict set ::fieldRects $field [list [px $x] [px $y] [px $w] [px $h] $combo $editable $text]

        if {[focus] ne $field && ![winfo ismapped $field]} {
            return
        }
    }

    place $field -x [px $x] -y [px $y] -width [px $w] -height [px $h]
}

# PM paints the idle control. Map a native editor only during an interaction.
proc activateEditor {x y} {
    if {![info exists ::fieldRects]} {return 0}

    dict for {field rect} $::fieldRects {
        lassign $rect left top width height combo editable text

        if {$x < $left || $x >= $left+$width || $y < $top || $y >= $top+$height} {
            continue
        }

        if {![winfo exists $field]} {continue}

        place $field -x $left -y $top -width $width -height $height
        raise $field
        update idletasks
        focus $field

        if {$combo && (!$editable || $x >= $left+$width-[px 17])} {
            ttk::combobox::Post $field
        } else {
            $field icursor @[expr {$x-$left}]
        }

        return 1
    }

    return 0
}

# Preserve a pending entry across nested message loops. On Windows the
# widget survives. Other hosts rebuild it when the original dialog returns.
proc suspendEditor {} {
    syncCaret 0

    set field [focus]

    if {![info exists ::fieldRects] || ![dict exists $::fieldRects $field]} {
        return {}
    }

    lassign [dict get $::fieldRects $field] x y w h combo editable original
    set first -1
    set last -1

    if {[$field selection present]} {
        set first [$field index sel.first]
        set last [$field index sel.last]
    }

    set ::suspendedField $field

    return [list $field $original [$field get] [$field index insert] $first $last]
}

# Restore only a matching control whose value the guest has not changed.
# The saved text stays literal data, including any Tcl metacharacters.
proc restoreEditor {state} {
    unset -nocomplain ::suspendedField
    lassign $state field original draft cursor first last

    if {![winfo exists $field] || ![dict exists $::fieldRects $field]} {
        return
    }

    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {$original ne $text} {
        return
    }

    if {[$field get] ne $draft && [$field cget -state] eq "normal"} {
        $field delete 0 end
        $field insert 0 $draft
    }

    place $field -x $x -y $y -width $w -height $h
    raise $field

    # X11 cannot focus a newly reconstructed editor before Tk maps it.
    if {![winfo viewable $field]} {
        update idletasks
    }

    focus $field
    $field selection clear
    $field icursor $cursor

    if {$first >= 0} {
        $field selection range $first $last
    }
}

# Closing a popup returns focus to its editor. Keep typed text until the
# user commits it or explicitly cancels it with Escape.
proc finishEditor {field id} {
    if {[info exists ::suspendedField] && $::suspendedField eq $field} {return}
    if {![winfo exists $field] || ![dict exists $::fieldRects $field]} {return}
    if {[focus] eq $field || [string match "$field.*" [focus]]} {return}

    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {[winfo ismapped $field] && (!$combo || $editable) && [$field get] ne $text} {
        set ::pendingText($field) [$field get]
        post field $id -1
    }

    place forget $field
}

# An earlier click may repaint the form before its edit notification arrives.
# Keep the committed value separate from the widget's next displayed value.
proc takeFieldText {field} {
    if {![info exists ::pendingText($field)]} {return [$field get]}

    set value $::pendingText($field)
    unset ::pendingText($field)

    return $value
}

proc cancelEditor {field} {
    if {![dict exists $::fieldRects $field]} {return}

    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {$combo} {
        $field set $text
    } else {
        $field delete 0 end
        $field insert 0 $text
    }

    place forget $field
    focus .
}

proc chooseRow {field id} {
    set row [$field curselection]
    if {$row ne ""} {post field $id $row}
}

proc chooseField {field id} {
    post field $id [$field current]

    if {[dict exists $::fieldRects $field]} {
        place forget $field
        focus .
    }
}

proc finishFields {} {
    foreach w [winfo children .paper.view] {
        if {[string match .paper.view.f* $w] && $w ni $::formFields} {
            unset -nocomplain ::pendingText($w)

            if {[info exists ::suspendedField] && $::suspendedField eq $w} {
                unset ::suspendedField
            }

            destroy $w
        }
    }
}

proc browserIcon {canvas x y name tag} {
    $canvas create image [px $x] [px $y] -image $name -anchor nw -tags [list guest $tag]
}

# Keep the session drive and all mounted roots available for switching.
proc drivePicker {letters title mount hint cancel} {
    set ::driveChoice ""
    toplevel .drives
    transientWindow .drives
    wm title .drives $title
    wm protocol .drives WM_DELETE_WINDOW {set ::driveChoice ""}
    frame .drives.roots
    set n 0
    foreach letter [split $letters ""] {
        ttk::button .drives.roots.b$n -text "$letter:\\" -width 5 -command [list set ::driveChoice $letter]
        grid .drives.roots.b$n -column [expr {$n%6}] -row [expr {$n/6}] -padx 2 -pady 2
        incr n
    }
    pack .drives.roots -anchor w -padx 10 -pady 10
    set free {}
    foreach letter [split DEFGHIJKLMNOPQRSTUVWXYZ ""] {
        if {[string first $letter $letters]<0} {lappend free "$letter:"}
    }
    if {[llength $free]} {
        ttk::label .drives.hint -text $hint
        pack .drives.hint -anchor w -padx 10
        ttk::combobox .drives.letter -state readonly -values $free -width 4
        .drives.letter current 0
        ttk::button .drives.mount -text $mount -command {set ::driveChoice "mount [string index [.drives.letter get] 0]"}
        pack .drives.letter .drives.mount -side left -padx 8 -pady 10
    }
    ttk::button .drives.cancel -text $cancel -command {set ::driveChoice ""}
    pack .drives.cancel -side right -padx 10 -pady 10
    bind .drives <Escape> {set ::driveChoice ""}
    wm geometry .drives +[expr {[winfo rootx .]+30}]+[expr {[winfo rooty .]+60}]
    tkwait visibility .drives
    grab .drives
    focus .drives
    vwait ::driveChoice
    destroy .drives
    focus .
    return $::driveChoice
}
