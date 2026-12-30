# Host the retained PM drawing and field editors in their own PM parent.
# Keep field text separate from event arguments, including spaces in paths.

# Keep virtual drive management and file import in the system menu.
# Neither action issues a command to the guest's navigation controls.
proc hostFiles {drives add} {
    $::hostMenu insert $::hostOffset separator
    $::hostMenu insert $::hostOffset command -label $add -command {post import}
    $::hostMenu insert $::hostOffset command -label $drives -command {post drives}
}

# Give the PM entry and its owner the physical key. An editable combo
# retains its separate list navigation. The host keeps input composition.
proc bindEntryKeys {field id {combo 0}} {
    set keys {Return KP_Enter Escape}
    if {!$combo} {lappend keys Up Down Prior Next}
    foreach key $keys {
        bind $field <$key> "if {\[postEntryKey %W $id $key %s\]} {break}"
    }
}

proc postEntryKey {field id key state} {
    if {[info exists ::pmEditor::composing($field)]} {return 0}
    post entryKey $id $field [pmInput::virtualKey $key $state] [pointerFlags $state]
    return 1
}

# The bottom canvas is the keyboard proxy for a focused desktop child.
# An ordinary client and a compound frame can each own a desktop layer.
proc ensurePopup {} {
    if {![winfo exists .pmPopup]} {
        canvas .pmPopup -highlightthickness 0 -background $::face -takefocus 1

        bind .pmPopup <KeyPress> {clientKey %K %A %s; break}
    }
}

# A compound frame may have upper or left siblings without any editable
# fields. Their PM children share the regular client bindings and layout.
proc browserTools {} {
    ensurePopup
    if {!$::fixed} {
        # Keep the PM queue reachable when the guest releases keyboard focus.
        # Prior and Next are virtual keys. Editors and lists handle their own
        # navigation, and a mouse wheel uses the dedicated scroll binding.
        bind . <KeyPress> {
            if {"%W" in {. .paper.view}} {
                clientKey %K %A %s
                break
            }
        }
    }

    font configure browserFont -size -[px $::pmFontEm]
    .paper.view configure -background $::face
    bindClientMotion
    if {[winfo exists .fileStatus]} {
        bind .fileStatus <Button-3> {
            post context [expr {int(%x/$::scale)}] [expr {int((%Y-[winfo rooty .paper.view])/$::scale)}]
            break
        }
    }
    unset -nocomplain ::statusCells
}

# A frame control uses coordinates relative to its own parent. PM pointer
# messages remain relative to the client even when a drag changes parents.
proc bindStripMotion {} {
    bind .tools.background <Button-3> {
        post context [expr {int(floor(%x/$::scale))}] [expr {int(floor((%Y-[winfo rooty .paper.view])/$::scale))}]
        break
    }
    bind .tools.background <Motion> {
        clientCursorMove %W %x %y
        post move [expr {int(%x/$::scale)}] [expr {int((%y-[winfo height .tools.background])/$::scale)}]
    }
    bind .tools.background <Leave> {
        clientCursorLeave %W
        post move [expr {int(floor((%X-[winfo rootx .paper.view])/$::scale))}] [expr {int(floor((%Y-[winfo rooty .paper.view])/$::scale))}] leave
    }
    # Owner-drawn frame children receive the initial press and may take
    # capture or display a popup before the primary button is released.
    bind .tools.background <ButtonPress-1> {
        if {[activateEditor %x %y .tools]} {break}
        browserPress %X %Y %s 0 1
    }
    bind .tools.background <B1-Motion> {browserDrag %X %Y 0}
    bind .tools.background <ButtonRelease-1> {browserDrag %X %Y 1; break}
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
        clientCursorMove %W %x %y
        set ::clientPoint [list [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]]
        if {![info exists ::clientTimer]} {
            set ::clientTimer [after 20 {unset ::clientTimer;post move {*}$::clientPoint}]
        }
    }
    bind .paper.view <Leave> {
        clientCursorLeave %W
        cancelClientMotion
        post move [expr {int(floor((%X-[winfo rootx .paper.view])/$::scale))}] [expr {int(floor((%Y-[winfo rooty .paper.view])/$::scale))}] leave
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
    return [overBoxes $::scrollBox $x $y]
}

# Test the same logical PM rectangles used for the current paint.
proc overBoxes {boxes x y} {
    foreach {left top width height} $boxes {
        if {$x >= $left && $x < $left+$width && $y >= $top && $y < $top+$height} {return 1}
    }
    return 0
}

# A menu or a focus change can take the release away from the client.
# Complete a captured gesture at its last position without inventing a click.
proc finishClientPress {} {
    cancelClientMotion
    unset -nocomplain ::doublePress

    if {[info exists ::controlPress]} {
        unset ::controlPress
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
    set kcShift 8
    set kcCtrl 16
    set kcAlt 32
    set flags 0

    if {$state & $tkShift} {set flags [expr {$flags | $kcShift}]}
    if {$state & $tkControl} {set flags [expr {$flags | $kcCtrl}]}
    if {$state & $::pmInput::altMask} {set flags [expr {$flags | $kcAlt}]}
    return $flags
}

# BS_NOPOINTERFOCUS leaves the insertion point in the live editor. The
# guest can query its text and selection while handling the button command.
proc syncFocusedEditor {} {
    set field [focus]
    if {![regexp {^\.(?:paper\.view|tools)\.f([0-9]+)$} $field -> id]} {return}
    if {![dict exists $::fieldRects $field] || [info exists ::pendingText($field)]} {return}
    if {[info exists ::pmEditor::composing($field)] || [pmEditor::unchanged $field]} {return}
    set ::pendingText($field) [editorText $field]
    post field $id -1 {*}[pmEditor::draftRange $field]
}

# Notify the owner before its button sees the press. BS_NOPOINTERFOCUS
# leaves the insertion point and selection in the current PM editor.
proc prepareButtonPress {preserve} {
    if {$preserve} {
        syncFocusedEditor
    } elseif {[info exists ::fieldRects] && [dict size $::fieldRects]} {
        focus .
        update idletasks
    }
}

# The press target chooses the focus policy, even when the release is
# outside its rectangle. PM decides whether to send the command.
proc releaseClient {action fallback x y screenX screenY state} {
    # Tk counts an outside dismissal in its double-click sequence even
    # though PM never saw that press. Start a new sequence on the client.
    if {[info exists ::dismissedClientPress]} {
        unset ::dismissedClientPress
        if {$action eq "doubleClick"} {set action click}
    }
    set keep [expr {[info exists ::controlPress] && $::controlPress}]
    if {[browserDrag $screenX $screenY 1]} {return}
    if {!$keep} {
        if {[activateEditor $x $y]} {return}
        if {[info exists ::plainGLClient] && $::plainGLClient} {
            focus -force .paper.view
        } else {
            focus $fallback
        }
    }
    post $action [expr {int($x/$::scale)}] [expr {int($y/$::scale)}] [pointerFlags $state]
}

# Coordinates relative to the client stay valid across child boundaries.
proc browserPress {x y state {dialog 0} {immediate 0}} {
    if {[info exists ::plainGLClient] && $::plainGLClient && !$dialog} {
        focus -force .paper.view
    }
    finishClientPress
    set ::dragOrigin [list [expr {int(($x-[winfo rootx .paper.view])/$::scale)}] \
        [expr {int(($y-[winfo rooty .paper.view])/$::scale)}] \
        [pointerFlags $state]]
    set ::dragging 0
    lassign $::dragOrigin sx sy
    set ::dragLast [list $sx $sy]

    set button [expr {[info exists ::clientButtons] && [overBoxes $::clientButtons $sx $sy]}]
    set preserve [expr {$button && [overBoxes $::noFocusButtons $sx $sy]}]
    if {$immediate || [overScroll $sx $sy]} {
        if {$button} {prepareButtonPress $preserve}
        set ::dragging 1
        post beginDrag {*}$::dragOrigin
    } elseif {$dialog || $button} {
        set ::controlPress $preserve
        prepareButtonPress $preserve
        post press {*}$::dragOrigin
    }
}

proc browserDrag {x y done} {
    # A press outside an open menu closes it. Its release can reach this pane.
    if {![info exists ::dragOrigin]} {return $done}

    set x [expr {int(($x-[winfo rootx .paper.view])/$::scale)}]
    set y [expr {int(($y-[winfo rooty .paper.view])/$::scale)}]
    lassign $::dragOrigin sx sy
    if {[info exists ::controlPress]} {
        if {$done} {
            unset ::controlPress ::dragOrigin ::dragLast
            return 0
        }
        post trackButton $x $y
        return 1
    }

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

# The guest positions desktop children relative to its root. A popup
# outside an unframed root needs its own drawable on the host desktop.
proc popupSurface {name} {
    if {$::desktopBounds eq ""} {return $name}
    return ${name}Host.view
}

proc positionMenu {widget handle x y w h} {
    set host [winfo toplevel $widget]
    if {$host eq "."} {
        set width [winfo width .paper.view]
        set height [winfo height .paper.view]
        set left [expr {max(0, min([px $x],$width-[px $w]))}]
        set top [expr {max(-[px 8], min([px $y],$height-[px $h]))}]
    } else {
        lassign [monitorArea] originX originY width height
        set left [expr {[winfo rootx .paper.view]+[px $x]}]
        set top [expr {[winfo rooty .paper.view]+[px $y]}]
        set left [expr {max($originX,min($left,$originX+$width-[px $w]))}]
        set top [expr {max($originY,min($top,$originY+$height-[px $h]))}]
    }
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
    if {$host eq "."} {
        place $widget -in .paper.view -x $left -y $top -width [px $w] -height [expr {min([px $h],$height-$top)}]
        if {$newlyMapped} {raise $widget}
    } else {
        set width [expr {min([px $w],$width)}]
        set height [expr {min([px $h],$height)}]
        wm geometry $host ${width}x${height}+$left+$top
        if {[wm state $host] eq "withdrawn"} {wm deiconify $host}
        raise $host
    }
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
    set widget [popupSurface $name]
    if {$widget ne $name} {
        if {![winfo exists $widget]} {
            set host ${name}Host
            toplevel $host -borderwidth 0 -highlightthickness 0 -takefocus 0
            wm withdraw $host
            wm overrideredirect $host 1
            if {[tk windowingsystem] eq "aqua"} {wm attributes $host -transparent 1}
            transientWindow $host
            canvas $widget -highlightthickness 0 -background $::face
            pack $widget -fill both -expand 1
        }
    } elseif {$name eq ".pmPopup"} {
        ensurePopup
    } elseif {![winfo exists $name]} {
        canvas $name -highlightthickness 0 -background $::face
    }
    positionMenu $widget $handle $x $y $w $h
    return $widget
}

# Replace the pixels of a single retained item in one operation. The
# viewport and its scroll offset survive hover updates and cascades.
proc paintPopup {name data} {
    set img popupPhoto$name
    if {![llength [info commands $img]]} {
        image create photo $img
    }
    $img configure -data $data -format png
    showPopupImage $name $img
}

# A new backing can replace a Tk photo or reuse the last canvas item.
proc showPopupImage {name img} {
    if {[$name find withtag layer] eq ""} {
        $name delete all
        $name create image 0 0 -anchor nw -image $img -tags layer
    } else {
        $name itemconfigure layer -image $img
    }
}

proc trimPopups {count} {
    if {[info exists ::popupCount]} {
        for {set i $count} {$i < $::popupCount} {incr i} {
            set widget [popupSurface [expr {$i ? ".pmParent$i" : ".pmPopup"}]]
            if {[winfo exists $widget]} {
                set host [winfo toplevel $widget]
                if {$host eq "."} {
                    place forget $widget
                } else {
                    wm withdraw $host
                }
            }
            unset -nocomplain ::level($widget) ::menuBounds($widget)
        }
    }
    set ::popupCount $count
}

proc placePopup {count handle} {
    set opening [expr {![info exists ::popupCount] || !$::popupCount}]
    trimPopups $count
    set ::popupHandle $handle
    if {$opening} {
        watchDropDown .
        focus [popupFocus]
    }
}

# Override-redirect popups receive pointer events while the originating
# PM client retains the keyboard on Aqua.
proc popupFocus {} {
    if {$::desktopBounds ne ""} {return .paper.view}
    return .pmPopup
}

# Only a closing guest layer can restore focus. A teardown has no live
# client snapshot and an independent host focus change takes precedence.
proc hidePopup {{id {}}} {
    set restore [expr {[info exists ::popupHandle] && [focus] eq [popupFocus]}]
    if {[info exists ::edgeTask]} {after cancel $::edgeTask}
    if {[info exists ::moveTimer]} {after cancel $::moveTimer; unset ::moveTimer}
    unset -nocomplain ::popupHandle
    trimPopups 0
    if {$restore} {
        if {$id ne ""} {
            focusClientControl $id
        } else {
            focus .
        }
    }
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

    comboPaper $field $::blue
    bindtags $field [list $field TEntry . all]
    foreach key {Down F4} {bind $field <$key> {openChoices %W; break}}
}

# The painted frame reserves the exact field area for Tk selection text.
proc comboPaper {field selection} {
    if {"PM.field" ni [ttk::style element names]} {
        ttk::style element create PM.field from default field
        ttk::style layout PM.TCombobox {
            PM.field -sticky nswe -children {Combobox.textarea -sticky nswe}
        }
    }
    ttk::style configure PM.TCombobox -fieldbackground white -foreground black \
        -borderwidth 0 -selectbackground $selection -selectforeground white
    ttk::style map PM.TCombobox -fieldbackground {readonly white}
    $field configure -style PM.TCombobox
}

# Intercept presses before widget and class bindings. An Aqua grab can
# leave a sibling entry or canvas handling the release of an outside click.
proc watchDropDown {widget} {
    set tags [bindtags $widget]
    if {"PmDropDown" ni $tags} {bindtags $widget [linsert $tags 0 PmDropDown]}
    foreach child [winfo children $widget] {
        if {[winfo toplevel $child] eq [winfo toplevel $widget] && [winfo ismapped $child] &&
            [winfo name $child] ne "pmChoices" && ![string match .pmParent* $child] &&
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
    if {[info exists ::popupHandle] && [winfo ismapped [popupSurface .pmPopup]] && !$::pmMenu::count} {
        post dismissPopup
        return 1
    }
    return 0
}

# A client press consumed by a popup cannot start a PM double-click.
proc recordDismissedPress {widget button} {
    set primaryButton 1
    if {$widget eq ".paper.view" && $button == $primaryButton} {
        set ::dismissedClientPress 1
    }
    set ::dismissPress [list $widget $button]
}

bind PmDropDown <ButtonPress> {
    unset -nocomplain ::dismissPress
    if {[dismissDropDown]} {
        recordDismissedPress %W %b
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
    set popup $::choicePopup
    unset ::choiceField ::choicePopup
    if {![winfo exists $popup]} {return}
    set row [$popup.rows curselection]
    destroy $popup
    if {![winfo exists $field]} {return}

    if {$commit && $row ne ""} {
        $field current $row
        event generate $field <<ComboboxSelected>>
    }
    if {![winfo exists $field]} {return}
    if {[winfo toplevel $field] ne "."} {
        if {[winfo ismapped $field]} {focus $field}
    } elseif {!$commit || $row eq ""} {
        if {[winfo ismapped $field]} {focus $field} else {focus .paper.view}
    }
}

# The guest owns the item order and selection. A list can open above its
# field near the bottom of the client, including after a PM scale change.
proc openChoices {field} {
    lassign [dict get $::fieldRects $field] left top width height combo editable text cell
    set parent [winfo parent $field]
    set left [expr {$left+[winfo rootx $parent]-[winfo rootx .]}]
    set top [expr {$top+[winfo rooty $parent]-[winfo rooty .]}]
    if {$cell eq "" || $cell <= 0} {
        set cell [expr {round(([font metrics browserFont -linespace]+1)/$::scale)}]
    }
    showChoices $field . $left $top $width $height [listTextFont $cell] [px $cell] $::blue $cell
}

# Guest rows use PM logical pels. Standalone fields take the line height
# from the same Tk font that draws their text inside the PM frame.
proc showChoices {field owner left top width height font rowHeight blue {cell ""}} {
    closeChoices
    set items [$field cget -values]
    if {![llength $items]} {return}
    # Tk can return either an empty string or -1 for an unmatched draft.
    # Keep the list unselected until the user actually chooses a row.
    set index [$field current]
    set selected [expr {[string is integer -strict $index] && $index >= 0 && $index < [llength $items]}]
    set below [expr {[winfo height $owner]-$top-$height}]
    set popup [expr {$owner eq "." ? ".pmChoices" : "$owner.pmChoices"}]
    set ::choicePopup $popup
    # A ten-row popup keeps long font lists scrollable within the owner.
    # Reserve two screen pixels per edge for the inset list border.
    set maxRows 10
    set edge 2
    set rows [expr {max(1,min($maxRows,[llength $items],(max($below,$top)-2*$edge)/$rowHeight))}]
    set ::choiceField $field
    frame $popup -background black -borderwidth 1 -relief flat
    set list $popup.rows
    listbox $list -font $font -exportselection 0 -highlightthickness 0 \
        -borderwidth 0 -height $rows -background white -foreground black \
        -selectbackground $blue -selectforeground white -selectborderwidth 0 -activestyle none
    $list insert end {*}$items
    # NULLHANDLE distinguishes a combo scrollbar from a standalone list.
    set comboListHandle 0
    if {$cell eq ""} {
        launcherScrollbar $popup.bar $list
    } else {
        pmListScroll $popup.bar $list $comboListHandle $cell
    }
    if {$rows < [llength $items]} {
        pack $popup.bar -side right -fill y
    }
    pack $list -fill both -expand 1
    set h [expr {($cell eq "" ? $rowHeight*$rows : [px [expr {$rows*$cell}]])+$edge}]
    set y [expr {$h <= $below ? $top+$height : $top-$h}]
    place $popup -bordermode outside -x $left -y $y -width $width -height $h
    raise $popup
    update idletasks

    if {![winfo exists $list] || ![info exists ::choiceField] || $::choiceField ne $field} {return}
    if {$selected} {
        $list selection set $index
        $list activate $index
        $list see $index
    } else {
        $list activate 0
    }
    bind $popup <ButtonPress> {if {"%W" eq $::choicePopup} {closeChoices; break}}
    bind $list <Motion> {
        set row [%W nearest %y]
        if {[%W curselection] ne $row} {
            %W selection clear 0 end
            %W selection set $row
            %W activate $row
            if {[info exists ::choiceByList(%W)]} {choiceInput $::choiceByList(%W) paint}
        }
    }
    bind $list <ButtonRelease-1> {
        closeChoices [pmMenu::contains %W %X %Y]
        break
    }
    if {$cell eq ""} {
        foreach key {Return KP_Enter} {bind $list <$key> {closeChoices 1; break}}
    } else {
        # Keep both the key and confirmation ordered even if Tk batches
        # multiple events before the next PM turn.
        set serial $::choiceByList($list)
        foreach key {Up Down Prior Next Home End} {
            set vk [dict get $::pmVirtualKeys $key]
            bind $list <KeyPress-$key> "post choiceBar $serial key $vk 0; break"
        }
        foreach key {Return KP_Enter} {
            bind $list <$key> "post choiceBar $serial confirm 0 0; break"
        }
    }
    foreach key {Escape F4 Tab} {bind $list <$key> {closeChoices; break}}
    if {$cell ne "" && $::fixed && [regexp {^\.(?:paper\.view|tools)\.f([0-9]+)$} $field -> id]} {
        bindDialogTab $list $id
    }
    bindtags $list [list $list Listbox]
    watchDropDown $owner
    focus $list
}

# Canceling or replacing a list invalidates its serial. A queued key from
# the old list cannot select or confirm a row in the new one.
proc pendingChoice {serial} {
    return [expr {[info exists ::choiceField] &&
        [info exists ::choiceByList(.pmChoices.rows)] &&
        $::choiceByList(.pmChoices.rows) == $serial}]
}

proc previewChoice {serial row first} {
    if {![pendingChoice $serial]} {return}
    set list .pmChoices.rows
    $list selection clear 0 end
    $list selection set $row
    $list activate $row
    $list yview $first
    choiceInput $serial paint
}

proc confirmChoice {serial} {
    if {[pendingChoice $serial]} {closeChoices 1}
}

# The list keeps wheel behavior and text search. PM owns the row text, cursor,
# scrollbar hit tests and repeat intervals, including at fractional DPI.
proc pmListScroll {bar list handle cell} {
    set serial [incr ::choiceSerial]
    set photo [image create photo pmChoice$serial]
    set rows [image create photo pmChoiceRows$serial]
    set owner $handle
    if {!$owner && [info exists ::choiceField]} {
        regexp {^\.(?:paper\.view|tools)\.f([0-9]+)$} $::choiceField -> owner
    }
    set ::choiceByList($list) $serial
    set ::choiceLists($serial) [list $bar $list $photo $handle $owner $cell $rows]
    canvas $bar -width [px $::choiceBarWidth] -height 1 -highlightthickness 0 \
        -borderwidth 0 -background $::face -takefocus 0
    canvas $list.pmRows -highlightthickness 0 -borderwidth 0 -takefocus 0
    $bar create image 0 0 -image $photo -anchor nw
    $list.pmRows create image 0 0 -image $rows -anchor nw
    bind $bar <Destroy> [list removeChoiceBar $serial]
    bind $bar <Configure> [list choiceInput $serial paint]
    bind $bar <ButtonPress-1> "choiceInput $serial press %x %y; break"
    bind $bar <B1-Motion> "choiceInput $serial drag %x %y; break"
    bind $bar <ButtonRelease-1> "choiceInput $serial release %x %y; break"
    foreach event {<ButtonPress-1> <ButtonRelease-1> <Motion>} {
        bind $list.pmRows $event "choicePoint $serial $event %x %y %s; break"
    }
    if {$handle} {
        bind $list.pmRows <Double-Button-1> "choicePoint $serial activate %x %y %s; break"
    }
    foreach target [list $list $bar $list.pmRows] {
        bind $target <MouseWheel> "choiceWheel $serial %D; break"
        if {[tk windowingsystem] eq "x11"} {
            bind $target <Button-4> "choiceWheel $serial 1; break"
            bind $target <Button-5> "choiceWheel $serial -1; break"
        }
    }
    # Route precise input from the real list and its painted overlays
    # directly. Re-emitting TouchpadScroll changes the event serial; Tk's
    # Listbox class filters on that serial and can drop synthetic streams.
    if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
        foreach target [list $list $bar $list.pmRows] {
            bind $target <TouchpadScroll> "choiceTouchpad $serial %D; break"
        }
    }
    foreach event {<Configure> <FocusIn> <FocusOut> <<ListboxSelect>>} {
        bind $list $event "+choiceInput $serial paint"
    }
    $list configure -yscrollcommand [list choiceScrolled $serial]
    choiceInput $serial open
}

# A Mac device can report a conventional MouseWheel event rather than the
# precise Tk event. Route both through the PM viewport, including the clipped
# row canvas, rather than relying on a synthetic Listbox event.
proc choiceWheel {serial delta} {
    if {!$delta || ![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list
    if {[$list cget -state] eq "disabled"} {return}
    choiceScrollRows $serial [choiceWheelRows $delta]
}

# A conventional wheel detent is 120 units. Aqua can send smaller deltas.
proc choiceWheelRows {delta} {
    if {!$delta} {return 0}
    set detent 120
    set rows [expr {max(1,abs($delta)/$detent)}]
    return [expr {$delta>0 ? -$rows : $rows}]
}

# Use the same first-flick rule as the client, but keep each list's
# accumulation separate and measure the actual PM row cell in device pels.
proc choiceTouchpad {serial packed} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign [tk::PreciseScrollDeltas $packed] dx dy
    lassign $::choiceLists($serial) bar list photo handle owner cell
    if {[$list cget -state] eq "disabled"} {return}
    # The PM rows and horizontal thumb share a logical pel offset. Only
    # host-owned lists use Tk's horizontal viewport.
    if {$dx} {
        if {$handle} {
            set pels [expr {max(1,round(abs($dx)/double($::scale)))}]
            post listPan $handle [expr {$dx>0 ? -$pels : $pels}]
        } else {
            $list xview scroll [expr {-$dx}] units
        }
    }
    if {!$dy} {return}
    set rows [choiceFlickRows $serial $dy [expr {max(1,[px $cell])}]]
    if {$rows} {choiceScrollRows $serial $rows}
}

# Share first-flick and accumulation rules with host lists. A serial is
# a guest list number or the widget path of one host-owned scrollbar.
proc choiceFlickRows {serial dy line} {
    set direction [expr {$dy>0 ? -1 : 1}]
    set now [clock milliseconds]
    set gestureGap 160
    if {![info exists ::choiceGesture($serial)]} {
        set previous -1
        set priorDirection 0
        set remainder 0
    } else {
        lassign $::choiceGesture($serial) previous priorDirection remainder
    }
    set distance [expr {abs($dy)}]
    if {$previous<0 || $now-$previous>$gestureGap || $direction!=$priorDirection} {
        set steps [expr {max(1,$distance/$line)}]
        set remainder [expr {$distance%$line}]
    } else {
        incr remainder $distance
        set steps [expr {$remainder/$line}]
        set remainder [expr {$remainder%$line}]
    }
    set ::choiceGesture($serial) [list $now $direction $remainder]
    return [expr {$direction*$steps}]
}

# This action carries a signed row count, not device coordinates. The same
# PM scrollbar renderer owns clamping, repaint and the guest LM_QUERYTOPINDEX.
proc choiceScrollRows {serial rows} {
    post choiceBar $serial wheel $rows 0
}

# A Tk font can be a fraction shorter than a PM cell. Translate the click to
# the corresponding listbox row while retaining the modifier and button mask.
proc choicePoint {serial event x y state} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle owner cell
    if {$cell <= 0 || ![winfo exists $list] || [$list cget -state] eq "disabled"} {return}
    set first [$list nearest 0]
    if {$handle && [info exists ::choiceTop($serial)]} {set first $::choiceTop($serial)}
    set row [expr {$first+int(floor($y/($cell*$::scale)))}]
    if {$y >= 0 && $y < [winfo height $list.pmRows]} {
        if {$row < 0 || $row >= [$list size]} {return}

        # Keep both physical presses on this surface. A second synthetic
        # press on the list widget resets Tk's double-click sequence.
        if {$handle && ($event eq "<ButtonPress-1>" || $event eq "activate")} {
            if {$event eq "activate"} {
                set key [dict get $::pmVirtualKeys KP_Enter]
            } else {
                set noVirtualKey 0
                set key $noVirtualKey
            }
            focus $list
            post listRow $handle $row $key [pointerFlags $state]
            return
        }

        set box [$list bbox $row]
        if {$box ne ""} {
            lassign $box left top width height
            set y [expr {$top+$height/2}]
        }
    }
    if {$event ne "activate"} {
        event generate $list $event -x $x -y $y -state $state
    }
}

# A list may disappear with its parent while a press or repaint is queued.
proc removeChoiceBar {serial} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle owner cell rows
    unset ::choiceLists($serial)
    unset -nocomplain ::choiceTop($serial) ::choiceOrigin($serial) ::choiceGesture($serial)
    unset -nocomplain ::choiceByList($list)
    if {[info exists ::choiceRepeat($serial)]} {
        after cancel $::choiceRepeat($serial)
        unset ::choiceRepeat($serial)
    }
    if {[winfo exists $list]} {$list configure -yscrollcommand {}}
    if {[winfo exists $list.pmRows]} {destroy $list.pmRows}
    image delete $photo $rows
    post choiceBar $serial close
}

# Only movement of the backing list by the user is a new PM scroll request.
# Tk clamps the final page and rounds row heights to its own font metrics.
proc choiceScrolled {serial first last} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle
    if {$handle && [info exists ::choiceOrigin($serial)] &&
            [$list nearest 0] != $::choiceOrigin($serial)} {
        choiceInput $serial scroll
    } else {
        choiceInput $serial paint
    }
}

# Read the live viewport when processing each event, so several queued
# presses advance from the last applied row. Ignore dismissed lists.
proc choiceInput {serial action {x 0} {y 0}} {
    if {![info exists ::choiceLists($serial)]} {return}
    # Coalesce redraws only while the matching update remains queued.
    if {$action eq "paint" && [list choiceBar $serial paint 0 0] in $::pending} {return}
    post choiceBar $serial $action [expr {int(floor($x/$::scale))}] \
        [expr {int(floor($y/$::scale))}]
}

proc choiceViewport {serial} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle owner cell
    if {![winfo exists $bar] || ![winfo exists $list]} {return}
    lassign [$list yview] first last
    set total [$list size]
    set edges [expr {2*[$list cget -borderwidth]}]
    set width [expr {[winfo width $list]-$edges}]
    set height [expr {[winfo height $list]-$edges}]
    if {$width <= 0 || $height <= 0} {return}
    set pending [lindex [$list curselection] 0]
    if {$pending eq ""} {set pending -1}
    # A disabled bar on an empty list still needs a nonzero viewport.
    set minimumRows 1
    set visible [expr {max($minimumRows,round(($last-$first)*$total))}]
    return [list [expr {round($first*$total)}] $visible $total \
        [expr {round([winfo height $bar]/$::scale)}] $handle [winfo width $bar] [winfo height $bar] \
        $owner [expr {round($width/$::scale)}] [expr {round($height/$::scale)}] \
        $width $height $pending [expr {[focus] eq $list}]]
}

# Leave native rows accessible until their matching PM image is available.
proc paintChoiceRows {serial painted} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo handle owner cell rows
    if {!$painted} {
        place forget $list.pmRows
        return
    }
    foreach layer [pmClip::layers $list.pmRows] {
        $layer itemconfigure all -image $rows
    }
    if {![winfo ismapped $list.pmRows]} {
        place $list.pmRows -x 0 -y 0 -relwidth 1 -relheight 1
    }
}

proc repeatChoiceBar {serial} {
    unset -nocomplain ::choiceRepeat($serial)
    choiceInput $serial repeat
}

# A scrollbar gesture only changes the first visible row. It never accepts
# a highlighted choice or takes the keyboard focus away from the list.
proc paintChoiceBar {serial first delay} {
    if {![info exists ::choiceLists($serial)]} {return}
    lassign $::choiceLists($serial) bar list photo
    foreach layer [pmClip::layers $bar] {
        $layer itemconfigure all -image $photo
    }
    if {[$list size] && [$list nearest 0] != $first} {
        $list yview $first
    }
    set ::choiceTop($serial) $first
    set ::choiceOrigin($serial) [$list nearest 0]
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

# A guest can move a field between parents without changing its HWND.
proc fieldPath {id} {
    if {".tools.f$id" in $::formFields} {return .tools.f$id}
    return .paper.view.f$id
}

# Queue the current draft ahead of traversal. The PM owner may repaint the
# current control before the destination editor has been placed.
proc dialogTab {id reverse} {
    closeChoices
    set field [fieldPath $id]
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
    focusClientControl $id 1
}

# A dialog traversal selects the current field. Returning from a guest
# popup preserves its prior selection, including a live editor draft.
proc focusClientControl {id {select 0}} {
    set field [fieldPath $id]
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
    if {$select && [winfo class $field] in {Entry TCombobox}} {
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

# Handles can be reused after an owner closes. Retire both the Tk widget and
# its queued draft so a different class never inherits the old editor.
proc retireField {field} {
    if {[info exists ::choiceField] && $::choiceField eq $field} {closeChoices}
    if {[info exists ::suspendedField] && $::suspendedField eq $field} {
        unset ::suspendedField
    }
    unset -nocomplain ::pendingText($field) ::multilineState($field) ::multilineView($field)
    unset -nocomplain ::pmEditor::guestRange($field)
    if {[winfo exists ${field}bar]} {destroy ${field}bar}
    destroy $field
}

# Report a row only inside its actual cell. Tk's nearest also returns the
# last row in the unused area below a short list.
proc selectListRow {field id y state key} {
    set row [$field nearest $y]
    if {$row < 0} {return}
    set box [$field bbox $row]
    if {$box eq ""} {return}

    lassign $box x top width height
    if {$y < $top || $y >= $top+$height} {return}

    focus $field
    post listRow $id $row $key [pointerFlags $state]
}

# Both PM hosts delegate row movement, Ctrl toggles and Shift ranges to the
# same control. Tk keeps the selection only as an image of the guest state.
proc bindMultipleList {field id} {
    set noVirtualKey 0
    $field configure -selectmode multiple
    bind $field <ButtonPress-1> "selectListRow %W $id %y %s $noVirtualKey; break"
    bind $field <B1-Motion> break
    bind $field <ButtonRelease-1> break
}

# The second press activates the selected row without toggling it again.
# A key uses the focused list, leaving PM accelerators to the guest.
proc bindListActivation {field id} {
    set enter [dict get $::pmVirtualKeys KP_Enter]
    bind $field <Double-Button-1> "selectListRow %W $id %y %s $enter; break"

    set noRow -1
    foreach key {space Up Down Prior Next Home End Return KP_Enter} {
        bind $field <KeyPress-$key> "post listRow $id $noRow \[pmInput::virtualKey $key %s\] \[pointerFlags %s\]; break"
    }
}

# Retain edit widgets and focus across guest paints. Only numeric handles
# are put on the event queue. Go reads the text using literal Tcl arguments.
proc browserField {parent id x y w h text selected combo listboxMode rowHeight painted editable readOnly multiline inPlace args} {
    set field $parent.f$id
    set multiple [expr {$listboxMode && [lindex $selected 0] eq "multiple"}]
    if {[winfo exists $field]} {
        set class [expr {$multiline ? "Text" : $listboxMode ? "Listbox" : $combo ? "TCombobox" : "Entry"}]
        set tracksSelection [expr {$multiline && !$inPlace}]
        if {[winfo class $field] ne $class || [info exists ::multilineState($field)] != $tracksSelection} {
            retireField $field
        } elseif {$listboxMode && ([$field cget -selectmode] eq "multiple") != $multiple} {
            retireField $field
        }
    }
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
                -selectbackground $::blue -selectforeground white -exportselection 0
            bindtags $field [list $field Text all]
            bind $field <Control-Return> {focus .; break}
            bind $field <Tab> {focus .; break}
        } elseif {$listboxMode} {
            listbox $field -font browserFont -exportselection 0 -highlightthickness 0 -borderwidth 1
            if {$multiple} {
                bindMultipleList $field $id
            } else {
                bind $field <<ListboxSelect>> [list chooseRow $field $id]
            }
            bindListActivation $field $id
        } elseif {$combo} {
            ttk::combobox $field -font browserFont
            bind $field <<ComboboxSelected>> [list chooseField $field $id]
        } else {
            entry $field -font browserFont -relief sunken -borderwidth 1 -highlightthickness 0 -readonlybackground white
        }

        bind $field <FocusIn> [list post focusField $id %W]
        if {!$listboxMode && !$multiline} {bindClientWheel $field}
        if {($painted || ($multiline && !$inPlace)) && !$listboxMode} {
            bind $field <FocusOut> [list after idle [list finishEditor $field $id]]
            if {$multiline && !$inPlace} {
                bind $field <Escape> {cancelMultiline %W; break}
            }
        } elseif {!$combo && !$listboxMode} {
            bind $field <FocusOut> [list post field $id -1]
        }

        if {!$listboxMode && !$multiline && !$inPlace && (!$combo || $editable)} {
            bindEntryKeys $field $id $combo
            bind $field <Alt-KeyPress> {clientKey %K %A %s; break}
            foreach key {F1 F2 F3 F4 F5 F6 F7 F8 F9 F10 F11 F12} {
                bind $field <$key> {clientKey %K %A %s; break}
            }
        }
        if {$inPlace} {
            bind $field <Return> "post editDone $id 1; break"
            bind $field <KP_Enter> "post editDone $id 1; break"
            bind $field <Escape> "post editDone $id 0; break"
        }
    }

    if {$painted} {bindDialogTab $field $id}

    if {$multiline && !$inPlace} {
        lassign $args anchor cursor wrap first left textWidth
        set state [list $id $text $anchor $cursor]
        if {$first ne ""} {
            set ::multilineView($field) [list $first $left $textWidth]
            bindClientWheel $field
        } else {
            unset -nocomplain ::multilineView($field)
        }
        $field configure -wrap [expr {$wrap ? "word" : "none"}]
        if {$created || ![info exists ::multilineState($field)] || $::multilineState($field) ne $state} {
            set ::multilineState($field) $state
            if {[editorText $field] ne $text} {
                $field replace 1.0 end $text
                $field edit reset
            }
            selectMultiline $field $anchor $cursor
        }
    } elseif {$multiline} {
        if {[focus] ne $field && [editorText $field] ne $text} {
            $field replace 1.0 end $text
            $field edit reset
            $field mark set insert 1.0
        }
    } elseif {$listboxMode} {
        lassign $rowHeight rowHeight first disabled rowX rowY rowW rowH barX barY barW barH
        if {!$::native} {
            $field configure -borderwidth 0 -relief flat
        } else {
            $field configure -borderwidth 1 -relief sunken
        }
        $field configure -state normal -font [listTextFont $rowHeight] -background white -foreground black \
            -selectbackground $::blue -selectforeground white -selectborderwidth 0 -activestyle dotbox
        if {[$field get 0 end] ne $args} {
            $field delete 0 end
            $field insert end {*}$args
        }
        if {$multiple} {
            set cursor [lindex $selected 1]
            set rows [lrange $selected 2 end]
            if {[$field curselection] ne $rows} {
                $field selection clear 0 end
                foreach row $rows {$field selection set $row}
            }
            if {$cursor >= 0 && [$field index active] != $cursor} {
                $field activate $cursor
                if {$first eq ""} {$field see $cursor}
            }
        } elseif {[$field curselection] ne $selected} {
            $field selection clear 0 end
            if {$selected >= 0} {
                $field selection set $selected
                $field activate $selected
                if {$first eq ""} {$field see $selected}
            }
        }
        if {$first ne "" && [$field size] && [$field nearest 0] != $first} {
            $field yview $first
        }
        if {$disabled ne "" && $disabled} {$field configure -state disabled}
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
            pmEditor::setText $field $text
        }
        $field configure -state [expr {$readOnly ? "readonly" : "normal"}]
    }

    if {$painted && !$listboxMode} {
        dict set ::fieldRects $field [list [px $x] [px $y] [px $w] [px $h] $combo $editable $text $rowHeight]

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
        if {![winfo exists $bar]} {
            pmListScroll $bar $field $id $rowHeight
        } else {
            set serial $::choiceByList($field)
            lassign $::choiceLists($serial) bar list photo handle owner cell rows
            set ::choiceLists($serial) [list $bar $list $photo $handle $owner $rowHeight $rows]
            choiceInput $serial paint
        }
        if {$first ne ""} {
            set serial $::choiceByList($field)
            set ::choiceTop($serial) $first
            set ::choiceOrigin($serial) [$field nearest 0]
        }
        # The outer and inner bevels belong to the shared PM control layer.
        # Round each exposed edge once, including after a clipped resize.
        set left [px $rowX]
        set top [px $rowY]
        set width [expr {[px [expr {$rowX+$rowW}]]-$left}]
        set height [expr {[px [expr {$rowY+$rowH}]]-$top}]
        set barLeft [px $barX]
        set barTop [px $barY]
        set barWidth [expr {[px [expr {$barX+$barW}]]-$barLeft}]
        set barHeight [expr {[px [expr {$barY+$barH}]]-$barTop}]
        pmClip::position $field $field $left $top $width $height
        pmClip::position $field $bar $barLeft $barTop $barWidth $barHeight

        set edge [$field cget -borderwidth]
        pmClip::layout $field $field.pmRows [expr {$left+$edge}] [expr {$top+$edge}] \
            [expr {$width-2*$edge}] [expr {$height-2*$edge}]
        pmClip::layout $field $bar $barLeft $barTop $barWidth $barHeight
        foreach source [list $field.pmRows $bar] {
            foreach layer [pmClip::layers $source] {
                if {![llength [$layer find all]]} {
                    $layer create image 0 0 -image [$source itemcget all -image] -anchor nw
                }
            }
        }
        return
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

# Tk counts one character for a newline. The shared runtime translates the
# selection to PM byte positions and owns CRLF and code-page conversion.
proc multilineSelection {field} {
    set cursor [$field count -chars 1.0 insert]
    lassign [$field tag ranges sel] first last
    if {$first eq ""} {return [list $cursor $cursor]}
    set start [$field count -chars 1.0 $first]
    set stop [$field count -chars 1.0 $last]
    if {$cursor == $start} {return [list $stop $start]}
    return [list $start $stop]
}

# The same guest row and horizontal origin drive the editor and the painted
# scrollbars. A pending draft keeps its own viewport until PM accepts it.
proc positionMultiline {field} {
    if {![info exists ::multilineView($field)] || ![winfo exists $field]} {return}
    if {[editorText $field] ne [lindex $::multilineState($field) 1]} {return}
    lassign $::multilineView($field) first left width
    $field yview "1.0 + $first chars"
    $field xview moveto [expr {double($left) / max(1,$width)}]
}

proc selectMultiline {field anchor cursor} {
    $field mark set insert "1.0 + $cursor chars"
    $field tag remove sel 1.0 end
    if {$anchor != $cursor} {
        $field tag add sel "1.0 + [expr {min($anchor,$cursor)}] chars" "1.0 + [expr {max($anchor,$cursor)}] chars"
    }
    $field see insert
}

# PM menu tracking deliberately leaves keyboard focus in the owner. Deliver
# the selection before the guest enables commands or acts on the document.
proc activeMultiline {} {
    set field [focus]
    if {![info exists ::multilineState($field)] || ![winfo exists $field]} {return {}}
    return [list [lindex $::multilineState($field) 0] {*}[multilineSelection $field]]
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
    if {!$::native && [info exists ::pmEditor::box($field)]} {
        pmClip::position $field $field {*}$::pmEditor::box($field)
    } else {
        pmClip::position $field $field $x $y [expr {max(1,$width)}] [expr {max(1,$height)}]
    }
    if {[info exists ::multilineView($field)]} {
        after idle [list positionMultiline $field]
    }
}

# Map an idle combo's editor on demand. The arrow remains part of the PM control.
proc activateEditor {x y {parent .paper.view}} {
    if {![info exists ::fieldRects]} {return 0}

    dict for {field rect} $::fieldRects {
        if {![winfo exists $field] || [winfo parent $field] ne $parent} {continue}
        lassign $rect left top width height combo editable text

        if {$x < $left || $x >= $left+$width || $y < $top || $y >= $top+$height} {
            continue
        }

        if {![pmClip::contains $field $x $y]} {continue}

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

        if {!$::native && [info exists ::pmEditor::token($field)]} {
            if {[info exists ::pmEditor::box($field)]} {
                lassign $::pmEditor::box($field) left top
            } else {
                incr left [px 1]
                incr top [px 1]
            }
            pmEditor::pointer $field pointer [expr {$x-$left}] [expr {$y-$top}] 0
        } elseif {[winfo class $field] eq "Text"} {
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
        if {[info exists ::multilineState($field)]} {
            return [list $field $original [editorText $field] {*}[multilineSelection $field] $::multilineState($field)]
        }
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

    if {[info exists ::multilineState($field)]} {
        lassign $state field original draft anchor cursor previous
        if {$previous eq $::multilineState($field)} {
            if {[editorText $field] ne $draft} {$field replace 1.0 end $draft}
            selectMultiline $field $anchor $cursor
        }
        focus $field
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
        pmEditor::setText $field $draft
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

# Closing a popup returns focus to its editor. Only a genuine focus
# transfer to another control commits the current draft here.
proc finishEditor {field id} {
    if {[info exists ::choiceField] && $::choiceField eq $field} {return}
    if {[info exists ::suspendedField] && $::suspendedField eq $field} {return}
    if {![winfo exists $field]} {return}
    if {[focus] eq $field || [string match "$field.*" [focus]] || [info exists ::pendingText($field)]} {return}

    if {[info exists ::multilineState($field)]} {
        set text [editorText $field]
        set selection [multilineSelection $field]
        if {[winfo ismapped $field] && $::multilineState($field) ne [list $id $text {*}$selection]} {
            set ::pendingText($field) $text
            post field $id -1 {*}$selection
        }
        return
    }

    if {![dict exists $::fieldRects $field]} {return}
    lassign [dict get $::fieldRects $field] x y w h combo editable text

    if {[winfo ismapped $field] && (!$combo || $editable) && [editorText $field] ne $text} {
        set ::pendingText($field) [editorText $field]
        post field $id -1 {*}[pmEditor::draftRange $field]
    }

    if {$combo || $::native} {
        pmClip::clear $field.glyphs
        place forget $field
    }
}

# An earlier click may repaint the form before its edit notification arrives.
# Keep the committed value separate from the widget's next displayed value.
proc takeFieldText {field} {
    if {![info exists ::pendingText($field)]} {return [editorText $field]}

    set value $::pendingText($field)
    unset ::pendingText($field)

    return $value
}

proc cancelMultiline {field} {
    if {![info exists ::multilineState($field)]} {return}

    lassign $::multilineState($field) id text anchor cursor
    $field replace 1.0 end $text
    $field edit reset
    selectMultiline $field $anchor $cursor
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
        pmClip::clear $field.glyphs
        place forget $field
        focus .
    }
}

# Mapping a window can replace the initial focus with the frame itself.
# Only transfer it to a field actually exposed by the guest.
proc focusMappedField {} {
    if {[info exists ::mappedField] && $::mappedField ne "" &&
        [fieldPath $::mappedField] in $::formFields} {
        focusClientControl $::mappedField
    }
}

proc finishFields {{id ""}} {
    set changed [expr {[info exists ::mappedField] && $::mappedField ne $id &&
        $id ne "" && [focus] ne "" && [winfo ismapped .] &&
        ![info exists ::choiceField] && ![info exists ::tabMove]}]
    set ::mappedField $id
    if {[info exists ::choiceField] && $::choiceField ni $::formFields} {closeChoices}
    foreach parent {.paper.view .tools} {
        foreach w [winfo children $parent] {
            if {[string match $parent.f* $w] && $w ni $::formFields} {
                retireField $w
            }
        }
    }
    return $changed
}

proc browserIcon {canvas x y name tag} {
    $canvas create image [px $x] [px $y] -image $name -anchor nw -tags [list guest $tag]
}

# Show mounted volumes as text. Only a free drive letter may be selected.
proc createDrivePicker {letters title mount hint cancel {rwLabel ""} {syncLabel ""}} {
    set ::driveChoice ""
    set ::driveRW 0
    toplevel .drives
    transientWindow .drives
    wm title .drives $title
    wm protocol .drives WM_DELETE_WINDOW {set ::driveChoice ""}
    frame .drives.roots
    set n 0
    foreach letter [split $letters ""] {
        ttk::label .drives.roots.b$n -text "$letter:\\" -width 5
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
        if {$rwLabel ne ""} {
            ttk::checkbutton .drives.rw -text $rwLabel -variable ::driveRW
            pack .drives.rw -anchor w -padx 10
        }
        ttk::button .drives.mount -text $mount -command {
            set ::driveChoice [string index [.drives.letter get] 0]
            if {$::driveRW} {append ::driveChoice " rw"}
        }
        pack .drives.letter .drives.mount -side left -padx 8 -pady 10
    }
    if {$syncLabel ne ""} {
        ttk::button .drives.sync -text $syncLabel -command {set ::driveChoice sync}
        pack .drives.sync -anchor w -padx 10 -pady 6
    }
    ttk::button .drives.cancel -text $cancel -command {set ::driveChoice ""}
    pack .drives.cancel -side right -padx 10 -pady 10
    bind .drives <Escape> {set ::driveChoice ""}
    wm geometry .drives +[expr {[winfo rootx .]+30}]+[expr {[winfo rooty .]+60}]
}

# Return only a new mount letter. Cancel and Close leave the session alone.
proc drivePicker {letters title mount hint cancel {rwLabel ""} {syncLabel ""}} {
    createDrivePicker $letters $title $mount $hint $cancel $rwLabel $syncLabel
    tkwait visibility .drives
    grab .drives
    focus .drives
    vwait ::driveChoice
    destroy .drives
    focus .
    return $::driveChoice
}

# Native host launch catalogue. Only a user selection returns an application
# key or an explicitly chosen file; the guest has no access to this dialog.
proc applicationPicker {args} {
    set ::applicationChoice cancel
    toplevel .launcher
    wm title .launcher "PM Anywhere — Applications"
    wm protocol .launcher WM_DELETE_WINDOW {set ::applicationChoice cancel}
    ttk::label .launcher.title -text "PM Anywhere" -font TkHeadingFont
    pack .launcher.title -anchor w -padx 12 -pady 12
    ttk::label .launcher.hint -text "Each application has a private saved workspace. Mount folders from Drives."
    pack .launcher.hint -anchor w -padx 12
    ttk::treeview .launcher.apps -columns {name detail} -show headings -selectmode browse -height 12
    .launcher.apps heading name -text "Application"
    .launcher.apps heading detail -text "Description"
    .launcher.apps column name -width 200
    .launcher.apps column detail -width 360
    set n 0
    foreach {key name detail} $args {
        .launcher.apps insert {} end -id $n -values [list $name $detail]
        incr n
    }
    pack .launcher.apps -fill both -expand 1 -padx 12 -pady 12
    if {$n>0} {.launcher.apps selection set 0}
    ttk::frame .launcher.buttons
    ttk::button .launcher.buttons.open -text "Launch" -command {set choice [.launcher.apps selection]; if {[llength $choice]} {set ::applicationChoice [lindex $choice 0]}}
    ttk::button .launcher.buttons.file -text "Open program…" -command {
        set file [tk_getOpenFile -parent .launcher -filetypes {{{OS/2 programs and archives} {.exe .zip .hlp .inf}} {{All files} *}}]
        if {$file ne ""} {set ::applicationChoice "file $file"}
    }
    ttk::button .launcher.buttons.close -text "Close" -command {set ::applicationChoice cancel}
    pack .launcher.buttons.open .launcher.buttons.file -side left -padx 6
    pack .launcher.buttons.close -side right -padx 6
    pack .launcher.buttons -fill x -padx 6 -pady 6
    bind .launcher.apps <Double-1> {.launcher.buttons.open invoke}
    bind .launcher <Return> {.launcher.buttons.open invoke}
    bind .launcher <Escape> {set ::applicationChoice cancel}
    wm minsize .launcher 560 300
    raise .launcher
    focus .launcher.apps
    vwait ::applicationChoice
    destroy .launcher
    return $::applicationChoice
}
