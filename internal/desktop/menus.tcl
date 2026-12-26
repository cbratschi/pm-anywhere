# The Tk menu tree stores the PM commands and accelerators. A themed popup
# draws those entries without entering the platform's blocking menu loop.
namespace eval pmMenu {
    variable count 0
    variable heading ""
    variable hover ""
    variable context ""
    variable keyboard ""
    variable target ""
}

# Only cascades in the guest menu bar have a PM owner to notify.
proc pmMenu::notify {menu opening} {
    variable cascade

    if {[info exists cascade($menu)]} {
        post submenu $cascade($menu) $opening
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
        wm withdraw .pmMenu$count
    }
}

proc pmMenu::close {} {
    variable heading
    variable context
    variable keyboard
    variable target

    trim 0
    if {[winfo exists $heading]} {$heading configure -state normal}
    set heading ""
    if {$target ne "" && [grab current .] eq $target} {grab release $target}
    foreach {widget tag} [list $target PmTrack $keyboard PmMenuKeys] {
        if {[winfo exists $widget]} {
            bindtags $widget [lsearch -all -inline -not -exact [bindtags $widget] $tag]
        }
    }
    set target ""
    set keyboard ""
    if {$context ne ""} {
        unmapContext $context
        set context ""
    }
}

# Intercept input while tracking without transferring keyboard focus away
# from the current entry field. Navigation works even while a button is held.
proc pmMenu::track {{anchor ""}} {
    variable target
    variable keyboard

    if {$target ne ""} {return}

    finishClientPress
    set target $anchor
    if {$target eq ""} {
        set target [expr {[winfo ismapped .bar] ? ".bar" : ".paper.view"}]
    }
    set keyboard [focus]
    if {$keyboard eq ""} {set keyboard .}
    bindtags $target [linsert [bindtags $target] 0 PmTrack]
    bindtags $keyboard [linsert [bindtags $keyboard] 0 PmMenuKeys]
    grab set $target
}

proc pmMenu::open {button} {
    variable heading
    variable context

    if {$button eq $heading || [$button cget -state] eq "disabled"} {return}
    if {$context ne ""} {close}
    if {[winfo exists $heading]} {$heading configure -state normal}
    set heading $button
    $button configure -state active
    track
    set y [expr {[winfo rooty $button] + [winfo height $button]}]
    show 0 [$button cget -menu] [winfo rootx $button] $y
}

# Use the same nonblocking popup as guest menus, including keyboard access.
proc pmMenu::systemAt {x y {anchor ""}} {
    close
    track $anchor
    show 0 .system $x $y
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

    if {[$menu index end] eq "none"} {return}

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

    layout $depth 1

    if {$count <= $depth} {
        set count [expr {$depth+1}]
        wm deiconify .pmMenu$depth
        raise .pmMenu$depth
    }
}

# Measure each column in physical pixels. Checkmarks always have their own
# gutter, separate from the caption, mnemonic and accelerator. Preserve the
# anchor, highlight, grab and scroll offset when a live menu changes size.
proc pmMenu::layout {depth opening} {
    variable source
    variable anchor
    variable bounds
    variable gutter
    variable width
    variable rowHeight

    set menu $source($depth)
    set end [$menu index end]

    if {$end eq "none"} {return}

    lassign $anchor($depth) x y
    set gutter [px 20]
    set rowHeight [expr {[font metrics warpFont -linespace] + [px 4]}]
    set bounds($depth) {}
    set label 0
    set shortcut 0
    set height 0
    for {set i 0} {$i <= $end} {incr i} {
        lappend bounds($depth) $height
        if {[$menu type $i] eq "separator"} {
            incr height [px 7]
            continue
        }
        incr height $rowHeight
        set text [font measure warpFont [$menu entrycget $i -label]]
        set key [font measure warpFont [$menu entrycget $i -accelerator]]
        set label [expr {max($label, $text)}]
        set shortcut [expr {max($shortcut, $key)}]
    }
    set width($depth) [expr {$gutter*2 + $label + ($shortcut ? $shortcut+[px 20] : 0)}]
    set w .pmMenu$depth
    set c $w.rows
    if {![winfo exists $w]} {
        toplevel $w -relief raised -borderwidth 2 -takefocus 0
        wm withdraw $w
        wm overrideredirect $w 1
        transientWindow $w
        canvas $c -borderwidth 0 -highlightthickness 0 -takefocus 0 -yscrollincrement [px 6]
        bindtags $c {PmTrack}
        pack $c -fill both -expand 1
    }
    $w configure -background $::face
    $c configure -background $::face -scrollregion [list 0 0 $width($depth) $height]
    $c delete all

    if {$opening} {$c yview moveto 0}

    for {set i 0} {$i <= $end} {incr i} {
        drawRow $depth $i
    }
    set sw [winfo screenwidth .]
    set sh [winfo screenheight .]
    set dw [expr {min($sw, $width($depth)+4)}]
    set dh [expr {min($sh, $height+4)}]
    if {$depth > 0 && $x+$dw > $sw} {
        set x [expr {[winfo rootx .pmMenu[expr {$depth-1}]]-$dw+2}]
    }
    set x [expr {max(0, min($x,$sw-$dw))}]
    set y [expr {max(0, min($y,$sh-$dh))}]
    wm geometry $w "${dw}x${dh}+$x+$y"
}

proc pmMenu::drawRow {depth i} {
    variable selected
    variable source
    variable gutter
    variable width
    variable bounds
    variable rowHeight

    set m $source($depth)
    set c .pmMenu$depth.rows
    set top [lindex $bounds($depth) $i]
    set right $width($depth)
    set tag row$i
    set type [$m type $i]
    $c delete $tag
    if {$type eq "separator"} {
        set y [expr {$top+[px 3]}]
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
        $c create rectangle 0 $top $right $bottom -outline {} -fill $::blue -tags $tag
    }
    set text [$m entrycget $i -label]
    $c create text $gutter $y -text $text -font warpFont -anchor w -fill $ink -tags $tag
    set key [$m entrycget $i -underline]
    if {$key >= 0} {
        set x [expr {$gutter+[font measure warpFont [string range $text 0 $key-1]]}]
        set end [expr {$x+[font measure warpFont [string index $text $key]]}]
        set line [expr {$top+[px 2]+[font metrics warpFont -ascent]+1}]
        $c create line $x $line $end $line -fill $ink -tags $tag
    }
    set x [expr {$right-$gutter}]
    $c create text $x $y -text [$m entrycget $i -accelerator] -font warpFont -anchor e -fill $ink -tags $tag
    if {$type eq "cascade"} {
        set child [$m entrycget $i -menu]
        if {[info exists ::menuDefault($child)]} {
            $c create rectangle $x [expr {$top+1}] [expr {$right-2}] [expr {$bottom-2}] -outline $ink -tags $tag
        }
        set x [expr {$right-[px 13]}]
        set r [px 4]
        $c create polygon $x [expr {$y-$r}] [expr {$x+[px 7]}] $y $x [expr {$y+$r}] -fill $ink -tags $tag
    } elseif {$type in {checkbutton radiobutton}} {
        set var [$m entrycget $i -variable]
        if {[info exists $var] &&
            ($type eq "radiobutton" ? [set $var] eq [$m entrycget $i -value] : [set $var])} {
            $c create line [px 4] $y [px 8] [expr {$y+[px 4]}] [px 15] [expr {$y-[px 5]}] \
                -fill $ink -width [px 2] -tags [list $tag check$i]
        }
    }
    if {[info exists ::menuDefault($m)] && $::menuDefault($m) == $i} {
        $c create rectangle 1 [expr {$top+1}] [expr {$right-2}] [expr {$bottom-2}] -outline $ink -tags $tag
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
    variable selected
    variable source
    variable bounds
    variable count

    if {$depth >= $count} {return}
    set i $selected($depth)
    set m $source($depth)
    if {$i < 0 || [$m type $i] ne "cascade"} {return}
    set c .pmMenu$depth.rows
    set x [expr {[winfo rootx $c]+[winfo width $c]}]
    set y [expr {int([winfo rooty $c]+[lindex $bounds($depth) $i]-[$c canvasy 0]-2)}]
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
        } else {
            $m invoke $i
            close
        }
    }
}

# A grab redirects popup events to the menu bar or client, and OS hit
# testing can return an unrelated top-level window. Test the visible menu
# surfaces in stacking order, including a submenu overlapping its parent.
proc pmMenu::hitAt {x y} {
    variable count

    for {set depth [expr {$count-1}]} {$depth >= 0} {incr depth -1} {
        set rows .pmMenu$depth.rows
        if {[contains $rows $x $y]} {return $rows}
    }
    foreach button [pack slaves .bar] {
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

    set hit [hitAt $x $y]
    if {[string match .bar.b* $hit] && [winfo class $hit] eq "Menubutton"} {
        if {$action eq "press" && $hit eq $heading} {
            close
        } elseif {$action eq "press" || $heading ne ""} {
            open $hit
        }
        return
    }
    if {![regexp {^\.pmMenu([0-9]+)\.rows$} $hit -> depth] || $depth >= $count} {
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
        set c .pmMenu$depth.rows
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
                set buttons [pack slaves .bar]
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
    if {[regexp {^\.pmMenu([0-9]+)\.rows$} $hit -> depth]} {
        trim [expr {$depth+1}]
        $hit yview scroll [expr {$delta < 0 ? 3 : -3}] units
        pointer move $x $y
    }
}

bind PmTrack <ButtonPress-1> {pmMenu::pointer press %X %Y; break}
bind PmTrack <Double-Button-1> {
    if {$::pmMenu::target eq ".caption.icon" && [pmMenu::contains .caption.icon %X %Y]} {
        iconClose
    } else {
        pmMenu::pointer press %X %Y
    }
    break
}
bind PmTrack <Motion> {pmMenu::pointer move %X %Y; break}
bind PmTrack <Enter> {pmMenu::pointer move %X %Y; break}
bind PmTrack <ButtonRelease-1> {pmMenu::pointer release %X %Y; break}
bind PmTrack <ButtonPress-3> {pmMenu::close; break}
bind PmTrack <MouseWheel> {pmMenu::wheel %X %Y %D; break}
bind PmMenuKeys <KeyPress> {pmMenu::key %K; break}
