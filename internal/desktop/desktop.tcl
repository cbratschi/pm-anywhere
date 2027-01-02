# All OS/2 data arrives as literal arguments to the procedures in this file.
wm withdraw .
set pending {}
set native 0
set zoomed 0
set fixed 0
set screen 0
set desktopBounds {}
lassign $pmFrame(warp4) face blue inactiveBlue captionCell
set titleText ""
set resizeTimer ""
set workerTimer ""
lassign $pmDocument clientWidth clientHeight minimumWidth minimumHeight
set currentSize [list $clientWidth $clientHeight]
set scale 1.0
set densityTimer ""
if {[tk windowingsystem] eq "aqua" && [info exists pmDisplayFamily]} {
    set warpOutlines [expr {$pmDisplayFamily eq "PM WarpSans"}]
    set pmOutlines 1
} else {
    set warpOutlines [expr {[tk windowingsystem] eq "aqua" && "PM WarpSans" in [font families] && "PM WarpSans Large" in [font families]}]
    set pmOutlines [expr {$warpOutlines || ([tk windowingsystem] eq "aqua" && "Workplace Sans" in [font families])}]
}
# Mac windows start at 150% in logical points. Retina then scales to pixels.
# Windows and X11 follow the monitor until a user chooses a percentage.
set macDefaultPercent 150
set pmScaleChoices {100 125 150 175 200}
set pmPercent [expr {[tk windowingsystem] eq "aqua" ? $macDefaultPercent : "auto"}]
# The default 9-point PM face has a 12-pel em on a 96 dpi display.
set pmFontEm 12
set pmFamily [expr {$pmOutlines ? "Workplace Sans" : "Arial"}]
if {$warpOutlines} {set pmFamily "PM WarpSans"}

proc px {value} {return [expr {round($value*$::scale)}]}

# Keep the host's normal tracking limits unless PM requested a smaller
# document. A toolbar can still require extra space for its controls.
proc documentMinimum {{toolbar 0}} {
    set ::toolbarMinimum $toolbar
    set width $::minimumWidth
    set height $::minimumHeight
    if {[info exists ::requestedMinimum]} {
        lassign $::requestedMinimum requestedWidth requestedHeight
        set width [expr {min($width,$requestedWidth)}]
        set height [expr {min($height,$requestedHeight)}]
    }
    wm minsize . [px [expr {max($width,$toolbar)}]] [px $height]
}

# Preserve the visible PM client dimensions on a user-requested scale change.
proc beginScale {} {
    unset -nocomplain ::scaleClient
    if {!$::fixed && !$::screen && $::desktopBounds eq "" && ![frameMaximized] && [winfo ismapped .paper.view]} {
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
        fitDocument
    } elseif {$::fixed && !$::screen} {
        fitDialog
    }
}

proc setDensity {dpi} {
    set ::scale [expr {$dpi/96.0}]
    if {[winfo exists .paper.view]} {
        .tools configure -height [px 30]

        if {!$::fixed && !$::screen && $::desktopBounds eq ""} {
            .paper.view configure -width [px $::clientWidth] -height [px $::clientHeight]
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

# The system button already includes its outside face. Reserve room for
# Tk's hover border inside that cell without shrinking guest icon images.
proc captionIcon {name} {
    set size 0
    if {$name eq "pm-system-0"} {
        set size [expr {[image width $name] - 2 * [.caption.icon cget -borderwidth]}]
    }
    .caption.icon configure -image $name -width $size -height $size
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
    # A full-client DIVE view can be drawing for several host turns.
    # Replace only adjacent motion samples, preserving each input edge.
    set moveFields 3 ;# A bare move carries only the event name and client X and Y.
    if {[lindex $args 0] eq "move" && [llength $args] == $moveFields &&
        [info exists ::videoInput] && $::videoInput} {
        set prior [lindex $::pending end]
        if {[lindex $prior 0] eq "move" && [llength $prior] == $moveFields} {
            lset ::pending end $args
            set ::wake 1
            return
        }
    }

    # A plain GL client presents absolute pointer samples, not drawing strokes.
    # Keep only the most recent adjacent drag motion while the host renders.
    # Never coalesce a press, release, key or an intervening guest event.
    if {[info exists ::plainGLClient] && $::plainGLClient &&
        [lindex $args 0] eq "drag" && [lindex $args 3] eq "0"} {
        set prior [lindex $::pending end]
        if {[lindex $prior 0] eq "drag" && [lindex $prior 3] eq "0"} {
            lset ::pending end $args
            set ::wake 1
            return
        }
    }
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
    set ::workerTimer ""
    if {$delay > 0} {set ::workerTimer [after $delay {post workerWake}]}
}

# Coalesce successive configure events during an interactive resize.
proc queueSize {w h} {
    if {$::fixed || $::desktopBounds ne ""} {return}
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
    if {$::fixed || $::desktopBounds ne "" || ![winfo ismapped .paper.view]} {return}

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
    set ::plainGLClient 0
    set ::nativeGLKeyCount 0
    pmMenu::close
    hideTool
    unset -nocomplain ::popupHandle ::popupCount ::level ::menuBounds
    wm withdraw .
    after cancel $::workerTimer
    set ::workerTimer ""
    after cancel $::resizeTimer
    set ::resizeTimer ""
    set ::fixed 0
    set ::screen 0
    set ::desktopBounds {}
    set ::zoomed 0
    wm resizable . 1 1
    wm geometry . ""
    unset -nocomplain ::requestedMinimum
    unset -nocomplain ::workerGeometry ::home ::ownerBounds ::ownerOrigin ::restoreDialog ::minimizedBounds ::resumeBounds
    set ::ownerLevel 0
    set ::dialogID 0
    set ::fieldRects {}
    unset -nocomplain ::pendingText ::suspendedField ::multilineState ::multilineView

    # The root outlives File Browser's popup on a reused Tk interpreter.
    bind . <ButtonPress-1> {}
    set ::pending {}
    set ::currentSize {}
    cancelClientMotion
    armScroll 0 0 0 0 0
    unset -nocomplain ::cursorHotspot
    unset -nocomplain ::imageMotion ::resizeOwner ::resizeDrag ::drag ::dragOrigin ::dragLast ::controlPress ::clientButtons ::noFocusButtons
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
    pack .caption.icon -side left
    bind .caption.icon <Enter> {iconHover raised}
    bind .caption.icon <Leave> {iconHover flat}
    bind .caption.icon <Button-1> {iconPress}
    bind .caption.icon <Double-Button-1> {iconClose; break}
    bind .caption.icon <Button-3> {iconPress}

    foreach {kind action} {max toggleZoom min minimize close {post close}} {
        set c .caption.$kind
        canvas $c -width 18 -height 18 -highlightthickness 0 -borderwidth 0 -background $face
        glyph $kind 0
        bind $c <ButtonPress-1> [list glyph $kind 1]
        bind $c <Leave> [list glyph $kind 0]
        bind $c <ButtonRelease-1> [list releaseControl $kind $action %x %y]
    }
    packCaptionButtons .caption $::theme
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
    # The frame supplies the entire inset. Child controls paint their own edges.
    frame .paper -borderwidth 0 -background $face
    canvas .paper.view -width [px $::clientWidth] -height [px $::clientHeight] -background white -highlightthickness 0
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

# The launcher and guest menu display the same labels for persisted keys.
proc themeChoices {host} {
    return [list warp4 "OS/2 Warp 4" warp3 "OS/2 Warp 3" candybarz CandyBarZ ecs eComStation native $host]
}

proc setTheme {theme lang host minimize maximize restore close windowLabel scaleLabel automaticLabel} {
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
    lassign $::pmFrame($theme) ::face ::blue ::inactiveBlue ::captionCell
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
    array unset ::pmMenu::glyphs
    array unset ::pmMenu::cascade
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
        set ::hostMenu [hostMenuBar .menubar]
        set ::hostOffset 0
    }
    set ::themeCheck $theme
    foreach {id caption} [themeChoices $host] {
        $::hostMenu add radiobutton -label $caption -variable ::themeCheck -value $id -command [list post theme $id]
    }
    $::hostMenu add separator
    menu $::hostMenu.scale -tearoff 0
    if {[tk windowingsystem] ne "aqua"} {
        $::hostMenu.scale add radiobutton -label $automaticLabel -variable ::pmPercent \
            -value auto -command {post scale}
        $::hostMenu.scale add separator
    }
    foreach percent $::pmScaleChoices {
        $::hostMenu.scale add radiobutton -label "$percent %" -variable ::pmPercent \
            -value $percent -command {post scale}
    }
    $::hostMenu add cascade -label $scaleLabel -menu $::hostMenu.scale
    $::hostMenu add separator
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
    set borderless [expr {!$native || $::screen || $::desktopBounds ne ""}]

    if {[wm state .] ne "iconic"} {
        setFrameBorderless $borderless
    }
    if {$native} {
        if {![winfo exists .menubar]} {menu .menubar -tearoff 0}
        if {[tk windowingsystem] eq "win32"} {
            menu .menubar.system -tearoff 0
            .menubar.system add separator
            .menubar.system add command -label "PM Anywhere – OS/2 Warp 4" \
                -accelerator Ctrl+Shift+T -command {post theme warp4}
        }
        . configure -borderwidth 0 -relief flat
        .tools configure -background [ttk::style lookup TFrame -background] -borderwidth 0
    } else {
        # Warp 4 paints the two one-pel rules inside the same frame inset.
        set trim [expr {$theme eq "warp4" ? "flat" : "raised"}]
        . configure -borderwidth [px $::pmFrameInset] -relief $trim
        .tools configure -background $::face -borderwidth 1
        pack .caption .bar -fill x
        if {[tk windowingsystem] eq "aqua"} {
            . configure -menu .menubar
        }
    }
    applyChrome
    layoutEdges
}

# Aqua places a first cascade named "apple" inside the application menu.
# Other platforms keep a regular PM Anywhere menu in the terminal.
proc hostMenuBar {bar} {
    menu $bar -tearoff 0
    set name [expr {[tk windowingsystem] eq "aqua" ? "apple" : "pm"}]
    set actions [menu $bar.$name -tearoff 0]
    $bar add cascade -label $::pmApplicationName -menu $actions
    return $actions
}

# Host commands stay outside the LX menu tree. On macOS, leave all
# PM window menus intact, including the system menu of a tool window.
proc sessionMenu {owner scope end title warning {prompt "Command prompt…"}} {
    if {$owner eq ".terminal"} {
        set targets [list [hostMenuBar .terminal.bar]]
        if {[tk windowingsystem] eq "win32"} {
            # Attach the native title bar menu after regular terminal commands.
            set system [menu .terminal.bar.system -tearoff 0]
            .terminal.bar add cascade -label "PM Anywhere" -menu $system
            lappend targets $system
        }
    } elseif {[tk windowingsystem] eq "aqua"} {
        set targets [list $::hostMenu]
    } else {
        set targets [list .system .toolSystem]
        if {[winfo exists .menubar.system]} {lappend targets .menubar.system}
    }
    foreach menu $targets {
        set action [list confirmSessionEnd $owner $title $warning]
        if {$menu in {.system .toolSystem}} {
            set slot [$menu index end]
            $menu insert $slot separator
            $menu insert $slot command -label $end -command $action
            $menu insert $slot command -label $prompt -command {post workspacePrompt}
            $menu insert $slot command -label $scope -state disabled
        } else {
            if {[$menu index end] ne "none"} {$menu add separator}
            $menu add command -label $scope -state disabled
            $menu add command -label $prompt -command {post workspacePrompt}
            $menu add command -label $end -command $action
        }
    }
    # Aqua appends its standard items when a menu bar is attached.
    if {$owner eq ".terminal"} {.terminal configure -menu .terminal.bar}
}

proc confirmSessionEnd {owner title warning} {
    if {[tk_messageBox -parent $owner -type yesno -icon warning -default no \
            -message $title -detail $warning] ne "yes"} {return}
    if {$owner eq ".terminal"} {
        set ::vioSessionEnded 1
        set ::vioClosing 1
        set ::vioKey close
    } else {
        post endSession
    }
}

proc finishControls {} {
    # The custom frame icon is hidden when the OS owns the title bar.
    if {$::native} {
        .menubar add cascade -label $::windowLabel -menu .system -underline 0
        if {[tk windowingsystem] eq "win32"} {
            # Tk stops adding normal menu entries at the special system menu.
            # Attach it last so the Windows title bar and all guest menus work.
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

    if {$::desktopBounds ne ""} {
        pack forget .caption .bar .tools
        if {[winfo exists .fileStatus]} {pack forget .fileStatus}
        . configure -borderwidth 0
        if {[tk windowingsystem] ne "aqua"} {. configure -menu {}}
        placeDesktopWindow
    } elseif {$::screen} {
        pack forget .caption .bar .tools
        if {[winfo exists .fileStatus]} {pack forget .fileStatus}
        . configure -menu {} -borderwidth 0
        fillMonitor
        # Complete the move before a taskbar style update can reset the origin.
        update idletasks
        bind . <KeyPress> {clientKey %K %A %s}
        bind . <Escape> {post key 0 15 0}
    } else {
        if {[info exists ::resumeBounds]} {
            restoreDocumentBounds
        }
    }
}

# The portable canvas pointer follows raw Tk motion even between two PM
# messages. It is never a separate widget or a target for mouse events.
proc clientCursorMove {view x y} {
    if {![info exists ::cursorHotspot]} {return}
    lassign $::cursorHotspot hotX hotY
    set left [expr {$x-$hotX}]
    set top [expr {$y-$hotY}]
    if {[$view find withtag pmPointer] eq ""} {
        $view create image $left $top -anchor nw -image pmPointer -tags pmPointer
    } else {
        $view coords pmPointer $left $top
        $view raise pmPointer
    }
}

proc clientCursorLeave {view} {
    if {[info exists ::cursorHotspot]} {$view delete pmPointer}
}

# Use PM's selected shape on the client and any toolbar drawing surface.
# Ask Tk which window currently owns the mouse before setting a native
# cursor, since the guest can also request a shape from a timer.
proc clientPointer {tracking shape hotX hotY} {
    if {$tracking && ![info exists ::imageMotion]} {
        set ::imageMotion 1
        bindClientMotion
    } elseif {!$tracking && [info exists ::imageMotion]} {
        unset ::imageMotion
        cancelClientMotion
        bind .paper.view <Motion> {}
        bind .paper.view <Leave> {}
    }

    set names {default arrow text xterm wait watch move fleur none none bitmap none native arrow}
    if {[tk windowingsystem] eq "win32"} {
        lappend names nwse-resize size_nw_se nesw-resize size_ne_sw ew-resize size_we ns-resize size_ns not-allowed no
    } else {
        lappend names nwse-resize top_left_corner nesw-resize top_right_corner ew-resize sb_h_double_arrow ns-resize sb_v_double_arrow
        lappend names not-allowed [expr {[tk windowingsystem] eq "aqua" ? "notallowed" : "X_cursor"}]
    }

    set cursor {}
    if {[dict exists $names $shape]} {set cursor [dict get $names $shape]}
    set under {}
    if {$shape in {bitmap native}} {
        lassign [winfo pointerxy .] x y
        set under [winfo containing $x $y]
    }

    set active 0
    foreach view {.paper.view .tools.background .pmTool.view} {
        if {![winfo exists $view]} {continue}
        if {[info exists ::resizeOwner] && [lindex $::resizeOwner 0] eq $view} {
            lset ::resizeOwner 1 $cursor
            clientCursorLeave $view
            continue
        }
        if {[$view cget -cursor] ne $cursor} {$view configure -cursor $cursor}
        if {$under eq $view} {set active 1}
        if {$shape eq "bitmap" && $under eq $view} {
            set ::cursorHotspot [list $hotX $hotY]
            clientCursorMove $view [expr {$x-[winfo rootx $view]}] [expr {$y-[winfo rooty $view]}]
        } else {
            clientCursorLeave $view
        }
    }
    if {$shape ne "bitmap"} {
        unset -nocomplain ::cursorHotspot
    } else {
        set ::cursorHotspot [list $hotX $hotY]
    }

    return $active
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
proc frameMode {fixed screen dialogID {placement {}}} {
    if {($fixed || $::desktopBounds ne $placement) && [info exists ::popupHandle]} {hidePopup}
    set ::newDialog [expr {$fixed && $::dialogID != $dialogID}]
    set ::dialogID $dialogID
    unset -nocomplain ::scrollBox
    set wasLocked [expr {$::fixed || $::screen || $::desktopBounds ne ""}]
    set locked [expr {$fixed || $screen || $placement ne ""}]
    set ::desktopBounds $placement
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
            .paper.view configure -width [px $::clientWidth] -height [px $::clientHeight]
            wm geometry . ""
        }
    }
}

# Honor the guest's new size without moving a dialog the user positioned.
proc fitDialog {} {
    update idletasks
    wm geometry . [winfo reqwidth .]x[winfo reqheight .]
}

# Keep a resizable document inside the monitor work area after a guest
# resize or a scale change. Tk reports the resulting client size to PM.
# A fixed dialog, desktop child or full-screen guest manages its own fit.
proc fitDocument {} {
    lassign [monitorArea] left top width height
    lassign [wm minsize .] minW minH
    set w [expr {max($minW,min($width,[winfo reqwidth .]))}]
    set h [expr {max($minH,min($height,[winfo reqheight .]))}]
    set bounds ${w}x${h}
    if {[winfo ismapped .]} {
        set x [expr {max($left,min([winfo x .],$left+$width-$w))}]
        set y [expr {max($top,min([winfo y .],$top+$height-$h))}]
        append bounds +$x+$y
    }
    wm geometry . $bounds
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

    # Measure the current theme and menu trim in the same units as the PM bounds.
    .paper.view configure -width [px $width] -height [px $height]
    update idletasks
    set ::requestedMinimum [list [expr {[winfo reqwidth .]/$::scale}] \
        [expr {[winfo reqheight .]/$::scale}]]
    documentMinimum $::toolbarMinimum
    fitDocument
}

# Apply a manual frame's explicit PM position after measuring its host trim.
# Delay initial placement until the window has its final monitor and density.
proc positionDocument {left top} {
    if {![winfo ismapped .]} {
        set ::documentPosition [list $left $top]
        return
    }
    if {[frameMaximized]} {return}
    update idletasks
    lassign [monitorArea] x y width height
    set x [expr {$x+round(max(0,$width-[winfo width .])*$left)}]
    set y [expr {$y+round(max(0,$height-[winfo height .])*$top)}]
    wm geometry . +$x+$y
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
    set fit [expr {!$::fixed && ($w > $width || $h > $height)}]
    if {$fit} {
        set w [expr {max($minW,min($width,$w))}]
        set h [expr {max($minH,min($height,$h))}]
    }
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
    if {$::fixed || $fit} {
        wm geometry . ${w}x${h}+$x+$y
    } else {
        wm geometry . +$x+$y
    }
}

# Keep the guest rectangle within the host work area. This never sends
# a new WM_SIZE to the owner of a desktop child.
proc desktopDensity {dpi base width height} {
    lassign [monitorArea] x y availableWidth availableHeight
    return [expr {max(1,min($dpi,$availableWidth*$base/$width,$availableHeight*$base/$height))}]
}

# Map the free space on each axis from PM to host coordinates. A guest
# aligned to a desktop edge stays there, including when the Dock moves.
proc placeDesktopWindow {} {
    lassign $::desktopBounds width height left top visible
    if {!$visible} {
        if {[winfo ismapped .]} {
            wm withdraw .
            set ::desktopHidden 1
        }
        return
    }
    lassign [monitorArea] x y availableWidth availableHeight
    set w [px $width]
    set h [px $height]
    set x [expr {$x+round(($availableWidth-$w)*$left)}]
    set y [expr {$y+round(($availableHeight-$h)*$top)}]
    .paper.view configure -width $w -height $h
    wm geometry . ${w}x${h}+$x+$y
    if {[info exists ::desktopHidden]} {
        unset ::desktopHidden
        wm deiconify .
    }
    update idletasks
}

proc showWindow {} {
    if {$::desktopBounds ne ""} {
        if {![lindex $::desktopBounds end]} {
            set ::desktopHidden 1
            return
        }
        placeDesktopWindow
    } elseif {!$::screen} {
        centerFrame
    }
    update idletasks
    wm deiconify .
    update idletasks
    if {[info exists ::documentPosition]} {
        positionDocument {*}$::documentPosition
        unset ::documentPosition
    }
    raise .
    focus -force .
    focusMappedField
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
    lassign [monitorArea] x0 y0 width height
    set left [expr {max($x0,min($x-$::toolDX,$x0+$width-[winfo width .pmTool]))}]
    set top [expr {max($y0,min($y-$::toolDY,$y0+$height-[winfo height .pmTool.bar]))}]
    wm geometry .pmTool +$left+$top
}

# Commit only a completed move. PM refers to the two client origins, while
# the host frame also has a border and caption outside the guest canvas.
proc commitToolMove {} {
    if {![info exists ::toolHandle] || ![winfo ismapped .pmTool]} {return}

    update idletasks
    set x [expr {round(([winfo rootx .pmTool.view]-[winfo rootx .paper.view])/$::scale)}]
    set y [expr {round(([winfo rooty .pmTool.view]-[winfo rooty .paper.view])/$::scale)}]
    if {[list $x $y] ne $::toolPosition} {
        set ::toolPosition [list $x $y]
        post toolPlace $::toolHandle $x $y
    }
}

# A pressed control receives trackButton. Unpressed motion belongs to
# the PM child under the pointer, including a subclassed control.
proc toolPointer {phase x y} {
    if {![info exists ::toolHandle] || [info exists ::toolPress] || $::pmMenu::target ne ""} {return}
    if {$phase eq "leave"} {
        clientCursorLeave .pmTool.view
    } else {
        cancelClientMotion
        clientCursorMove .pmTool.view $x $y
    }
    post toolPointer $::toolHandle [expr {int(floor($x/$::scale))}] [expr {int(floor($y/$::scale))}] $phase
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
        Return - KP_Enter - space {commitToolMove; pmMenu::close; return}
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
        unset -nocomplain ::toolPress ::toolPosition
        unset ::toolHandle
    }
}

proc showTool {handle title data left top} {
    if {![winfo exists .pmTool]} {
        toplevel .pmTool -relief raised -borderwidth $::pmPaletteInset -takefocus 0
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
        canvas .pmTool.view -borderwidth 0 -highlightthickness 0 -takefocus 0
        .pmTool.view create image 0 0 -anchor nw -image toolClient
        pack .pmTool.view
        bind .pmTool.bar.name <ButtonPress-1> {toolOffset %X %Y}
        bind .pmTool.bar.name <B1-Motion> {moveTool %X %Y}
        bind .pmTool.bar.name <ButtonRelease-1> {commitToolMove}
        bind .pmTool.view <Enter> {toolPointer enter %x %y}
        bind .pmTool.view <Motion> {toolPointer move %x %y}
        bind .pmTool.view <Leave> {toolPointer leave %x %y}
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
    .pmTool.view configure -width [image width toolClient] -height [image height toolClient]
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

    set same [expr {[info exists ::toolHandle] && $::toolHandle == $handle && $::toolOwner eq $owner}]
    if {$same && $::toolPosition eq [list $left $top]} {return}

    set ::toolOwner $owner
    set ::toolHandle $handle
    set ::toolPosition [list $left $top]

    # The PM rectangle names the painted surface. Account for the actual
    # decoration size before constraining the tool to the visible display.
    update idletasks
    set width [winfo reqwidth .pmTool]
    set height [winfo reqheight .pmTool]
    set x [expr {[winfo rootx .paper.view]+[px $left]-($width-[image width toolClient])/2}]
    set y [expr {[winfo rooty .paper.view]+[px $top]-[winfo reqheight .pmTool.bar]-$::pmPaletteInset}]
    lassign [monitorArea] x0 y0 w h
    set x [expr {max($x0,min($x,$x0+$w-$width))}]
    set y [expr {max($y0,min($y,$y0+$h-$height))}]
    wm geometry .pmTool +$x+$y
    if {$same} {return}
    wm deiconify .pmTool
    update idletasks

    return [wm frame .pmTool]
}

proc positionPicture {x y} { .paper.view coords bitmap $x $y }

proc topMenu {index id text key right art} {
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
        if {$art ne ""} {
            set ::pmMenu::glyphs($b) $art
            # Warp 4 leaves nine pels from the button edge to the first glyph.
            set margin [px 8]
            $b configure -image $art-normal -width [expr {[image width $art-normal]+2*$margin}]
        } else {
            pmMenu::underlineHeading $b
        }
        if {$right} {lappend ::pmMenu::separate $b}
    }
    pmMenu::register $m $id
    return $m
}

proc menuItem {m id text key shortcut submenu art} {
    if {$submenu} {
        set sub $m.sub$id
        menu $sub -tearoff 0

        pmMenu::register $sub $id
        $m add cascade -label $text -underline $key -menu $sub -accelerator $shortcut
    } else {
        $m add checkbutton -label $text -underline $key -accelerator $shortcut \
            -variable ::checked($id) -command [list menuCommand $id]
    }

    # A guest can disable a whole cascade even when its children are enabled.
    set index [$m index end]
    set ::item($id) [list $m $index $text $key]
    set ::pmMenu::glyphs($m,$index) $art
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
proc setItemLabel {id text key shortcut art} {
    if {![info exists ::item($id)]} {return}
    lassign $::item($id) m index
    if {![winfo exists $m]} {return}

    set ::pmMenu::glyphs($m,$index) $art
    $m entryconfigure $index -label $text -underline $key -accelerator $shortcut
    set ::item($id) [list $m $index $text $key]

    pmMenu::updateRow $m $index 1
}

# Fixed dialogs and guest full-screen surfaces have their own geometry.
proc toolbarSize {height minimum} {
    if {$height > 0} {.tools configure -height [px $height]}
    if {!$::fixed && !$::screen && $::desktopBounds eq ""} {documentMinimum $minimum}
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
        bindStripMotion
    }
    .tools.background delete all
}

# The PM painter supplies the complete face. Use clipped views of the same
# image for occluded buttons. Only the original widget participates in Tab.
proc createToolbarFace {b handle ownerDraw} {
    if {$::native && !$ownerDraw} {
        ttk::button $b -command [list post toolbarKey $handle] -padding 1
    } else {
        if {"PM.label" ni [ttk::style element names]} {
            ttk::style element create PM.label from default label
        }
        ttk::style layout PMPainted.TButton {PM.label -sticky nswe}
        ttk::style configure PMPainted.TButton -anchor center -padding 0 -borderwidth 0
        ttk::button $b -style PMPainted.TButton -command [list post toolbarKey $handle]
    }
    foreach {event phase} {Enter enter Leave leave ButtonPress-1 down B1-Motion move ButtonRelease-1 up Button-3 context} {
        bind $b <$event> [list toolbarPointer $handle $phase %X %Y]
    }
    bind $b <KeyPress-space> [list toolbarKey $b $handle]
    bind $b <KeyPress-Return> [list toolbarKey $b $handle]
}

# Round shared edges, including both ends of each clip, at the display DPI.
# A hidden or clipped button can still own the implicit Tk pointer grab.
# Keep those widgets mapped outside the parent until the original release.
proc toolbarButton {handle x y width height img text ownerDraw preserve clipped args} {
    set b .tools.b$handle
    if {![winfo exists $b]} {
        createToolbarFace $b $handle $ownerDraw
        set ::toolbarParts($handle) {}
        bind $b <Destroy> [list releaseButtonImage $handle]
    }
    set left [px $x]
    set top [px $y]
    set w [expr {[px [expr {$x+$width}]]-$left}]
    set h [expr {[px [expr {$y+$height}]]-$top}]
    set ::toolbarBox($handle) [list $left $top $w $h $preserve]
    $b configure -image $img -text $text -takefocus [expr {!$clipped || [llength $args] != 0}]
    place $b -bordermode outside -x [expr {$clipped ? -$w : $left}] -y $top -width $w -height $h

    set used 0
    foreach {x0 y0 x1 y1} $args {
        set panel [lindex $::toolbarParts($handle) $used]
        if {$panel eq ""} {
            set panel .tools.part${handle}_$used
            frame $panel -borderwidth 0 -highlightthickness 0
            createToolbarFace $panel.face $handle $ownerDraw
            $panel.face configure -takefocus 0
            lappend ::toolbarParts($handle) $panel
        }
        set l [px [expr {$x+$x0}]]
        set t [px [expr {$y+$y0}]]
        set r [px [expr {$x+$x1}]]
        set bottom [px [expr {$y+$y1}]]
        place $panel -bordermode outside -x $l -y $t -width [expr {$r-$l}] -height [expr {$bottom-$t}]
        $panel.face configure -image $img -text $text
        place $panel.face -x [expr {$left-$l}] -y [expr {$top-$t}] -width $w -height $h
        incr used
    }
    foreach panel [lrange $::toolbarParts($handle) $used end] {
        place $panel -x [expr {-[winfo width $panel]}]
    }
}

# A toolbar HWND is unique inside the current guest interpreter.
proc releaseButtonImage {handle} {
    foreach panel $::toolbarParts($handle) {destroy $panel}
    unset ::toolbarParts($handle) ::toolbarBox($handle)
    set name img$handle
    if {$name in [image names]} {image delete $name}
}

# Map every visible part and captured release to the original full button.
# Negative button coordinates let PM cancel an outside release.
proc toolbarPointer {handle phase screenX screenY} {
    set b .tools.b$handle
    lassign $::toolbarBox($handle) left top w h preserve
    set x [expr {$screenX-[winfo rootx .tools]-$left}]
    set y [expr {$screenY-[winfo rooty .tools]-$top}]
    if {[$b cget -state] ne "disabled" || $phase in {up leave}} {
        if {$phase eq "down"} {prepareButtonPress $preserve}
        post toolbarPointer $handle $phase [expr {int(floor($x/$::scale))}] [expr {int(floor($y/$::scale))}]
    }
    if {$phase in {down move up}} {
        if {[$b cget -state] ne "disabled"} {
            set inside [expr {$x >= 0 && $y >= 0 && $x < $w && $y < $h}]
            set state [expr {$phase ne "up" && $inside ? "pressed" : "!pressed"}]
            $b state $state
            foreach panel $::toolbarParts($handle) {$panel.face state $state}
        }
        return -code break
    }
}

proc toolbarKey {b handle} {
    if {[$b cget -state] ne "disabled"} {post toolbarKey $handle}
    return -code break
}

proc enableButton {handle enabled} {
    set state [expr {$enabled ? "normal" : "disabled"}]
    .tools.b$handle configure -state $state
    foreach panel $::toolbarParts($handle) {$panel.face configure -state $state}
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
        bind . <Return> {clientKey %K %A %s}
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
    bind .paper.view <KeyPress> {
        if {[info exists ::plainGLClient] && $::plainGLClient} {
            clientKey %K %A %s
            break
        }
    }
    bind .paper.view <ButtonPress-1> [list browserPress %X %Y %s $dialog]
    bind .paper.view <Double-Button-1> "[bind .paper.view <ButtonPress-1>]\nset ::doublePress 1"
    bind .paper.view <B1-Motion> {browserDrag %X %Y 0}
    bind .paper.view <ButtonRelease-1> {
        set action click
        if {[info exists ::doublePress]} {
            unset ::doublePress
            set action doubleClick
        }
        releaseClient $action . %x %y %X %Y %s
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

# TkWinGetModifierState uses Mod1 and Mod3 for Num Lock and Scroll Lock.
# Tk's GetState adds EXTENDED_MASK for keys such as keypad Enter. Keep
# that bit separate from the modifiers reported to the PM application.
namespace eval pmInput {
    # Windows Tk reports Alt as 0x20000 and X11 uses Mod1 (0x08).
    variable altMask 0x20000
    variable lockMask 0x02
    variable extendedMask 0
    set mod1Mask 0x08

    if {[tk windowingsystem] eq "win32"} {
        set mod3Mask 0x20
        set lockMask [expr {$lockMask | $mod1Mask | $mod3Mask}]
        set extendedMask 0x40000
    } else {
        set altMask [expr {$altMask | $mod1Mask}]
    }
}

# Both Windows Enter keys arrive as Return. Other Tk ports already
# distinguish KP_Enter in the keysym. Preserve the same WM_CHAR on each.
proc pmInput::virtualKey {key state} {
    variable extendedMask

    if {$key eq "Return" && ($state & $extendedMask)} {set key KP_Enter}
    return [dict get $::pmVirtualKeys $key]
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

# Keep motion in the same queue as button edges, including a captured
# drag. The ordinary delayed canvas hover would arrive after a fast click.
bind PMVideo <Motion> {
    if {$::videoInput} {
        clientCursorMove %W %x %y
        post move [expr {int(floor(%x/$::scale))}] [expr {int(floor(%y/$::scale))}]
        break
    }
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
    if {[dict exists $::pmVirtualKeys $key]} {set vk [pmInput::virtualKey $key $state]}
    if {[regexp {^F([1-9]|1[0-2])$} $key _ n]} {set vk [expr {31+$n}]}
    set ch 0
    if {$text ne "" && ($vk == 0 || $key eq "space")} {scan $text %c ch}
    if {$vk || $ch} {
        set flags [pointerFlags $state]
        if {[info exists ::plainGLClient] && $::plainGLClient && [info exists ::env(PMANYWHERE_GL_INPUT_TRACE)]} {
            puts stderr "GL Tk key queued, virtual=$vk"
        }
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
