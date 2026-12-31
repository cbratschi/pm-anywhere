# Redraw the host frame without recreating the guest or the client canvas.
set theme warp4
set active 1

# Tk packs from the right edge inward. The PM title is followed by Close,
# Minimize and Maximize or Restore. Warp 3 has no separate Close button.
proc packCaptionButtons {caption theme} {
    foreach kind {max min close} {
        if {$theme eq "warp3" && $kind eq "close"} {continue}
        pack $caption.$kind -side right
    }
}

proc applyChrome {} {
    set weight bold
    if {$::theme eq "ecs"} {set weight normal}
    font configure warpFont -weight $weight -size [expr {-[px 13]}]
    if {$::pmOutlines && $::theme eq "warp4"} {
        font configure warpFont -weight normal -size -[px $::pmFontEm]
    }
    set size [px $::captionCell]
    if {$::theme eq "ecs"} {set size $::controlSize}
    .caption configure -height [expr {$size+1}]
    font configure warpTitle -size [expr {$::theme eq "ecs" ? -round($size*0.6) : -[px 13]}]
    if {$::pmOutlines && $::theme eq "warp4"} {font configure warpTitle -size -[px $::pmFontEm]}
    foreach kind {max min close} {
        .caption.$kind configure -width $size -height $size
    }
    pack forget .caption.min .caption.max .caption.close .caption.title
    foreach kind {max min close} {
        if {$::theme eq "warp3" && $kind eq "close"} {continue}
        glyph $kind 0
    }
    packCaptionButtons .caption $::theme
    pack .caption.title -side left -fill both -expand 1 -padx 1
    paintTitle
}

# Only regenerate the shared Go control images on a style or scale change.
proc setControlSize {theme size} {
    if {[info exists ::controlSize] && $::controlSize == $size && $::controlTheme eq $theme} {return cached}
    set ::controlSize $size
    set ::controlTheme $theme
    return new
}

proc controlPhoto {kind state data} {
    image create photo pm-$kind-$state -data $data -format png
}

# A CandyBarZ-style striped gradient. Each side stops short of the centred text.
# Only the title canvas needs repainting on activation, resizing or renaming.
proc candyTitle {c w h} {
    if {$::active} {
        set from {230 114 72}
        set to {104 49 161}
        set stripe #ffb746
        set ink #19101e
    } else {
        set from {110 25 106}
        set to {38 138 79}
        set stripe #494680
        set ink white
    }
    set half [expr {$w/2}]
    set margin [expr {$half-[font measure warpTitle $::titleText]/2-5}]
    for {set i 0} {$i<96} {incr i} {
        set rgb {}
        foreach a $from b $to {lappend rgb [expr {$a+($b-$a)*$i/95}]}
        set color [format "#%02x%02x%02x" {*}$rgb]
        $c create rectangle [expr {$i*$w/96}] 0 [expr {($i+1)*$w/96}] $h -fill $color -outline {}
    }
    if {$margin>5} {
        for {set y 4} {$y<$h-3} {incr y 2} {
            $c create line 4 $y $margin $y -fill $stripe
            $c create line [expr {$w-$margin}] $y [expr {$w-4}] $y -fill $stripe
        }
    }
    $c create text $half [expr {$h/2}] -text $::titleText -font warpTitle -fill $ink
}

proc paintTitle {} {
    set c .caption.title
    if {$::native || ![winfo exists $c]} {return}
    set w [winfo width $c]
    set h [winfo height $c]
    if {$w<3 || $h<3} {return}
    $c delete all
    if {$::theme eq "candybarz"} {
        candyTitle $c $w $h
        return
    }
    set color $::blue
    set ink white
    if {!$::active} {
        set color $::inactiveBlue
        if {$::theme eq "warp3"} {set ink #777777}
    }
    $c configure -background $color
    if {$::theme eq "warp4" && $::titleText ne "" && "warpCaption" in [image names]} {
        $c create image [px 7] [expr {$h/2}] -anchor w -image warpCaption
        return
    }
    $c create text [px 7] [expr {$h/2}] -anchor w -font warpTitle -fill $ink -text $::titleText
}
