wm withdraw .
toplevel .terminal
wm withdraw .terminal
set ::vioTitle {PM Anywhere - OS/2 VIO}
set ::vioBusy 0
set ::vioClosing 0
set ::vioColumns 80
set ::vioRows 25

wm title .terminal $::vioTitle
.terminal configure -background #0000aa
font create vioFace -family [font actual TkFixedFont -family] -size 12
font create vioMeasure {*}[font actual vioFace]

text .terminal.vio -font vioFace -width $::vioColumns -height $::vioRows \
    -wrap none -padx 0 -pady 0 -bd 0 -highlightthickness 0 \
    -background #0000aa -state disabled -cursor arrow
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
    if {"%W" eq ".terminal"} {fitVio %w %h}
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

bind .terminal.vio <KeyPress> {
    if {$::vioBusy} {break}

    set key [regsub {^KP_(Left|Right|Up|Down)$} %K {\1}]
    set ch %A
    # Windows Tk reports Alt as 0x20000 and X11 uses Mod1.
    set shiftControlMask 0x05
    set vioAlt 0x08
    set mods [expr {(%s & $shiftControlMask) | (%s & $::pmInput::altMask ? $vioAlt : 0)}]
    switch -- $key {
        Return - KP_Enter {set key Enter}
        BackSpace {set key Backspace}
        Prior {set key PageUp}
        Next {set key PageDown}
        Left - Right - Up - Down {set key Arrow$key}
        default {
            if {[string length $ch] == 1 && [scan $ch %%c] >= 32 && !($mods & 12)} {
                set key $ch
            }
        }
    }
    set ::vioKey "$mods $key"
    break
}

proc vioSpan {fore back value} {
    set tag $fore$back
    .terminal.vio tag configure $tag -foreground $fore -background $back
    .terminal.vio insert end $value $tag
}

proc vioWait {} {
    if {$::vioClosing} {return close}

    .terminal.vio configure -state disabled
    if {[wm state .terminal] eq "withdrawn"} {
        update idletasks
        wm deiconify .terminal
        raise .terminal
        focus -force .terminal.vio
    } else {
        focus .terminal.vio
    }
    tkwait variable ::vioKey
    return $::vioKey
}
