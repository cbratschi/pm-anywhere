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

# Return whether the main window changed decorations. On Aqua, override
# redirect prevents the window from becoming the keyboard and mouse target.
# Hide just the title bar there and leave the document managed by AppKit.
proc setFrameBorderless {borderless} {
    if {[tk windowingsystem] eq "aqua" && ![catch {wm attributes . -stylemask} style]} {
        if {("titled" ni $style) == $borderless} {return 0}
        if {$borderless} {
            set style [lsearch -all -inline -exact -not $style titled]
        } else {
            lappend style titled
        }
        wm attributes . -stylemask $style
        # The style switch fixes a new window at Tk's placeholder height.
        # Let its PM controls request the first size before centering it.
        if {[wm state .] eq "withdrawn"} {wm geometry . ""}
    } else {
        if {[wm overrideredirect .] == $borderless} {return 0}
        wm overrideredirect . $borderless
    }
    return 1
}

# The window manager needs a managed frame to minimize. Remember the PM
# bounds before Tk temporarily adds the native borders and caption.
proc minimize {} {
    if {[wm state .] eq "iconic"} {return}

    unset -nocomplain ::drag
    if {$::native && !$::screen && !$::fixed} {
        wm iconify .
        return
    }

    set bounds [wm geometry .]
    if {$::zoomed} {set bounds $::normalSize}
    setFrameBorderless 0
    wm iconify .
    set ::minimizedBounds [list $bounds $::zoomed]
}

# Ignore stale Map events from the temporary managed wrapper. A real
# restore may use a different title bar or a new PM dialog template.
proc restoreMappedFrame {} {
    if {![winfo ismapped .]} {return}

    if {[info exists ::minimizedBounds]} {
        lassign $::minimizedBounds bounds maximized
        unset ::minimizedBounds
    } elseif {!$::native && [wm state .] eq "zoomed"} {
        # The host restored a managed window after a hidden theme change.
        nativeZoom 0
        update idletasks
        set bounds [wm geometry .]
        set maximized 1
    }

    if {(!$::native || $::screen) && [setFrameBorderless 1]} {
        post restored
    }

    if {![info exists bounds]} {return}

    if {$::screen} {
        fillMonitor
    } elseif {$::fixed} {
        wm geometry . ""
        regsub {^[0-9]+x[0-9]+} $bounds "" position
        wm geometry . $position
    } elseif {$maximized} {
        set ::zoomed 0
        set ::resumeBounds [list $bounds 1]
        restoreDocumentBounds
    } else {
        wm geometry . $bounds
    }
}

# Use the current monitor for a guest screen and its work area for an
# ordinary maximized window. Other hosts fall back to the Tk display.
proc monitorArea {{screen 0}} {
    if {$screen && [info exists ::monitorBounds]} {return $::monitorBounds}
    if {!$screen && [info exists ::workBounds]} {return $::workBounds}
    return [list 0 0 [winfo screenwidth .] [winfo screenheight .]]
}

# A frame can move to a second monitor without a DPI change. Only replace
# its geometry when the available rectangle actually changes.
proc setMonitorArea {x y width height sx sy sw sh} {
    if {$width <= 0 || $height <= 0 || $sw <= 0 || $sh <= 0} {return}

    set previous [monitorArea $::screen]
    set ::workBounds [list $x $y $width $height]
    set ::monitorBounds [list $sx $sy $sw $sh]

    if {($::zoomed || $::screen) && [winfo ismapped .] && $previous ne [monitorArea $::screen]} {
        fillMonitor
    }
}

# Explicit plus signs make negative virtual desktop offsets absolute in Tk.
proc fillMonitor {} {
    lassign [monitorArea $::screen] x y width height
    wm geometry . ${width}x${height}+$x+$y
}

# The host tracks maximization for managed windows. PM frames use our own
# restore rectangle because the window manager does not decorate them.
proc frameMaximized {} {
    if {!$::native} {return $::zoomed}
    if {[tk windowingsystem] eq "x11"} {return [wm attributes . -zoomed]}
    return [expr {[wm state .] eq "zoomed"}]
}

# Tk exposes maximization through an attribute on X11 and a state elsewhere.
proc nativeZoom {enabled} {
    if {[tk windowingsystem] eq "x11"} {
        wm attributes . -zoomed $enabled
    } else {
        wm state . [expr {$enabled ? "zoomed" : "normal"}]
    }
}

# Capture the normal size and maximize state separately. Tk reports the
# monitor dimensions while a managed frame is maximized. Unzoom it before
# switching to a temporary full-screen frame or changing decorations.
proc saveDocumentBounds {} {
    if {$::zoomed} {
        set ::zoomed 0
        return [list $::normalSize 1]
    }

    set maximized [frameMaximized]

    if {$maximized} {
        nativeZoom 0
        update idletasks
    }

    return [list [wm geometry .] $maximized]
}

# Let Tk finish adding the menu before restoring the document so it cannot
# deduct the menu height again. Restore the zoom using the current theme.
proc restoreDocumentBounds {} {
    lassign $::resumeBounds bounds maximized
    unset ::resumeBounds
    update idletasks
    wm geometry . $bounds
    update idletasks

    if {$maximized} {
        maximizeWindow
        update idletasks
    }
}

proc maximizeWindow {} {
    if {$::fixed || $::screen} {return}
    unset -nocomplain ::drag
    if {$::native} {nativeZoom 1; return}
    if {$::zoomed} {return}
    set ::normalSize [wm geometry .]
    set ::zoomed 1
    layoutEdges
    fillMonitor
    glyph max 0
}

proc restoreWindow {} {
    unset -nocomplain ::drag
    if {$::native} {nativeZoom 0; return}
    if {!$::zoomed} {return}
    set ::zoomed 0
    layoutEdges
    wm geometry . $::normalSize
    glyph max 0
}

proc toggleZoom {} {
    if {[frameMaximized]} {restoreWindow} else {maximizeWindow}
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
    if {$right <= $cornerGrip || $bottom <= $cornerGrip} {
        set sx [expr {floor(($x-[winfo rootx .paper.view])/$::scale)}]
        set sy [expr {floor(($y-[winfo rooty .paper.view])/$::scale)}]
        if {[overScroll $sx $sy]} {return {}}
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
    set border [px $::pmFrameInset]
    foreach edge {n s e w ne se nw sw} {
        set w .edge$edge
        if {$::native || $::fixed || $::zoomed || $::screen || [info exists ::workerGeometry]} {
            place forget $w
            continue
        }
        set x [expr {[string first e $edge]>=0}]
        set y [expr {[string first s $edge]>=0}]
        set anchor [lindex {nw ne sw se} [expr {2*$y+$x}]]
        $w configure -background $::face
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
