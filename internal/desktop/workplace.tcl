# Initial window sizes and the transfer bar use logical PM pels. The monitor
# bounds and the page minimum determine the final geometry at each scale.
array set ::launcherSize {
    .launcher {900 650}
    .archive {600 360}
    .system {660 460}
    .workspace {760 496}
    .recovery {600 360}
    .filePreview {760 520}
}
set ::launcherProgressWidth 180
set ::launcherProgressHeight 13
set ::launcherFullPercent 100

# Spacing in Tk pixels for Workplace actions and the file picker.
set ::launcherActionGap 8
set ::launcherSummaryGap 6

# Layout distances in logical PM pels. The table can shrink to a few
# records on small screens without pushing the actions below the frame.
set ::launcherHeadingInset 3
set ::workspaceColumnInset 6
set ::launcherTableEdge 2
set ::launcherPageInset 8
set ::workspaceInset 10
set ::workspaceControlGap 6
set ::workspaceSearchInset 2
set ::workspaceMinimumRows 3

# Combo widths count characters. Leave room for the PM dropdown arrow.
set ::workspaceFilterWidth 5
set ::workspaceLetterWidth 4
set ::workspaceAccessWidth 11

# ManageWorkspace passes each file as its guest path and formatted size.
set ::workspaceFileFields {path size}

# Field order supplied to launcherAdd by the desktop bridge. Derive the
# indexes used for partial updates from the same list used to unpack rows.
set ::launcherFields {
    name img detail features updated size status favorite lastStarted usage
    starts sizeBytes lastUnix usageSeconds download percent category tags
    recommended showcase
}
apply {{} {
    foreach field $::launcherFields {
        set ::launcherField($field) [lsearch -exact $::launcherFields $field]
    }
}}

# The workplace shares the guest control, scrollbar and menu renderers.
# Match the PM scale used for the notebook and button hit targets.
# Tk draws its own text at screen resolution using the point size here.
proc launcherPoints {pels} {
    return [expr {round($pels*$::launcherScale)}]
}
# A readonly combo keeps its Tk value and selection event, while PM
# supplies the frame, arrow and popup in the same units as the caption.
proc launcherCombo {field role args} {
    set entry $field.value
    if {$::launcherNative} {
        frame $field -background $::launcherFace
        ttk::combobox $entry -font LauncherBody -state readonly {*}$args
        pack $entry
        return
    }
    lassign $::launcherCombo($role) name x y width height
    label $field -image $name -borderwidth 0 -padx 0 -pady 0 -highlightthickness 0 -takefocus 0
    ttk::combobox $entry -font LauncherBody -state readonly {*}$args
    comboPaper $entry $::launcherBlue
    place $entry -x $x -y $y -width $width -height $height
    bindtags $entry [list $entry [winfo toplevel $entry] all]
    foreach target [list $field $entry] {
        bind $target <ButtonPress-1> "launcherChoices $entry; break"
    }
    foreach key {Down Up F4 Return space} {
        bind $entry <$key> {launcherChoices %W; break}
    }
    bind $entry <FocusIn> {%W selection range 0 end}
    bind $entry <FocusOut> {%W selection clear}
    bind $entry <Unmap> {if {[info exists ::choiceField] && $::choiceField eq "%W"} {closeChoices}}
}

proc launcherChoices {field} {
    pmMenu::close
    set box [winfo parent $field]
    set owner [winfo toplevel $field]
    set left [expr {[winfo rootx $box]-[winfo rootx $owner]}]
    set top [expr {[winfo rooty $box]-[winfo rooty $owner]}]
    set font [$field cget -font]
    set line [expr {[font metrics $font -linespace]+1}]
    showChoices $field $owner $left $top [winfo width $box] [winfo height $box] $font $line $::launcherBlue
}

proc launcherStyle {theme} {
    set ::launcherNative [expr {$theme eq "native"}]
    set ::launcherEvents {}
    if {![info exists ::pmFrame($theme)]} {set theme warp4}
    lassign $::pmFrame($theme) face blue inactive cell
    set ::launcherFace $face
    set ::launcherBlue $blue
    set ::launcherDesk #007f80
    foreach {name size weight} {LauncherBody 14 normal LauncherHeading 17 bold LauncherCaption 14 bold LauncherSmall 12 normal} {
        if {$name ni [font names]} {font create $name}
        font configure $name -family $::pmFamily -size [expr {-[launcherPoints $size]}] -weight $weight
    }
    if {![info exists ::hostAppearance]} {set ::hostAppearance [ttk::style theme use]}
    ttk::style theme use [expr {$::launcherNative ? $::hostAppearance : "clam"}]
    ttk::style layout Launcher.PMButton {Button.label -sticky nswe}
    ttk::style configure Launcher.PMButton -padding 0 -borderwidth 0 -background $face
    ttk::style configure Launcher.TFrame -background $face
    ttk::style configure Launcher.TLabel -background $face -foreground black -font LauncherBody
    ttk::style configure Launcher.TButton -background $face -foreground black -font LauncherBody -padding {10 4} -borderwidth 2 -relief raised
    ttk::style configure Launcher.Treeview -background white -fieldbackground white -foreground black -rowheight [launcherPoints 25] -font LauncherBody
    ttk::style configure Launcher.Treeview.Heading -font LauncherCaption -foreground black -background $face -relief raised -padding [launcherPoints $::launcherHeadingInset]
    if {!$::launcherNative} {
        ttk::style configure Launcher.Treeview -borderwidth [launcherPoints $::launcherTableEdge] -relief sunken -bordercolor #808080 \
            -lightcolor white -darkcolor #808080 -padding 0
        ttk::style map Launcher.Treeview.Heading -background [list active $face]
        # Align details and headings inside the PM bevel at every display scale.
        set inset [launcherPoints $::workspaceColumnInset]
        # Tk's cell layout ignores the widget's padding. Transparent layout
        # elements keep text clear of both edges without changing any names.
        if {"pmFileGutter" ni [image names]} {
            image create photo pmFileGutter
        }
        pmFileGutter configure -width $inset -height $inset
        if {"Files.gutter" ni [ttk::style element names]} {
            ttk::style element create Files.gutter image pmFileGutter
        }
        ttk::style layout Files.Launcher.Treeview.Cell {
            Files.gutter -side left -sticky ns
            Files.gutter -side right -sticky ns
            Treeitem.text -sticky nswe
        }
        ttk::style configure Files.Launcher.Treeview.Heading -font LauncherBody -foreground black \
            -background $face -bordercolor $face -lightcolor white -darkcolor #808080 \
            -relief raised -padding [list $inset [launcherPoints $::launcherHeadingInset]]
    }
    ttk::style configure Launcher.TCheckbutton -font LauncherBody -background $face
    ttk::style map Launcher.Treeview -background [list selected $blue] -foreground {selected white}
}

# Apply the same close/minimize art as the guest window. Aqua keeps its
# managed, resizable window but drops the duplicate host title bar.
proc launcherChrome {window theme title minIcon closeIcon maxIcon restoreIcon systemIcon {closeCommand {set ::applicationChoice cancel}}} {
    set custom 0
    if {[tk windowingsystem] eq "aqua" && ![catch {wm attributes $window -stylemask} flags]} {
        if {"titled" in $flags} {
            set flags [lsearch -all -inline -not -exact $flags titled]
            if {![catch {wm attributes $window -stylemask $flags}]} {set custom 1}
        }
    }
    if {!$custom} {return}
    frame $window.caption -background $::launcherFace -relief raised -borderwidth 1
    label $window.caption.title -text "  $title" -font LauncherCaption -background $::launcherBlue -foreground white -anchor w -relief sunken -borderwidth 1
    set zoom [list launcherZoom $window]
    foreach {key glyph command} [list close $closeIcon $closeCommand min $minIcon [list wm iconify $window] max $maxIcon $zoom] {
        ttk::button $window.caption.$key -takefocus 0 -style Launcher.PMButton \
            -image [list $glyph pressed ${glyph}Down] -command $command
    }
    set edge 1
    set side [expr {[image width $systemIcon]-2*$edge}]
    label $window.caption.system -image $systemIcon -width $side -height $side \
        -background $::launcherFace -borderwidth $edge -relief flat
    bind $window.caption.system <Enter> {iconHover raised %W}
    bind $window.caption.system <Leave> {iconHover flat %W}
    pack $window.caption.system -side left
    packCaptionButtons $window.caption $theme
    pack $window.caption.title -fill both -expand 1 -side left
    pack $window.caption -fill x -padx 3 -pady 3
    bind $window.caption.title <ButtonPress-1> [format {set ::launcherDrag [list %%X %%Y [winfo x %s] [winfo y %s]]} $window $window]
    bind $window.caption.title <B1-Motion> [format {lassign $::launcherDrag x y wx wy; wm geometry %s +[expr {$wx+%%X-$x}]+[expr {$wy+%%Y-$y}]} $window]
    bind $window.caption.title <Double-Button-1> $zoom
    menu $window.system -tearoff 0
    $window.system add command -label Restore -underline 0 -command $zoom
    $window.system add command -label Minimize -underline 2 -command [list wm iconify $window]
    $window.system add command -label Maximize -underline 2 -command $zoom
    $window.system add separator
    $window.system add command -label Close -underline 0 -command $closeCommand
    bind $window.caption.system <Button-1> [list launcherSystem $window]
    bind $window.caption.system <<PMSystemClose>> [list $window.caption.close invoke]
    bind $window.caption.system <Double-Button-1> [list $window.caption.close invoke]
    bind $window <Alt-space> [list launcherSystem $window]
    bind $window <Unmap> {if {[winfo toplevel %W] eq "%W"} {pmMenu::close}}
    bind $window <Configure> [list launcherFrameSize $window %W %w %h $maxIcon $restoreIcon]
}

# Keep the caption popup inside the PM owner, with the same pointer,
# keyboard and dismissal handling used by guest system menus.
proc launcherSystem {window} {
    closeChoices
    set icon $window.caption.system
    set menu $window.system
    if {$::pmMenu::system eq $menu} {
        pmMenu::close
        return
    }
    # A palette can lack keyboard focus after switching applications.
    # Route Escape to this owner without taking focus away from its fields.
    if {[focus] eq "" || [winfo toplevel [focus]] ne $window} {focus $icon}
    if {$window eq ".launcher"} {launcherSessionCommand}
    set maximized [info exists ::launcherNormalGeometry($window)]
    $menu entryconfigure Restore -state [expr {$maximized ? "normal" : "disabled"}]
    $menu entryconfigure Maximize -state [expr {$maximized ? "disabled" : "normal"}]
    set x [winfo rootx $icon]
    set y [expr {[winfo rooty $icon]+[winfo height $icon]}]
    if {$::launcherNative} {
        tk_popup $menu $x $y
    } else {
        pmMenu::systemAt $x $y $icon $menu [list LauncherBody $::launcherFace $::launcherBlue $::launcherScale]
    }
}

proc workspaceReleaseArtwork {} {
    foreach img $::launcherImages {image delete $img}
    set ::launcherImages {}
}
# Artwork is owned by the Go raster cache for the lifetime of this window.
proc launcherButtonArt {text normal down disabled} {
    set ::launcherButtonArt($text) [list $normal $down $disabled]
}
proc launcherSetButton {button text} {
    $button configure -text $text
    if {[info exists ::launcherButtonArt($text)]} {
        lassign $::launcherButtonArt($text) normal down disabled
        $button configure -style Launcher.PMButton -compound none -image [list $normal disabled $disabled pressed $down]
    }
}
proc launcherApplyButtons {} {
    ttk::style layout Launcher.PMButton {Button.label -sticky nswe}
    ttk::style configure Launcher.PMButton -padding 0 -borderwidth 0 -background $::launcherFace
    foreach page $::launcherPages {
        foreach widget {buttons.open filter.file hint.system hint.installed hint.prompt buttons.prompt buttons.favorite buttons.mount buttons.finder buttons.reset buttons.end save form.view.body.showBase form.view.body.showCache} {
            set button $page.$widget
            if {[winfo exists $button]} {launcherSetButton $button [$button cget -text]}
        }
    }
}

# Fit the logical minimum on small displays, keeping one common scale
# for PM geometry, hit targets, notebook content and action buttons.
proc launcherDensity {dpi base minWidth minHeight} {
    lassign [monitorArea] x y width height
    set dpi [expr {max($base,min($dpi,$width*$base/$minWidth,$height*$base/$minHeight))}]
    set ::launcherScale [expr {double($dpi)/$base}]
    set ::launcherMinimum [list [expr {round($minWidth*$::launcherScale)}] [expr {round($minHeight*$::launcherScale)}]]
    return $dpi
}
# Center the final size. Tk applying a larger minimum after placement
# would push the bottom of a high-scale window past the work area.
proc launcherGeometry {window {contentHeight 0}} {
    lassign $::launcherSize($window) width height
    lassign [monitorArea] x y availableWidth availableHeight
    lassign $::launcherMinimum minWidth minHeight
    set minWidth [expr {min($availableWidth,$minWidth)}]
    set minHeight [expr {min($availableHeight,max($minHeight,$contentHeight))}]
    wm minsize $window $minWidth $minHeight
    set w [expr {min($availableWidth,max($minWidth,round($width*$::launcherScale)))}]
    set h [expr {min($availableHeight,max($minHeight,round($height*$::launcherScale)))}]
    set left [expr {$x+($availableWidth-$w)/2}]
    set top [expr {$y+($availableHeight-$h)/2}]
    if {[info exists ::launcherOwnerBounds]} {
        lassign $::launcherOwnerBounds px py pw ph
        set left [expr {max($x,min($x+$availableWidth-$w,$px+($pw-$w)/2))}]
        set top [expr {max($y,min($y+$availableHeight-$h,$py+($ph-$h)/2))}]
    }
    wm geometry $window ${w}x${h}+$left+$top
}

# A maximized window can also be restored by dragging its resize corner.
# Keep the glyph and system menu synchronized with the actual work area.
proc launcherFrameSize {window widget w h maxIcon restoreIcon} {
    if {$window ne $widget || ![winfo exists $window.caption.max]} {return}
    # Wake a modal wait on a move between monitors, including equal sizes.
    if {$window ne ".launcher"} {set ::launcherEvents $::launcherEvents}
    lassign [monitorArea] x y width height
    if {$w >= $width && $h >= $height} {
        if {![info exists ::launcherNormalGeometry($window)]} {
            lassign [wm minsize $window] minW minH
            set left [expr {$x+($width-$minW)/2}]
            set top [expr {$y+($height-$minH)/2}]
            set ::launcherNormalGeometry($window) ${minW}x${minH}+$left+$top
        }
        set glyph $restoreIcon
    } else {
        unset -nocomplain ::launcherNormalGeometry($window)
        set glyph $maxIcon
    }
    if {[lindex [$window.caption.max cget -image] 0] ne $glyph} {
        $window.caption.max configure -image [list $glyph pressed ${glyph}Down]
    }
}

# Separate managed host bounds from the PM maximize toggle.
proc launcherZoom {window} {
    if {[info exists ::launcherNormalGeometry($window)]} {
        wm geometry $window $::launcherNormalGeometry($window)
        unset ::launcherNormalGeometry($window)
    } else {
        set ::launcherNormalGeometry($window) [wm geometry $window]
        lassign [monitorArea] x y width height
        wm geometry $window ${width}x${height}+$x+$y
    }
}

# Display a notebook backing produced by the PM renderer, not ttk tabs.
proc launcherBookState {} {
    return [list [winfo width .launcher.tabs] [winfo height .launcher.tabs] $::launcherPageIndex]
}
proc launcherNotebookClick {} {
    set click $::launcherClick
    set ::launcherClick ""
    return $click
}

# Use the same page titles and order as the PM notebook. Button 2 is the
# OS/2 context button. Aqua and X11 number secondary clicks differently.
proc launcherPageMenu {args} {
    set book .launcher.tabs
    set menu [menu $book.pages -tearoff 0]
    set index 0
    foreach title $args {
        $menu add radiobutton -label $title -variable ::launcherPageIndex \
            -value $index -command [list launcherBookSelect $index]
        incr index
    }
    bind $book <Button-3> {launcherBookPopup %X %Y; break}
    if {[tk windowingsystem] eq "aqua"} {
        bind $book <Button-2> {launcherBookPopup %X %Y; break}
        bind $book <Control-Button-1> {launcherBookPopup %X %Y; break}
    }
}

proc launcherBookPopup {x y} {
    closeChoices
    focus .launcher.tabs
    if {$::launcherNative} {
        tk_popup .launcher.tabs.pages $x $y
    } else {
        pmMenu::systemAt $x $y .launcher.tabs .launcher.tabs.pages \
            [list LauncherBody $::launcherFace $::launcherBlue $::launcherScale]
    }
}

proc launcherBookSelect {index} {
    if {$index>=0 && $index<[llength $::launcherPages]} {
        set ::launcherPageIndex $index
        if {[info exists ::launcherBookBounds]} {
            launcherPlacePage
        }
    }
}
proc launcherPlacePage {} {
    lassign $::launcherBookBounds x y w h
    foreach page $::launcherPages {place forget $page}
    place [lindex $::launcherPages $::launcherPageIndex] -x $x -y $y -width $w -height $h
}
proc launcherBookPaint {name x y w h} {
    .launcher.tabs delete launcherBook
    .launcher.tabs create image 0 0 -anchor nw -image $name -tags launcherBook
    set ::launcherBookBounds [list $x $y $w $h]
    launcherPlacePage
}
proc launcherSelectPage {page} {
    launcherBookSelect [lsearch -exact $::launcherPages $page]
}

# Use the existing widget and its bindings for the native theme. Otherwise
# only the PM control owns pointer tracking. The content owns its yview.
proc launcherScrollbar {bar target} {
    if {$::launcherNative} {
        ttk::scrollbar $bar -orient vertical -command [list $target yview]
        $target configure -yscrollcommand [list $bar set]
        return
    }
    set ::launcherOwner($bar) $target
    canvas $bar -width $::launcherBarWidth -height $::launcherBarHeight -background $::launcherFace \
        -highlightthickness 0 -borderwidth 0 -takefocus 0
    $bar create image 0 0 -anchor nw
    $target configure -yscrollcommand [list launcherScrolled $bar]
    bind $bar <Configure> [list launcherRequest $bar paint]
    bind $bar <Map> [list launcherRequest $bar open]
    bind $bar <ButtonPress-1> [list launcherRequest $bar press %x %y]
    bind $bar <B1-Motion> [list launcherRequest $bar drag %x %y]
    bind $bar <ButtonRelease-1> [list launcherRequest $bar release %x %y]
    bind $bar <Unmap> [list launcherStopRepeat $bar]
    bind $bar <Destroy> [list launcherRemoveBar $bar]
    bind $target <Destroy> +[list launcherRemoveBar $bar]
    foreach widget [list $bar $target] {
        bind $widget <MouseWheel> "launcherRequest $bar wheel \[choiceWheelRows %D\]; break"
        if {[tk windowingsystem] eq "x11"} {
            bind $widget <Button-4> "launcherRequest $bar wheel -1; break"
            bind $widget <Button-5> "launcherRequest $bar wheel 1; break"
        }
        if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
            bind $widget <TouchpadScroll> "launcherFlick $bar %D; break"
        }
    }
}

# Gallery steps, tree rows and wrapped text lines have distinct heights.
proc launcherFlick {bar packed} {
    if {![info exists ::launcherOwner($bar)]} {return}
    set target $::launcherOwner($bar)
    lassign [tk::PreciseScrollDeltas $packed] dx dy
    if {$dx} {$target xview scroll [expr {$dx>0 ? -1 : 1}] units}
    if {!$dy} {return}
    switch [winfo class $target] {
        Canvas {set line [$target cget -yscrollincrement]}
        Treeview {set line [ttk::style lookup Launcher.Treeview -rowheight]}
        default {set line [font metrics [$target cget -font] -linespace]}
    }
    set rows [choiceFlickRows $bar $dy [expr {max(1,$line)}]]
    if {$rows} {launcherRequest $bar wheel $rows}
}

proc launcherStopRepeat {bar} {
    if {[info exists ::launcherRepeat($bar)]} {
        after cancel $::launcherRepeat($bar)
        unset ::launcherRepeat($bar)
    }
}
proc launcherRemoveBar {bar} {
    launcherStopRepeat $bar
    unset -nocomplain ::choiceGesture($bar) ::launcherOwner($bar)
    set ::launcherEvents [lsearch -all -inline -not -index 0 -exact $::launcherEvents $bar]
}

# Include bars already visible when a window moves to another monitor.
proc launcherRefreshBars {window} {
    foreach bar [array names ::launcherOwner] {
        if {[winfo exists $bar] && [winfo toplevel $bar] eq $window && [winfo ismapped $bar]} {
            launcherRequest $bar paint
        }
    }
}

# Read the live yview just before each PM action. Queue only numeric input
# and trusted widget paths. A paint never moves the underlying selection.
proc launcherScrolled {bar first last} {launcherRequest $bar paint}
proc launcherRequest {bar action {x 0} {y 0}} {
    if {![info exists ::launcherOwner($bar)]} {return}
    if {$action eq "repeat"} {unset -nocomplain ::launcherRepeat($bar)}
    set event [list $bar $action $x $y]
    if {$action eq "paint" && $event in $::launcherEvents} {return}
    lappend ::launcherEvents $event
}
proc launcherNextScroll {} {
    while {[llength $::launcherEvents]} {
        lassign [lindex $::launcherEvents 0] bar action x y
        set ::launcherEvents [lrange $::launcherEvents 1 end]
        if {![info exists ::launcherOwner($bar)] || ![winfo ismapped $bar]} {continue}
        set target $::launcherOwner($bar)
        return [list $bar $action $x $y [winfo width $bar] [winfo height $bar] {*}[$target yview]]
    }
}
proc launcherPaintScroll {bar name delay args} {
    $bar itemconfigure all -image $name
    if {[llength $args]} {$::launcherOwner($bar) yview {*}$args}
    if {!$delay} {
        launcherStopRepeat $bar
    } elseif {![info exists ::launcherRepeat($bar)]} {
        set ::launcherRepeat($bar) [after $delay [list launcherRequest $bar repeat]]
    }
}

# A modal dialog can wake for input or for its final answer. Avoid polling
# an idle interpreter and remove the answer trace before returning to Go.
proc launcherAnswer {args} {set ::launcherEvents {}}
proc launcherWait {variable} {
    if {[set $variable] eq "" && ![llength $::launcherEvents]} {
        trace add variable $variable write launcherAnswer
        try {vwait ::launcherEvents} finally {trace remove variable $variable write launcherAnswer}
    }
    return [set $variable]
}
proc launcherCloseDialog {window} {
    closeChoices
    pmMenu::close
    unset -nocomplain ::launcherNormalGeometry($window)
    destroy $window
    workspaceReleaseArtwork
}

# Precise device scrolls move artwork or file rows directly.
proc launcherScroll {tree packed} {
    lassign [tk::PreciseScrollDeltas $packed] dx dy
    if {$dy} {$tree yview scroll [expr {$dy>0 ? -1 : 1}] units}
    if {$dx} {$tree xview scroll [expr {$dx>0 ? -1 : 1}] units}
}

proc launcherTree {parent columns} {
    ttk::treeview $parent.rows -style Launcher.Treeview -columns $columns -show {tree headings} -selectmode browse
    launcherScrollbar $parent.scroll $parent.rows
    pack $parent.scroll -side right -fill y
    pack $parent.rows -side left -fill both -expand 1
    if {!$::launcherNative} {return $parent.rows}
    if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
        bind $parent.rows <TouchpadScroll> [format {launcherScroll %s %%D; break} $parent.rows]
    }
    bind $parent.rows <MouseWheel> [format {%s yview scroll [expr {%%D>0 ? -1 : 1}] units; break} $parent.rows]
    return $parent.rows
}

# Each program has an identical icon cell and a two-line label area. The
# canvas gives proper keyboard navigation and a scrollable icon folder.
proc launcherGallery {page action} {
    frame $page.gallery -background $::launcherFace -relief sunken -borderwidth 2
    canvas $page.gallery.icons -background $::launcherDesk -borderwidth 0 -highlightthickness 0 -yscrollincrement [launcherPoints 16] -takefocus 1
    set c $page.gallery.icons
    launcherScrollbar $page.gallery.scroll $c
    pack $page.gallery.scroll -side right -fill y
    pack $c -fill both -expand 1 -side left
    set ::launcherIDs($c) {}
    set ::launcherVisible($c) {}
    set ::launcherAction($c) $action
    set ::launcherSelection($c) ""
    bind $c <Configure> [list launcherLayout $c]
    if {$::launcherNative} {
        bind $c <MouseWheel> [format {%s yview scroll [expr {%%D>0 ? -2 : 2}] units; break} $c]
        if {[llength [info commands ::tk::PreciseScrollDeltas]]} {
            bind $c <TouchpadScroll> [format {launcherScroll %s %%D; break} $c]
        }
        if {[tk windowingsystem] eq "x11"} {
            bind $c <Button-4> [list $c yview scroll -2 units]
            bind $c <Button-5> [list $c yview scroll 2 units]
        }
    }
    foreach {key delta} {Left -1 Right 1 Up up Down down Home home End end} {
        bind $c <Key-$key> [list launcherNavigate $c $delta]
    }
    bind $c <Return> [list launcherActivate $c]
    bind $c <space> [list launcherActivate $c]
    return $c
}

proc launcherAdd {c id name img detail features updated size status favorite lastStarted usage starts sizeBytes lastUnix usageSeconds download percent category tags recommended showcase} {
    lappend ::launcherIDs($c) $id
    set ::launcherInfo($c,$id) [lmap field $::launcherFields {set $field}]
    $c create rectangle 0 0 1 1 -fill $::launcherDesk -outline $::launcherDesk -tags [list cell$id entry$id]
    $c create rectangle 0 0 1 1 -fill $::launcherFace -outline #9f9f9f -tags [list iconbase$id entry$id]
    $c create image 0 0 -image $img -anchor n -tags [list icon$id entry$id]
    $c create rectangle 0 0 1 1 -fill $::launcherDesk -outline $::launcherDesk -tags [list labelbg$id entry$id]
    if {$favorite} {
        $c create text 0 0 -text "*" -font LauncherCaption -fill #ffdf52 -anchor n -tags [list favorite$id entry$id]
    }
    # Both labels wrap inside the same icon cell at every display density.
    set labelWidth [launcherPoints 140]
    set caption $::launcherStorage($id)
    if {$category ne ""} {append caption "\n" $category}
    set ink white
    if {$showcase} {
        set caption "Not verified"
        set ink $::launcherFace
    }
    $c create text 0 0 -text $caption -font LauncherSmall -fill $ink -anchor n -justify center -width $labelWidth -tags [list category$id entry$id]
    $c create text 0 0 -text $name -font LauncherBody -fill $ink -anchor n -justify center -width $labelWidth -tags [list name$id entry$id]
    if {$showcase} {return}
    $c bind entry$id <Button-1> [list launcherSelect $c $id]
    $c bind entry$id <Double-Button-1> [list launcherOpen $c $id]
}

# Only offer categories present on this page. A selection can disappear
# after removing a favorite or opening a different set of local programs.
proc launcherCategories {c} {
    set page [winfo parent [winfo parent $c]]
    set categories {}
    foreach id $::launcherIDs($c) {
        set value [lindex $::launcherInfo($c,$id) $::launcherField(category)]
        if {$value ne ""} {lappend categories $value}
    }
    set options [linsert [lsort -unique -dictionary $categories] 0 All]
    $page.filter.category.value configure -values $options
    if {![info exists ::launcherCategory($page)] || $::launcherCategory($page) ni $options} {
        set ::launcherCategory($page) All
    }
}

# Rebuild the visible ordering without losing the original, trusted row IDs.
# Search is a literal case-insensitive substring, not a Tcl pattern.
proc launcherFilter {c {preserve 0}} {
    set top [expr {$preserve ? [lindex [$c yview] 0] : 0}]
    set page [winfo parent [winfo parent $c]]
    set body $page.info.view.body
    set query [string tolower [string trim [$page.filter.search get]]]
    set sort [$page.filter.sort.value get]
    set selectedCategory [$page.filter.category.value get]
    set keys {}
    foreach id $::launcherIDs($c) {
        lassign $::launcherInfo($c,$id) {*}$::launcherFields
        if {$selectedCategory ne "" && $selectedCategory ne "All" && $selectedCategory ne $category} {continue}
        if {$query ne "" && [string first $query [string tolower "$name $detail $features $category $tags $::launcherStorage($id)"]] < 0} {continue}
        switch $sort {
            "Last update" {set key [expr {[string is digit [string index $updated 0]] ? [string range $updated 0 9] : ""}]}
            "Size" {set key $sizeBytes}
            "Recently started" {set key $lastUnix}
            "Most used" {set key $usageSeconds}
            "Launch count" {set key $starts}
            "Recommended" {set key [expr {$recommended ? 1 : 0}]}
            default {set key $name}
        }
        lappend keys [list $key $id]
    }
    switch $sort {
        "Name Z–A" {set keys [lsort -dictionary -decreasing -index 0 $keys]}
        "Last update" {set keys [lsort -dictionary -decreasing -index 0 $keys]}
        "Size" - "Recently started" - "Most used" - "Launch count" - "Recommended" {set keys [lsort -integer -decreasing -index 0 $keys]}
        default {set keys [lsort -dictionary -index 0 $keys]}
    }
    if {$page eq ".launcher.tabs.discover"} {
        set recommendedRows {}
        set classicRows {}
        foreach item $keys {
            if {[lindex $::launcherInfo($c,[lindex $item 1]) $::launcherField(showcase)]} {lappend classicRows $item} else {lappend recommendedRows $item}
        }
        set keys [concat $recommendedRows $classicRows]
    }
    set visible {}
    set enabled {}
    $c itemconfigure all -state hidden
    $c delete emptyNotice
    foreach item $keys {
        set id [lindex $item 1]
        lappend visible $id
        if {[lindex $::launcherInfo($c,$id) $::launcherField(showcase)]} {
            $c itemconfigure entry$id -state disabled
        } else {
            lappend enabled $id
            $c itemconfigure entry$id -state normal
        }
    }
    set ::launcherVisible($c) $visible
    set ::launcherEnabled($c) $enabled
    if {$::launcherSelection($c) ni $enabled} {
        if {[llength $enabled]} {
            launcherSelect $c [lindex $enabled 0] 0
        } else {
            set ::launcherSelection($c) ""
            $page.buttons.open configure -state disabled
            $page.buttons.favorite configure -state disabled
            if {$::launcherAction($c) eq "manage"} {launcherWorkspaceSelection}
            $page.info.view yview moveto 0
            $body.icon configure -image ""
            $body.title configure -text [expr {$page eq ".launcher.tabs.favorites" ? "Your favorites" : "No matching programs"}]
            foreach w {features date size status usage download} {$body.$w configure -text ""}
            grid remove $body.progress $body.download
            if {[llength $visible]} {
                $body.title configure -text "Compatibility not yet verified"
                launcherLayout $c
                $c yview moveto $top
                return
            }
            $c create text [expr {[winfo width $c]/2}] 30 -anchor n -font LauncherBody -fill white -text [expr {$page eq ".launcher.tabs.favorites" && $query eq "" ? "Select an app and choose Add to favorites." : "No matching programs."}] -tags emptyNotice
        }
    }
    launcherLayout $c
    $c yview moveto $top
}

proc launcherLayout {c} {
    if {![winfo exists $c] || ![info exists ::launcherIDs($c)]} {return}
    # Fixed square program images, equal cell dimensions and aligned labels.
    set cellW [launcherPoints 155]
    set cellH [launcherPoints 112]
    set edge [launcherPoints 3]
    set gap [launcherPoints 4]
    set inset [launcherPoints 5]
    set padding [launcherPoints 8]
    set tile [launcherPoints 25]
    set nameY [launcherPoints 58]
    set categoryY [launcherPoints 89]
    set headingH [launcherPoints 30]

    # Keep the tallest wrapped name and category within every cell.
    set categoryHeight [font metrics LauncherSmall -linespace]
    foreach id $::launcherVisible($c) {
        lassign [$c bbox name$id] l t r b
        set categoryY [expr {max($categoryY,$nameY+$b-$t+$gap)}]
        lassign [$c bbox category$id] l t r b
        if {$b ne ""} {set categoryHeight [expr {max($categoryHeight,$b-$t)}]}
    }
    set cellH [expr {max($cellH,$categoryY+$categoryHeight+2*$gap)}]
    set width [winfo width $c]
    set cols [expr {max(1,$width/$cellW)}]
    set ::launcherCols($c) $cols
    set offset [expr {max(0,($width-$cols*$cellW)/2)}]
    set i 0
    set baseY $padding
    set group ""
    $c delete groupHeading
    set discover [expr {[winfo parent [winfo parent $c]] eq ".launcher.tabs.discover"}]
    foreach id $::launcherVisible($c) {
        if {$discover} {
            set nextGroup [expr {[lindex $::launcherInfo($c,$id) $::launcherField(showcase)] ? "OS/2 classics — compatibility not yet verified" : "Recommended — verified useful workflows"}]
            if {$nextGroup ne $group} {
                if {$i>0} {incr baseY [expr {(($i+$cols-1)/$cols)*$cellH}]}
                set group $nextGroup
                $c create text [expr {$offset+$padding}] [expr {$baseY+$gap}] -text $group -font LauncherCaption -fill white -anchor nw -tags groupHeading
                incr baseY $headingH
                set i 0
            }
        }
        set x [expr {$offset+($i%$cols)*$cellW}]
        set y [expr {$baseY+($i/$cols)*$cellH}]
        set center [expr {$x+$cellW/2}]
        $c coords cell$id [expr {$x+$edge}] $y [expr {$x+$cellW-$edge}] [expr {$y+$cellH-$gap}]
        $c coords iconbase$id [expr {$center-$tile}] [expr {$y+$inset}] [expr {$center+$tile}] [expr {$y+$inset+2*$tile}]
        $c coords icon$id $center [expr {$y+[launcherPoints 6]}]
        $c coords name$id $center [expr {$y+$nameY}]
        lassign [$c bbox name$id] l t r b
        $c coords labelbg$id [expr {$l-$edge}] [expr {$t-1}] [expr {$r+$edge}] [expr {$b+1}]
        $c coords favorite$id [expr {$center+$tile+$gap}] [expr {$y+$inset}]
        $c coords category$id $center [expr {$y+$categoryY}]
        incr i
    }
    if {![llength $::launcherVisible($c)]} {$c coords emptyNotice [expr {$width/2}] $headingH}
    set height [expr {$baseY+$padding+(($i+$cols-1)/$cols)*$cellH}]
    $c configure -scrollregion [list 0 0 $width [expr {max($height,[winfo height $c])}]]
}

proc launcherNavigate {c delta} {
    set ids $::launcherEnabled($c)
    if {![llength $ids]} {return}
    set i [lsearch -exact $ids $::launcherSelection($c)]
    switch $delta {
        up {set delta [expr {-$::launcherCols($c)}]}
        down {set delta $::launcherCols($c)}
        home {set i 0; set delta 0}
        end {set i [expr {[llength $ids]-1}]; set delta 0}
    }
    set i [expr {max(0,min([llength $ids]-1,$i+$delta))}]
    set id [lindex $ids $i]
    launcherSelect $c $id
    lassign [$c bbox cell$id] left top right bottom
    if {$top < [$c canvasy 0] || $bottom > [$c canvasy [winfo height $c]]} {
        lassign [$c cget -scrollregion] a b w h
        if {$h>0} {$c yview moveto [expr {double($top)/$h}]}
    }
}

# Join only present metadata, both on selection and on live status updates.
proc launcherStatusText {category tags status} {
    set headings {}
    foreach field [list $category $tags] {
        if {$field ne ""} {lappend headings $field}
    }
    if {![llength $headings]} {return $status}
    set text [join $headings "  |  "]
    if {$status ne ""} {append text "\n" $status}
    return $text
}

# Filtering and restoring a selection must leave focus on the active widget.
proc launcherSelect {c id {takeFocus 1}} {
    if {$id ni $::launcherEnabled($c)} {return}
    set old $::launcherSelection($c)
    if {$old ne ""} {$c itemconfigure cell$old -outline $::launcherDesk; $c itemconfigure labelbg$old -fill $::launcherDesk -outline $::launcherDesk}
    set ::launcherSelection($c) $id
    $c itemconfigure cell$id -outline white -dash {2 2}
    $c itemconfigure labelbg$id -fill $::launcherBlue -outline $::launcherBlue
    if {$takeFocus} {focus $c}
    lassign $::launcherInfo($c,$id) {*}$::launcherFields
    set page [winfo parent [winfo parent $c]]
    set body $page.info.view.body
    if {$old ne $id} {$page.info.view yview moveto 0}
    $body.icon configure -image $img
    $body.title configure -text $name
    if {$features eq ""} {set features $detail}
    if {$features ne ""} {set features "Features: $features"}
    $body.features configure -text $features
    $body.date configure -text "Last update: $updated"
    $body.size configure -text "Size: $size"
    $body.status configure -text [launcherStatusText $category $tags $status]
    $body.usage configure -text "Starts: $starts   |   Last started: $lastStarted   |   Run time: $usage"
    launcherDownloadStatus $page $download $percent
    launcherSetButton $page.buttons.open [expr {$::launcherAction($c) eq "manage" ? "View / Export files…" : "Launch"}]
    $page.buttons.open configure -state normal
    launcherSetButton $page.buttons.favorite [expr {$favorite ? "Remove favorite" : "Add to favorites"}]
    $page.buttons.favorite configure -state normal
    if {$::launcherAction($c) eq "manage"} {launcherWorkspaceSelection}
}

proc launcherActivate {c} {
    set id $::launcherSelection($c)
    if {$id in $::launcherEnabled($c)} {
        if {$::launcherAction($c) eq "manage" && [.launcher.tabs.files.buttons.open instate disabled]} {return}
        set ::applicationChoice "$::launcherAction($c) $id"
    }
}
proc launcherOpen {c id} {
    if {$id ni $::launcherEnabled($c)} {return}
    launcherSelect $c $id
    launcherActivate $c
}
proc launcherShowWorkspace {c} {
    set id $::launcherSelection($c)
    if {$id ne ""} {set ::applicationChoice "show-workspace $id"}
}
proc launcherRecover {c} {
    set id $::launcherSelection($c)
    if {$id in $::launcherEnabled($c)} {set ::applicationChoice "recover $id"}
}
proc launcherPrompt {c} {
    set id $::launcherSelection($c)
    if {$id in $::launcherEnabled($c) && ![dict exists $::launcherActive $::launcherProgramKey($id)]} {
        set ::applicationChoice "workspace-prompt $id"
    }
}
proc launcherMountWorkspace {c} {
    set id $::launcherSelection($c)
    if {$id ne ""} {set ::applicationChoice "mount-workspace $id"}
}
proc launcherFavorite {c} {
    set id $::launcherSelection($c)
    if {$id ne ""} {set ::applicationChoice "favorite $id"}
}
proc launcherOpenFile {} {
    set file [tk_getOpenFile -parent .launcher -filetypes {{{OS/2 programs and archives} {.exe .zip .hlp .inf}} {{All files} *}}]
    if {$file ne ""} {set ::applicationChoice "file $file"}
}

# Retain the full gallery row and the action buttons at small window sizes.
# Only the extra lines of the details or settings form need to scroll.
proc launcherSection {panel} {
    frame $panel -background $::launcherFace -relief groove -borderwidth 2
    canvas $panel.view -background $::launcherFace -highlightthickness 0 -borderwidth 0 \
        -yscrollincrement [launcherPoints 12] -width 1 -height 1 -takefocus 0
    set body $panel.view.body
    frame $body -background $::launcherFace -padx 10 -pady 8
    $panel.view create window 0 0 -anchor nw -window $body -tags contents
    launcherScrollbar $panel.scroll $panel.view
    pack $panel.view -fill both -expand 1 -side left
    bind $panel.view <Configure> [list launcherSectionSize $panel]
    bind $body <Configure> [list launcherSectionSize $panel]
    return $body
}

# Form controls retain their own key bindings and scroll into view on Tab.
proc launcherSectionFocus {canvas widget} {
    lassign [$canvas bbox contents] left top right bottom
    if {$bottom <= 0} {return}
    set y [winfo y $widget]
    set h [winfo height $canvas]
    set end [expr {$y+[winfo height $widget]}]
    if {$y < [$canvas canvasy 0]} {
        $canvas yview moveto [expr {double($y)/$bottom}]
    } elseif {$end > [$canvas canvasy $h]} {
        $canvas yview moveto [expr {double($end-$h+[$canvas cget -yscrollincrement])/$bottom}]
    }
}

proc launcherSectionBindings {panel} {
    set body $panel.view.body
    foreach widget [linsert [winfo children $body] 0 $body] {
        foreach event {<MouseWheel> <Button-4> <Button-5> <TouchpadScroll>} {
            if {$event eq "<TouchpadScroll>" && ![llength [info commands ::tk::PreciseScrollDeltas]]} {continue}
            if {[set code [bind $panel.view $event]] ne ""} {bind $widget $event $code}
        }
        if {[winfo exists $widget.value]} {
            bind $widget.value <FocusIn> +[list launcherSectionFocus $panel.view $widget]
        } else {
            bind $widget <FocusIn> [list launcherSectionFocus $panel.view $widget]
        }
    }
}

proc launcherSectionSize {panel} {
    set view $panel.view
    set body $view.body
    set width [winfo width $view]
    if {$width <= 1} {return}
    set height [winfo reqheight $body]
    if {[winfo exists $body.features]} {
        set page [winfo parent $panel]
        # Account for the packed header, filters, actions and gallery borders.
        set reserve [expr {[launcherPoints 150]+[winfo reqheight $page.hint]+[winfo reqheight $page.filter]+[winfo reqheight $page.buttons]+48}]
        set limit [expr {max([launcherPoints 48],[winfo height $page]-$reserve)}]
        $view configure -height [expr {min($height,$limit)}]
        set wrap [expr {max(1,$width-[winfo reqwidth $body.icon]-32)}]
        foreach column {features title usage status} {$body.$column configure -wraplength $wrap}
    } else {
        set wrap [expr {max(1,$width-[winfo reqwidth $body.storageLabel]-56)}]
        foreach column {storage cache} {$body.$column configure -wraplength $wrap}
    }
    $view itemconfigure contents -width $width
    $view configure -scrollregion [list 0 0 $width $height]
    if {$height > [winfo height $view]} {
        pack $panel.scroll -side right -fill y -before $view
    } else {
        pack forget $panel.scroll
        $view yview moveto 0
    }
}

# Use the ordinary gallery so launching, favorites and sorting all work
# the same way. Old search terms must not hide newly installed programs.
proc launcherShowInstalled {} {
    set page .launcher.tabs.apps
    set ::launcherQuery($page) ""
    set ::launcherCategory($page) $::launcherInstalledCategory
    launcherSelectPage $page
    launcherFilter $page.gallery.icons
    focus $page.gallery.icons
}

# The shared drive belongs to the Workplace. Keep its actions above the
# private workspace filter so it never appears to act on a selected program.
proc launcherDriveHeader {header hint} {
    ttk::frame $header -style Launcher.TFrame
    ttk::button $header.system -style Launcher.TButton -text "Shared C:…" -command {set ::applicationChoice system}
    ttk::button $header.installed -style Launcher.TButton -text "Installed programs" -command launcherShowInstalled -state disabled
    ttk::button $header.prompt -style Launcher.TButton -text "Command prompt…" -command {set ::applicationChoice system-prompt}
    label $header.summary -background $::launcherFace -foreground black -font LauncherBody -anchor w -justify left \
        -text "No programs installed. Open Shared C: to run an installer or register an EXE."
    bind $header.summary <Configure> {%W configure -wraplength %w}
    grid $header.system -row 0 -column 0 -sticky w -padx [list 0 $::launcherActionGap]
    grid $header.installed -row 0 -column 1 -sticky w -padx [list 0 $::launcherActionGap]
    grid $header.prompt -row 0 -column 2 -sticky w -padx [list 0 $::launcherActionGap]
    grid $header.summary -row 0 -column 3 -sticky ew
    grid columnconfigure $header 3 -weight 1

    label $header.private -background $::launcherFace -foreground black -font LauncherHeading -anchor w -text "Private workspaces"
    label $header.hint -background $::launcherFace -foreground black -font LauncherSmall -anchor w -justify left -text $hint
    bind $header.hint <Configure> {%W configure -wraplength %w}
    grid $header.private -row 1 -column 0 -columnspan 4 -sticky ew -pady [list $::launcherActionGap 0]
    grid $header.hint -row 2 -column 0 -columnspan 4 -sticky ew
}

proc launcherPage {page title hint action} {
    ttk::frame $page -style Launcher.TFrame -padding 8
    if {$action eq "manage"} {
        launcherDriveHeader $page.hint $hint
    } else {
        label $page.hint -background $::launcherFace -foreground black -font LauncherSmall -text $hint -anchor w -justify left -wraplength [launcherPoints 760]
    }
    pack $page.hint -fill x -pady {1 5}
    ttk::frame $page.filter -style Launcher.TFrame
    label $page.filter.searchLabel -text "Search:" -background $::launcherFace -font LauncherBody
    ttk::entry $page.filter.search -font LauncherBody -textvariable ::launcherQuery($page)
    label $page.filter.sortLabel -text "Sort:" -background $::launcherFace -font LauncherBody
    launcherCombo $page.filter.category category -width 13 -textvariable ::launcherCategory($page)
    launcherCombo $page.filter.sort sort -width 16 -values {Recommended {Name A–Z} {Name Z–A} {Last update} Size {Recently started} {Most used} {Launch count}} -textvariable ::launcherSort($page)
    if {![info exists ::launcherQuery($page)]} {set ::launcherQuery($page) ""}
    if {![info exists ::launcherSort($page)] || $::launcherSort($page) eq ""} {set ::launcherSort($page) [expr {$page eq ".launcher.tabs.discover" ? "Recommended" : "Name A–Z"}]}
    # Let Search take the remaining width, keeping the controls to its right intact.
    set gap [list $::launcherActionGap 0]
    grid $page.filter.searchLabel -row 0 -column 0
    grid $page.filter.search -row 0 -column 1 -padx $gap -sticky ew
    grid columnconfigure $page.filter 1 -weight 1
    grid $page.filter.category -row 0 -column 2 -padx $gap
    grid $page.filter.sortLabel -row 0 -column 3 -padx $gap
    grid $page.filter.sort -row 0 -column 4 -padx $gap
    if {$action ne "manage"} {
        ttk::button $page.filter.file -style Launcher.TButton -text "Open program…" -command launcherOpenFile
        grid $page.filter.file -row 0 -column 5 -padx $gap
    }
    pack $page.filter -fill x -pady {0 6}
    ttk::frame $page.buttons -style Launcher.TFrame
    pack $page.buttons -side bottom -fill x -pady {6 0}
    set c [launcherGallery $page $action]
    bind $page.filter.search <KeyRelease> [list launcherFilter $c]
    bind $page.filter.sort.value <<ComboboxSelected>> [list launcherFilter $c]
    bind $page.filter.category.value <<ComboboxSelected>> [list launcherFilter $c]
    set body [launcherSection $page.info]
    label $body.icon -background $::launcherFace
    label $body.title -background $::launcherFace -foreground black -font LauncherHeading -anchor w
    label $body.features -background $::launcherFace -foreground black -font LauncherBody -wraplength [launcherPoints 650] -justify left -anchor w
    label $body.date -background $::launcherFace -foreground black -font LauncherSmall -anchor w
    label $body.size -background $::launcherFace -foreground black -font LauncherSmall -anchor w
    label $body.status -background $::launcherFace -foreground black -font LauncherSmall -justify left -anchor w
    label $body.usage -background $::launcherFace -foreground black -font LauncherSmall -anchor w
    label $body.download -background $::launcherFace -foreground black -font LauncherSmall -anchor w
    canvas $body.progress -width [launcherPoints $::launcherProgressWidth] -height [launcherPoints $::launcherProgressHeight] -highlightthickness 0 -borderwidth 1 -relief sunken -background white
    $body.progress create rectangle 0 0 0 [launcherPoints $::launcherProgressHeight] -fill $::launcherBlue -outline "" -tags fill
    grid $body.icon -row 0 -column 0 -rowspan 3 -padx {0 12} -sticky n
    grid $body.title -row 0 -column 1 -columnspan 2 -sticky w
    grid $body.features -row 1 -column 1 -columnspan 2 -sticky ew -pady {3 6}
    grid $body.date -row 2 -column 1 -sticky w -padx {0 16}
    grid $body.size -row 2 -column 2 -sticky w
    grid $body.status -row 3 -column 1 -columnspan 2 -sticky w -pady {2 0}
    grid $body.usage -row 4 -column 1 -columnspan 2 -sticky w -pady {2 0}
    grid $body.download -row 5 -column 1 -sticky w -pady {2 0}
    grid $body.progress -row 5 -column 2 -sticky w
    grid remove $body.progress
    grid columnconfigure $body 1 -weight 1
    grid columnconfigure $body 2 -weight 1
    launcherSectionBindings $page.info
    bind $page <Configure> [list launcherSectionSize $page.info]
    pack $page.info -side bottom -fill x -pady {8 0}
    pack $page.gallery -fill both -expand 1
    ttk::button $page.buttons.open -style Launcher.TButton -text [expr {$action eq "manage" ? "View / Export files…" : "Launch"}] -command [list launcherActivate $c] -state disabled
    pack $page.buttons.open -side right
    ttk::button $page.buttons.favorite -style Launcher.TButton -text "Add to favorites" -command [list launcherFavorite $c] -state disabled
    pack $page.buttons.favorite -side right -padx [list 0 $::launcherActionGap]
    if {$action eq "manage"} {
        ttk::button $page.buttons.finder -style Launcher.TButton -text $::launcherFolderLabel -command [list launcherShowWorkspace $c]
        ttk::button $page.buttons.mount -style Launcher.TButton -text "Mount folder…" -command [list launcherMountWorkspace $c]
        ttk::button $page.buttons.prompt -style Launcher.TButton -text "Command prompt…" -command [list launcherPrompt $c] -state disabled
        pack forget $page.buttons.favorite
        ttk::button $page.buttons.reset -style Launcher.TButton -text "Reset / Restore…" -command [list launcherRecover $c]
        pack $page.buttons.finder $page.buttons.mount -side left -padx [list 0 $::launcherActionGap]
        pack $page.buttons.prompt $page.buttons.reset -side right -padx [list 0 $::launcherActionGap]
    }
    return $c
}

# Display labels can change without changing the stored theme key.
proc launcherSavePreferences {form} {
    set index [$form.theme.value current]
    if {$index eq "" || $index < 0} {return}
    set theme [lindex [dict keys [themeChoices "Host window"]] $index]
    set language [expr {[$form.lang.value get] eq "Deutsch" ? "de" : "en"}]
    set ::applicationChoice "settings $theme $language"
}

# The row identity is a per-launch token. A process number is never a command.
proc launcherRunningPage {page} {
    set ::launcherActive {}
    set ::launcherSessionIDs {}
    set ::launcherEnding {}
    ttk::frame $page -style Launcher.TFrame -padding [launcherPoints $::launcherPageInset]
    label $page.summary -background $::launcherFace -font LauncherHeading -anchor w -text "No running programs"
    pack $page.summary -fill x -pady [list 0 $::launcherSummaryGap]
    ttk::frame $page.buttons -style Launcher.TFrame
    ttk::button $page.buttons.end -style Launcher.TButton -text "End session…" -state disabled -command launcherEndSession
    pack $page.buttons.end -side right
    pack $page.buttons -side bottom -fill x -pady [list $::launcherSummaryGap 0]
    label $page.detail -background $::launcherFace -font LauncherBody -anchor w -justify left
    bind $page.detail <Configure> {%W configure -wraplength %w}
    pack $page.detail -side bottom -fill x -pady [list $::launcherSummaryGap 0]
    ttk::frame $page.table -style Launcher.TFrame
    set tree [launcherTree $page.table {drive started elapsed memory pid}]
    # Widths are unscaled PM pels. Only Program stretches so the fixed
    # columns still fit beside the scrollbar at the minimum notebook width.
    foreach {column title width anchor} {
        #0 Program 162 w
        drive Workspace 128 w
        started Started 143 w
        elapsed Elapsed 86 e
        memory Memory 97 e
        pid {Host PID} 77 e
    } {
        $tree heading $column -text $title -anchor $anchor
        $tree column $column -anchor $anchor -width [launcherPoints $width] -stretch [expr {$column eq "#0"}]
    }
    bind $tree <<TreeviewSelect>> launcherRunningSelection
    pack $page.table -expand 1 -fill both
}

# Update in place to retain scrolling, focus and the exact selection.
proc launcherSessions {failure args} {
    set page .launcher.tabs.running
    set tree $page.table.rows
    set active {}
    set ending {}
    set seen {}
    set count 0
    set shared 0
    set summary $::launcherDriveSummary
    foreach {id key name scope start elapsed memory pid stopping} $args {
        lappend seen $id
        if {$scope ne "Desktop host"} {incr count}
        if {$key ne ""} {dict incr active $key}
        if {$scope in {"Shared C:" "Live C:" "Desktop host"}} {
            set shared 1
            if {$scope eq "Shared C:"} {
                set summary "Shared C: is in use by $name. See Running for details."
            } else {
                set summary "The live desktop is using Shared C:. See Running for details."
            }
        }
        if {$stopping} {
            lappend ending $id
            set elapsed "Ending…"
        }
        if {![$tree exists $id]} {$tree insert {} end -id $id}
        $tree item $id -text $name -values [list $scope $start $elapsed $memory $pid]
    }
    foreach id $::launcherSessionIDs {
        if {$id ni $seen} {$tree delete $id}
    }
    set ::launcherSessionIDs $seen
    set ::launcherActive $active
    set ::launcherEnding $ending
    .launcher.tabs.files.hint.summary configure -text $summary
    set summary [expr {$count == 1 ? "1 running program" : "$count running programs"}]
    if {!$count} {set summary "No running programs"}
    if {$failure ne ""} {set summary "Running programs unavailable"}
    $page.summary configure -text $summary
    .launcher.status configure -text "$::launcherSummary    |    $summary"
    .launcher.tabs.files.hint.system configure -state [expr {$shared ? "disabled" : "normal"}]
    .launcher.tabs.files.hint.prompt configure -state [expr {$shared ? "disabled" : "normal"}]
    launcherRunningSelection
    if {$failure ne ""} {$page.detail configure -text $failure}
    launcherWorkspaceSelection
}

proc launcherRunningSelection {} {
    set page .launcher.tabs.running
    set tree $page.table.rows
    set id [lindex [$tree selection] 0]
    set enabled [expr {$id in $::launcherSessionIDs && $id ni $::launcherEnding}]
    $page.buttons.end configure -state [expr {$enabled ? "normal" : "disabled"}]
    launcherSessionCommand
    set text "Select a program to see how its files are saved."
    if {$id in $::launcherSessionIDs} {
        switch -- [$tree set $id drive] {
            "Shared C:" {set text "Installed programs use the same saved files and settings, one at a time."}
            "Live C:" {set text "Live programs share files, settings, text and the task list. Shared C: is saved when the last program closes."}
            "Desktop host" {set text "This controls the whole live desktop. Ending it stops all its programs and discards changes to Shared C:."}
            "Private C:" {set text "Files and settings belong to this program. Manage them in Files & Drives after closing it."}
            default {set text "Temporary files are discarded when this session ends."}
        }
        append text " Close normally to save changes. Use End session only if the program stops responding."
    }
    $page.detail configure -text $text
}

# The application menu targets only a visible Running selection.
proc launcherSessionCommand {} {
    if {![winfo exists .launcher.menubar.apple]} {return}
    set page .launcher.tabs.running
    set enabled [expr {[lindex $::launcherPages $::launcherPageIndex] eq $page && ![$page.buttons.end instate disabled]}]
    .launcher.menubar.apple entryconfigure "End session…" -state [expr {$enabled ? "normal" : "disabled"}]
}

proc launcherEndSession {} {
    if {[lindex $::launcherPages $::launcherPageIndex] ne ".launcher.tabs.running"} {return}
    set tree .launcher.tabs.running.table.rows
    set id [lindex [$tree selection] 0]
    if {$id ni $::launcherSessionIDs || $id in $::launcherEnding} {return}
    set name [$tree item $id -text]
    set question "End the session for $name?"
    set detail "All its windows will close immediately. Unsaved changes may be lost."
    set scope [lindex [$tree item $id -values] 0]
    if {$scope eq "Desktop host"} {
        set question "End every program on the live desktop?"
        set detail "All shared windows will close. Shared C: will keep its last saved contents."
    } elseif {$scope eq "Live C:"} {
        set detail "Other programs keep running. Changes to Shared C: from all programs will be discarded at the end."
    }
    if {[tk_messageBox -parent .launcher -title "End session" -type yesno -icon warning -default no -message $question -detail $detail] eq "yes"} {
        set ::applicationChoice "end-session $id"
    }
}

# Files & Drives must never offer to edit a workspace that is already open.
proc launcherWorkspaceSelection {} {
    set page .launcher.tabs.files
    set c $page.gallery.icons
    set id $::launcherSelection($c)
    set running [expr {$id ne "" && [dict exists $::launcherActive $::launcherProgramKey($id)]}]
    set canEdit [expr {$id ne "" && !$running}]
    foreach button {open mount reset prompt} {
        if {[winfo exists $page.buttons.$button]} {
            $page.buttons.$button configure -state [expr {$canEdit ? "normal" : "disabled"}]
        }
    }
    $page.buttons.finder configure -state [expr {$id ne "" ? "normal" : "disabled"}]
    set hint "Each program below has its own C: drive. Close it before managing files or mounting folders."
    if {$running} {
        if {[tk windowingsystem] eq "aqua"} {
            set hint "In use. Choose Command prompt… in the running application’s menu next to the Apple logo."
        } else {
            set hint "In use. Choose Command prompt… in the running program’s system menu."
        }
    }
    $page.hint.hint configure -text $hint
}

# Update gallery contents in the mapped notebook. An installer may reorder
# or delete shortcuts, so retain selections by program key, never row number.
proc launcherPopulate {args} {
    set t .launcher.tabs
    foreach page {discover apps favorites demos files} {
        set c $t.$page.gallery.icons
        set $page $c
        set id $::launcherSelection($c)
        if {[info exists ::launcherProgramKey($id)]} {
            set selected($c) $::launcherProgramKey($id)
        }
        if {[llength $::launcherIDs($c)]} {
            set top($c) [lindex [$c yview] 0]
            $c delete all
        }
        set ::launcherIDs($c) {}
        set ::launcherSelection($c) ""
    }
    array unset ::launcherInfo
    array unset ::launcherStorage
    array unset ::launcherProgramKey
    set n 0
    set ::launcherInstalledCategory "Installed"
    set hasLive 0
    foreach {key name detail demo persistent shared live icon features updated size status favorite lastStarted usage starts sizeBytes lastUnix usageSeconds download percent category tags recommended showcase} $args {
        set ::launcherProgramKey($n) $key
        # Derive the scope from the launch route, never from a catalog label.
        if {$shared} {
            set ::launcherStorage($n) [expr {$live ? "Live C:" : "Shared C:"}]
            if {$live} {set hasLive 1}
            set category $::launcherInstalledCategory
        } else {
            set ::launcherStorage($n) [expr {$persistent ? "Private C:" : "Temporary C:"}]
            if {$category eq $::launcherInstalledCategory} {append category " (catalog)"}
        }
        set img $icon
        set c [expr {$demo ? $demos : $apps}]
        if {!$showcase} {launcherAdd $c $n $name $img $detail $features $updated $size $status $favorite $lastStarted $usage $starts $sizeBytes $lastUnix $usageSeconds $download $percent $category $tags $recommended $showcase}
        if {$showcase || $recommended} {launcherAdd $discover $n $name $img $detail $features $updated $size $status $favorite $lastStarted $usage $starts $sizeBytes $lastUnix $usageSeconds $download $percent $category $tags $recommended $showcase}
        if {$persistent} {launcherAdd $files $n $name $img $detail $features $updated $size $status $favorite $lastStarted $usage $starts $sizeBytes $lastUnix $usageSeconds $download $percent $category $tags $recommended $showcase}
        if {$favorite} {launcherAdd $favorites $n $name $img $detail $features $updated $size $status $favorite $lastStarted $usage $starts $sizeBytes $lastUnix $usageSeconds $download $percent $category $tags $recommended $showcase}
        incr n
    }
    foreach c [list $discover $apps $favorites $demos $files] {
        launcherCategories $c
        launcherFilter $c 1
        if {[info exists selected($c)]} {
            foreach id $::launcherEnabled($c) {
                if {$::launcherProgramKey($id) eq $selected($c)} {
                    launcherSelect $c $id 0
                    break
                }
            }
        } elseif {[info exists ::launcherPrevious($c)] && $::launcherPrevious($c) in $::launcherVisible($c)} {
            launcherSelect $c $::launcherPrevious($c) 0
        }
        if {[info exists top($c)]} {$c yview moveto $top($c)}
    }

    $t.files.hint.installed configure -state disabled
    $t.files.hint.summary configure -text $::launcherEmptySummary
    if {$::launcherInstalledCategory in [$t.apps.filter.category.value cget -values]} {
        $t.files.hint.installed configure -state normal
        if {$hasLive} {
            $t.files.hint.summary configure -text "Start programs marked Live C: together. Close all of them to save."
        } else {
            $t.files.hint.summary configure -text "Installed programs share files and settings. Run one at a time."
        }
    }

    set ::launcherDriveSummary [$t.files.hint.summary cget -text]
    if {![info exists ::launcherHasLive] || $::launcherHasLive != $hasLive} {
        set ::launcherHasLive $hasLive
        launcherHelpText $t $hasLive
    }
    set ::launcherSummary "Native PM runtime    |    [llength $::launcherIDs($apps)] programs    |    [llength $::launcherIDs($demos)] tests"
}

# Refresh the live desktop instructions only when that mode changes.
proc launcherHelpText {t hasLive} {
    $t.help.body configure -state normal
    $t.help.body delete 1.0 end
    foreach {heading paragraph} {
        {How PM Anywhere works} {PM Anywhere runs original OS/2 Presentation Manager programs without booting OS/2. The x86 CPU runs in an emulator; PM Anywhere implements OS/2 services and displays each program in a native host window.}
        Programs {Double-click a program to launch it. Use Open program in the search row to choose an executable or archive. Each ordinary saved program has its own C: drive.}
        {Shared C:} {In Files & Drives, choose Shared C: to install or register programs. Close the installer, then choose Installed programs. Installed shortcuts share writable files, settings and libraries. Programs marked Shared C: need the drive to themselves. Private shortcuts keep their own drives. Only run programs you trust here. They can run OS/2 commands and change files on this drive.}
        Tests {Select a diagnostic program to read its purpose. Transient tests start fresh.}
        {Command prompt} {In Files & Drives, use the button beside Shared C: for installed programs or select a private workspace and use its own Command prompt button. While a program is running, use its application menu on macOS or its window menu on other systems. Type DIR to browse, a program name to start it, or EXIT to close the prompt.}
        Running {See which programs are open, where their files live and how long they have been running. Memory shows current host RAM including the runtime. Live C: programs share the amount shown on the Desktop host row. Close a program normally to save changes. If it stops responding, select its row and choose End session. All windows in that session close and unsaved changes can be lost.}
        {Favorites & usage} {Use Search and Sort to browse the local catalog. Favorite any program to keep it in Favorites. Starts, last started time and completed guest process runtime are recorded only on this computer. No keyboard or mouse activity or telemetry is collected. Forced exits may not record their elapsed time.}
        {Files & Drives} {Import and export saved virtual files while the guest is closed. Drives D: through Z: may be mapped to explicitly chosen host folders. Read-only is the default; read-write mappings synchronize on normal exit or on request from the Drives menu. Conflicts retain pending guest changes.}
        {Extended attributes} {OS/2 extended attributes are stored privately with guest files, not converted into host metadata. Mounted-volume metadata is currently application-specific.}
        Settings {Choose the OS/2 theme and interface language. Settings and saved workspaces survive restart. Compatibility is developing; not every OS/2 API or program is supported.}
    } {
        $t.help.body insert end "$heading\n" heading "$paragraph\n\n" paragraph
        if {$hasLive && $heading eq "Shared C:"} {
            $t.help.body insert end "Live C:\n" heading "Start two Live C: programs from this Workplace to share windows, the task list and clipboard text. Close all of them normally to save the drive. Ending one session discards this group's changes when the last program closes. The Desktop host row stops the entire group.\n\n" paragraph
        }
    }
    $t.help.body configure -state disabled
}

proc applicationPicker {theme lang base cache args} {
    set ::applicationChoice ""
    launcherStyle $theme
    array unset ::launcherButtonArt
    array unset ::launcherIDs
    array unset ::launcherVisible
    array unset ::launcherEnabled
    array unset ::launcherInfo
    array unset ::launcherStorage
    array unset ::launcherProgramKey
    array unset ::launcherSelection
    array unset ::launcherAction
    array unset ::launcherCols
    toplevel .launcher
    .launcher configure -background $::launcherFace -borderwidth 2 -relief raised
    wm title .launcher "PM Anywhere — Workplace"
    wm protocol .launcher WM_DELETE_WINDOW {set ::applicationChoice cancel}
    unset -nocomplain ::launcherNormalGeometry ::launcherBookBounds
    launcherChrome .launcher $theme "PM Anywhere — Workplace" {*}$::workspaceCaption
    if {[tk windowingsystem] eq "aqua"} {
        set actions [hostMenuBar .launcher.menubar]
        $actions add command -label "Running programs" -command {launcherSelectPage .launcher.tabs.running}
        $actions add command -label "End session…" -state disabled -command launcherEndSession
        .launcher configure -menu .launcher.menubar
    }
    canvas .launcher.tabs -background $::launcherFace -highlightthickness 0 -borderwidth 0 -takefocus 1
    set ::launcherClick ""
    bind .launcher.tabs <ButtonRelease-1> {set ::launcherClick [list %x %y]}
    bind .launcher.tabs <Left> {launcherBookSelect [expr {$::launcherPageIndex-1}]}
    bind .launcher.tabs <Right> {launcherBookSelect [expr {$::launcherPageIndex+1}]}
    set t .launcher.tabs
    set discover [launcherPage $t.discover "Discover" "Choose a recommended program. Untested OS/2 classics are disabled." launch]
    set apps [launcherPage $t.apps "Programs" "Private C: saves files for one program. Shared C: saves files for installed programs. Temporary C: resets on exit." launch]
    set favorites [launcherPage $t.favorites "Favorites" "Your favorite programs and tests, kept on this computer." launch]
    set demos [launcherPage $t.demos "Tests" "Select a test to see which OS/2 features it exercises." launch]
    set files [launcherPage $t.files "Files and drives" "Each program below has its own C: drive. Close it before managing files or mounting folders." manage]
    launcherRunningPage $t.running
    set ::launcherPages [list $t.discover $t.apps $t.favorites $t.demos $t.files $t.running $t.settings $t.help]
    unset -nocomplain ::launcherHasLive
    set ::launcherEmptySummary [$t.files.hint.summary cget -text]
    ttk::frame $t.settings -style Launcher.TFrame -padding 16
    label $t.settings.title -background $::launcherFace -font LauncherHeading -text "Application settings" -anchor w
    label $t.settings.subtitle -background $::launcherFace -font LauncherBody -text "Preferences for new guest windows. Saved across launches." -anchor w
    pack $t.settings.title $t.settings.subtitle -fill x -pady {0 7}
    set form [launcherSection $t.settings.form]
    label $form.themeLabel -background $::launcherFace -font LauncherBody -text "OS/2 window theme:" -anchor w
    set themes [themeChoices "Host window"]
    launcherCombo $form.theme setting -values [dict values $themes] -width 22
    $form.theme.value set [dict get $themes $theme]
    label $form.langLabel -background $::launcherFace -font LauncherBody -text "Interface language:" -anchor w
    launcherCombo $form.lang setting -values {English Deutsch} -width 22
    $form.lang.value set [expr {$lang eq "de" ? "Deutsch" : "English"}]
    label $form.storageLabel -background $::launcherFace -font LauncherBody -text "Workspace storage:" -anchor w
    label $form.storage -background white -foreground black -font LauncherSmall -relief sunken -borderwidth 2 -padx 5 -pady 5 -text $base -wraplength [launcherPoints 480] -justify left -anchor w
    grid $form.themeLabel $form.theme -sticky w -pady 7
    grid $form.langLabel $form.lang -sticky w -pady 7
    grid $form.storageLabel $form.storage -sticky nw -pady 7
    ttk::button $form.showBase -style Launcher.TButton -text $::launcherFolderLabel -command {set ::applicationChoice show-base}
    grid $form.showBase -column 1 -sticky w
    label $form.cacheLabel -background $::launcherFace -font LauncherBody -text "Archive cache:" -anchor w
    label $form.cache -background white -foreground black -font LauncherSmall -relief sunken -borderwidth 2 -padx 5 -pady 5 -text $cache -wraplength [launcherPoints 480] -justify left -anchor w
    grid $form.cacheLabel $form.cache -sticky nw -pady 7
    ttk::button $form.showCache -style Launcher.TButton -text $::launcherFolderLabel -command {set ::applicationChoice show-cache}
    grid $form.showCache -column 1 -sticky w
    grid columnconfigure $form 1 -weight 1 -pad 14
    launcherSectionBindings $t.settings.form
    ttk::button $t.settings.save -style Launcher.TButton -text "Save preferences" -command [list launcherSavePreferences $form]
    pack $t.settings.save -side bottom -anchor e -pady 8
    pack $t.settings.form -fill both -expand 1


    ttk::frame $t.help -style Launcher.TFrame -padding 12
    text $t.help.body -wrap word -height 16 -width 62 -background white -foreground black -font LauncherBody -relief sunken -borderwidth 2 -padx 14 -pady 12
    launcherScrollbar $t.help.scroll $t.help.body
    $t.help.body tag configure heading -font LauncherHeading -foreground $::launcherBlue -spacing1 8 -spacing3 5
    $t.help.body tag configure paragraph -spacing3 8
    launcherPopulate {*}$args
    pack $t.help.scroll -side right -fill y
    pack $t.help.body -fill both -expand 1

    pack $t -fill both -expand 1 -padx 5 -pady 5
    label .launcher.status -background $::launcherFace -foreground black -font LauncherSmall -relief sunken -borderwidth 1 -anchor w -padx 5 -text $::launcherSummary
    pack .launcher.status -fill x -padx 5 -pady {0 4}
    set ::launcherPageIndex 0
    if {[info exists ::launcherTab] && $::launcherTab < [llength $::launcherPages]} {set ::launcherPageIndex $::launcherTab}
    bind .launcher <Escape> {set ::applicationChoice cancel}
    launcherGeometry .launcher
    raise .launcher
    return
}

# Display a real bounded-byte transfer in the selected app's details.
proc launcherDownloadStatus {page text percent} {
    set body $page.info.view.body
    $body.download configure -text $text
    if {$text ne ""} {grid $body.download} else {grid remove $body.download}
    if {$percent>=0} {
        grid $body.progress
        set width [launcherPoints $::launcherProgressWidth]
        set full $::launcherFullPercent
        set fill [expr {$width*min($full,$percent)/$full}]
        $body.progress coords fill 0 0 $fill [launcherPoints $::launcherProgressHeight]
    } else {
        grid remove $body.progress
    }
}

# Update the selected details in place when a child starts or finishes.
proc launcherUpdate {id status lastStarted usage starts lastUnix usageSeconds download percent} {
    foreach c [array names ::launcherIDs] {
        if {$id ni $::launcherIDs($c)} {continue}
        set info $::launcherInfo($c,$id)
        lset info $::launcherField(status) $status
        lset info $::launcherField(lastStarted) $lastStarted
        lset info $::launcherField(usage) $usage
        lset info $::launcherField(starts) $starts
        lset info $::launcherField(lastUnix) $lastUnix
        lset info $::launcherField(usageSeconds) $usageSeconds
        lset info $::launcherField(download) $download
        lset info $::launcherField(percent) $percent
        set ::launcherInfo($c,$id) $info
        set page [winfo parent [winfo parent $c]]
        set body $page.info.view.body
        if {$::launcherSelection($c) eq $id} {
            set category [lindex $info $::launcherField(category)]
            set tags [lindex $info $::launcherField(tags)]
            $body.status configure -text [launcherStatusText $category $tags $status]
            $body.usage configure -text "Starts: $starts   |   Last started: $lastStarted   |   Run time: $usage"
            launcherDownloadStatus $page $download $percent
        }
        if {[$page.filter.sort.value get] in {{Recently started} {Most used} {Launch count}}} {launcherFilter $c 1}
    }
}

# Retain tab, sort, search and selected program across user-initiated actions.
proc applicationClose {} {
    if {![winfo exists .launcher]} {return}
    set t .launcher.tabs
    set ::launcherTab $::launcherPageIndex
    foreach c [array names ::launcherIDs] {set ::launcherPrevious($c) $::launcherSelection($c)}
    closeChoices
    pmMenu::close
    destroy .launcher
}

# Return an index into the original archive list. A heading, a blank
# area or a canceled choice must never activate a previously selected row.
proc archiveSelect {mode {x {}} {y {}}} {
    set tree .archive.list.rows
    if {$x eq ""} {
        set row [lindex [$tree selection] 0]
    } else {
        if {[$tree identify region $x $y] ni {tree cell}} {return}
        set row [$tree identify row $x $y]
    }
    if {$row ne ""} {set ::archiveChoice [list $mode $row]}
}

# Keep native selections separate from guest-controlled names.
proc systemImport {} {
    set paths [tk_getOpenFile -parent .system -multiple 1 -title "Copy files to the shared C: drive"]
    if {![llength $paths]} {return}
    foreach path $paths {
        if {[regexp {[\r\n]} $path]} {
            tk_messageBox -parent .system -message "Choose files without line breaks in their names."
            return
        }
    }
    set ::systemChoice "import\n[join $paths \n]"
}

proc systemSelect {action {x {}} {y {}}} {
    set tree .system.list.rows
    if {$x eq ""} {
        if {[llength [$tree selection]] != 1} {return}
        set row [lindex [$tree selection] 0]
    } else {
        if {[$tree identify region $x $y] ni {tree cell}} {return}
        set row [$tree identify row $x $y]
    }
    if {$row eq ""} {return}
    if {$action eq "register"} {
        if {[.system.name.register instate disabled]} {return}
        set detail [string trim [.system.name.title get]]
        if {$detail eq ""} {focus .system.name.title; return}
        set ::systemChoice "$action\n$row\n$detail"
    } else {
        set ::systemChoice "$action\n$row"
    }
}

# A filtered row keeps its original file index and suggested program name.
proc systemUpdateSelection {} {
    set tree .system.list.rows
    set count [llength [$tree selection]]
    set row [expr {$count == 1 ? [lindex [$tree selection] 0] : ""}]
    if {[winfo exists .system.commands.export]} {
        .system.commands.export configure -state [expr {$count ? "normal" : "disabled"}]
        .system.commands.exportZIP configure -state [expr {$count == 1 ? "normal" : "disabled"}]
        if {$count > 1} {
            .system.scope configure -text "$count files selected. Export creates one ZIP with OS/2 extended attributes."
        } else {
            .system.scope configure -text $::systemScope
        }
    }
    .system.commands.open configure -state [expr {$row eq "" ? "disabled" : "normal"}]
    if {![winfo exists .system.name]} {return}
    if {$row ne "" && $row eq $::systemSelected} {return}
    set ::systemSelected $row
    set path [expr {$row eq "" ? "" : [$tree item $row -text]}]
    set leaf [lindex [split $path "\\"] end]
    set program [string equal -nocase [file extension $leaf] ".exe"]
    .system.name.title configure -state normal
    .system.name.title delete 0 end
    if {$program} {.system.name.title insert end [file rootname $leaf]}
    set access [expr {$program ? "normal" : "disabled"}]
    .system.name.title configure -state $access
    .system.name.register configure -state $access
}

# Keep literal search, column layout and keyboard interaction consistent
# with a private workspace. The separate Open with picker only lists handlers.
proc systemFilter {} {
    set tree .system.list.rows
    workspaceMatchFiles $tree $::systemRows All [.system.filter.search get]
    if {![llength [$tree selection]]} {
        set first [lindex [$tree children {}] 0]
        if {$first ne ""} {
            $tree selection set $first
            $tree focus $first
        }
    }
    systemUpdateSelection
}

# While a transfer runs, only Close or Escape can affect the result.
proc systemDownloading {} {
    .system.catalog.hint configure -text "Downloading and verifying…"
    foreach field {catalog filter list name commands.open commands.export commands.exportZIP} {
        tk busy hold .system.$field
    }
    focus .system.commands.close
}

# Size the shared-drive controls with the same logical units and WC_BUTTON
# artwork as Files & Drives. Only the file picker offers downloads.
proc systemPicker {theme document selected action hint args} {
    set ::systemChoice ""
    set ::systemSelected ""
    set ::systemRows {}
    launcherStyle $theme
    unset -nocomplain ::launcherNormalGeometry
    toplevel .system
    wm withdraw .system
    set title [expr {$document eq "" ? "Shared C:" : "Open with"}]
    set inset [launcherPoints $::workspaceInset]
    set gap [launcherPoints $::workspaceControlGap]
    .system configure -background $::launcherFace
    wm title .system $title
    wm protocol .system WM_DELETE_WINDOW {set ::systemChoice cancel}
    launcherChrome .system $theme $title {*}$::workspaceCaption {set ::systemChoice cancel}

    ttk::frame .system.commands -style Launcher.TFrame
    workspaceButton .system.commands.open "Open" {systemSelect open}
    workspaceButton .system.commands.close "Close" {set ::systemChoice cancel}
    pack .system.commands.close -side right
    pack .system.commands.open -side right -padx [list 0 $gap]
    pack .system.commands -side bottom -fill x -padx $inset -pady $inset

    ttk::frame .system.list -style Launcher.TFrame
    if {$document eq ""} {
        if {$action ne ""} {
            ttk::frame .system.catalog -style Launcher.TFrame
            ttk::label .system.catalog.hint -text $hint -style Launcher.TLabel
            workspaceButton .system.catalog.get $action {set ::systemChoice download}
            pack .system.catalog.get -side right
            pack .system.catalog.hint -side left
            pack .system.catalog -side top -fill x -padx $inset -pady [list $gap 0]
        }
        ttk::frame .system.filter -style Launcher.TFrame
        ttk::label .system.filter.label -style Launcher.TLabel -text "Find:"
        workspaceEntry .system.filter.search
        workspaceButton .system.filter.import "Import files…" systemImport
        pack .system.filter.label -side left
        pack .system.filter.import -side right
        pack .system.filter.search -side left -fill x -expand 1 -padx $gap -ipady [launcherPoints $::workspaceSearchInset]
        pack .system.filter -side top -fill x -padx $inset -pady $gap
        set tree [workspaceTable .system.list]
        workspaceButton .system.commands.export "Export…" [list workspaceExport $tree export]
        workspaceButton .system.commands.exportZIP "ZIP + EAs…" [list workspaceExport $tree exportZIP]
        pack .system.commands.export .system.commands.exportZIP -side left -padx [list 0 $gap]
        bind .system.filter.search <KeyRelease> systemFilter
        bind .system.filter.search <Down> [list focus $tree]
        bind .system.filter.search <Return> {systemSelect open; break}

        set ::systemScope "Programs here can run OS/2 commands and change files on Shared C:"
        ttk::label .system.scope -style Launcher.TLabel -text $::systemScope
        pack .system.scope -side bottom -anchor w -padx $inset
        ttk::frame .system.name -style Launcher.TFrame
        ttk::label .system.name.label -text "Program title:" -style Launcher.TLabel
        workspaceEntry .system.name.title
        workspaceButton .system.name.register "Add to Programs" {systemSelect register}
        pack .system.name.label -side left
        pack .system.name.register -side right
        pack .system.name.title -side left -fill x -expand 1 -padx $gap -ipady [launcherPoints $::workspaceSearchInset]
        pack .system.name -side bottom -fill x -padx $inset -pady $gap
        bind .system.name.title <Return> {systemSelect register; break}
    } else {
        ttk::label .system.hint -style Launcher.TLabel -text $document -anchor w
        pack .system.hint -side top -fill x -padx $inset -pady $gap
        set tree [launcherTree .system.list {}]
        $tree heading #0 -text "Registered programs" -anchor w
    }

    set row 0
    set current 0
    foreach {path size} $args {
        if {$document eq ""} {
            workspaceAddFile $tree $row $path $size
        } else {
            $tree insert {} end -id $row -text $path
        }
        if {[string equal -nocase $selected $path]} {set current $row}
        lappend ::systemRows $row
        incr row
    }
    bind $tree <<TreeviewSelect>> systemUpdateSelection
    bind $tree <Double-1> {systemSelect open %x %y}
    bind $tree <Return> {systemSelect open; break}
    bind .system <Escape> {set ::systemChoice cancel}
    pack .system.list -fill both -expand 1 -padx $inset -pady $gap
    launcherGeometry .system
    wm deiconify .system
    if {$row} {
        $tree selection set $current
        $tree focus $current
        $tree see $current
    }
    systemUpdateSelection
    focus $tree
}

# Share caption, PM button artwork and the scrolling tree with Files & Drives.
proc archivePicker {theme name args} {
    set ::archiveChoice ""
    launcherStyle $theme
    unset -nocomplain ::launcherNormalGeometry
    toplevel .archive
    wm withdraw .archive
    set title "Open OS/2 program — $name"
    .archive configure -background $::launcherFace
    wm title .archive $title
    wm protocol .archive WM_DELETE_WINDOW {set ::archiveChoice cancel}
    launcherChrome .archive $theme $title {*}$::workspaceCaption {set ::archiveChoice cancel}

    ttk::frame .archive.commands -style Launcher.TFrame
    foreach {id caption command} {
        open "Open program" {archiveSelect open}
        folder "Open as folder" {archiveSelect folder}
        cancel "Cancel" {set ::archiveChoice cancel}
    } {
        set button .archive.commands.$id
        ttk::button $button -text $caption -style Launcher.TButton -command $command
        launcherSetButton $button $caption
        pack $button -side left -padx 4
    }
    pack .archive.commands -side bottom -anchor e -padx 8 -pady 10
    ttk::label .archive.hint -style Launcher.TLabel -justify left -text \
        "Open as folder also copies the selected program's data to its virtual drive.\nThe ZIP stays unchanged."
    pack .archive.hint -side bottom -anchor w -padx 12

    ttk::frame .archive.list -style Launcher.TFrame
    set tree [launcherTree .archive.list {}]
    $tree heading #0 -text "Program in ZIP"
    set row 0
    foreach member $args {
        $tree insert {} end -id $row -text $member
        incr row
    }
    $tree selection set 0
    $tree focus 0
    bind $tree <Double-1> {archiveSelect open %x %y}
    bind $tree <Return> {archiveSelect open; break}
    bind .archive <Escape> {set ::archiveChoice cancel}
    pack .archive.list -fill both -expand 1 -padx 12 -pady 10

    launcherGeometry .archive
    wm deiconify .archive
    focus $tree
}

# A reset archives the entire private volume. Never ask a user to edit a
# profile directory, remove a database or reconnect the original host folder.
proc recoveryPicker {theme name current interrupted args} {
    set ::recoveryChoice ""
    launcherStyle $theme
    toplevel .recovery
    wm withdraw .recovery
    set title "$name — Private workspace"
    .recovery configure -background $::launcherFace
    wm title .recovery $title
    wm protocol .recovery WM_DELETE_WINDOW {set ::recoveryChoice cancel}
    launcherChrome .recovery $theme $title {*}$::workspaceCaption {set ::recoveryChoice cancel}
    set margin [launcherPoints $::workspaceInset]
    set summary "A reset saves your files, settings and folder connections. The next launch starts fresh. Host folders stay untouched."
    if {!$current} {set summary "The next launch starts fresh. Choose a saved copy below to bring back your previous files and settings."}
    if {!$current && ![llength $args]} {set summary "There is no saved workspace yet. Launch the program to create one."}
    if {$interrupted} {set summary "An earlier reset or restore was interrupted. Choose Finish to complete it before opening this program."}
    label .recovery.summary -text $summary -background $::launcherFace -font LauncherBody -justify left -anchor w
    bind .recovery.summary <Configure> {%W configure -wraplength %w}
    pack .recovery.summary -fill x -padx $margin -pady $margin
    ttk::frame .recovery.actions -style Launcher.TFrame
    set buttons .recovery.actions
    foreach {id label command} {
        reset "Reset workspace…" {recoveryConfirm reset}
        restore "Restore…" {recoveryConfirm restore}
        finish "Finish…" {recoveryConfirm finish}
        close "Close" {set ::recoveryChoice cancel}
    } {
        ttk::button $buttons.$id -command $command -style Launcher.TButton
        launcherSetButton $buttons.$id $label
    }
    if {$interrupted} {
        pack $buttons.finish -side left
    } else {
        pack $buttons.reset $buttons.restore -side left -padx [list 0 $margin]
        if {!$current} {$buttons.reset configure -state disabled}
        $buttons.restore configure -state disabled
    }
    pack $buttons.close -side right
    pack $buttons -side bottom -fill x -padx $margin -pady $margin
    ttk::frame .recovery.list -style Launcher.TFrame
    set tree [launcherTree .recovery.list {}]
    $tree heading #0 -text "Saved copies" -anchor w
    foreach stamp $args {
        $tree insert {} end -id [llength [$tree children {}]] -text $stamp
    }
    if {!$interrupted} {
        bind $tree <<TreeviewSelect>> {
            .recovery.actions.restore configure -state [expr {[llength [%W selection]] ? "normal" : "disabled"}]
        }
    }
    pack .recovery.list -expand 1 -fill both -padx $margin
    bind .recovery <Escape> {set ::recoveryChoice cancel}
    launcherGeometry .recovery
    wm deiconify .recovery
    focus $buttons.close
}

proc recoveryConfirm {action} {
    switch -- $action {
        reset {
            set question "Reset this private workspace?"
            set note "You can restore the saved copy here later. The next launch uses the original program files."
        }
        restore {
            set tree .recovery.list.rows
            set row [lindex [$tree selection] 0]
            if {$row eq ""} {return}
            set question "Restore the copy from [$tree item $row -text]?"
            set note "Your current workspace will be saved first. This also restores the saved folder connections and access modes."
            set action "restore $row"
        }
        finish {
            set question "Finish the interrupted operation?"
            set note "This completes the move of your workspace files without writing to mounted folders."
        }
        default {return}
    }
    if {[tk_messageBox -parent .recovery -type yesno -icon warning -default no -message $question -detail $note] eq "yes"} {
        set ::recoveryChoice $action
    }
}

# The file and mount commands each open one task-specific dialog. Row IDs
# remain bound to the original snapshot, even when a filter hides a file.
proc workspacePicker {theme name legacy prepared mountFirst warnings count args} {
    set ::workspaceChoice ""
    launcherStyle $theme
    unset -nocomplain ::launcherNormalGeometry
    toplevel .workspace
    wm withdraw .workspace
    .workspace configure -background $::launcherFace
    set task [expr {$mountFirst ? "Mounted folders" : "Files"}]
    set title "$name — $task"
    wm title .workspace $title
    wm protocol .workspace WM_DELETE_WINDOW {set ::workspaceChoice cancel}
    launcherChrome .workspace $theme $title {*}$::workspaceCaption {set ::workspaceChoice cancel}
    set margin [launcherPoints $::workspaceInset]
    set gap [launcherPoints $::workspaceControlGap]
    if {$prepared} {
        label .workspace.note -background $::launcherFace -text "Private C: is created on first launch." -font LauncherBody -anchor w
        pack .workspace.note -fill x -padx $margin -pady [list $gap 0]
    }
    if {$warnings ne ""} {
        # Bound missing or unresolved mount notices, leaving room for actions.
        set notice .workspace.warning
        ttk::frame $notice -style Launcher.TFrame
        text $notice.text -height 2 -wrap word -font LauncherBody -background $::launcherFace \
            -foreground #800000 -borderwidth 0 -highlightthickness 0
        launcherScrollbar $notice.scroll $notice.text
        $notice.text insert end $warnings
        $notice.text configure -state disabled
        pack $notice.scroll -side right -fill y
        pack $notice.text -fill x -expand 1
        pack $notice -fill x -padx $margin -pady [list $gap 0]
    }
    set t .workspace.tabs
    ttk::frame $t -style Launcher.TFrame
    ttk::button .workspace.close -style Launcher.TButton -text "Close" -command {set ::workspaceChoice cancel}
    launcherSetButton .workspace.close "Close"
    set split [expr {$count * [llength $::workspaceFileFields]}]
    set mounts [lrange $args $split end]
    if {$mountFirst} {
        workspaceDrivePicker $t.drives $mounts
        set target $t.drives.buttons.letter.value
    } else {
        workspaceFilePicker $t.files [lrange $args 0 [expr {$split-1}]] $mounts $legacy $prepared
        set target $t.files.filter.search
    }
    if {!$mountFirst && $legacy} {
        pack .workspace.close -side bottom -anchor e -padx $margin -pady [list 0 $margin]
    } else {
        set actions [expr {$mountFirst ? "$t.drives.actions" : "$t.files.buttons"}]
        pack .workspace.close -in $actions -side right
        raise .workspace.close
    }
    pack $t -fill both -expand 1 -padx $margin -pady $margin
    bind .workspace <Escape> {set ::workspaceChoice cancel}
    update idletasks
    launcherGeometry .workspace [winfo reqheight .workspace]
    wm deiconify .workspace
    focus $target
}

# All actions use the same WC_BUTTON surfaces as the Workplace.
proc workspaceButton {widget caption command} {
    ttk::button $widget -style Launcher.TButton -command $command
    launcherSetButton $widget $caption
}

# Share the Workplace entry font and inset with file and program fields.
proc workspaceEntry {field} {
    entry $field -background white -foreground black -font LauncherBody -relief sunken -highlightthickness 0
}

# Use the same name, folder and right-aligned size columns on both drives.
proc workspaceTable {table} {
    set tree [launcherTree $table {name folder size}]
    $tree configure -show headings -height $::workspaceMinimumRows
    if {!$::launcherNative} {$tree configure -style Files.Launcher.Treeview}
    workspaceFileBindings $tree
    # Start inside the narrowest picker's client area, leaving the scrollbar
    # and frame outside the columns. Tk distributes spare space to the paths.
    foreach {column label width align stretch} {
        name Name 178 w 1
        folder Folder 230 w 1
        size Size 134 e 0
    } {
        $tree heading $column -text $label -anchor $align
        $tree column $column -width [launcherPoints $width] -anchor $align -stretch $stretch
    }
    return $tree
}

# Retain the full path outside the visible columns for selection and filtering.
proc workspaceAddFile {tree index path size} {
    set slash [string last "\\" $path]
    set name [string range $path [expr {$slash+1}] end]
    set folder [string range $path 0 $slash]
    $tree insert {} end -id $index -text $path -values [list $name $folder $size]
}

# Keep the original row identifiers stable across literal searches.
proc workspaceMatchFiles {tree rows drive search} {
    set query [string tolower $search]
    foreach id $rows {
        set name [$tree item $id -text]
        if {($drive eq "All" || [string match "$drive*" $name]) &&
            ($query eq "" || [string first $query [string tolower $name]] >= 0)} {
            $tree move $id {} end
        } else {
            $tree selection remove $id
            $tree detach $id
        }
    }
}

proc workspaceFilePicker {page files mounts legacy prepared} {
    set gap [launcherPoints $::workspaceControlGap]
    set filter $page.filter
    set buttons $page.buttons
    set drives {All C:}
    foreach {letter folder rw pending} $mounts {lappend drives "$letter:"}
    ttk::frame $page -style Launcher.TFrame
    ttk::frame $filter -style Launcher.TFrame
    label $filter.label -background $::launcherFace -font LauncherBody -text "Drive:"
    launcherCombo $filter.drive drive -width $::workspaceFilterWidth -values $drives
    $filter.drive.value current 0
    label $filter.searchLabel -background $::launcherFace -font LauncherBody -text "Find:"
    workspaceEntry $filter.search
    workspaceButton $filter.import "Import file…" {workspaceImport import}
    workspaceButton $filter.importZIP "Import ZIP…" {workspaceImport importZIP}
    if {$prepared} {
        $filter.import configure -state disabled
        $filter.importZIP configure -state disabled
    }
    pack $filter.label $filter.drive $filter.searchLabel -side left -padx [list 0 $gap]
    pack $filter.importZIP $filter.import -side right -padx [list $gap 0]
    pack $filter.search -side left -fill x -expand 1 -ipady [launcherPoints $::workspaceSearchInset]
    pack $filter -fill x -pady [list 0 $gap]
    ttk::frame $buttons -style Launcher.TFrame
    workspaceButton $buttons.view "View file…" workspaceViewFile
    workspaceButton $buttons.export "Export…" [list workspaceExport $page.table.rows export]
    workspaceButton $buttons.exportZIP "ZIP + EAs…" [list workspaceExport $page.table.rows exportZIP]
    pack $buttons.view $buttons.export $buttons.exportZIP -side left -padx [list 0 $gap]
    if {$legacy} {
        workspaceButton $buttons.finder $::launcherFolderLabel {
            if {[tk_messageBox -parent .workspace -type yesno -icon question -default no \
                    -message "Convert this workspace to real C: files and SQLite metadata?" \
                    -detail "A verified compressed copy of the complete original is retained."] eq "yes"} {
                set ::workspaceChoice migrate
            }
        }
        pack $buttons.finder -side right
    }
    pack $buttons -side bottom -fill x -pady [list $gap 0]
    label $page.status -background $::launcherFace -foreground black -font LauncherSmall -anchor w -relief sunken -borderwidth 1
    pack $page.status -side bottom -fill x -pady [list $gap 0]
    ttk::frame $page.table -style Launcher.TFrame
    set tree [workspaceTable $page.table]
    set ::workspaceRows {}
    set index 0
    foreach {path size} $files {
        workspaceAddFile $tree $index $path $size
        lappend ::workspaceRows $index
        incr index
    }
    bind $filter.drive.value <<ComboboxSelected>> workspaceFilterFiles
    bind $filter.search <KeyRelease> workspaceFilterFiles
    bind $filter.search <Down> [list focus $tree]
    bind $tree <<TreeviewSelect>> workspaceFileSelection
    bind $tree <Double-1> {workspaceViewFile %x %y}
    bind $tree <Return> {workspaceViewFile; break}
    pack $page.table -fill both -expand 1
    pack $page -fill both -expand 1
    workspaceFileSelection
}

proc workspaceFileSelection {} {
    set page .workspace.tabs.files
    set tree $page.table.rows
    set rows [$tree children {}]
    set selection [$tree selection]
    set selected [llength $selection]
    $page.buttons.export configure -state [expr {$selected ? "normal" : "disabled"}]
    foreach name {view exportZIP} {
        $page.buttons.$name configure -state [expr {$selected == 1 ? "normal" : "disabled"}]
    }
    set count [llength $rows]
    set summary [expr {$count == 1 ? "1 file" : "$count files"}]
    if {$selected > 1} {
        append summary "   |   $selected selected. Export creates one ZIP with OS/2 extended attributes."
    } elseif {$selected} {
        append summary "   |   [$tree item [lindex $selection 0] -text]"
    } elseif {$count} {
        append summary "   |   Select files to export, or one file to preview."
    } else {
        set summary [expr {[llength $::workspaceRows] ? "No matching files." : "No saved files."}]
    }
    $page.status configure -text " $summary"
}

proc workspaceImport {action} {
    if {$action eq "importZIP"} {
        set path [tk_getOpenFile -parent .workspace -filetypes {{{ZIP archives} {.zip .ZIP}}}]
    } else {
        set path [tk_getOpenFile -parent .workspace]
    }
    if {$path ne ""} {set ::workspaceChoice "$action $path"}
}

proc workspaceDrivePicker {page mounts} {
    set gap [launcherPoints $::workspaceControlGap]
    set buttons $page.buttons
    set actions $page.actions
    ttk::frame $page -style Launcher.TFrame
    ttk::label $page.hint -style Launcher.TLabel -text "Mount a folder for this program only. Read-write changes sync on request or on normal exit." -anchor w
    bind $page.hint <Configure> {%W configure -wraplength %w}
    pack $page.hint -fill x -pady [list 0 $gap]
    ttk::frame $buttons -style Launcher.TFrame
    label $buttons.label -font LauncherBody -background $::launcherFace -text "Drive:"
    launcherCombo $buttons.letter letter -width $::workspaceLetterWidth -values {D E F G H I J K L M N O P Q R S T U V W X Y Z}
    $buttons.letter.value current 0
    launcherCombo $buttons.access category -width $::workspaceAccessWidth -values {Read-only Read-write}
    $buttons.access.value current 0
    workspaceButton $buttons.mount "Choose folder…" workspaceChooseFolder
    pack $buttons.label $buttons.letter $buttons.access $buttons.mount -side left -padx [list 0 $gap]
    pack $buttons -fill x -pady [list 0 $gap]
    ttk::frame $actions -style Launcher.TFrame
    workspaceButton $actions.forget "Forget mapping" {
        set row [lindex [.workspace.tabs.drives.table.rows selection] 0]
        if {$row ne "" && [tk_messageBox -parent .workspace -type yesno -default no \
                -message "Forget drive $row:?" -detail "The host folder and files will stay in place."] eq "yes"} {
            set ::workspaceChoice "forget $row"
        }
    }
    workspaceButton $actions.finder $::launcherFolderLabel {
        set row [lindex [.workspace.tabs.drives.table.rows selection] 0]
        if {$row ne ""} {set ::workspaceChoice "showMount $row"}
    }
    $actions.forget configure -state disabled
    $actions.finder configure -state disabled
    pack $actions.finder $actions.forget -side left -padx [list 0 $gap]
    pack $actions -side bottom -fill x -pady [list $gap 0]
    ttk::frame $page.table -style Launcher.TFrame
    set tree [launcherTree $page.table {drive mode folder}]
    $tree configure -show headings -height $::workspaceMinimumRows
    foreach {column label width stretch} {
        drive Drive 75 0
        mode Access 190 0
        folder {Host folder} 380 1
    } {
        $tree heading $column -text $label -anchor w
        $tree column $column -width [launcherPoints $width] -stretch $stretch
    }
    foreach {letter folder rw pending} $mounts {
        set mode [expr {$rw ? "Read-write" : "Read-only"}]
        if {$pending} {append mode " (pending)"}
        $tree insert {} end -id $letter -values [list "$letter:" $mode $folder]
    }
    bind $tree <<TreeviewSelect>> {
        set state [expr {[llength [%W selection]] ? "normal" : "disabled"}]
        .workspace.tabs.drives.actions.forget configure -state $state
        .workspace.tabs.drives.actions.finder configure -state $state
    }
    pack $page.table -fill both -expand 1
    pack $page -fill both -expand 1
}

proc workspaceChooseFolder {} {
    set page .workspace.tabs.drives
    set letter [$page.buttons.letter.value get]
    set mode [expr {[$page.buttons.access.value get] eq "Read-write" ? "rw" : "ro"}]
    set folder [tk_chooseDirectory -parent .workspace -mustexist 1]
    if {$folder eq ""} {return}
    if {[$page.table.rows exists $letter] && [tk_messageBox -parent .workspace -type yesno -default no \
            -message "Replace the saved mapping for drive $letter:?"] ne "yes"} {return}
    set ::workspaceChoice "mount $letter $mode $folder"
}

# Direct file search remains independent of immutable source row numbering.
proc workspaceFilterFiles {} {
    set t .workspace.tabs.files
    set tree $t.table.rows
    set drive [$t.filter.drive.value get]
    workspaceMatchFiles $tree $::workspaceRows $drive [$t.filter.search get]
    workspaceFileSelection
}

# File selections belong to the visible rows. Filtering detaches the
# rest, so Select all cannot accidentally export files outside the search.
proc workspaceSelectAll {tree} {
    set rows [$tree children {}]
    $tree selection set $rows
    if {[$tree focus] ni $rows && [llength $rows]} {
        $tree focus [lindex $rows 0]
    }
    focus $tree
}

# Keep the current group when right-clicking any member. A secondary
# click on an unselected file makes that file the new selection.
proc workspaceFileMenu {tree x y screenX screenY} {
    set menu $tree.menu
    set row [$tree identify row $x $y]
    if {$row ne "" && $row ni [$tree selection]} {
        $tree selection set $row
        $tree focus $row
    }
    set count [llength [$tree selection]]
    $menu entryconfigure "Select all" -state [expr {[llength [$tree children {}]] ? "normal" : "disabled"}]
    $menu entryconfigure "Export…" -state [expr {$count ? "normal" : "disabled"}]
    $menu entryconfigure "ZIP + EAs…" -state [expr {$count == 1 ? "normal" : "disabled"}]
    focus $tree
    if {$::launcherNative} {
        tk_popup $menu $screenX $screenY
    } else {
        pmMenu::systemAt $screenX $screenY $tree $menu \
            [list LauncherBody $::launcherFace $::launcherBlue $::launcherScale]
    }
}

# Shift selects a range and the platform toggle modifier changes a single
# row. Both use the tree's built-in extended selection and keyboard focus.
proc workspaceFileBindings {tree} {
    $tree configure -selectmode extended
    set menu [menu $tree.menu -tearoff 0]
    $menu add command -label "Select all" -command [list workspaceSelectAll $tree]
    $menu add separator
    $menu add command -label "Export…" -command [list workspaceExport $tree export]
    $menu add command -label "ZIP + EAs…" -command [list workspaceExport $tree exportZIP]
    set popup {workspaceFileMenu %W %x %y %X %Y; break}
    bind $tree <Button-3> $popup
    bind $tree <Control-a> {workspaceSelectAll %W; break}
    if {[tk windowingsystem] eq "aqua"} {
        bind $tree <Button-2> $popup
        bind $tree <Control-Button-1> $popup
        bind $tree <Command-a> {workspaceSelectAll %W; break}
    }
}

# Keep the destination separate from the comma-delimited row identifiers.
# A multi-file selection always uses one ZIP, including the source EAs.
proc workspaceExport {tree action} {
    set rows [$tree selection]
    if {![llength $rows]} {return}
    set owner [winfo toplevel $tree]
    if {[llength $rows] > 1} {
        set action exportZIP
        set name PMAnywhere.zip
    } else {
        set name [$tree set [lindex $rows 0] name]
        if {$action eq "exportZIP"} {append name .zip}
    }
    set path [tk_getSaveFile -parent $owner -initialfile $name]
    if {$path eq ""} {return}
    set selection "$action [join $rows ,] $path"
    if {$owner eq ".system"} {
        set ::systemChoice $selection
    } else {
        set ::workspaceChoice $selection
    }
}

# A double-click must hit a data row. Return and View file use the
# current selection even when the pointer is elsewhere.
proc workspaceViewFile {{x ""} {y ""}} {
    set tree .workspace.tabs.files.table.rows
    if {$x eq ""} {
        if {[llength [$tree selection]] != 1} {return}
        set row [lindex [$tree selection] 0]
    } else {
        if {[$tree identify region $x $y] ni {tree cell}} {return}
        set row [$tree identify row $x $y]
    }
    if {$row ne ""} {set ::workspaceChoice "view $row"}
}

# Display text, decoded image or hexadecimal data inside the native host.
# This never opens or executes the selected file on the host filesystem.
proc workspaceFileViewer {theme name size mode contents artwork} {
    set ::previewChoice ""
    launcherStyle $theme
    unset -nocomplain ::launcherNormalGeometry
    toplevel .filePreview
    wm withdraw .filePreview
    .filePreview configure -background $::launcherFace
    wm title .filePreview "$name — $mode"
    wm protocol .filePreview WM_DELETE_WINDOW {set ::previewChoice 1}
    launcherChrome .filePreview $theme "$name — $mode" {*}$::workspaceCaption {set ::previewChoice 1}
    label .filePreview.title -background $::launcherFace -foreground black -font LauncherHeading -text $name -anchor w
    label .filePreview.info -background $::launcherFace -foreground black -font LauncherSmall -text "$mode   |   $size" -anchor w
    pack .filePreview.title .filePreview.info -fill x -padx 12 -pady 5
    ttk::button .filePreview.close -style Launcher.TButton -text "Close" -command {set ::previewChoice 1}
    launcherSetButton .filePreview.close "Close"
    pack .filePreview.close -side bottom -anchor e -padx 12 -pady 10
    if {$artwork ne ""} {
        set img [image create photo -data $artwork -format png]
        lappend ::launcherImages $img
        label .filePreview.image -image $img -background $::launcherFace -relief sunken -bd 2
        pack .filePreview.image -fill both -expand 1 -padx 12 -pady 8
    } else {
        frame .filePreview.body -background $::launcherFace
        set font [expr {$mode eq "Hexadecimal" ? "TkFixedFont" : "LauncherBody"}]
        text .filePreview.body.text -font $font -wrap word -background white -relief sunken -bd 2 -padx 8 -pady 8
        launcherScrollbar .filePreview.body.scroll .filePreview.body.text
        .filePreview.body.text insert end $contents
        .filePreview.body.text configure -state disabled
        pack .filePreview.body.scroll -fill y -side right
        pack .filePreview.body.text -fill both -expand 1
        pack .filePreview.body -fill both -expand 1 -padx 12 -pady 8
    }
    # A natural-size image must fit above the footer even at the minimum
    # setting. Measure it after Tk has computed the host font metrics.
    set contentHeight 0
    if {$artwork ne ""} {
        update idletasks
        set contentHeight [winfo reqheight .filePreview]
    }
    launcherGeometry .filePreview $contentHeight
    wm deiconify .filePreview
    bind .filePreview <Escape> {set ::previewChoice 1}
}
