# All OS/2 data arrives as literal arguments to the procedures in this file.
wm withdraw .
set pending {}
set native 0
set zoomed 0
set fixed 0
set screen 0
set face #cccccc
set blue #210890
set titleText ""
set resizeTimer ""
set workerTimer ""
set currentSize {640 420}
set scale 1.0
set densityTimer ""
set warpOutlines [expr {[tk windowingsystem] eq "aqua" && "PM WarpSans" in [font families] && "PM WarpSans Large" in [font families]}]
set pmOutlines [expr {$warpOutlines || ([tk windowingsystem] eq "aqua" && "Workplace Sans" in [font families])}]
# Mac windows start at 150% in logical points. Retina then scales to pixels.
set pmPercent 150
# The default 9-point PM face has a 12-pel em on a 96 dpi display.
set pmFontEm 12
set pmFamily [expr {$pmOutlines ? "Workplace Sans" : "Arial"}]
if {$warpOutlines} {set pmFamily "PM WarpSans"}
set outlineTitle 0

proc px {value} {return [expr {round($value*$::scale)}]}

# Minimum frame dimensions are in logical PM pixels. Reserve both edges
# and the toolbar's trailing margin. Cap wide bars as in the web adapter.
proc documentMinimum {{extent 0} {browser 0}} {
    set toolbarInsets 14
    set toolbarLimit 900
    set width [expr {max(285,min($extent+$toolbarInsets,$toolbarLimit))}]
    set height [expr {$browser ? 190 : 165}]
    wm minsize . [px $width] [px $height]
}

# Preserve the visible PM client dimensions on a user-requested scale change.
proc beginScale {} {
    unset -nocomplain ::scaleClient
    if {!$::fixed && !$::screen && ![frameMaximized] && [winfo ismapped .paper.view]} {
        set ::scaleClient [list [expr {round([winfo width .paper.view]/$::scale)}] \
            [expr {round([winfo height .paper.view]/$::scale)}]]
    }
}

proc finishScale {} {
    if {[info exists ::scaleClient]} {
        lassign $::scaleClient width height
        unset ::scaleClient
        .paper.view configure -width [px $width] -height [px $height]
        update idletasks
        wm geometry . [winfo reqwidth .]x[winfo reqheight .]
    } elseif {$::fixed && !$::screen} {
        fitDialog
    }
}

proc setDensity {dpi} {
    set ::scale [expr {$dpi/96.0}]
    if {[winfo exists .paper.view]} {
        .tools configure -height [px 30]

        if {!$::fixed && !$::screen} {
            .paper.view configure -width [px 640] -height [px 420]
            documentMinimum
        }
    }
}

# Keep the caption button recessed while its system menu is open. Hover
# only changes its bevel, leaving the title and client geometry untouched.
proc iconHover {relief {icon .caption.icon}} {
    if {$::pmMenu::target ne $icon} {
        $icon configure -relief $relief
    }
}

# Anchor the menu to the icon so a second press can close the frame.
proc iconPress {{icon .caption.icon}} {
    set menu [expr {$icon eq ".pmTool.bar.icon" ? ".toolSystem" : ".system"}]
    set x [winfo rootx $icon]
    set y [expr {[winfo rooty $icon]+[winfo height $icon]}]
    pmMenu::systemAt $x $y $icon $menu
}

proc iconClose {{icon .caption.icon}} {
    pmMenu::close
    if {$icon eq ".pmTool.bar.icon"} {
        post toolClose $::toolHandle
    } else {
        post close
    }
}

proc post {args} {
    lappend ::pending $args
    set ::wake 1
}

proc nextEvent {{wait 1}} {
    while {![llength $::pending]} {
        if {!$wait} { return }
        vwait ::wake
    }

    set event [lindex $::pending 0]
    set ::pending [lrange $::pending 1 end]
    return $event
}

# One outstanding wake keeps a drawing thread responsive without polling.
proc wakeAfter {delay} {
    after cancel $::workerTimer
    set ::workerTimer [after $delay {post workerWake}]
}

# Coalesce successive configure events during an interactive resize.
proc queueSize {w h} {
    if {$::fixed} {return}
    set w [expr {round($w/$::scale)}]
    set h [expr {round($h/$::scale)}]
    set ::queuedSize [list $w $h]
    if {$::resizeTimer eq ""} {
        set ::resizeTimer [after 16 sendSize]
    }
}

# A configure event received during a CPU slice can be the last one.
# Read the current surface again instead of replaying stale drag coordinates.
proc measureClient {} {
    if {$::fixed || ![winfo ismapped .paper.view]} {return}

    set ::currentSize {}
    queueSize [winfo width .paper.view] [winfo height .paper.view]
}

proc sendSize {} {
    set ::resizeTimer ""
    lassign $::queuedSize w h
    if {$w < 2 || $h < 2 || $::queuedSize eq $::currentSize} {return}
    set ::currentSize [list $w $h]
    post size $w $h
}

proc buildWindow {} {
    global face blue
    pmMenu::close
    hideTool
    unset -nocomplain ::popupSerial ::popupHandle ::popupCount ::level ::menuBounds
    wm withdraw .
    after cancel $::workerTimer
    set ::workerTimer ""
    after cancel $::resizeTimer
    set ::resizeTimer ""
    set ::fixed 0
    set ::screen 0
    set ::zoomed 0
    wm resizable . 1 1
    wm geometry . ""
    unset -nocomplain ::workerGeometry ::home ::ownerBounds ::ownerOrigin ::restoreDialog ::minimizedBounds ::resumeBounds
    set ::ownerLevel 0
    set ::dialogID 0
    set ::fieldRects {}
    unset -nocomplain ::pendingText ::suspendedField

    # The root outlives File Browser's popup on a reused Tk interpreter.
    bind . <ButtonPress-1> {}
    set ::pending {}
    set ::currentSize {}
    cancelClientMotion
    armScroll 0 0 0 0 0
    unset -nocomplain ::imageMotion ::resizeOwner ::resizeDrag ::drag ::dragOrigin ::dragLast ::dialogPress
    if {[winfo exists .caption]} {
        foreach child [winfo children .] {
            if {$child ne ".terminal"} {destroy $child}
        }
        foreach name {warpFont warpTitle browserFont} {
            if {$name in [font names]} {font delete $name}
        }
    }
    documentMinimum
    wm protocol . WM_DELETE_WINDOW {post close}
    . configure -background $face -padx 0 -pady 0
    font create warpFont -family $::pmFamily -size -13 -weight bold
    font create warpTitle -family $::pmFamily -size -13 -weight bold
    font create browserFont -family $::pmFamily -size -[px $::pmFontEm]

    frame .caption -background $face -height 19
    label .caption.icon -background $face -borderwidth 1 -padx 0 -pady 0 -highlightthickness 0
    image create photo appIcon
    image create photo smallIcon
    .caption.icon configure -text "\u25c6" -font warpFont -foreground $blue
    pack .caption.icon -side left
    bind .caption.icon <Enter> {iconHover raised}
    bind .caption.icon <Leave> {iconHover flat}
    bind .caption.icon <Button-1> {iconPress}
    bind .caption.icon <Double-Button-1> {iconClose; break}
    bind .caption.icon <Button-3> {iconPress}

    foreach {kind action} {max toggleZoom min minimize close {post close}} {
        set c .caption.$kind
        canvas $c -width 18 -height 18 -highlightthickness 0 -borderwidth 0 -background $face
        pack $c -side right
        glyph $kind 0
        bind $c <ButtonPress-1> [list glyph $kind 1]
        bind $c <Leave> [list glyph $kind 0]
        bind $c <ButtonRelease-1> [list releaseControl $kind $action %x %y]
    }
    canvas .caption.title -highlightthickness 0 -borderwidth 1 -relief sunken -background $blue
    bind .caption.title <Configure> paintTitle
    pack propagate .caption 0
    bind .caption.title <ButtonPress-1> {startDrag move %X %Y}
    bind .caption.title <B1-Motion> {dragFrame %X %Y}
    # A double-click finishes any pending move, including motion generated
    # when the pointer lands inside the newly restored window.
    bind . <ButtonRelease-1> {unset -nocomplain ::drag}
    bind .caption.title <Double-Button-1> {toggleZoom; break}

    canvas .bar -width 1 -height 1 -highlightthickness 0 -borderwidth 0 -background $face
    bind .bar <Configure> {pmMenu::layoutBar %w}
    frame .tools -background $face -height [px 30] -relief raised -borderwidth 1
    pack propagate .tools 0
    frame .paper -borderwidth 1 -relief sunken -background $face
    canvas .paper.view -width [px 640] -height [px 420] -background white -highlightthickness 0
    pack .paper.view -fill both -expand 1
    label .paper.notice -background $face -font warpFont -justify left -anchor w -relief raised -borderwidth 2
    image create photo picture
    .paper.view create image 0 0 -anchor nw -image picture -tags bitmap
    bind .paper.view <Configure> {queueSize %w %h}
    bind . <Control-Shift-T> {post theme; break}
    bind . <Control-Shift-t> {post theme; break}
    bind . <Control-Shift-L> {post language [expr {$::language eq "de" ? "en" : "de"}]}
    bind . <Alt-space> {
        if {$::native} {
            pmMenu::systemAt [winfo rootx .] [winfo rooty .]
        } else {
            iconPress
        }
        break
    }
    bind . <Alt-F4> {post close}
    bind . <Alt-KeyPress> {
        if {[pmMenu::shortcut %K]} {break}
        clientKey %K %A %s
    }
    bind . <F10> {
        if {[pmMenu::shortcut F10]} {break}
        clientKey %K %A %s
    }
    bind . <Configure> {
        if {"%W" eq "."} {
            after cancel $::densityTimer
            set ::densityTimer [after 100 {post density}]
        }
    }
    bind . <Map> {
        if {"%W" eq "."} {restoreMappedFrame}
    }
    if {[tk windowingsystem] eq "aqua"} {
        bind . <Deactivate> {
            if {"%W" eq "."} {pmMenu::close; dismissDropDown}
        }
    }
    bind . <FocusOut> {
        if {"%W" eq "." && "%d" ne "NotifyInferior"} {
            set ::active 0
            if {$::videoInput} {post releaseKeys}
            syncCaret
            finishClientPress
            pmMenu::close
            paintTitle
        }
    }
    bind . <FocusIn> {
        if {!$::active} {
            set ::active 1
            syncCaret
        }

        paintTitle
    }
    bindClientWheel .paper.view
    bindtags .paper.view [linsert [bindtags .paper.view] 0 PMVideo]
    # The client supplies its own context menus, including in a modal frame.
    bind .paper.view <Button-3> {
        post context [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
        break
    }
    makeEdges
}

# A menu change can replace the native wrapper. Do not center a moved
# dialog again or redirect input to a disabled parent in another interpreter.
proc beginRestyle {} {
    set ::restyleFocus [focus]
    set ::restylePosition {}
    if {[winfo ismapped .] && [wm state .] eq "normal" && ![frameMaximized] && !$::screen} {
        # On X11, winfo y includes the native menu above the client.
        # Keep the window manager's signed offsets when replacing that menu.
        if {$::native && [tk windowingsystem] eq "x11"} {
            set ::restylePosition [regsub {^[0-9]+x[0-9]+} [wm geometry .] {}]
        } else {
            set ::restylePosition +[winfo x .]+[winfo y .]
        }
    }
}

proc endRestyle {} {
    if {$::restylePosition ne ""} {
        wm geometry . $::restylePosition
    }
    update idletasks
    if {$::restyleFocus ne "" && [winfo exists $::restyleFocus] &&
        [winfo viewable $::restyleFocus]} {
        focus $::restyleFocus
    }
    unset ::restyleFocus ::restylePosition
}

proc setTheme {theme lang host minimize maximize restore close windowLabel} {
    pmMenu::close
    closeChoices
    unset -nocomplain ::drag ::menuDefault
    set ::windowLabel $windowLabel
    set ::refocus [expr {[winfo ismapped .] && ![info exists ::restyleFocus]}]
    set native [expr {$theme eq "native"}]

    # A native menu changes the client height. Save normal geometry before
    # replacing the wrapper, even when the document is currently maximized.
    if {$::native != $native && !$::fixed && !$::screen && [winfo ismapped .] &&
        ![info exists ::resumeBounds] && ![info exists ::minimizedBounds]} {
        set ::resumeBounds [saveDocumentBounds]
    }

    set ::theme $theme
    set ::face [expr {$theme eq "ecs" ? "#d7d7d7" : "#cccccc"}]
    set ::blue [dict get {warp3 #400080 warp4 #210890 ecs #353692 candybarz #583995 native #195380} $theme]
    foreach region {. .caption .bar .fileStatus .pmPopup} {
        if {[winfo exists $region]} {$region configure -background $::face}
    }
    if {$theme eq "warp4"} {.bar configure -background $::pmMenu::actionFace}
    set ::native $native
    set ::language $lang
    . configure -menu {}
    destroy .system .menubar .toolSystem
    unset -nocomplain ::frameListStart ::activeFrame
    foreach w [concat [winfo children .tools] [winfo children .bar]] { destroy $w }
    array unset ::item
    array unset ::itemState
    set ::pmMenu::separate {}
    menu .system -tearoff 0
    .system add command -label $restore -command restoreWindow
    .system add command -label $minimize -command minimize
    .system add command -label $maximize -command maximizeWindow
    .system add separator
    set ::hostMenu .system
    set ::hostOffset 4
    if {[tk windowingsystem] eq "aqua"} {
        # Keep window operations on the PM icon. Mac host commands belong
        # to the application menu bar, also when no guest menu was loaded.
        menu .menubar -tearoff 0
        set ::hostMenu [menu .menubar.pm -tearoff 0]
        set ::hostOffset 0
        .menubar add cascade -label "PM Anywhere" -menu $::hostMenu
    }
    set ::themeCheck $theme
    foreach {id caption} [list warp4 "OS/2 Warp 4" warp3 "OS/2 Warp 3" candybarz CandyBarZ ecs eComStation native $host] {
        $::hostMenu add radiobutton -label $caption -variable ::themeCheck -value $id -command [list post theme $id]
    }
    $::hostMenu add separator
    if {[tk windowingsystem] eq "aqua"} {
        menu $::hostMenu.scale -tearoff 0
        foreach percent {100 125 150 175 200} {
            $::hostMenu.scale add radiobutton -label "$percent %" -variable ::pmPercent \
                -value $percent -command {post scale}
        }
        $::hostMenu add cascade -label [expr {$lang eq "de" ? "Skalierung" : "Scale"}] -menu $::hostMenu.scale
        $::hostMenu add separator
    }
    foreach {id caption} {en English de Deutsch} {
        $::hostMenu add radiobutton -label $caption -variable ::language -value $id -command [list post language $id]
    }
    if {$::hostMenu eq ".system"} {.system add separator}
    .system add command -label $close -accelerator Alt+F4 -command {post close}

    # A fixed modeless frame moves and closes independently of the document.
    menu .toolSystem -tearoff 0
    .toolSystem add command -label [expr {$lang eq "de" ? "Verschieben" : "Move"}] \
        -underline 0 -command startToolMove
    .toolSystem add separator
    .toolSystem add command -label $close -underline 0 -accelerator Alt+F4 -command {post toolClose $::toolHandle}

    pack forget .caption .bar .tools .paper
    set borderless [expr {!$native || $::screen}]

    if {[wm state .] ne "iconic"} {
        setFrameBorderless $borderless
    }
    if {$native} {
        if {![winfo exists .menubar]} {menu .menubar -tearoff 0}
        . configure -borderwidth 0 -relief flat
        .tools configure -background [ttk::style lookup TFrame -background] -borderwidth 0
    } else {
        . configure -borderwidth [px 4] -relief raised
        .tools configure -background $::face -borderwidth 1
        pack .caption .bar -fill x
        if {[tk windowingsystem] eq "aqua"} {
            pmButtonStyles
            . configure -menu .menubar
        }
    }
    applyChrome
    layoutEdges
}

proc finishControls {} {
    # The custom frame icon is hidden when the OS owns the title bar.
    if {$::native} {
        .menubar add cascade -label $::windowLabel -menu .system -underline 0
        if {[tk windowingsystem] eq "win32"} {
            # Tk stops adding normal menu entries at the special system menu.
            # Attach it last so the Windows title bar and all guest menus work.
            menu .menubar.system -tearoff 0
            .menubar.system add separator
            .menubar.system add command -label "PM Anywhere – OS/2 Warp 4" \
                -accelerator Ctrl+Shift+T -command {post theme warp4}
            .menubar add cascade -label "PM Anywhere" -menu .menubar.system
        }
        . configure -menu .menubar
    } else {
        pmMenu::layoutBar [winfo width .bar]
    }
    if {$::refocus && [focus] eq ""} {focus .}
    if {[llength [winfo children .tools]]} {pack .tools -fill x}
    pack .paper -fill both -expand 1
    if {$::fixed || $::screen} {
        pack forget .caption.max
        .system entryconfigure 2 -state disabled
    }
    if {[winfo ismapped .] && ($::fixed || [info exists ::restoreDialog])} {
        if {[info exists ::restoreDialog]} {
            wm geometry . $::restoreDialog
        } elseif {$::newDialog} {
            centerFrame
        } else {
            fitDialog
        }

        # Apply both the dialog and its restored owner before the Windows style refresh.
        update idletasks
    }

    unset -nocomplain ::restoreDialog

    if {$::screen} {
        pack forget .caption .bar .tools
        if {[winfo exists .fileStatus]} {pack forget .fileStatus}
        . configure -menu {} -borderwidth 0
        .paper configure -borderwidth 0
        fillMonitor
        # Complete the move before a taskbar style update can reset the origin.
        update idletasks
        bind . <KeyPress> {clientKey %K %A %s}
        bind . <Escape> {post key 0 15 0}
    } else {
        # File Browser paints its own recessed client. Its toolbar, client
        # and status strip all share the same PM origin and right edge.
        .paper configure -borderwidth [expr {[winfo exists .tools.address] ? 0 : 1}]

        if {[info exists ::resumeBounds]} {
            restoreDocumentBounds
        }
    }
}

# Use the shape chosen by the guest control owner without repainting the
# bitmap. A hidden pointer takes precedence until WinShowPointer restores it.
proc clientPointer {hidden tracking shape} {
    if {$tracking && ![info exists ::imageMotion]} {
        set ::imageMotion 1
        bindClientMotion
    } elseif {!$tracking && [info exists ::imageMotion]} {
        unset ::imageMotion
        cancelClientMotion
        bind .paper.view <Motion> {}
        bind .paper.view <Leave> {}
        .paper.view configure -cursor {}
    }

    if {$hidden} {
        set cursor none
    } elseif {$tracking} {
        if {[tk windowingsystem] eq "win32"} {
            set names {move fleur nwse-resize size_nw_se nesw-resize size_ne_sw ew-resize size_we ns-resize size_ns}
        } else {
            set names {move fleur nwse-resize top_left_corner nesw-resize top_right_corner ew-resize sb_h_double_arrow ns-resize sb_v_double_arrow}
        }

        set cursor {}
        if {[dict exists $names $shape]} {set cursor [dict get $names $shape]}
    } elseif {[.paper.view cget -cursor] eq "none"} {
        set cursor {}
    } else {
        return
    }

    if {[info exists ::resizeOwner] && [lindex $::resizeOwner 0] eq ".paper.view"} {
        lset ::resizeOwner 1 $cursor
    } elseif {[.paper.view cget -cursor] ne $cursor} {
        .paper.view configure -cursor $cursor
    }
}

# A limitation message is host UI. Never pass guest text to Tcl as source.
proc setNotice {message} {
    if {$message eq ""} {place forget .paper.notice; return}
    .paper.notice configure -text $message -padx [px 12] -pady [px 12] -wraplength [px 235]
    place .paper.notice -relx .5 -rely .5 -anchor center
    raise .paper.notice
}

# Save explicit user bounds before a dialog or a guest full-screen request.
# Dialog templates specify client pixels, independent of the owner's size.
proc frameMode {fixed screen dialogID} {
    if {$fixed && [info exists ::popupHandle]} {hidePopup}
    set ::newDialog [expr {$fixed && $::dialogID != $dialogID}]
    set ::dialogID $dialogID
    unset -nocomplain ::scrollBox
    set wasLocked [expr {$::fixed || $::screen}]
    set locked [expr {$fixed || $screen}]
    set ::fixed $fixed
    set ::screen $screen

    if {$locked == $wasLocked} {return}
    after cancel $::resizeTimer
    set ::resizeTimer ""
    unset -nocomplain ::drag
    if {$locked} {
        if {[winfo ismapped .]} {
            set ::home [list [saveDocumentBounds] [wm minsize .] \
                [.paper.view cget -width] [.paper.view cget -height]]
        }

        set ::zoomed 0
        wm minsize . 1 1
        wm resizable . 0 0
    } else {
        wm resizable . 1 1
        if {[info exists ::home]} {
            lassign $::home ::resumeBounds minimum w h
            unset ::home
            wm minsize . {*}$minimum
            .paper.view configure -width $w -height $h
        } else {
            documentMinimum
            .paper.view configure -width [px 640] -height [px 420]
            wm geometry . ""
        }
    }
}

# Honor the guest's new size without moving a dialog the user positioned.
proc fitDialog {} {
    update idletasks
    wm geometry . [winfo reqwidth .]x[winfo reqheight .]
}

# Honor a PM drawing area's requested size without locking manual resizing.
proc sizeDocument {width height} {
    if {[frameMaximized]} {return}

    # A configure event from the previous frame may already be in the queue.
    # The guest has applied its new size, so keep only later host resizes.
    if {$::resizeTimer ne ""} {
        after cancel $::resizeTimer
        set ::resizeTimer ""
    }
    set ::pending [lsearch -all -inline -not -index 0 -exact $::pending size]
    set ::currentSize [list $width $height]
    resizeDialog $width $height
}

# WinSetWindowPos can resize the client after WM_INITDLG has returned.
proc resizeDialog {width height} {
    .paper.view configure -width [px $width] -height [px $height]
    fitDialog
}

# On Windows, wm geometry reports the restore origin of a maximized window.
# Use its current coordinates when centering a dialog over the visible owner.
proc mappedFrameBounds {} {
    return [format "%dx%d%+d%+d" [winfo width .] [winfo height .] [winfo x .] [winfo y .]]
}

# Center the first visible frame using its final minimum size and DPI.
proc centerFrame {} {
    update idletasks
    lassign [wm minsize .] minW minH
    set w [expr {max($minW,[winfo reqwidth .])}]
    set h [expr {max($minH,[winfo reqheight .])}]
    lassign [monitorArea] left top width height
    set x [expr {$left+($width-$w)/2}]
    set y [expr {$top+($height-$h)/2}]
    if {$::fixed && [info exists ::ownerBounds($::ownerLevel)]} {
        scan $::ownerBounds($::ownerLevel) "%dx%d%d%d" ow oh ox oy
        set x [expr {$ox+($ow-$w)/2}]
        set y [expr {$oy+($oh-$h)/2}]
    } elseif {[info exists ::documentAnchor]} {
        # Keep the previous document's caption reachable when opening a peer.
        scan $::documentAnchor "%dx%d%d%d" ow oh ox oy
        unset ::documentAnchor
        set step [expr {max([winfo reqheight .caption],[font metrics TkDefaultFont -linespace])}]
        set x [expr {$ox+$step+$w <= $left+$width ? $ox+$step : $ox-$step}]
        set y [expr {$oy+$step+$h <= $top+$height ? $oy+$step : $oy-$step}]
    }
    set x [expr {max($left,min($x,$left+$width-$w))}]
    set y [expr {max($top,min($y,$top+$height-$h))}]
    if {$::fixed} {
        wm geometry . ${w}x${h}+$x+$y
    } else {
        wm geometry . +$x+$y
    }
}

proc showWindow {} {
    if {!$::screen} {centerFrame}
    update idletasks
    wm deiconify .
    update idletasks
    raise .
    focus -force .
}

proc setTitle {text} {
    if {$::titleText ne $text} {
        set ::titleText $text
        wm title . $text
        paintTitle
    }
}

# Reserve space for a temporary PM display without resizing the guest owner.
# The window manager limits the available client size on smaller monitors.
proc workerDisplay {width height} {
    if {$width == 0 || $height == 0} {
        if {[info exists ::workerGeometry]} {
            wm geometry . $::workerGeometry
            unset ::workerGeometry
            layoutEdges
            update idletasks
        }
        return
    }

    if {[frameMaximized]} {return}
    update idletasks
    if {![info exists ::workerGeometry]} {
        set ::workerGeometry [wm geometry .]
        layoutEdges
    }

    lassign [monitorArea] left top maxWidth maxHeight
    set w [expr {min($maxWidth, $width + [winfo width .] - [winfo width .paper.view])}]
    set h [expr {min($maxHeight, $height + [winfo height .] - [winfo height .paper.view])}]
    set x [expr {$left+($maxWidth-$w)/2}]
    set y [expr {$top+($maxHeight-$h)/2}]

    wm geometry . ${w}x${h}+$x+$y
    update idletasks
}

proc setPicture {data} {
    # Reset the fixed upload size so Tk takes both dimensions from the PNG.
    set automatic 0
    picture configure -width $automatic -height $automatic -data $data -format png
}
proc clearPicture {} { picture blank }

# Set the taskbar role before a secondary top-level window can appear.
proc transientWindow {window} {
    if {[tk windowingsystem] eq "win32"} {
        wm attributes $window -toolwindow 1
    }

    wm transient $window .
}

# Preserve the pointer offset for both title drags and the Move command.
proc toolOffset {x y} {
    set ::toolDX [expr {$x-[winfo rootx .pmTool]}]
    set ::toolDY [expr {$y-[winfo rooty .pmTool]}]
}

proc moveTool {x y} {
    set left [expr {max(0,min($x-$::toolDX,[winfo screenwidth .]-[winfo width .pmTool]))}]
    set top [expr {max(0,min($y-$::toolDY,[winfo screenheight .]-[winfo height .pmTool.bar]))}]
    wm geometry .pmTool +$left+$top
}

# Reuse menu tracking without a nested event loop or a global pointer grab.
proc startToolMove {} {
    pmMenu::track .pmTool.bar.name
    set ::toolStart [wm geometry .pmTool]
    .pmTool.bar.name configure -cursor fleur
    set ::pmMenu::lastPointer [winfo pointerxy .]
    toolOffset {*}$::pmMenu::lastPointer
    pmMenu::watchPointer
}

proc moveToolKey {key} {
    set step [px 1]
    switch -- $key {
        Escape {
            wm geometry .pmTool $::toolStart
            pmMenu::close
            return
        }
        Return - KP_Enter - space {pmMenu::close; return}
        Left {incr ::toolDX $step}
        Right {incr ::toolDX -$step}
        Up {incr ::toolDY $step}
        Down {incr ::toolDY -$step}
        default {return}
    }
    moveTool {*}[winfo pointerxy .]
}

# A modeless guest window follows its owner without entering a dialog loop.
proc hideTool {} {
    if {[info exists ::toolHandle]} {
        if {[string match .pmTool.* $::pmMenu::target]} {pmMenu::close}
        if {[winfo exists .pmTool]} {wm withdraw .pmTool}
        unset -nocomplain ::toolPress
        unset ::toolHandle
    }
}

proc showTool {handle title data} {
    if {![winfo exists .pmTool]} {
        toplevel .pmTool -relief raised -borderwidth 2 -takefocus 0
        wm withdraw .pmTool
        transientWindow .pmTool
        wm overrideredirect .pmTool 1
        if {[tk windowingsystem] eq "aqua"} {
            # A square floating palette keeps the full PM client visible.
            wm attributes .pmTool -transparent 1
            bind .pmTool <ButtonRelease-1> {pmMenu::returnPointer %W}
        }
        wm protocol .pmTool WM_DELETE_WINDOW {post toolClose $::toolHandle}
        frame .pmTool.bar
        label .pmTool.bar.icon -borderwidth 1 -padx 0 -pady 0 -highlightthickness 0
        pack .pmTool.bar.icon -side left
        bind .pmTool.bar.icon <Enter> {iconHover raised %W}
        bind .pmTool.bar.icon <Leave> {iconHover flat %W}
        bind .pmTool.bar.icon <Button-1> {iconPress %W}
        bind .pmTool.bar.icon <Double-Button-1> {iconClose %W; break}
        bind .pmTool.bar.icon <Button-3> {iconPress %W}
        label .pmTool.bar.name -anchor w -foreground white -font warpTitle -padx [px 4] -relief sunken -borderwidth 1
        button .pmTool.bar.close -text "×" -takefocus 0 -borderwidth 0 -padx 0 -pady 0 \
            -command {post toolClose $::toolHandle}
        pack .pmTool.bar.close -side right
        pack .pmTool.bar.name -fill x -expand 1
        pack .pmTool.bar -fill x
        image create photo toolClient
        label .pmTool.view -image toolClient -borderwidth 0 -highlightthickness 0
        pack .pmTool.view
        bind .pmTool.bar.name <ButtonPress-1> {toolOffset %X %Y}
        bind .pmTool.bar.name <B1-Motion> {moveTool %X %Y}
        bind .pmTool.view <ButtonPress-1> {
            set ::toolPress $::toolHandle
            post toolPress $::toolHandle [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
        }
        bind .pmTool.view <B1-Motion> {
            if {[info exists ::toolPress] && $::toolPress == $::toolHandle} {
                post trackButton [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
            }
        }
        bind .pmTool.view <ButtonRelease-1> {
            if {[info exists ::toolPress] && $::toolPress == $::toolHandle} {
                post toolClick $::toolHandle [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
            }
            unset -nocomplain ::toolPress
        }
    }
    toolClient configure -data $data -format png
    .pmTool configure -background $::face
    .pmTool.bar configure -background $::face
    .pmTool.bar.icon configure -background $::face -image pm-system-0
    .pmTool.bar.name configure -text $title -background $::blue
    if {[info exists ::controlSize] && !$::native} {
        .pmTool.bar.close configure -image pm-close-0
        bind .pmTool.bar.close <ButtonPress-1> {.pmTool.bar.close configure -image pm-close-1}
        bind .pmTool.bar.close <ButtonRelease-1> {.pmTool.bar.close configure -image pm-close-0}
        bind .pmTool.bar.close <Leave> {.pmTool.bar.close configure -image pm-close-0}
    } else {
        .pmTool.bar.close configure -image {}
        bind .pmTool.bar.close <ButtonPress-1> {}
        bind .pmTool.bar.close <ButtonRelease-1> {}
        bind .pmTool.bar.close <Leave> {}
    }

    # Tk can replace the native document wrapper after a theme change.
    set owner [wm frame .]

    if {[info exists ::toolHandle] && $::toolHandle == $handle && $::toolOwner eq $owner} {
        return
    }

    set ::toolOwner $owner
    set ::toolHandle $handle
    set width [expr {[image width toolClient]+4}]
    set x [expr {[winfo rootx .]+[winfo width .]+[px 4]}]
    if {$x+$width > [winfo screenwidth .]} {
        set x [expr {[winfo rootx .]-$width-[px 4]}]
        if {$x < 0} {set x [expr {[winfo screenwidth .]-$width}]}
    }
    set y [expr {min([winfo rooty .],[winfo screenheight .]-[image height toolClient]-[px 30])}]
    wm geometry .pmTool +[expr {max(0,$x)}]+[expr {max(0,$y)}]
    wm deiconify .pmTool
    update idletasks

    return [wm frame .pmTool]
}

proc positionPicture {x y} { .paper.view coords bitmap $x $y }

proc topMenu {index caption right} {
    set text [string map {~ {}} $caption]
    set key [string first ~ $caption]
    if {$::native} {
        set m .menubar.m$index
        menu $m -tearoff 0
        .menubar add cascade -label $text -menu $m -underline $key
    } else {
        set b .bar.b$index
        set m $b.menu
        # Only the popup model needs a Tk menu. Aqua draws a native selector
        # on menubutton widgets even when their relief and bindings are flat.
        label $b -text $text -underline $key -font warpFont -takefocus 0 \
            -padx [px 7] -pady [px 2] -borderwidth 1 -highlightthickness 0 \
            -relief flat -foreground black -background [.bar cget -background] \
            -activebackground $::blue -activeforeground white
        menu $m -tearoff 0 -background $::face -font warpFont -activebackground $::blue -activeforeground white
        bindtags $b [list $b PmTrack . all]
        pmMenu::underlineHeading $b
        if {$right} {lappend ::pmMenu::separate $b}
    }
    return $m
}

proc menuItem {m id label submenu} {
    lassign [split [string map [list "\t" "\b"] $label] "\b"] label shortcut
    set text [string map {~ {}} $label]
    set key [string first ~ $label]
    if {$submenu} {
        set sub $m.sub$id
        menu $sub -tearoff 0

        if {[string match ".pmContext*" $m]} {
            set ::pmMenu::popupID($sub) $id

            if {$::native} {
                $sub configure -postcommand [list pmMenu::notify $sub 1]
                bind $sub <Unmap> [list pmMenu::notify $sub 0]
            }
        } else {
            set ::pmMenu::cascade($sub) $id

            if {$::native} {
                $sub configure -postcommand [list post submenu $id 1]
                bind $sub <Unmap> [list post submenu $id 0]
            }
        }

        $m add cascade -label $text -underline $key -menu $sub -accelerator $shortcut
    } else {
        $m add checkbutton -label $text -underline $key -accelerator $shortcut \
            -variable ::checked($id) -command [list menuCommand $id]
    }

    # A guest can disable a whole cascade even when its children are enabled.
    set ::item($id) [list $m [$m index end] $text $key]
    unset -nocomplain ::itemState($id)

    if {$submenu} {return $sub}
}

# A conditional cascade marks its default command with a rectangular frame.
proc defaultMenuItem {menu id} {
    if {![info exists ::item($id)]} {
        return
    }

    lassign $::item($id) parent index

    if {$parent ne $menu} {
        return
    }

    set ::menuDefault($menu) $index
    set size [px 12]
    set icon defaultIndicator$size

    if {[lsearch -exact [image names] $icon] < 0} {
        image create photo $icon -width $size -height $size

        set end [expr {$size - 1}]
        $icon put black -to 0 2 $size 3
        $icon put black -to 0 [expr {$end - 2}] $size [expr {$end - 1}]
        $icon put black -to 0 2 1 [expr {$end - 1}]
        $icon put black -to $end 2 $size [expr {$end - 1}]
    }

    $menu entryconfigure $index -image $icon -compound left
}

proc setItem {id enabled checked} {
    set state [list $enabled $checked]
    if {[info exists ::itemState($id)] && $::itemState($id) eq $state} {return}
    set ::itemState($id) $state
    lassign $::item($id) m index
    set ::checked($id) $checked
    $m entryconfigure $index -state [expr {$enabled ? "normal" : "disabled"}]

    pmMenu::updateRow $m $index
}

# PM owns the check state. Discard Tk's automatic toggle on command dispatch.
proc menuCommand {id} {
    if {[info exists ::itemState($id)]} {
        set ::checked($id) [lindex $::itemState($id) 1]
    }

    post command $id
}

# Updating a shortcut must not unmap the frame or disturb keyboard focus.
proc setItemLabel {id label} {
    if {![info exists ::item($id)]} {return}
    lassign $::item($id) m index
    if {![winfo exists $m]} {return}

    lassign [split [string map [list "\t" "\b"] $label] "\b"] label shortcut
    set text [string map {~ {}} $label]
    set key [string first ~ $label]

    $m entryconfigure $index -label $text -underline $key -accelerator $shortcut
    set ::item($id) [list $m $index $text $key]

    pmMenu::updateRow $m $index 1
}

# Fixed dialogs and guest full-screen surfaces have their own geometry.
proc toolbarSize {height extent browser} {
    if {$height > 0} {.tools configure -height [px $height]}
    if {!$::fixed && !$::screen} {documentMinimum $extent $browser}
}

# A guest-painted strip already includes the bevels around its button groups.
proc toolbarBackground {painted} {
    if {!$painted} {
        destroy .tools.background
        .tools configure -borderwidth 1
        return
    }
    .tools configure -borderwidth 0
    if {![winfo exists .tools.background]} {
        canvas .tools.background -highlightthickness 0 -borderwidth 0 -background $::face
        place .tools.background -x 0 -y 0 -relwidth 1 -relheight 1
        lower .tools.background
    }
    .tools.background delete all
}

# Aqua draws a white bezel even on a flat classic button. Use Tk's generic
# border and label elements, keeping the standard keyboard and mouse bindings.
proc pmButtonStyles {} {
    if {"PM.border" ni [ttk::style element names]} {
        ttk::style element create PM.fill from default fill
        ttk::style element create PM.border from default border
        ttk::style element create PM.label from default label
    }
    foreach {kind relief width} {Push raised 2 Flat flat 1 Painted flat 0} {
        set style PM$kind.TButton
        ttk::style layout $style {PM.fill -sticky nswe -children {
            PM.border -sticky nswe -children {PM.label -sticky nswe}
        }}
        ttk::style configure $style -font browserFont -anchor center -background $::face \
            -foreground black -padding 0 -relief $relief -borderwidth [px $width]
        if {$kind ne "Painted"} {
            ttk::style map $style -relief [list disabled $relief pressed sunken active raised] \
                -background [list disabled $::face pressed #bbbbbb active #dddddd] \
                -foreground {disabled #777777}
        }
    }
}

proc toolbarButton {handle command x y width height data muted text flat painted} {
    set b .tools.b$handle
    set img img$handle
    if {[lsearch -exact [image names] $img] < 0} {
        image create photo $img
    }
    if {$data ne ""} {$img configure -data $data -format png} else {set img ""}
    if {!$::native && [tk windowingsystem] eq "aqua"} {
        if {$muted ne ""} {
            set gray disabled$handle
            if {$gray ni [image names]} {image create photo $gray}
            $gray configure -data $muted -format png
            set img [list $img disabled $gray]
        }
        set kind [expr {$painted ? "Painted" : ($flat ? "Flat" : "Push")}]
        ttk::button $b -style PM$kind.TButton -image $img -text $text -command [list post command $command]
    } elseif {$painted} {
        button $b -image $img -command [list post command $command] -padx 0 -pady 0 \
            -borderwidth 0 -highlightthickness 0 -relief flat
    } elseif {$::native} {
        ttk::button $b -image $img -text $text -command [list post command $command] -padding 1
    } else {
        button $b -image $img -text $text -font warpFont -padx 0 -pady 0 -command [list post command $command] -background $::face \
            -activebackground #dddddd -borderwidth 2 -highlightthickness 0 -relief raised
    }
    if {$flat && !$::native && !$painted && [winfo class $b] eq "Button"} {
        $b configure -relief flat -overrelief raised -borderwidth 1 -font warpFont -background $::face -activebackground $::face
    }
    if {$flat && !$painted && $command in {102 103}} {
        bind $b <Button-3> [list post buttonMenu $handle]
        bind $b <ButtonPress-1> [list pressNavigation $b $handle %x %y]
        bind $b <ButtonRelease-1> {if {[info exists ::holdTimer]} {after cancel $::holdTimer}}
        bind $b <Leave> {if {[info exists ::holdTimer]} {after cancel $::holdTimer}}
    }
    # Round each edge so adjacent buttons also touch at fractional DPI.
    place $b -bordermode outside -x [px $x] -y [px $y] \
        -width [expr {[px [expr {$x+$width}]]-[px $x]}] \
        -height [expr {[px [expr {$y+$height}]]-[px $y]}]
}

proc pressNavigation {b handle x y} {
    if {[$b cget -state] eq "disabled"} {return}
    if {$x >= [winfo width $b]-[px 9] && $y >= [winfo height $b]-[px 9]} {
        post buttonMenu $handle
        return -code break
    }
    set ::holdTimer [after 500 [list post buttonMenu $handle]]
}

proc enableButton {handle enabled} {
    .tools.b$handle configure -state [expr {$enabled ? "normal" : "disabled"}]
}

proc chooseFile {title import open cancel args} {
    set ::choice ""
    toplevel .pick
    transientWindow .pick
    wm title .pick "$title  C:\\"
    wm protocol .pick WM_DELETE_WINDOW {set ::choice ""}
    listbox .pick.files -width 43 -height 10 -exportselection 0
    foreach path $args { .pick.files insert end $path }
    .pick.files selection set 0
    pack .pick.files -fill both -expand 1 -padx 10 -pady 10
    set accept {
        if {[llength [.pick.files curselection]]} {
            set ::choice [.pick.files get [.pick.files curselection]]
        }
    }
    ttk::button .pick.import -text $import -command {
        set selected [tk_getOpenFile -parent .pick]
        if {$selected ne ""} {set ::choice "import $selected"}
    }
    ttk::button .pick.cancel -text $cancel -command {set ::choice ""}
    ttk::button .pick.open -text $open -command $accept
    pack .pick.import -side left -padx 10 -pady 10
    pack .pick.cancel .pick.open -side right -padx 5 -pady 10
    bind .pick.files <Double-Button-1> $accept
    bind .pick <Return> $accept
    bind .pick <Escape> {set ::choice ""}
    wm geometry .pick +[expr {[winfo rootx .]+30}]+[expr {[winfo rooty .]+60}]
    tkwait visibility .pick
    grab .pick
    focus .pick.files
    vwait ::choice
    destroy .pick
    focus .
    return $::choice
}

# Use the guest's logical client dimensions for a fixed DLGTEMPLATE.
proc clientTools {dialog width height status scrollWidth} {
    set ::scrollBox [list [expr {$width-$scrollWidth}] 0 $scrollWidth $height]
    if {[winfo exists .fileStatus]} {pack forget .fileStatus}
    bind . <KeyPress> {}
    bind . <Escape> {}
    bind . <Return> {}
    bind . <Tab> {}
    bind . <Shift-Tab> {}
    catch {bind . <ISO_Left_Tab> {}}
    if {$dialog} {
        bindDialogTab . 0
        font configure browserFont -size -[px $::pmFontEm]
        bind . <KeyPress> {dialogKey %K %A %s}
        bind . <Escape> {post key 0 15 0}
        bind . <Return> {post key 0 8 0}
        if {![llength [winfo children .bar]]} {pack forget .bar}
        .paper.view configure -width [px $width] -height [px $height] -background $::face
    } else {
        .paper.view configure -background white
        bind . <KeyPress> {clientKey %K %A %s}
    }
    if {$status > 0} {
        if {![winfo exists .fileStatus]} {
            canvas .fileStatus -background $::face -highlightthickness 0
        }
        enableResizeZone .fileStatus
        .fileStatus configure -height [px $status]
        pack .fileStatus -side bottom -fill x
    }
    if {$dialog} {
        bind .paper.view <ButtonPress-1> {
            if {[info exists ::fieldRects] && [dict size $::fieldRects]} {
                focus .
                update idletasks
            }

            if {[overScroll [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]]} {
                browserPress %X %Y %s
                break
            }
            set ::dialogPress click
            post press [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}] [pointerFlags %s]
        }
        bind .paper.view <Double-Button-1> "[bind .paper.view <ButtonPress-1>]\nset ::dialogPress doubleClick"
        bind .paper.view <B1-Motion> {
            if {[info exists ::dragOrigin]} {
                browserDrag %X %Y 0
            } else {
                post trackButton [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}]
            }
        }
    } else {
        bind .paper.view <ButtonPress-1> {browserPress %X %Y %s}
        bind .paper.view <Double-Button-1> {browserPress %X %Y %s; set ::doublePress 1}
        bind .paper.view <B1-Motion> {browserDrag %X %Y 0}
    }
    bind .paper.view <ButtonRelease-1> {
        set action click
        if {[info exists ::dialogPress]} {
            set action $::dialogPress
            unset ::dialogPress
        } else {
            if {[info exists ::doublePress]} {
                unset ::doublePress
                set action doubleClick
            }
            if {[browserDrag %X %Y 1]} {break}
        }

        if {[activateEditor %x %y]} {break}

        focus .
        post $action [expr {int(%x/$::scale)}] [expr {int(%y/$::scale)}] [pointerFlags %s]
    }
}

# Keep each suspended frame's own bounds, including dialogs moved by the user.
proc saveOwnerBounds {level active} {
    # A startup dialog can replace another before the main frame ever maps.
    if {$active && [winfo ismapped .]} {
        set ::ownerBounds($level) [wm geometry .]
    } elseif {[info exists ::restoreDialog]} {
        set ::ownerBounds($level) $::restoreDialog
    }

    unset -nocomplain ::restoreDialog
    set ::ownerLevel $level
}

# The first owner retains the existing .owner path used by native hosts.
proc ownerWindow {level} {
    if {$level == 1} {return .owner}
    return .owner$level
}

proc closeModalOwner {level} {
    destroy [ownerWindow $level]
    unset -nocomplain ::ownerOrigin($level)

    if {"modalOwner$level" in [image names]} {
        image delete modalOwner$level
    }

    unset -nocomplain ::restoreDialog
    if {[info exists ::ownerBounds($level)]} {
        set ::restoreDialog $::ownerBounds($level)
        unset ::ownerBounds($level)
    }

    set ::ownerLevel [expr {$level-1}]
}

# Retain the selected theme's own inactive caption in the client snapshot.
proc captionState {active} {
    set previous $::active
    set ::active $active
    paintTitle
    return $previous
}

# Restrict preview updates to the original client within the inactive frame.
proc updateOwnerPixels {level data} {
    lassign $::ownerOrigin($level) x y
    set name modalOwner$level
    $name put $data -format png -to $x $y
}

# A mapped snapshot can receive focus under X11. Route it to the current
# editor only when the focus belongs to one of our own inactive windows.
proc redirectOwnerFocus {name} {
    set current [focus]

    if {$current eq "" || [winfo toplevel $current] ne $name || ![winfo ismapped .]} {
        return
    }

    set target [focus -lastfor .]

    if {$target eq "" || ![winfo viewable $target]} {
        set target .
    }

    focus $target
}

# Keep all suspended clients visible and redirect activation to the live dialog.
proc showModalOwner {level title data framed} {
    set name [ownerWindow $level]
    set photo modalOwner$level

    toplevel $name

    if {[tk windowingsystem] eq "win32"} {wm attributes $name -toolwindow 1}
    wm title $name $title
    wm protocol $name WM_DELETE_WINDOW {raise .}
    bind $name <FocusIn> [list redirectOwnerFocus $name]

    image create photo $photo -data $data -format png
    label $name.picture -image $photo -borderwidth 0 -highlightthickness 0
    pack $name.picture

    set x [expr {max(0,([winfo screenwidth .]-[image width $photo])/2-[px 50])}]
    set y [expr {max([px 36],([winfo screenheight .]-[image height $photo])/2-[px 50])}]

    set ::ownerOrigin($level) {0 0}
    if {$framed} {
        wm overrideredirect $name 1
        set x [winfo rootx .]
        set y [winfo rooty .]
        set dx [expr {[winfo rootx .paper.view]-$x}]
        set dy [expr {[winfo rooty .paper.view]-$y}]
        set ::ownerOrigin($level) [list $dx $dy]
    } elseif {[winfo ismapped .]} {
        # The portable snapshot starts at the client, inside the resize border.
        set x [winfo rootx .paper.view]
        set y [winfo rooty .paper.view]
    }

    wm geometry $name +$x+$y
    bind $name <ButtonPress> {raise .}
    lower $name .

    if {[winfo ismapped .]} {
        raise .
        focus .
    }
}

# A focused entry or combo keeps its own editing keys. F1 still belongs to PM.
proc dialogKey {key text state} {
    if {$key eq "F1" || [focus] in {. .paper.view}} {
        clientKey $key $text $state
    }
}

# Map Tk keysyms to OS/2 WM_CHAR virtual keys for clients and popup menus.
# Return is VK_NEWLINE. The keypad Enter key sends VK_ENTER.
set ::pmVirtualKeys {
    BackSpace 5 Tab 6 Return 8 Escape 15 space 16
    Prior 17 Next 18 End 19 Home 20
    Left 21 Up 22 Right 23 Down 24
    Insert 26 Delete 27 KP_Enter 30
}

# DIVE surfaces need input even without an ordinary PM control canvas.
# Keep menu bindings and the host's own keyboard shortcuts in place.
set ::videoInput 0
set ::videoModifiers {
    Shift_L 9 Shift_R 9 Control_L 10 Control_R 10 Alt_L 11 Alt_R 11
}

# Tk numbers the middle button before the secondary button on X11 and
# Windows. Aqua uses the PM order. Leave ordinary PM client bindings alone.
proc videoButton {button x y state edge} {
    set pmButtons [expr {[tk windowingsystem] eq "aqua" ? {1 2 3} : {1 3 2}}]
    set ordinal [lindex $pmButtons [expr {$button-1}]]
    set clientX [expr {int(floor($x/$::scale))}]
    set clientY [expr {int(floor($y/$::scale))}]

    post videoButton $ordinal $clientX $clientY [pointerFlags $state] $edge
}

foreach button {1 2 3} {
    bind PMVideo <ButtonPress-$button> {
        if {$::videoInput} {
            videoButton %b %x %y %s down
            break
        }
    }
    bind PMVideo <ButtonRelease-$button> {
        if {$::videoInput} {
            videoButton %b %x %y %s up
            break
        }
    }
}

proc videoInput {active} {
    if {$active} {
        bind . <KeyPress> {clientKey %K %A %s}
        bind . <KeyRelease> {clientKey %K %A %s keyUp}
    } elseif {$::videoInput} {
        bind . <KeyPress> {}
        bind . <KeyRelease> {}
    }
    set ::videoInput $active
}

# Send only numeric values through the event queue. Text is encoded by Go.
proc clientKey {key text state {transition key}} {
    set vk 0
    if {$::videoInput} {
        if {[dict exists $::videoModifiers $key]} {set vk [dict get $::videoModifiers $key]}
        if {[string length $key] == 1 && ($text eq "" || [string is control $text])} {
            set text $key
        }
    }
    if {[dict exists $::pmVirtualKeys $key]} {set vk [dict get $::pmVirtualKeys $key]}
    if {[regexp {^F([1-9]|1[0-2])$} $key _ n]} {set vk [expr {31+$n}]}
    set ch 0
    if {$text ne "" && ($vk == 0 || $key eq "space")} {scan $text %c ch}
    if {$vk || $ch} {
        set flags [pointerFlags $state]
        post $transition $ch $vk $flags
    }
}

# Retain the guest's blink flag when a suspended window regains focus.
proc paintCaret {x y w h style} {
    set ::caretFlash [expr {($style & 4) != 0}]
    set options [list -fill black -outline {}]

    if {$style & 2} {
        set options [list -outline black]
    } elseif {$style & 1} {
        lappend options -stipple gray50
    }

    .paper.view create rectangle [px $x] [px $y] [px [expr {$x+$w}]] [px [expr {$y+$h}]] \
        {*}$options -tags {guest caret}

    syncCaret
}

# A modal dialog can disable its owner before Tk delivers FocusOut.
proc syncCaret {{enabled 1}} {
    if {[info exists ::caretTimer]} {
        after cancel $::caretTimer
        unset ::caretTimer
    }

    if {!$enabled || !$::active} {
        if {[winfo exists .paper.view]} {
            .paper.view itemconfigure caret -state hidden
        }

        return
    }

    blinkCaret normal
}

# Stop when the guest hides the cursor or the host switches clients.
proc blinkCaret {state} {
    if {![winfo exists .paper.view] || ![llength [.paper.view find withtag caret]]} {
        return
    }

    .paper.view itemconfigure caret -state $state

    if {$::caretFlash} {
        set next [expr {$state eq "hidden" ? "normal" : "hidden"}]
        set ::caretTimer [after 500 [list blinkCaret $next]]
    }
}

# Save As accepts a virtual filename. No native save dialog is exposed.
proc saveName {title save cancel} {
    set ::choice ""
    toplevel .pick
    transientWindow .pick
    wm title .pick "$title  C:\\"
    wm protocol .pick WM_DELETE_WINDOW {set ::choice ""}
    ttk::entry .pick.name -width 40
    pack .pick.name -padx 12 -pady 12
    set accept {set ::choice [.pick.name get]}
    ttk::button .pick.cancel -text $cancel -command {set ::choice ""}
    ttk::button .pick.save -text $save -command $accept
    pack .pick.cancel .pick.save -side right -padx 5 -pady 10
    bind .pick <Return> $accept
    bind .pick <Escape> {set ::choice ""}
    tkwait visibility .pick
    grab .pick
    focus .pick.name
    vwait ::choice
    destroy .pick
    focus .
    return $::choice
}
