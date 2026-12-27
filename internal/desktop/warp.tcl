# Shared artwork comes from internal/chrome. The zoom state selects Restore.
proc glyph {kind down} {
    set c .caption.$kind
    $c delete all
    if {$kind eq "max" && $::zoomed} {set kind restore}
    if {[info exists ::controlSize]} {
        $c create image 0 0 -anchor nw -image pm-$kind-$down
    }
}

proc releaseControl {kind action x y} {
    glyph $kind 0
    if {$x>=0 && $x<[winfo width .caption.$kind] && $y>=0 && $y<[winfo height .caption.$kind]} { {*}$action }
}

# The window manager needs a managed frame to minimize. Remember the PM
# bounds before Tk temporarily adds the native borders and caption.
proc minimize {} {
    if {[wm state .] eq "iconic"} {return}

    unset -nocomplain ::drag
    set bounds [wm geometry .]
    wm overrideredirect . 0
    wm iconify .
    set ::minimizedBounds $bounds
}

# Restore custom chrome before applying the saved geometry. A dialog's
# current template and theme determine its size even after a hidden restyle.
proc restoreMappedFrame {} {
    if {!$::native && ![wm overrideredirect .]} {
        wm overrideredirect . 1
        post restored
    }

    if {![info exists ::minimizedBounds]} {return}

    set bounds $::minimizedBounds
    unset ::minimizedBounds

    if {$::fixed} {
        wm geometry . ""
        regsub {^[0-9]+x[0-9]+} $bounds "" bounds
    }

    wm geometry . $bounds
}

proc maximizeWindow {} {
    if {$::fixed || $::screen} {return}
    unset -nocomplain ::drag
    if {$::native} {wm state . zoomed; return}
    if {$::zoomed} {return}
    set ::normalSize [wm geometry .]
    set ::zoomed 1
    layoutEdges
    wm geometry . [winfo screenwidth .]x[winfo screenheight .]+0+0
    glyph max 0
}

proc restoreWindow {} {
    unset -nocomplain ::drag
    if {$::native && !$::zoomed} {wm state . normal; return}
    if {!$::zoomed} {return}
    set ::zoomed 0
    layoutEdges
    wm geometry . $::normalSize
    glyph max 0
}

proc toggleZoom {} {
    if {$::zoomed} {restoreWindow} else {maximizeWindow}
}

# Extend the lower and right hit areas without painting over guest pixels.
# Test the outer window in screen pixels so all client surfaces agree.
proc resizeZone {x y} {
    if {$::native || $::zoomed || $::fixed || $::screen || [info exists ::workerGeometry]} {
        return {}
    }

    set right [expr {[winfo rootx .]+[winfo width .]-$x}]
    set bottom [expr {[winfo rooty .]+[winfo height .]-$y}]

    if {$right <= 0 || $bottom <= 0} {return {}}

    # The corner needs a wider target than a single edge at each host DPI.
    set cornerGrip [px 18]
    set edgeGrip [px 8]

    # Keep the full PM scrollbar clickable inside the extended grip.
    if {[info exists ::frameScrollWidth] && $::frameScrollWidth > 0 && $right <= $cornerGrip} {
        set clientRight [expr {[winfo rootx .paper.view]+[winfo width .paper.view]}]
        set clientTop [winfo rooty .paper.view]

        if {$x >= $clientRight-[px $::frameScrollWidth] && $x < $clientRight &&
            $y >= $clientTop && $y < $clientTop+[winfo height .paper.view]} {
            return {}
        }
    }

    if {$right <= $cornerGrip && $bottom <= $cornerGrip} {return se}
    if {$right <= $edgeGrip} {return e}
    if {$bottom <= $edgeGrip} {return s}
    return {}
}

# Let the client recover its own cursor as soon as the pointer moves away.
proc releaseResizeCursor {} {
    if {![info exists ::resizeOwner]} {return}

    lassign $::resizeOwner widget cursor
    unset ::resizeOwner

    if {[winfo exists $widget]} {$widget configure -cursor $cursor}
}

proc hoverResize {widget x y} {
    set edge [resizeZone $x $y]

    if {$edge eq ""} {
        releaseResizeCursor
        return 0
    }

    if {![info exists ::resizeOwner] || [lindex $::resizeOwner 0] ne $widget} {
        releaseResizeCursor
        cancelClientMotion

        set ::resizeOwner [list $widget [$widget cget -cursor]]
    }

    set cursor $::edgeCursor($edge)

    if {[$widget cget -cursor] ne $cursor} {
        $widget configure -cursor $cursor
    }

    return 1
}

# Give a press on the enlarged border priority over the guest. A drag
# started inside the document keeps its original capture at the border.
proc enableResizeZone {widget} {
    set tags [bindtags $widget]
    if {"PmResize" ni $tags} {bindtags $widget [linsert $tags 0 PmResize]}
}

bind PmResize <Motion> {
    if {[hoverResize %W %X %Y]} {break}
}
bind PmResize <Leave> {
    if {![info exists ::resizeDrag]} {releaseResizeCursor}
}
bind PmResize <ButtonPress-1> {
    set edge [resizeZone %X %Y]

    if {$edge ne ""} {
        hoverResize %W %X %Y
        set ::resizeDrag %W
        startDrag $edge %X %Y
        break
    }
}
bind PmResize <B1-Motion> {
    if {[info exists ::resizeDrag]} {
        dragFrame %X %Y
        break
    }
}
bind PmResize <ButtonRelease-1> {
    if {[info exists ::resizeDrag]} {
        dragFrame %X %Y
        unset -nocomplain ::drag ::resizeDrag
        releaseResizeCursor
        break
    }
}

proc makeEdges {} {
    foreach {edge cursor} {
        nw top_left_corner ne top_right_corner sw bottom_left_corner se bottom_right_corner
        n top_side s bottom_side w left_side e right_side
    } {
        if {[tk windowingsystem] eq "win32"} {
            set cursor [dict get {nw size_nw_se se size_nw_se sw size_ne_sw ne size_ne_sw n size_ns s size_ns w size_we e size_we} $edge]
        }
        set ::edgeCursor($edge) $cursor
        set w .edge$edge
        frame $w -cursor $cursor -background $::face
        bind $w <ButtonPress-1> [list startDrag $edge %X %Y]
        bind $w <B1-Motion> {dragFrame %X %Y}
        bind $w <ButtonRelease-1> {dragFrame %X %Y}
    }

    foreach widget {.paper .paper.view .edgee .edges .edgese} {
        enableResizeZone $widget
    }
}

proc layoutEdges {} {
    releaseResizeCursor
    unset -nocomplain ::resizeDrag
    set border [px 4]
    foreach edge {n s e w ne se nw sw} {
        set w .edge$edge
        if {$::native || $::fixed || $::zoomed || $::screen || [info exists ::workerGeometry]} {
            place forget $w
            continue
        }
        set x [expr {[string first e $edge]>=0}]
        set y [expr {[string first s $edge]>=0}]
        set anchor [lindex {nw ne sw se} [expr {2*$y+$x}]]
        place $w -bordermode outside -relx $x -rely $y -anchor $anchor -width $border -height $border
        if {$edge in {n s}} {place configure $w -relwidth 1 -width [expr {-2*$border}] -x $border}
        if {$edge in {w e}} {place configure $w -relheight 1 -height [expr {-2*$border}] -y $border}

        # The extended southeast hit area already covers the corner. Keep
        # its opaque widget inside the border so the scrollbar stays visible.
        if {[string length $edge] == 2 && $edge ne "se"} {
            place configure $w -width [px 6] -height [px 6]
        }

        raise $w
    }
}

proc startDrag {edge x y} {
    if {$::zoomed || $::screen || ($::fixed && $edge ne "move")} {return}
    set ::drag [list $edge $x $y [winfo x .] [winfo y .] [winfo width .] [winfo height .]]
}

proc dragFrame {x y} {
    if {$::zoomed || ![info exists ::drag]} {return}
    lassign $::drag edge x0 y0 left top w h
    set dx [expr {$x-$x0}]
    set dy [expr {$y-$y0}]
    if {$edge eq "move"} {
        # Position-only requests must not enlarge small fixed PM dialogs.
        wm geometry . +[expr {$left+$dx}]+[expr {$top+$dy}]
        return
    }

    # File Browser reserves a minimum width for its original toolbar.
    lassign [wm minsize .] minW minH
    if {[string first w $edge]>=0} {
        set dx [expr {min($dx,$w-$minW)}]
        incr left $dx
        incr w [expr {-$dx}]
    }
    if {[string first n $edge]>=0} {
        set dy [expr {min($dy,$h-$minH)}]
        incr top $dy
        incr h [expr {-$dy}]
    }
    if {[string first e $edge]>=0} {incr w $dx}
    if {[string first s $edge]>=0} {incr h $dy}

    wm geometry . [expr {max($minW,$w)}]x[expr {max($minH,$h)}]+$left+$top
}
