# The Tk menu tree stores the PM commands and accelerators. A themed popup
# draws those entries without entering the platform's blocking menu loop.
namespace eval pmMenu {
    variable count 0
    variable heading ""
    variable hover ""
    variable context ""
    variable intercepted {}
    variable target ""
    variable system ""
    variable palette {}
    variable pointerTimer ""
    variable lastPointer {}
    variable separate {}
    variable glyphs

    # The OS/2 PMView action bar ends with a shadow followed by a highlight.
    variable actionFace #cecece
    variable actionShadow #828282
    variable actionLight #fefefe
    variable actionHeight 21
    variable ruleWeight 1

    # One physical pixel each for the raised edge and the dark outline.
    variable popupBevel 1
    variable popupOutline 1

    # The PMView OS/2 action bar and File Open screenshots leave two
    # empty logical rows between the baseline and the one-pel mnemonic.
    variable mnemonicGap 2
    variable mnemonicStroke 1
}

# SV_CYMENU includes the shadow and highlight in its 21 logical pixels.
# The other themes use the host font's requested height and have no rule.
proc pmMenu::headingHeight {button} {
    variable actionHeight
    variable ruleWeight

    if {$::theme ne "warp4"} {return [winfo reqheight $button]}
    set stroke [px $ruleWeight]
    return [expr {[px $actionHeight]-2*$stroke}]
}

# An OS/2 action bar wraps complete headings at a narrow frame edge.
# Preserve the original child order for both pointer and keyboard input.
proc pmMenu::layoutBar {width} {
    variable separate
    variable actionShadow
    variable actionLight
    variable actionHeight
    variable ruleWeight

    .bar delete rule
    set buttons [winfo children .bar]
    if {![llength $buttons]} {
        .bar configure -height 1
        return
    }
    set left 0
    set top 0
    set height [headingHeight [lindex $buttons 0]]
    set pitch [expr {$::theme eq "warp4" ? [px $actionHeight] : $height}]
    foreach button $buttons {
        set size [winfo reqwidth $button]
        if {$width > 1 && $left && $left+$size > $width} {
            incr top $pitch
            set left 0
        }
        if {$button in $separate} {
            set left [expr {max($left,$width-$size)}]
        }
        place $button -x $left -y $top -height $height
        incr left $size
    }
    set bottom [expr {$top+$height}]
    if {$::theme eq "warp4"} {
        set stroke [px $ruleWeight]
        foreach ink [list $actionShadow $actionLight] {
            .bar create rectangle 0 $bottom $width [expr {$bottom+$stroke}] \
                -outline {} -fill $ink -tags rule
            incr bottom $stroke
        }
    }
    .bar configure -height $bottom
}

# Aqua stores the underline index but suppresses the line on ordinary labels.
# Place the mnemonic relative to the centered text cell so wrapping the bar
# never changes the hit box. The line shares the heading's pointer bindings.
proc pmMenu::underlineHeading {button} {
    variable mnemonicGap
    variable mnemonicStroke

    if {[tk windowingsystem] ne "aqua"} {return}
    set index [$button cget -underline]
    set text [$button cget -text]
    if {$index < 0 || $index >= [string length $text]} {return}

    set font [$button cget -font]
    set prefix [font measure $font [string range $text 0 $index-1]]
    set end [font measure $font [string range $text 0 $index]]
    # Aqua shifts the text of text-only labels one point below TkComputeAnchor.
    # Match its integer division so odd caption widths never round right.
    set aquaTextOffset 1
    set x [expr {([winfo reqwidth $button]-[font measure $font $text])/2+$prefix}]
    set top [expr {([headingHeight $button]-[font metrics $font -linespace])/2+$aquaTextOffset}]
    set y [expr {$top+[font metrics $font -ascent]+[px $mnemonicGap]}]
    set line [frame $button.mnemonic -height $mnemonicStroke -width [expr {max(1,$end-$prefix)}] \
        -background [$button cget -foreground] -borderwidth 0 -takefocus 0]
    bindtags $line [bindtags $button]
    place $line -bordermode outside -x $x -y $y
}

# Keep the underline legible on both faces of an action-bar heading.
proc pmMenu::headingState {button active} {
    variable glyphs

    if {![winfo exists $button]} {return}
    if {[info exists glyphs($button)]} {
        set state [expr {$active ? "selected" : "normal"}]
        # Aqua text-only labels can retain the normal background when active.
        set paper [expr {$active ? $::blue : [.bar cget -background]}]
        $button configure -image $glyphs($button)-$state -background $paper
    }
    if {$active} {
        $button configure -state active -relief sunken
    } else {
        $button configure -state normal -relief flat
    }
    if {[winfo exists $button.mnemonic]} {
        # Aqua keeps the normal text color on a pressed label.
        $button.mnemonic configure -background [$button cget -foreground]
    }
}

# Use the original PM mnemonic rather than inferring it from the first letter.
proc pmMenu::shortcut {key} {
    if {![winfo ismapped .bar]} {return 0}
    foreach button [winfo children .bar] {
        if {[$button cget -state] eq "disabled"} {continue}
        set index [$button cget -underline]
        if {$key eq "F10" || ($index >= 0 &&
            [string equal -nocase [string index [$button cget -text] $index] $key])} {
            open $button
            if {$::pmMenu::count} {step 0 1}
            return 1
        }
    }
    return 0
}

# Headings and nested menus both notify their PM owner on open and dismissal.
proc pmMenu::register {menu id} {
    variable cascade
    variable popupID

    if {[string match ".pmContext*" $menu]} {
        set popupID($menu) $id
    } else {
        set cascade($menu) $id
    }

    if {$::native} {
        $menu configure -postcommand [list pmMenu::notify $menu 1]
        bind $menu <Unmap> [list pmMenu::notify $menu 0]
    }
}

# Forget bindings only for rows that are being replaced. The heading and
# its open surface keep their identity and receive the updated rows at idle.
proc pmMenu::resetActionBranch {menu} {
    variable cascade
    variable glyphs

    if {![resetContextBranch $menu]} {return 0}
    foreach id [array names ::item] {
        set parent [lindex $::item($id) 0]
        if {$parent eq $menu || [string match "$menu.*" $parent]} {
            unset -nocomplain ::item($id) ::itemState($id) ::checked($id)
        }
    }
    array unset cascade "$menu.*"
    array unset glyphs "$menu,*"
    array unset glyphs "$menu.*"
    unset -nocomplain ::menuDefault($menu)
    array unset ::menuDefault "$menu.*"
    return 1
}

# A context cascade belongs to the popup's owner, even in a modal frame.
proc pmMenu::notify {menu opening} {
    variable cascade
    variable popupID

    if {[info exists cascade($menu)]} {
        post submenu $cascade($menu) $opening
    } elseif {[info exists popupID($menu)] && [info exists ::contextHandle]} {
        post popupSubmenu $::contextHandle $popupID($menu) $opening $menu
    }
}

# A guest may add several shortcuts during WM_INITMENU. Measure the final
# captions together before Tk paints. A state-only change fits the same row.
proc pmMenu::updateRow {menu index {textChanged 0}} {
    variable count
    variable source
    variable pendingLayout

    for {set depth 0} {$depth < $count} {incr depth} {
        if {$source($depth) ne $menu || [info exists pendingLayout($depth)]} {continue}

        if {$textChanged} {
            set pendingLayout($depth) [after idle [list pmMenu::reflow $depth $menu]]
        } else {
            drawRow $depth $index
        }
    }
}

# Drop stale work when the pointer moves to a different menu before idle.
proc pmMenu::reflow {depth menu} {
    variable count
    variable source
    variable pendingLayout

    unset -nocomplain pendingLayout($depth)

    if {$depth >= $count || $source($depth) ne $menu || ![winfo exists $menu]} {return}

    layout $depth 0
}

# On Aqua the palette menu fits entirely inside the modeless window. A
# second transient here can become the key window as the first one resigns
# focus, leaving no visible window to receive the next click or Escape.
proc pmMenu::panel {depth} {
    variable target

    if {[tk windowingsystem] eq "aqua" && $target ne "" && [winfo exists $target]} {
        set owner [winfo toplevel $target]
        if {$owner ne "."} {return $owner.pmMenu$depth}
    }
    return .pmMenu$depth
}

proc pmMenu::unmap {depth} {
    set widget [panel $depth]
    if {![winfo exists $widget]} {return}
    if {[winfo toplevel $widget] eq $widget} {
        wm withdraw $widget
    } else {
        place forget $widget
    }
}

# Dismiss only the branches that have stopped tracking the pointer.
proc pmMenu::trim {depth} {
    variable count
    variable hover
    variable source

    after cancel $hover
    set hover ""
    while {$count > $depth} {
        incr count -1
        notify $source($count) 0
        unmap $count
    }
}

proc pmMenu::close {} {
    variable heading
    variable context
    variable intercepted
    variable target
    variable system
    variable palette

    trim 0
    headingState $heading 0
    set heading ""
    if {$target ne "" && [grab current .] eq $target} {grab release $target}
    if {$system ne "" && $target ne "" && [winfo exists $target] && [winfo class $target] eq "Label"} {
        $target configure -relief flat
    }
    if {$target eq ".pmTool.bar.name" && [winfo exists $target]} {
        $target configure -cursor {}
        unset -nocomplain ::toolStart
    }
    foreach {widget tag} $intercepted {
        if {[winfo exists $widget]} {
            bindtags $widget [lsearch -all -inline -not -exact [bindtags $widget] $tag]
        }
    }
    set target ""
    set system ""
    set palette {}
    set intercepted {}
    if {$context ne ""} {
        unmapContext $context
        set context ""
    }
    syncPointer
}

# Keep existing widget bindings intact, including a heading's own PmTrack
# tag. Only tags installed for this menu are removed when it closes.
proc pmMenu::intercept {widget tag} {
    variable intercepted

    set tags [bindtags $widget]
    if {$tag in $tags} {return}
    bindtags $widget [linsert $tags 0 $tag]
    lappend intercepted $widget $tag
}

# A mouse press in a non-key Aqua window redirects Tk's native event
# target to that window. Withdrawing it leaves the PM owner key but sends
# further clicks to the hidden popup. Reassert the current editor on release,
# before a command can open a dialog. A focus change to another app or
# interpreter must never reactivate this frame.
proc pmMenu::returnPointer {widget} {
    if {[tk windowingsystem] ne "aqua" || [winfo toplevel $widget] eq "."} {return}
    set current [focus]
    if {$current ne "" && [winfo toplevel $current] eq "." && [winfo viewable $current]} {
        focus -force $current
    }
}

# On Aqua a grab on the title icon can swallow events intended for a
# borderless menu. Route pointer and key events within this frame only.
# Leave other windows and native menu tracking to the Mac event loop.
proc pmMenu::trackFrame {widget} {
    intercept $widget PmTrack
    intercept $widget PmMenuKeys
    set owner [winfo toplevel $widget]
    foreach child [winfo children $widget] {
        set frame [winfo toplevel $child]
        if {($owner eq $frame || ($owner eq "." && $frame eq ".pmTool")) && [winfo ismapped $child]} {
            trackFrame $child
        }
    }
}

# Aqua only delivers Tk motion to the key window. Include the guest's
# separate desktop popup layers while their owner retains keyboard focus.
proc pmMenu::tracksPointer {} {
    variable count
    variable target

    return [expr {$count || $target eq ".pmTool.bar.name" ||
        ([info exists ::popupHandle] && $::desktopBounds ne "")}]
}

# Start and stop one sampler per interpreter, including when a context
# menu opens over a guest popup. Opening a menu is not a pointer move.
proc pmMenu::syncPointer {} {
    variable pointerTimer
    variable lastPointer

    after cancel $pointerTimer
    set pointerTimer ""
    if {[tk windowingsystem] eq "aqua" && [tracksPointer]} {
        set lastPointer [winfo pointerxy .]
        set pointerTimer [after idle pmMenu::watchPointer]
    }
}

# A stationary mouse leaves the selection made with the arrow keys alone.
proc pmMenu::samplePointer {current} {
    variable count
    variable lastPointer
    variable target

    if {$current eq $lastPointer} {return}
    set lastPointer $current
    if {$count || $target eq ".pmTool.bar.name"} {
        pointer move {*}$current
    } else {
        popupMotionAt {*}$current
    }
}

# A move can close the menu or open a new owner while tracking.
proc pmMenu::watchPointer {} {
    variable pointerTimer

    set pointerTimer ""
    if {![tracksPointer]} {return}
    samplePointer [winfo pointerxy .]
    if {[tracksPointer] && $pointerTimer eq ""} {
        set frameMilliseconds 16
        set pointerTimer [after $frameMilliseconds pmMenu::watchPointer]
    }
}

# Intercept input while tracking without transferring keyboard focus away
# from the current entry field. Navigation works even while a button is held.
proc pmMenu::track {{anchor ""}} {
    variable target

    if {$target ne ""} {return}

    finishClientPress
    set target $anchor
    if {$target eq ""} {
        set target [expr {[winfo ismapped .bar] ? ".bar" : ".paper.view"}]
    }
    if {[tk windowingsystem] eq "aqua"} {
        set owner [winfo toplevel $target]
        trackFrame [expr {$owner eq ".pmTool" ? "." : $owner}]
    } else {
        set keyboard [focus]
        if {$keyboard eq ""} {set keyboard .}
        intercept $target PmTrack
        intercept $keyboard PmMenuKeys
        grab set $target
    }
}

proc pmMenu::open {button} {
    variable heading
    variable context

    if {$button eq $heading || [$button cget -state] eq "disabled"} {return}
    if {$context ne ""} {close}
    headingState $heading 0
    set heading $button
    headingState $button 1
    track
    set y [expr {[winfo rooty $button] + [winfo height $button]}]
    show 0 $button.menu [winfo rootx $button] $y
}

# Use the same nonblocking popup as guest menus, including keyboard access.
proc pmMenu::systemAt {x y {anchor ""} {menu .system} {appearance {}}} {
    variable system
    variable palette

    close
    set system $menu
    set palette $appearance
    track $anchor
    show 0 $menu $x $y
    if {$anchor ne "" && $::pmMenu::count && [winfo class $anchor] eq "Label"} {
        $anchor configure -relief sunken
    }
}

proc pmMenu::contextAt {handle x y} {
    variable context

    close
    set context $handle
    track
    show 0 .pmContext $x $y
}

# Open or switch a branch without restarting the guest's tracking loop.
proc pmMenu::show {depth menu x y} {
    variable count
    variable source
    variable selected
    variable anchor
    variable pendingLayout

    if {[$menu index end] eq "none"} {
        if {!$depth} {close}
        return
    }

    if {[info exists pendingLayout($depth)]} {
        after cancel $pendingLayout($depth)
        unset pendingLayout($depth)
    }

    trim [expr {$depth+1}]

    if {$count <= $depth || $source($depth) ne $menu} {
        if {$count > $depth} {notify $source($depth) 0}

        notify $menu 1
    }

    set source($depth) $menu
    set selected($depth) -1
    set anchor($depth) [list $x $y]

    try {
        layout $depth 1
    } on error {message options} {
        unmap $depth
        close
        return -options $options $message
    }

    if {$count <= $depth} {
        set count [expr {$depth+1}]
    }

    if {!$depth} {syncPointer}
}

# Keep PM popups off the client backing store. On Aqua, overlapping sibling
# canvases can leave fragments in entries after an inline menu is dismissed.
proc pmMenu::surface {depth x y width height} {
    variable popupBevel
    variable popupOutline

    set w [panel $depth]
    set inline [expr {[string last . $w] > 0}]
    if {![winfo exists $w]} {
        set type [expr {$inline ? "frame" : "toplevel"}]
        $type $w -relief raised -borderwidth $popupBevel -takefocus 0 \
            -highlightthickness $popupOutline -highlightbackground black -highlightcolor black
        if {!$inline} {
            wm withdraw $w
            wm overrideredirect $w 1
            if {[tk windowingsystem] eq "aqua"} {
                # Remove the platform shadow and keep the square black PM outline.
                wm attributes $w -transparent 1
            }
            transientWindow $w
        }
        canvas $w.rows -borderwidth 0 -highlightthickness 0 -takefocus 0
        if {[tk windowingsystem] eq "aqua"} {bindtags $w {PmTrack PmMenuKeys}}
        bindtags $w.rows {PmTrack PmMenuKeys}
        pack $w.rows -fill both -expand 1
    }
    if {$inline} {
        set owner [winfo parent $w]
        set left [expr {max(0,min($x-[winfo rootx $owner],[winfo width $owner]-$width))}]
        set top [expr {max(0,min($y-[winfo rooty $owner],[winfo height $owner]-$height))}]
        place $w -x $left -y $top -width $width -height $height -bordermode outside
    } else {
        wm geometry $w "${width}x${height}+$x+$y"
        if {[wm state $w] eq "withdrawn"} {wm deiconify $w}
    }
    raise $w
}

# A standalone owner provides its own PM colors, typeface and scale. Keep
# the guest's font and global geometry untouched while the menu is active.
proc pmMenu::appearance {} {
    variable palette
    if {[llength $palette]} {return $palette}
    return [list warpFont $::face $::blue $::scale]
}
proc pmMenu::popupPx {pels} {
    variable palette
    if {![llength $palette]} {return [px $pels]}
    return [expr {round($pels*[lindex $palette end])}]
}

# Measure each column in physical pixels. Checkmarks always have their own
# gutter, separate from the caption, mnemonic and accelerator. Preserve the
# anchor, highlight, grab and scroll offset when a live menu changes size.
proc pmMenu::layout {depth opening} {
    lassign [appearance] captionFont paper selection

    variable glyphs
    variable source
    variable anchor
    variable bounds
    variable gutter
    variable width
    variable rowHeight
    variable popupBevel
    variable popupOutline

    set menu $source($depth)
    set end [$menu index end]

    if {$end eq "none"} {return}

    lassign $anchor($depth) x y
    set gutter [popupPx 20]
    set rowHeight [expr {[font metrics $captionFont -linespace] + [popupPx 4]}]
    if {[llength [array names glyphs "$menu,*"]]} {
        # The PM popup rows are one conditional cascade cell high.
        set rowHeight [image height pm-cascade-1]
    }
    set bounds($depth) {}
    set label 0
    set shortcut 0
    set height 0
    for {set i 0} {$i <= $end} {incr i} {
        lappend bounds($depth) $height
        if {[$menu type $i] eq "separator"} {
            incr height [popupPx 7]
            continue
        }
        incr height $rowHeight
        if {[info exists glyphs($menu,$i)] && $glyphs($menu,$i) ne ""} {
            set art $glyphs($menu,$i)
            set text [image width $art-normal]
            set key 0
            if {[$menu entrycget $i -accelerator] ne ""} {
                set key [image width $art-key-normal]
            }
        } else {
            set text [font measure $captionFont [$menu entrycget $i -label]]
            set key [font measure $captionFont [$menu entrycget $i -accelerator]]
        }
        set label [expr {max($label, $text)}]
        set shortcut [expr {max($shortcut, $key)}]
    }
    set width($depth) [expr {$gutter*2 + $label + ($shortcut ? $shortcut+[popupPx 20] : 0)}]
    set w [panel $depth]
    set c $w.rows
    # Menu anchors and monitorArea share Tk's desktop coordinates. The
    # usable rectangle can start on a secondary display or above the Dock.
    lassign [monitorArea] left top sw sh
    set edge [expr {$popupBevel+$popupOutline}]
    set dw [expr {min($sw, $width($depth)+2*$edge)}]
    set dh [expr {min($sh, $height+2*$edge)}]
    if {$depth > 0 && $x+$dw > $left+$sw} {
        set x [expr {[winfo rootx [panel [expr {$depth-1}]]]-$dw+$edge}]
    }
    set x [expr {max($left,min($x,$left+$sw-$dw))}]
    set y [expr {max($top,min($y,$top+$sh-$dh))}]
    surface $depth $x $y $dw $dh
    $w configure -background $paper
    $c configure -background $paper -yscrollincrement [popupPx 6] -scrollregion [list 0 0 $width($depth) $height]
    $c delete all

    if {$opening} {$c yview moveto 0}

    for {set i 0} {$i <= $end} {incr i} {
        drawRow $depth $i
    }
}

proc pmMenu::drawRow {depth i} {
    lassign [appearance] captionFont paper selection

    variable glyphs
    variable mnemonicGap
    variable mnemonicStroke
    variable selected
    variable source
    variable gutter
    variable width
    variable bounds
    variable rowHeight

    set m $source($depth)
    set c [panel $depth].rows
    set top [lindex $bounds($depth) $i]
    set right $width($depth)
    set tag row$i
    set type [$m type $i]
    $c delete $tag
    if {$type eq "separator"} {
        set y [expr {$top+[popupPx 3]}]
        $c create line 1 $y $right $y -fill #777777 -tags $tag
        incr y
        $c create line 1 $y $right $y -fill white -tags $tag
        return
    }

    set active [expr {$selected($depth) == $i}]
    set bottom [expr {$top+$rowHeight}]
    set y [expr {$top+$rowHeight/2}]
    set ink [expr {$active ? "white" : "black"}]
    if {[$m entrycget $i -state] eq "disabled"} {set ink #777777}
    if {$active} {
        $c create rectangle 0 $top $right $bottom -outline {} -fill $selection -tags $tag
    }
    if {[info exists glyphs($m,$i)] && $glyphs($m,$i) ne ""} {
        set art $glyphs($m,$i)
        set state [expr {$active ? "selected" : "normal"}]
        if {[$m entrycget $i -state] eq "disabled"} {set state disabled}
        $c create image $gutter $y -image $art-$state -anchor w -tags $tag
        if {[$m entrycget $i -accelerator] ne ""} {
            $c create image [expr {$right-$gutter}] $y -image $art-key-$state -anchor e -tags $tag
        }
    } else {
        set text [$m entrycget $i -label]
        $c create text $gutter $y -text $text -font $captionFont -anchor w -fill $ink -tags $tag
        set key [$m entrycget $i -underline]
        if {$key >= 0} {
            set x [expr {$gutter+[font measure $captionFont [string range $text 0 $key-1]]}]
            set end [expr {$x+[font measure $captionFont [string index $text $key]]}]
            set baseline [expr {$y-[font metrics $captionFont -linespace]/2+[font metrics $captionFont -ascent]}]
            set line [expr {$baseline+[popupPx $mnemonicGap]}]
            $c create line $x $line $end $line -width $mnemonicStroke -fill $ink -tags $tag
        }
        set x [expr {$right-$gutter}]
        $c create text $x $y -text [$m entrycget $i -accelerator] -font $captionFont -anchor e -fill $ink -tags $tag
    }
    if {$type eq "cascade"} {
        set child [$m entrycget $i -menu]
        set conditional [info exists ::menuDefault($child)]
        set arrow pm-cascade-$conditional
        if {$arrow in [image names]} {
            set arrowTag [expr {$conditional ? "defaultArrow$i" : "cascadeArrow$i"}]
            $c create image [expr {$right-$gutter/2}] $y -image $arrow -tags [list $tag $arrowTag]
        } else {
            # A standalone Tk frame can initialize before the host has supplied its artwork.
            # Fallback triangle dimensions and right inset in logical PM pixels.
            set arrowInset [popupPx 13]
            set halfHeight [popupPx 4]
            set arrowWidth [popupPx 7]
            set x [expr {$right-$arrowInset}]
            $c create polygon $x [expr {$y-$halfHeight}] [expr {$x+$arrowWidth}] $y \
                $x [expr {$y+$halfHeight}] -fill $ink -tags $tag
        }
    } elseif {$type in {checkbutton radiobutton}} {
        set var [$m entrycget $i -variable]
        if {[info exists $var] &&
            ($type eq "radiobutton" ? [set $var] eq [$m entrycget $i -value] : [set $var])} {
            $c create line [popupPx 4] $y [popupPx 8] [expr {$y+[popupPx 4]}] [popupPx 15] [expr {$y-[popupPx 5]}] \
                -fill $ink -width [popupPx 2] -tags [list $tag check$i]
        }
    }
    if {[info exists ::menuDefault($m)] && $::menuDefault($m) == $i} {
        $c create rectangle 1 [expr {$top+1}] [expr {$right-2}] [expr {$bottom-2}] \
            -outline $ink -tags [list $tag defaultItem$i]
    }
}

# A short delay lets the pointer cross neighboring rows diagonally.
proc pmMenu::highlight {depth i {pointer 1}} {
    variable source
    variable selected
    variable hover

    set menu $source($depth)
    if {$i >= 0 && ([$menu type $i] eq "separator" || [$menu entrycget $i -state] eq "disabled")} {
        set i -1
    }
    set old $selected($depth)
    if {$old == $i} {return}
    trim [expr {$depth+1}]
    set selected($depth) $i
    if {$old >= 0} {drawRow $depth $old}
    if {$i < 0} {return}
    drawRow $depth $i
    if {$pointer && [$menu type $i] eq "cascade"} {
        set hover [after 160 [list pmMenu::expand $depth]]
    }
}

proc pmMenu::expand {depth} {
    variable popupBevel
    variable popupOutline
    variable selected
    variable source
    variable bounds
    variable count

    if {$depth >= $count} {return}
    set i $selected($depth)
    set m $source($depth)
    if {$i < 0 || [$m type $i] ne "cascade"} {return}
    set c [panel $depth].rows
    # A keyboard cascade can open in the same turn as its parent.
    if {![winfo ismapped $c] || [winfo width $c] <= 1} {
        update idletasks
        if {$depth >= $count || $source($depth) ne $m || $selected($depth) != $i} {return}
    }
    set x [expr {[winfo rootx $c]+[winfo width $c]}]
    set edge [expr {$popupBevel+$popupOutline}]
    set y [expr {int([winfo rooty $c]+[lindex $bounds($depth) $i]-[$c canvasy 0]-$edge)}]
    show [expr {$depth+1}] [$m entrycget $i -menu] $x $y
}

proc pmMenu::invoke {depth arrow} {
    variable source
    variable selected

    set m $source($depth)
    set i $selected($depth)
    if {$i < 0} {return}
    if {[$m type $i] eq "cascade"} {
        set m [$m entrycget $i -menu]
        if {$arrow || ![info exists ::menuDefault($m)]} {
            expand $depth
            return
        }
        set i $::menuDefault($m)
    }
    if {[$m entrycget $i -state] ne "disabled"} {
        # A frame command follows WM_MENUEND. Context menus keep their owner
        # until the selection has been dispatched.
        if {[info exists ::pmMenu::cascade($m)]} {
            close
            $m invoke $i
        } elseif {$m eq $::pmMenu::system} {
            # Hide the popup before a move, minimize or close can change focus.
            close
            $m invoke $i
        } else {
            try {
                $m invoke $i
            } finally {
                close
            }
        }
    }
}

# A grab redirects popup events to the menu bar or client, and OS hit
# testing can return an unrelated top-level window. Test the visible menu
# surfaces in stacking order, including a submenu overlapping its parent.
proc pmMenu::hitAt {x y} {
    variable count

    for {set depth [expr {$count-1}]} {$depth >= 0} {incr depth -1} {
        set rows [panel $depth].rows
        if {[contains $rows $x $y]} {return $rows}
    }
    if {$::pmMenu::system ne "" || ![winfo exists .bar]} {return ""}
    foreach button [winfo children .bar] {
        if {[contains $button $x $y]} {return $button}
    }
    return ""
}

proc pmMenu::contains {widget x y} {
    if {![winfo ismapped $widget]} {return 0}
    set left [winfo rootx $widget]
    set top [winfo rooty $widget]
    return [expr {$x >= $left && $x < $left+[winfo width $widget] &&
                  $y >= $top && $y < $top+[winfo height $widget]}]
}

# Resolve screen coordinates so a drag starting over a heading can end on
# a different heading or a row in any visible submenu.
proc pmMenu::pointer {action x y} {
    variable count
    variable heading
    variable bounds
    variable gutter
    variable source
    variable target

    if {$target eq ".pmTool.bar.name"} {
        if {$action eq "move"} {moveTool $x $y}
        if {$action eq "press"} {commitToolMove; close}
        return
    }
    set hit [hitAt $x $y]
    if {$count == 1 && $source(0) eq $::pmMenu::system && $hit ne "[panel 0].rows"} {
        if {$action eq "move"} {highlight 0 -1}
        if {$action eq "press"} {close}
        return
    }
    if {[string match .bar.b* $hit] && [winfo exists $hit.menu]} {
        if {$action eq "press" && $hit eq $heading} {
            close
        } elseif {$action eq "press" || $heading ne ""} {
            open $hit
        }
        return
    }
    if {![regexp {\.pmMenu([0-9]+)\.rows$} $hit -> depth] || $depth >= $count} {
        if {$action eq "press"} {close}
        return
    }
    set row [$hit canvasy [expr {$y-[winfo rooty $hit]}]]
    set i [lsearch -bisect -real $bounds($depth) $row]
    highlight $depth $i
    if {$action eq "release"} {
        invoke $depth [expr {$x >= [winfo rootx $hit]+[winfo width $hit]-$gutter}]
    }
}

proc pmMenu::step {depth delta} {
    variable source
    variable selected
    variable rowHeight
    variable bounds

    set m $source($depth)
    set total [llength $bounds($depth)]
    set i $selected($depth)
    if {$i < 0 && $delta < 0} {set i 0}
    for {set n 0} {$n < $total} {incr n} {
        set i [expr {($i+$delta+$total)%$total}]
        if {[$m type $i] eq "separator" || [$m entrycget $i -state] eq "disabled"} {continue}
        highlight $depth $i 0
        set c [panel $depth].rows
        set y [lindex $bounds($depth) $i]
        if {$y < [$c canvasy 0] || $y+$rowHeight > [$c canvasy [winfo height $c]]} {
            $c yview moveto [expr {double($y)/[lindex [$c cget -scrollregion] 3]}]
        }
        break
    }
}

proc pmMenu::key {key} {
    variable count
    variable selected
    variable source
    variable heading
    variable target

    if {$target eq ".pmTool.bar.name"} {
        moveToolKey $key
        return
    }
    set depth [expr {$count-1}]
    if {$depth < 0} {return}
    set m $source($depth)
    set i $selected($depth)
    switch -- $key {
        Escape {
            if {$depth} {trim $depth} else {close}
        }
        Up - Down {step $depth [expr {$key eq "Up" ? -1 : 1}]}
        Left - Right {
            if {$key eq "Left" && $depth} {
                trim $depth
            } elseif {$key eq "Right" && $i >= 0 && [$m type $i] eq "cascade"} {
                expand $depth
                if {$count > $depth+1} {step [expr {$depth+1}] 1}
            } elseif {$heading ne ""} {
                set buttons [winfo children .bar]
                set delta [expr {$key eq "Left" ? -1 : 1}]
                set n [expr {([lsearch -exact $buttons $heading]+$delta)%[llength $buttons]}]
                open [lindex $buttons $n]
                step 0 1
            }
        }
        Return - KP_Enter - space {
            invoke $depth 0
            if {$count > $depth+1} {step [expr {$depth+1}] 1}
        }
        default {
            if {[string length $key] != 1} {return}
            for {set n 0} {$n <= [$m index end]} {incr n} {
                if {[$m type $n] eq "separator" || [$m entrycget $n -state] eq "disabled"} {continue}
                set pos [$m entrycget $n -underline]
                if {$pos >= 0 && [string equal -nocase [string index [$m entrycget $n -label] $pos] $key]} {
                    highlight $depth $n 0
                    invoke $depth 0
                    break
                }
            }
        }
    }
}

proc pmMenu::wheel {x y delta} {
    set hit [hitAt $x $y]
    if {[regexp {\.pmMenu([0-9]+)\.rows$} $hit -> depth]} {
        trim [expr {$depth+1}]
        $hit yview scroll [expr {$delta < 0 ? 3 : -3}] units
        pointer move $x $y
    }
}

bind PmTrack <ButtonPress-1> {pmMenu::pointer press %X %Y; break}
bind PmTrack <Double-Button-1> {
    if {$::pmMenu::target in {.caption.icon .pmTool.bar.icon} && [pmMenu::contains $::pmMenu::target %X %Y]} {
        iconClose $::pmMenu::target
    } elseif {$::pmMenu::target ne "" && [winfo exists $::pmMenu::target] &&
              [bind $::pmMenu::target <<PMSystemClose>>] ne "" &&
              [pmMenu::contains $::pmMenu::target %X %Y]} {
        set systemAnchor $::pmMenu::target
        pmMenu::close
        event generate $systemAnchor <<PMSystemClose>>
        unset systemAnchor
    } else {
        pmMenu::pointer press %X %Y
    }
    break
}
bind PmTrack <Motion> {pmMenu::pointer move %X %Y; break}
bind PmTrack <Enter> {pmMenu::pointer move %X %Y; break}
bind PmTrack <ButtonRelease-1> {
    pmMenu::returnPointer %W
    pmMenu::pointer release %X %Y
    break
}
bind PmTrack <ButtonPress-3> {
    pmMenu::returnPointer %W
    pmMenu::close
    break
}
bind PmTrack <MouseWheel> {pmMenu::wheel %X %Y %D; break}
bind PmMenuKeys <KeyPress> {pmMenu::key %K; break}
