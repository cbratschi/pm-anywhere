wm withdraw .
toplevel .terminal
wm withdraw .terminal
set ::vioTitle {PM Anywhere - OS/2 VIO}
set ::vioBusy 0
set ::vioClosing 0
set ::vioSessionEnded 0
set ::vioColumns 80
set ::vioRows 25
set ::vioRepeat {}

# Titles are guest data. A compiler temporarily appends its own status.
proc vioCaption {title} {
    if {$title eq $::vioTitle} {return}
    set ::vioTitle $title
    if {!$::vioBusy} {wm title .terminal $title}
}

proc vioBarEvent {action {x 0} {y 0}} {
    if {$::vioBusy || $::vioClosing} {return}
    if {$action in {press release}} {
        after cancel $::vioRepeat
        set ::vioRepeat {}
    }
    set ::vioKey [list scroll $action $x $y]
}

proc vioShowBar {name delay} {
    .terminal.scroll itemconfigure all -image $name
    if {$delay > 0 && $::vioRepeat eq {}} {
        set ::vioRepeat [after $delay {
            set ::vioRepeat {}
            vioBarEvent repeat
        }]
    }
}

proc vioReleaseBar {name} {
    after cancel $::vioRepeat
    unset -nocomplain ::choiceGesture(.terminal.scroll)
    if {$name in [image names]} {image delete $name}
}

proc vioTouchpad {packed} {
    lassign [tk::PreciseScrollDeltas $packed] dx dy
    if {!$dy} {return}
    set rows [choiceFlickRows .terminal.scroll $dy [font metrics vioFace -linespace]]
    if {$rows} {vioBarEvent wheel $rows}
}

wm title .terminal $::vioTitle
.terminal configure -background #0000aa
font create vioFace -family [font actual TkFixedFont -family] -size 12
font create vioMeasure {*}[font actual vioFace]

text .terminal.vio -font vioFace -width $::vioColumns -height $::vioRows \
    -wrap none -padx 0 -pady 0 -bd 0 -highlightthickness 0 \
    -background #0000aa -state disabled -cursor arrow
if {$::vioBarWidth} {
    canvas .terminal.scroll -width $::vioBarWidth -height 1 \
        -highlightthickness 0 -borderwidth 0 -takefocus 0
    .terminal.scroll create image 0 0 -anchor nw
    pack .terminal.scroll -side right -fill y
    bind .terminal.scroll <Configure> {vioBarEvent paint}
    bind .terminal.scroll <ButtonPress-1> {vioBarEvent press %x %y}
    bind .terminal.scroll <B1-Motion> {vioBarEvent drag %x %y}
    bind .terminal.scroll <ButtonRelease-1> {vioBarEvent release %x %y}
    # X11 reports wheel detents as buttons without a signed delta.
    set vioRowUp -1
    set vioRowDown 1
    foreach widget {.terminal.vio .terminal.scroll} {
        bind $widget <MouseWheel> {vioBarEvent wheel [choiceWheelRows %D]; break}
        if {[tk windowingsystem] eq "x11"} {
            bind $widget <Button-4> {vioBarEvent wheel $::vioRowUp; break}
            bind $widget <Button-5> {vioBarEvent wheel $::vioRowDown; break}
        }
        if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
            bind $widget <TouchpadScroll> {vioTouchpad %D; break}
        }
    }
}
pack .terminal.vio -expand 1

# Use the largest whole-pixel font that leaves every cell visible. Measure a
# separate font so intermediate sizes never affect geometry or mouse indexing.
proc fitVio {width height} {
    if {$width < $::vioColumns || $height < $::vioRows} {return}

    set low 1
    set high [expr {$height / $::vioRows + 1}]

    while {$high - $low > 1} {
        set size [expr {($low + $high) / 2}]
        font configure vioMeasure -size -$size

        if {[font measure vioMeasure 0] * $::vioColumns <= $width &&
            [font metrics vioMeasure -linespace] * $::vioRows <= $height} {
            set low $size
        } else {
            set high $size
        }
    }

    if {[font configure vioFace -size] != -$low} {
        font configure vioFace -size -$low
    }
}

# Freeze the initial request before scaling the child widget. A font change
# must not propagate back to the outer window and restart the resize.
update idletasks
wm geometry .terminal [winfo reqwidth .terminal]x[winfo reqheight .terminal]
wm minsize .terminal [expr {[winfo reqwidth .terminal] / 2}] [expr {[winfo reqheight .terminal] / 2}]
bind .terminal <Configure> {
    if {"%W" eq ".terminal"} {fitVio [expr {%w - $::vioBarWidth}] %h}
}
wm protocol .terminal WM_DELETE_WINDOW {
    set ::vioClosing 1
    set ::vioKey close
}

# Keep the window movable and paintable while the guest waits for its child.
# Do not deliver input to the editor or the next dialog during that wait.
proc vioPoll {} {
    set elapsed [expr {([clock milliseconds] - $::vioStarted) / 1000}]
    wm title .terminal "$::vioTitle - Compiling ($elapsed s)"
    update
}

proc vioStartBuild {} {
    set ::vioBusy 1
    set ::vioStarted [clock milliseconds]
    .terminal.vio configure -cursor watch
    vioPoll
}

proc vioEndBuild {} {
    if {$::vioBusy} {
        vioPoll
        set ::vioBusy 0
        wm title .terminal $::vioTitle
        .terminal.vio configure -cursor arrow
    }
    return $::vioClosing
}

proc vioMouse {x y buttons} {
    if {$::vioBusy} {return}

    focus .terminal.vio
    lassign [split [.terminal.vio index @$x,$y] .] row col
    set ::vioKey "mouse [expr {min($::vioColumns-1,$col)}] [expr {min($::vioRows-1,$row-1)}] $buttons"
}

foreach {button mask} {1 1 3 2 2 4} {
    bind .terminal.vio <Button-$button> "vioMouse %x %y $mask; break"
    bind .terminal.vio <B$button-Motion> "vioMouse %x %y $mask; break"
    bind .terminal.vio <ButtonRelease-$button> {vioMouse %x %y 0; break}
}

# Keep layout-translated text separate from the physical keysym. Return
# the modifier mask and key name expected by the shared VIO adapter.
proc vioInput {symbol ch state} {
    set key [regsub {^KP_(Left|Right|Up|Down)$} $symbol {\1}]
    # Windows Tk reports Alt as 0x20000 and X11 uses Mod1.
    set shiftControlMask 0x05
    set vioAlt 0x08
    set mods [expr {($state & $shiftControlMask) | ($state & $::pmInput::altMask ? $vioAlt : 0)}]
    switch -- $key {
        Return - KP_Enter {set key Enter}
        BackSpace {set key Backspace}
        Prior {set key PageUp}
        Next {set key PageDown}
        Left - Right - Up - Down {set key Arrow$key}
        default {
            # Option and AltGr can generate text even with Alt or Ctrl
            # held. Keep the keysym for control bytes and Alt shortcuts.
            if {[string length $ch] == 1 && [string is print $ch]} {
                set key $ch
            }
        }
    }
    return "$mods $key"
}

bind .terminal.vio <KeyPress> {
    if {$::vioBusy} {break}
    set ::vioKey [vioInput %K %A %s]
    break
}

proc vioSpan {fore back value} {
    set tag $fore$back
    .terminal.vio tag configure $tag -foreground $fore -background $back
    .terminal.vio insert end $value $tag
}

# A prompt and its owner share Tk's event loop. Keep spaces, braces and
# translated keyboard characters intact across the host's event tokenizer.
proc vioPost {args} {
    post vioInput [binary encode hex [encoding convertto utf-8 $::vioKey]]
}

proc vioShow {} {
    .terminal.vio configure -state disabled
    if {[wm state .terminal] eq "withdrawn"} {
        update idletasks
        wm deiconify .terminal
        raise .terminal
        focus -force .terminal.vio
    }
}

trace add variable ::vioKey write vioPost
