# PMApp supplies a toolbar, a status bar and an owner-drawn browser pane.
# Keep the address in its own entry so paths containing spaces remain literal.

# Import copies a host-selected document into the private drive. It does
# not issue an application command or dismiss a pending PM file dialog.
proc hostImport {caption} {
    $::hostMenu insert $::hostOffset separator
    $::hostMenu insert $::hostOffset command -label $caption -command {post import}
}

proc browserTools {drives add x y w h right labelX labelW} {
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
    }
    # Layout changes can add PM buttons without recreating the frame.
    if {[winfo exists .tools.address]} {
        place configure .tools.address -x [px $x] -y [px $y] -width [px $w] -height [px $h]
        set ::dropRegion [list [px [expr {$x+$w}]] [px $y] [px $right] [px [expr {$y+$h}]]]
        return
    }
    font configure browserFont -size -[px $::pmFontEm]
    .paper.view configure -background $::face
    enableResizeZone .fileStatus
    .fileStatus configure -height [px 20]
    canvas .tools.gpi -highlightthickness 0 -background $::face
    place .tools.gpi -bordermode outside -x 0 -y 0 -relwidth 1 -relheight 1
    lower .tools.gpi
    pack forget .fileStatus
    pack .fileStatus -side bottom -fill x
    # Host-only actions belong to the system menu. Leave the app toolbar intact.
    $::hostMenu insert $::hostOffset separator
    $::hostMenu insert $::hostOffset command -label $add -command {post import}
    $::hostMenu insert $::hostOffset command -label $drives -command {post drives}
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
    bindClientMotion
    bind .fileStatus <Button-3> {
        post context [expr {int(%x/$::scale)}] [expr {int((%Y-[winfo rooty .paper.view])/$::scale)}]
        break
    }
    if {[tk windowingsystem] ne "win32"} {
        catch {bind . <Button-8> {post navigate 102;break}}
        catch {bind . <Button-9> {post navigate 103;break}}
    }
    bind .paper.view <ButtonRelease-1> {
        if {[browserDrag %X %Y 1]} {break}
        if {[activateEditor %x %y]} {break}
        focus .paper.view
        set flags [pointerFlags %s]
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

# Tk 9 sends high-resolution trackpad motion separately from mouse wheels.
# Entry fields sit above the client. Route vertical gestures there as well,
# leaving list boxes to scroll their own rows with Tk's standard bindings.
proc bindClientWheel {widget} {
    bind $widget <MouseWheel> {clientWheel %D; break}
    if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
        bind $widget <TouchpadScroll> {clientTouchpad %D; break}
    }
    if {[tk windowingsystem] eq "x11"} {
        bind $widget <Button-4> {clientWheel 1; break}
        bind $widget <Button-5> {clientWheel -1; break}
    }
}

# Coalesce a queued direction while the guest is still painting. A physical
# wheel detent is one PM line whether the host sends 1 or 120 units.
proc clientWheel {delta {horizontal 0}} {
    if {!$delta} {return}
    set direction [expr {$delta < 0 ? "down" : "up"}]
    set action [list scroll $direction line]
    if {$horizontal} {lappend action horizontal}
    if {[lindex $::pending end] ne $action} {post {*}$action}
}

# Convert precise device motion to PM line commands. Count an initial flick
# immediately, then accumulate short deltas over roughly one text line.
proc clientTouchpad {packed} {
    lassign [tk::PreciseScrollDeltas $packed] dx dy
    set delta $dy
    set horizontal 0
    if {[info exists ::scrollBox]} {
        foreach {left top width height} $::scrollBox {
            if {$width > $height && abs($dx) > abs($dy)} {
                set delta $dx
                set horizontal 1
            }
        }
    }
    if {!$delta} {return}
    set now [clock milliseconds]
    # A pause of 160 ms separates flicks while keeping successive touchpad
    # updates together. Each further line spans 14 logical PM pixels.
    set gestureGap 160
    set line [px 14]
    if {![info exists ::wheelLast] || $now-$::wheelLast > $gestureGap ||
        ![info exists ::wheelHorizontal] || $horizontal != $::wheelHorizontal ||
        ($delta > 0) != ($::wheelDelta > 0)} {
        set ::wheelDistance 0
        clientWheel $delta $horizontal
    } else {
        incr ::wheelDistance [expr {abs($delta)}]
        if {$::wheelDistance >= $line} {
            set ::wheelDistance [expr {$::wheelDistance % $line}]
            clientWheel $delta $horizontal
        }
    }
    set ::wheelLast $now
    set ::wheelDelta $delta
    set ::wheelHorizontal $horizontal
}

# Keep at most one timer per captured arrow or shaft. The runtime decides
# when to pause a repeat, including when the slider reaches the pointer.
proc armScroll {delay args} {
    if {[llength $args]} {set ::scrollBox $args}
    if {$delay > 0 && [info exists ::dragOrigin] && $::dragging} {
        if {![info exists ::scrollTask]} {
            set ::scrollTask [after $delay {unset ::scrollTask; post repeatScroll}]
        }
    } elseif {[info exists ::scrollTask]} {
        after cancel $::scrollTask
        unset ::scrollTask
    }
}

# The file pane can have a horizontal or a vertical PM child. It need
# not reach either edge of the surrounding frame.
proc overScroll {x y} {
    if {![info exists ::scrollBox]} {return 0}
    foreach {left top width height} $::scrollBox {
        if {$x >= $left && $x < $left+$width && $y >= $top && $y < $top+$height} {return 1}
    }
    return 0
}

# A menu or a focus change can take the release away from the client.
# Complete a captured gesture at its last position without inventing a click.
proc finishClientPress {} {
    cancelClientMotion
    unset -nocomplain ::doublePress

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

# Translate the Tk state mask into PM KC_SHIFT, KC_CTRL and KC_ALT.
proc pointerFlags {state} {
    set tkShift 1
    set tkControl 4
    # Windows Tk reports Alt as 0x20000 and X11 uses Mod1 (0x08).
    set tkAlt 0x20008
    set kcShift 8
    set kcCtrl 16
    set kcAlt 32
    set flags 0

    if {$state & $tkShift} {set flags [expr {$flags | $kcShift}]}
    if {$state & $tkControl} {set flags [expr {$flags | $kcCtrl}]}
    if {$state & $tkAlt} {set flags [expr {$flags | $kcAlt}]}
    return $flags
}

# Coordinates relative to the client stay valid across child boundaries.
proc browserPress {x y state} {
    finishClientPress
    set ::dragOrigin [list [expr {int(($x-[winfo rootx .paper.view])/$::scale)}] \
        [expr {int(($y-[winfo rooty .paper.view])/$::scale)}] \
        [pointerFlags $state]]
    set ::dragging 0
    lassign $::dragOrigin sx sy
    set ::dragLast [list $sx $sy]

    if {[overScroll $sx $sy]} {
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
    # Scale a single PM pel once per batch to avoid alternating rule weights.
    set hairline 1
    set stroke [px $hairline]
    foreach {x y w h ink dots disk triangle} $args {
        set x1 [px $x]
        set y1 [px $y]
        set x2 [px [expr {$x+$w}]]
        set y2 [px [expr {$y+$h}]]
        # Thin PM rules are strokes. Their weight must not depend on
        # whether the start coordinate is odd at 150 percent.
        if {$w == $hairline} {set x2 [expr {$x1+$stroke}]}
        if {$h == $hairline} {set y2 [expr {$y1+$stroke}]}
        if {$triangle ne ""} {
            set vertices [lmap n $triangle {px $n}]
            $c create polygon {*}$vertices -fill $ink -outline {} -tags {guest arrow}
        } elseif {$disk} {
            $c create oval $x1 $y1 $x2 $y2 -fill $ink -outline {} -tags {guest disk}
        } elseif {$dots} {
            # Position dots on the PM grid and keep a constant device weight.
            for {set i 0} {$i < max($w,$h)} {incr i 2} {
                set dx [expr {$x+($w>1 ? $i : 0)}]
                set dy [expr {$y+($h>1 ? $i : 0)}]
                set left [px $dx]
                set top [px $dy]
                $c create rectangle $left $top [expr {$left+$stroke}] [expr {$top+$stroke}] \
                    -fill $ink -outline {} -tags guest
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
    if {$opening} {
        watchDropDown .
        focus .pmPopup
    }
}

proc hidePopup {} {
    if {[info exists ::edgeTask]} {after cancel $::edgeTask}
    if {[info exists ::moveTimer]} {after cancel $::moveTimer; unset ::moveTimer}
    if {[info exists ::popupTimer]} {after cancel $::popupTimer}
    unset -nocomplain ::popupSerial ::popupHandle
    trimPopups 0
    if {[focus] eq ".pmPopup"} {focus .tools.address}
}

# Replace only the document list. The other system commands stay in place.
proc clearFrameEntries {} {
    if {[info exists ::frameListStart]} {
        .system delete $::frameListStart end
        unset ::frameListStart ::activeFrame
    }
}

# Keep the system menu linked to the real PM handles, even for sibling windows.
proc frameEntry {handle index title} {
    if {$index == 1} {
        set ::activeFrame $handle
        set ::frameListStart [expr {[.system index end]+1}]
        .system add separator
    }
    .system add radiobutton -label "$index   $title" -variable ::activeFrame \
        -value $handle -command [list post activateFrame $handle]
}

# Drop-down menus are created from the live WinLoadMenu instance.
proc beginContext {handle} {
    if {[info exists ::contextHandle] && $::contextHandle == $handle} {return 0}
    set ::contextHandle $handle
    destroy .pmContext
    array unset ::pmMenu::popupID
    array unset ::menuDefault .pmContext*
    array unset ::itemState
    menu .pmContext -tearoff 0
    return 1
}

# A submenu can replace its placeholder during WM_INITMENU. Retain the
# mapped panel and remeasure once after all rows have been installed.
proc resetContextBranch {menu} {
    if {![winfo exists $menu]} {return 0}
    foreach child [winfo children $menu] {destroy $child}
    $menu delete 0 end
    pmMenu::updateRow $menu 0 1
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

# Keep the PM combo chrome on the canvas. The active editor covers only
# its text, and the list stays in the PM frame even on Aqua.
proc comboStyle {field} {
    if {$::native} {
        $field configure -style TCombobox
        bindtags $field [list $field TCombobox . all]
        foreach key {Down F4} {bind $field <$key> {}}
        return
    }

    if {"PM.field" ni [ttk::style element names]} {
        ttk::style element create PM.field from default field
        ttk::style layout PM.TCombobox {
            PM.field -sticky nswe -children {Combobox.textarea -sticky nswe}
        }
    }
    ttk::style configure PM.TCombobox -fieldbackground white -foreground black \
        -borderwidth 0 -selectbackground $::blue -selectforeground white
    $field configure -style PM.TCombobox
    bindtags $field [list $field TEntry . all]
    foreach key {Down F4} {bind $field <$key> {openChoices %W; break}}
}

# Intercept presses before widget and class bindings. An Aqua grab can
# leave a sibling entry or canvas handling the release of an outside click.
proc watchDropDown {widget} {
    set tags [bindtags $widget]
    if {"PmDropDown" ni $tags} {bindtags $widget [linsert $tags 0 PmDropDown]}
    foreach child [winfo children $widget] {
        if {[winfo toplevel $child] eq "." && [winfo ismapped $child] &&
            ![string match .pmChoices* $child] && ![string match .pmParent* $child] &&
            $child ne ".pmPopup"} {
            watchDropDown $child
        }
    }
}

# Suppress both halves of the dismissing click. A new press also clears
# stale state if the previous release went to a different application.
proc dismissDropDown {} {
    if {[info exists ::choiceField]} {
        closeChoices
        return 1
    }
    if {[info exists ::popupHandle] && [winfo ismapped .pmPopup] && !$::pmMenu::count} {
        post dismissPopup
        return 1
    }
    return 0
}

bind PmDropDown <ButtonPress> {
    unset -nocomplain ::dismissPress
    if {[dismissDropDown]} {
        set ::dismissPress [list %W %b]
        break
    }
}
bind PmDropDown <ButtonRelease> {
    if {[info exists ::dismissPress] && $::dismissPress eq [list %W %b]} {
        unset ::dismissPress
        break
    }
}

# Outside clicks, Escape and theme changes discard an unconfirmed row.
proc closeChoices {{commit 0}} {
    if {![info exists ::choiceField]} {return}
    set field $::choiceField
    unset ::choiceField
    set row [.pmChoices.rows curselection]
    destroy .pmChoices
    if {![winfo exists $field]} {return}

    if {$commit && $row ne ""} {
        $field current $row
        event generate $field <<ComboboxSelected>>
    } elseif {[winfo ismapped $field]} {
        focus $field
    } else {
        focus .paper.view
    }
}

# The guest owns the item order and selection. A list can open above its
# field near the bottom of the client, including after a PM scale change.
proc openChoices {field} {
    closeChoices
    set items [$field cget -values]
    if {![llength $items]} {return}
    # Tk can return either an empty string or -1 for an unmatched draft.
    # Keep the list unselected until the user actually chooses a row.
    set index [$field current]
    set selected [expr {[string is integer -strict $index] && $index >= 0 && $index < [llength $items]}]
    lassign [dict get $::fieldRects $field] left top width height
    set left [expr {$left+[winfo x .paper.view]+[winfo x .paper]}]
    set top [expr {$top+[winfo y .paper.view]+[winfo y .paper]}]
    set rowHeight [expr {[font metrics browserFont -linespace]+1}]
    set below [expr {[winfo height .]-$top-$height}]
    # A ten-row popup keeps long font lists scrollable within the owner.
    # Reserve two screen pixels per edge for the inset list border.
    set maxRows 10
    set edge 2
    set rows [expr {max(1,min($maxRows,[llength $items],(max($below,$top)-2*$edge)/$rowHeight))}]
    set ::choiceField $field
    frame .pmChoices -background black -borderwidth 1 -relief flat
    set list .pmChoices.rows
    listbox $list -font browserFont -exportselection 0 -highlightthickness 0 \
        -borderwidth 0 -height $rows -background white -foreground black \
        -selectbackground $::blue -selectforeground white -selectborderwidth 0 -activestyle none
    $list insert end {*}$items
    if {$rows < [llength $items]} {
        # NULLHANDLE identifies an expanded combo instead of a standalone list.
        set comboListHandle 0
        pmListScroll .pmChoices.bar $list $comboListHandle
        pack .pmChoices.bar -side right -fill y
    }
    pack $list -fill both -expand 1
    set h [expr {[winfo reqheight $list]+$edge}]
    set y [expr {$h <= $below ? $top+$height : $top-$h}]
    place .pmChoices -bordermode outside -x $left -y $y -width $width -height $h
    raise .pmChoices
    update idletasks

    if {![winfo exists $list] || ![info exists ::choiceField] || $::choiceField ne $field} {return}
    if {$selected} {
        $list selection set $index
        $list activate $index
        $list see $index
    } else {
        $list activate 0
    }
    bind .pmChoices <ButtonPress> {if {"%W" eq ".pmChoices"} {closeChoices; break}}
    bind $list <Motion> {
        set row [%W nearest %y]
        %W selection clear 0 end
        %W selection set $row
        %W activate $row
    }
    bind $list <ButtonRelease-1> {
        closeChoices [pmMenu::contains %W %X %Y]
        break
    }
    foreach key {Return KP_Enter} {bind $list <$key> {closeChoices 1; break}}
    foreach key {Escape F4 Tab} {bind $list <$key> {closeChoices; break}}
    if {$::fixed && [regexp {^\.paper\.view\.f([0-9]+)$} $field -> id]} {
        bindDialogTab $list $id
    }
    bindtags $list [list $list Listbox]
    watchDropDown .
    focus $list
}

# The list keeps its keyboard and wheel behavior. The shared PM scrollbar
# owns the pixels, hit tests and repeat intervals, including at fractional DPI.
proc pmListScroll {bar list handle} {
    set serial [incr ::choiceSerial]
    set photo [image create photo]
    set ::choiceLists($serial) [list $bar $list $photo $handle]
    canvas $bar -width [px $::choiceBarWidth] -height 1 -highlightthickness 0 \
        -borderwidth 0 -background $::face -takefocus 0
    $bar create image 0 0 -image $photo -anchor nw
    bind $bar <Destroy> [list removeChoiceBar $serial]
    bind $bar <Configure> [list choiceInput $serial paint]
    bind $bar <ButtonPress-1> "choiceInput $serial press %x %y; break"
    bind $bar <B1-Motion> "choiceInput $serial drag %x %y; break"
    bind $bar <ButtonRelease-1> "choiceInput $serial release %x %y; break"
    bind $bar <MouseWheel> "event generate $list <MouseWheel> -delta %D; break"
    if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
        bind $bar <TouchpadScroll> "event generate $list <TouchpadScroll> -delta %D; break"
    }
    if {[tk windowingsystem] eq "x11"} {
        foreach button {4 5} {
            bind $bar <Button-$button> "event generate $list <Button-$button>; break"
        }
    }
    $list configure -yscrollcommand [list choiceScrolled $serial]
    choiceInput $serial open
}

# A list may disappear with its parent while a press or repaint is queued.
proc removeChoiceBar {serial} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo
    unset ::choiceLists($serial)
    if {[info exists ::choiceRepeat($serial)]} {
        after cancel $::choiceRepeat($serial)
        unset ::choiceRepeat($serial)
    }
    if {[winfo exists $list]} {$list configure -yscrollcommand {}}
    image delete $photo
}

proc choiceScrolled {serial first last} {
    choiceInput $serial paint
}

# Read the live viewport when processing each event, so several queued
# presses advance from the last applied row. Ignore dismissed lists.
proc choiceInput {serial action {x 0} {y 0}} {
    if {![info exists ::choiceLists($serial)]} {return}
    post choiceBar $serial $action [expr {int(floor($x/$::scale))}] \
        [expr {int(floor($y/$::scale))}]
}

proc choiceViewport {serial} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle
    if {![winfo exists $bar] || ![winfo exists $list]} {return}
    lassign [$list yview] first last
    set total [$list size]
    # A disabled bar on an empty list still needs a nonzero viewport.
    set minimumRows 1
    set visible [expr {max($minimumRows,round(($last-$first)*$total))}]
    return [list [expr {round($first*$total)}] $visible $total \
        [expr {round([winfo height $bar]/$::scale)}] $handle]
}

proc repeatChoiceBar {serial} {
    unset -nocomplain ::choiceRepeat($serial)
    choiceInput $serial repeat
}

# A scrollbar gesture only changes the first visible row. It never accepts
# a highlighted choice or takes the keyboard focus away from the list.
proc paintChoiceBar {serial data first delay} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo
    $photo configure -data $data -format png
    if {[$list size] && [$list nearest 0] != $first} {
        $list yview $first
    }
    if {$delay > 0} {
        if {![info exists ::choiceRepeat($serial)]} {
            set ::choiceRepeat($serial) [after $delay [list repeatChoiceBar $serial]]
        }
    } elseif {[info exists ::choiceRepeat($serial)]} {
        after cancel $::choiceRepeat($serial)
        unset ::choiceRepeat($serial)
    }
}

# Route Tab through the guest order even when the native editor has focus.
# On X11 the shifted key can be a distinct keysym.
proc bindDialogTab {widget id} {
    bind $widget <Tab> "dialogTab $id 0; break"
    bind $widget <Shift-Tab> "dialogTab $id 1; break"
    catch {bind $widget <ISO_Left_Tab> "dialogTab $id 1; break"}
}

# Queue the current draft ahead of traversal. The PM owner may repaint the
# current control before the destination editor has been placed.
proc dialogTab {id reverse} {
    closeChoices
    set field .paper.view.f$id
    if {$id && [focus] eq $field} {
        focus .
        finishEditor $field $id
    }
    post dialogTab $id $reverse
}

# Only a user traversal moves host focus. Ordinary repaints keep a live draft.
proc finishTab {id} {
    if {![info exists ::tabMove]} {return}
    unset ::tabMove
    set field .paper.view.f$id
    if {$field ni $::formFields} {
        focus .
        return
    }
    if {[dict exists $::fieldRects $field]} {
        placeEditor $field
        raise $field
        update idletasks
    }
    focus $field
    if {[winfo class $field] in {Entry TCombobox}} {
        $field selection range 0 end
        $field icursor end
    }
}

# Tk adds one screen pixel between rows, even with no selection border.
# Fit the largest editor font that leaves room for every PM text row.
proc listTextFont {rowHeight} {
    if {$::native || $rowHeight <= 0} {return browserFont}
    set gap 1
    set target [expr {[px $rowHeight] - $gap}]
    if {[font metrics browserFont -linespace] <= $target} {return browserFont}
    # Tk treats a zero size as the default font size.
    set minimumPixels 1
    set size [px $::pmFontEm]
    while {$size > $minimumPixels} {
        incr size -1
        set candidate [list $::pmFamily -$size]
        if {[font metrics $candidate -linespace] <= $target} {return $candidate}
    }
    return browserFont
}

# Retain edit widgets and focus across guest paints. Only numeric handles
# are put on the event queue. Go reads the text using literal Tcl arguments.
proc browserField {id x y w h text selected combo listboxMode rowHeight painted editable readOnly multiline inPlace args} {
    set field .paper.view.f$id
    set created [expr {![winfo exists $field]}]
    if {$combo && !$::native} {set painted 1}
    lappend ::formFields $field
    if {$created} {
        if {$multiline} {
            # Logical PM insets keep glyphs clear of the entry bevel.
            set textInsetX [px 2]
            set textInsetY [px 1]
            text $field -font browserFont -relief flat -borderwidth 0 -highlightthickness 0 \
                -background white -foreground black -wrap word -undo 1 -padx $textInsetX -pady $textInsetY \
                -selectbackground $::blue -selectforeground white
            bindtags $field [list $field Text all]
            bind $field <Control-Return> {focus .; break}
            bind $field <Tab> {focus .; break}
        } elseif {$listboxMode} {
            listbox $field -font browserFont -exportselection 0 -highlightthickness 0 -borderwidth 1
            bind $field <<ListboxSelect>> [list chooseRow $field $id]
        } elseif {$combo} {
            ttk::combobox $field -font browserFont
            bind $field <<ComboboxSelected>> [list chooseField $field $id]
        } else {
            entry $field -font browserFont -relief sunken -borderwidth 1 -highlightthickness 0 -readonlybackground white
        }

        if {!$listboxMode && !$multiline} {bindClientWheel $field}
        if {$painted && !$listboxMode} {
            bind $field <FocusOut> [list after idle [list finishEditor $field $id]]
            bind $field <Escape> {cancelEditor %W; break}
            if {!$multiline} {bind $field <Return> {focus .; break}}
        } elseif {!$combo} {
            bind $field <FocusOut> [list post field $id -1]
            bind $field <Return> [list post field $id -1]
        }

        if {$inPlace} {
            bind $field <Return> "post editDone $id 1; break"
            bind $field <KP_Enter> "post editDone $id 1; break"
            bind $field <Escape> "post editDone $id 0; break"
        }
    }

    if {$painted} {bindDialogTab $field $id}

    if {$multiline} {
        if {[focus] ne $field && [editorText $field] ne $text} {
            $field replace 1.0 end $text
            $field edit reset
            $field mark set insert 1.0
        }
    } elseif {$listboxMode} {
        $field configure -font [listTextFont $rowHeight] -relief sunken -background white -foreground black \
            -selectbackground $::blue -selectforeground white -selectborderwidth 0 -activestyle dotbox
        if {[$field get 0 end] ne $args} {
            $field delete 0 end
            $field insert end {*}$args
        }
        if {[$field curselection] ne $selected} {
            $field selection clear 0 end
            if {$selected >= 0} {
                $field selection set $selected
                $field see $selected
            }
        }
    } elseif {$combo} {
        comboStyle $field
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

        if {$inPlace && $created} {
            placeEditor $field
            raise $field
            $field mark set insert end-1c
            update idletasks
            focus $field
            return
        }

        # Keep one editing surface on the PM interior in both focus states.
        if {!$::native && !$combo} {
            $field configure -borderwidth 0 -relief flat -highlightthickness 0 \
                -selectbackground $::blue -selectforeground white
            placeEditor $field
            return
        }

        if {[focus] ne $field && ![winfo ismapped $field]} {return}
        placeEditor $field
        return
    }

    # A WC_LISTBOX always has a bar, including when every row fits.
    if {$listboxMode && !$::native && $w > $::choiceBarWidth} {
        set bar ${field}bar
        lappend ::formFields $bar
        if {![winfo exists $bar]} {pmListScroll $bar $field $id}
        set w [expr {$w-$::choiceBarWidth}]
        set left [px [expr {$x+$w}]]
        set right [px [expr {$x+$w+$::choiceBarWidth}]]
        place $bar -x $left -y [px $y] -width [expr {$right-$left}] -height [px $h]
    }
    if {$combo && !$::native} {set w [expr {$w-$::comboArrowWidth}]}
    place $field -x [px $x] -y [px $y] -width [px $w] -height [px $h]
}

# Match the raised arrow and its outer edge in the PM control painter.
set comboArrowWidth 17

# Read plain text without the trailing newline that a Tk text widget owns.
proc editorText {field} {
    if {[winfo class $field] eq "Text"} {return [$field get 1.0 end-1c]}
    return [$field get]
}

# Preserve the guest's one-pel frame. Scale the far edge independently
# so focus, refresh and dialog restoration share exactly the same bounds.
proc placeEditor {field} {
    lassign [dict get $::fieldRects $field] x y width height combo
    if {!$::native} {
        set rim [px 1]
        if {$combo} {incr width -[px $::comboArrowWidth]}
        incr x $rim
        incr y $rim
        incr width -[expr {2*$rim}]
        incr height -[expr {2*$rim}]
    }
    place $field -x $x -y $y -width [expr {max(1,$width)}] -height [expr {max(1,$height)}]
}

# Map an idle combo's editor on demand. The arrow remains part of the PM control.
proc activateEditor {x y} {
    if {![info exists ::fieldRects]} {return 0}

    dict for {field rect} $::fieldRects {
        lassign $rect left top width height combo editable text

        if {$x < $left || $x >= $left+$width || $y < $top || $y >= $top+$height} {
            continue
        }

        if {![winfo exists $field]} {continue}

        set arrow [px $::comboArrowWidth]
        if {$combo && !$::native} {
            if {!$editable || $x >= $left+$width-$arrow} {
                openChoices $field
                return 1
            }
            incr width -$arrow
        }
        placeEditor $field
        raise $field
        update idletasks
        focus $field

        if {[winfo class $field] eq "Text"} {
            $field mark set insert @[expr {$x-$left}],[expr {$y-$top}]
        } elseif {$combo && $::native && (!$editable || $x >= $left+$width-$arrow)} {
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

    if {[winfo class $field] eq "Text"} {
        set ::suspendedField $field
        return [list $field $original [editorText $field] [$field index insert] {*}[$field tag ranges sel]]
    }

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

    if {[winfo class $field] eq "Text"} {
        if {[editorText $field] ne $draft} {$field replace 1.0 end $draft}
        $field mark set insert $cursor
        if {$first ne ""} {$field tag add sel $first $last}
        focus $field
        return
    }

    if {[$field get] ne $draft && [$field cget -state] eq "normal"} {
        $field delete 0 end
        $field insert 0 $draft
    }

    placeEditor $field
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
    if {[info exists ::choiceField] && $::choiceField eq $field} {return}
    if {[info exists ::suspendedField] && $::suspendedField eq $field} {return}
    if {![winfo exists $field] || ![dict exists $::fieldRects $field]} {return}
    if {[focus] eq $field || [string match "$field.*" [focus]] || [info exists ::pendingText($field)]} {return}

    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {[winfo ismapped $field] && (!$combo || $editable) && [editorText $field] ne $text} {
        set ::pendingText($field) [editorText $field]
        post field $id -1
    }

    if {$combo || $::native} {place forget $field}
}

# An earlier click may repaint the form before its edit notification arrives.
# Keep the committed value separate from the widget's next displayed value.
proc takeFieldText {field} {
    if {![info exists ::pendingText($field)]} {return [editorText $field]}

    set value $::pendingText($field)
    unset ::pendingText($field)

    return $value
}

proc cancelEditor {field} {
    if {![dict exists $::fieldRects $field]} {return}

    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {[winfo class $field] eq "Text"} {
        $field replace 1.0 end $text
        $field edit reset
    } elseif {$combo} {
        $field set $text
    } else {
        $field delete 0 end
        $field insert 0 $text
    }

    if {$combo || $::native} {place forget $field}
    focus .
}

proc chooseRow {field id} {
    set row [$field curselection]
    if {$row ne ""} {post field $id $row}
}

proc chooseField {field id} {
    set index [$field current]
    if {![string is integer -strict $index] || $index < 0} {return}
    post field $id $index

    if {[dict exists $::fieldRects $field]} {
        place forget $field
        focus .
    }
}

proc finishFields {} {
    if {[info exists ::choiceField] && $::choiceField ni $::formFields} {closeChoices}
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

# Draw ordinary PM strings at Aqua's backing resolution. End a span whenever
# the host advance differs so the next character starts at the PM coordinate.
proc browserText {canvas x baseline tag family size weight ink text advances} {
    # The family, em and weight come from the bounded PM font table.
    # Reuse each named font and its CP850 advances across directory repaints.
    set size [px $size]
    set font pm-$family-$size-$weight
    if {![info exists ::pmAscent($font)]} {
        font create $font -family $family -size -$size -weight $weight
        set ::pmAscent($font) [font metrics $font -ascent]
    }
    set y [expr {[px $baseline] - $::pmAscent($font)}]
    set start [px $x]
    set tags [list guest $tag outline]
    # The private vector faces already encode exact PM advances. Keep the
    # entire run together for fractional scaling at Retina resolution.
    if {$::warpOutlines && $family in {"PM WarpSans" "PM WarpSans Large"}} {
        $canvas create text $start $y -anchor nw -font $font -fill $ink -text $text -tags $tags
        return
    }
    # A file or tree link has a single PM origin. Snapping individual
    # glyphs to the rounded WarpSans advances can put the next letter
    # inside the preceding one on Retina. Shape each link in one run.
    set link [expr {$canvas eq ".paper.view" && $tag eq "link" && $family eq "Workplace Sans"}]
    set prose [expr {$canvas eq ".paper.view" && [info exists ::browserAddress] && $family eq "Go"}]
    # Text grids and the toolbar retain exact PM character origins.
    set label [expr {$canvas eq ".paper.view" && $::fixed && $tag eq "text" && $family eq "Workplace Sans"}]
    if {$label} {
        set end [px [expr {$x + [tcl::mathop::+ {*}$advances]}]]
    }
    if {$link || $prose || $canvas eq ".fileStatus" || ($label && $start + [font measure $font $text] <= $end)} {
        $canvas create text $start $y -anchor nw -font $font -fill $ink -text $text -tags $tags
        return
    }
    set span ""
    set width 0
    foreach character [split $text ""] advance $advances {
        append span $character
        incr x $advance
        if {![info exists ::pmAdvance($font,$character)]} {
            set ::pmAdvance($font,$character) [font measure $font $character]
        }
        incr width $::pmAdvance($font,$character)
        # Wider captions still need a PM width correction. Let a narrow
        # letter share its spare space with the next letter in the word.
        set next [px $x]
        if {$label && $character ne " " && $start+$width < $next} {continue}
        if {$start+$width != $next} {
            $canvas create text $start $y -anchor nw -font $font -fill $ink -text $span -tags $tags
            set start $next
            set width 0
            set span ""
        }
    }
    if {$span ne ""} {
        $canvas create text $start $y -anchor nw -font $font -fill $ink -text $span -tags $tags
    }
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
