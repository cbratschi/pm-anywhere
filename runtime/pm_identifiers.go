package pm

// wcFrame and the other WC identifiers are the low words stored in dialog
// resources and the class table. WinCreateWindow takes the full tagged value.
const (
    wcFrame      = 1  // WC_FRAME
    wcComboBox   = 2  // WC_COMBOBOX
    wcButton     = 3  // WC_BUTTON
    wcMenu       = 4  // WC_MENU
    wcStatic     = 5  // WC_STATIC
    wcEntryField = 6  // WC_ENTRYFIELD
    wcListBox    = 7  // WC_LISTBOX
    wcScrollbar  = 8  // WC_SCROLLBAR
    wcTitleBar   = 9  // WC_TITLEBAR
    wcMLE        = 10 // WC_MLE
    wcSpinButton = 32 // WC_SPINBUTTON
    wcContainer  = 37 // WC_CONTAINER
    wcSlider     = 38 // WC_SLIDER
    wcValueSet   = 39 // WC_VALUESET
    wcNotebook   = 40 // WC_NOTEBOOK
)

// systemClassPrefix distinguishes built-in class IDs from guest string pointers.
const (
    systemClassPrefix = 0xffff0000 // Tag used by WinCreateWindow.
)

// fidSysMenu and related identifiers select a child of a standard frame.
// The same numeric values can denote system commands in WM_SYSCOMMAND.
const (
    fidSysMenu    = 0x8002 // FID_SYSMENU
    fidTitleBar   = 0x8003 // FID_TITLEBAR
    fidMinMax     = 0x8004 // FID_MINMAX
    fidMenu       = 0x8005 // FID_MENU
    fidVertScroll = 0x8006 // FID_VERTSCROLL
    fidHorzScroll = 0x8007 // FID_HORZSCROLL
    fidClient     = 0x8008 // FID_CLIENT
)

// scSize and related commands identify actions in the frame system menu.
const (
    scSize         = 0x8000 // SC_SIZE
    scMove         = 0x8001 // SC_MOVE
    scMinimize     = 0x8002 // SC_MINIMIZE
    scMaximize     = 0x8003 // SC_MAXIMIZE
    scClose        = 0x8004 // SC_CLOSE
    scAppMenu      = 0x8006 // SC_APPMENU
    scSysMenu      = 0x8007 // SC_SYSMENU
    scRestore      = 0x8008 // SC_RESTORE
    scHelpKeys     = 0x8012 // SC_HELPKEYS
    scHelpIndex    = 0x8013 // SC_HELPINDEX
    scHelpExtended = 0x8014 // SC_HELPEXTENDED
)

// fcfTitleBar and related FRAMECDATA flags request standard frame controls.
const (
    fcfTitleBar   = 1                           // FCF_TITLEBAR
    fcfSysMenu    = 2                           // FCF_SYSMENU
    fcfMenu       = 4                           // FCF_MENU
    fcfSizeBorder = 8                           // FCF_SIZEBORDER
    fcfMinButton  = 0x10                        // FCF_MINBUTTON
    fcfMaxButton  = 0x20                        // FCF_MAXBUTTON
    fcfMinMax     = fcfMinButton | fcfMaxButton // FCF_MINMAX
    fcfVertScroll = 0x40                        // FCF_VERTSCROLL
    fcfHorzScroll = 0x80                        // FCF_HORZSCROLL
    fcfDlgBorder  = 0x100                       // FCF_DLGBORDER
    fcfBorder     = 0x200                       // FCF_BORDER
    fcfIcon       = 0x4000                      // FCF_ICON
    fcfAccelTable = 0x8000                      // FCF_ACCELTABLE
)

// swpSize and the other SWP flags select which parts of a position request take effect.
const (
    swpSize       = 1      // SWP_SIZE
    swpMove       = 2      // SWP_MOVE
    swpZOrder     = 4      // SWP_ZORDER
    swpShow       = 8      // SWP_SHOW
    swpHide       = 16     // SWP_HIDE
    swpNoAdjust   = 0x0040 // SWP_NOADJUST
    swpActivate   = 0x0080 // SWP_ACTIVATE
    swpDeactivate = 0x0100 // SWP_DEACTIVATE
    swpMinimize   = 0x0400 // SWP_MINIMIZE
    swpMaximize   = 0x0800 // SWP_MAXIMIZE
    swpRestore    = 0x1000 // SWP_RESTORE
)

// qwNext and the other WinQueryWindow relations identify one adjacent window.
const (
    qwNext       = 0 // QW_NEXT
    qwPrev       = 1 // QW_PREV
    qwTop        = 2 // QW_TOP
    qwBottom     = 3 // QW_BOTTOM
    qwOwner      = 4 // QW_OWNER
    qwParent     = 5 // QW_PARENT
    qwNextTop    = 6 // QW_NEXTTOP
    qwPrevTop    = 7 // QW_PREVTOP
    qwFrameOwner = 8 // QW_FRAMEOWNER
)

// svSwapButton and related PMWIN indices select desktop preferences,
// input bindings and screen metrics. Sizes are logical PM pixels.
const (
    svSwapButton          = 0  // SV_SWAPBUTTON
    svDblClkTime          = 1  // SV_DBLCLKTIME
    svCxDblClk            = 2  // SV_CXDBLCLK
    svCyDblClk            = 3  // SV_CYDBLCLK
    svCxSizeBorder        = 4  // SV_CXSIZEBORDER
    svCySizeBorder        = 5  // SV_CYSIZEBORDER
    svAlarm               = 6  // SV_ALARM
    svReservedFirst1      = 7  // SV_RESERVEDFIRST1
    svReservedLast1       = 8  // SV_RESERVEDLAST1
    svCursorRate          = 9  // SV_CURSORRATE
    svFirstScrollRate     = 10 // SV_FIRSTSCROLLRATE
    svScrollRate          = 11 // SV_SCROLLRATE
    svNumberEdLists       = 12 // SV_NUMBEREDLISTS
    svWarningFreq         = 13 // SV_WARNINGFREQ
    svNoteFreq            = 14 // SV_NOTEFREQ
    svErrorFreq           = 15 // SV_ERRORFREQ
    svWarningDuration     = 16 // SV_WARNINGDURATION
    svNoteDuration        = 17 // SV_NOTEDURATION
    svErrorDuration       = 18 // SV_ERRORDURATION
    svCxScreen            = 20 // SV_CXSCREEN
    svCyScreen            = 21 // SV_CYSCREEN
    svCxVScroll           = 22 // SV_CXVSCROLL
    svCyHScroll           = 23 // SV_CYHSCROLL
    svCyVScrollArrow      = 24 // SV_CYVSCROLLARROW
    svCxHScrollArrow      = 25 // SV_CXHSCROLLARROW
    svCxBorder            = 26 // SV_CXBORDER
    svCyBorder            = 27 // SV_CYBORDER
    svCxDlgFrame          = 28 // SV_CXDLGFRAME
    svCyDlgFrame          = 29 // SV_CYDLGFRAME
    svCyTitleBar          = 30 // SV_CYTITLEBAR
    svCyVSlider           = 31 // SV_CYVSLIDER
    svCxHSlider           = 32 // SV_CXHSLIDER
    svCxMinMaxButton      = 33 // SV_CXMINMAXBUTTON
    svCyMinMaxButton      = 34 // SV_CYMINMAXBUTTON
    svCyMenu              = 35 // SV_CYMENU
    svCxFullScreen        = 36 // SV_CXFULLSCREEN
    svCyFullScreen        = 37 // SV_CYFULLSCREEN
    svCxIcon              = 38 // SV_CXICON
    svCyIcon              = 39 // SV_CYICON
    svCxPointer           = 40 // SV_CXPOINTER
    svCyPointer           = 41 // SV_CYPOINTER
    svDebug               = 42 // SV_DEBUG
    svCMouseButtons       = 43 // SV_CMOUSEBUTTONS and SV_CPOINTERBUTTONS
    svPointerLevel        = 44 // SV_POINTERLEVEL
    svCursorLevel         = 45 // SV_CURSORLEVEL
    svTrackRectLevel      = 46 // SV_TRACKRECTLEVEL
    svCTimers             = 47 // SV_CTIMERS
    svMousePresent        = 48 // SV_MOUSEPRESENT
    svCxByteAlign         = 49 // SV_CXBYTEALIGN
    svCyByteAlign         = 50 // SV_CYBYTEALIGN
    svExtraKeyBeep        = 57 // SV_EXTRAKEYBEEP
    svSetLights           = 58 // SV_SETLIGHTS
    svInsertMode          = 59 // SV_INSERTMODE
    svMenuRollDownDelay   = 64 // SV_MENUROLLDOWNDELAY
    svMenuRollUpDelay     = 65 // SV_MENUROLLUPDELAY
    svAltMnemonic         = 66 // SV_ALTMNEMONIC
    svTaskListMouseAccess = 67 // SV_TASKLISTMOUSEACCESS
    svCxIconTextWidth     = 68 // SV_CXICONTEXTWIDTH
    svCIconTextLines      = 69 // SV_CICONTEXTLINES
    svChordTime           = 70 // SV_CHORDTIME
    svCxChord             = 71 // SV_CXCHORD
    svCyChord             = 72 // SV_CYCHORD
    svCxMotion            = 73 // SV_CXMOTIONSTART
    svCyMotion            = 74 // SV_CYMOTIONSTART
    svBeginDrag           = 75 // SV_BEGINDRAG
    svEndDrag             = 76 // SV_ENDDRAG
    svSingleSelect        = 77 // SV_SINGLESELECT
    svOpen                = 78 // SV_OPEN
    svContextMenu         = 79 // SV_CONTEXTMENU
    svContextHelp         = 80 // SV_CONTEXTHELP
    svTextEdit            = 81 // SV_TEXTEDIT
    svBeginSelect         = 82 // SV_BEGINSELECT
    svEndSelect           = 83 // SV_ENDSELECT
    svBeginDragKB         = 84 // SV_BEGINDRAGKB
    svEndDragKB           = 85 // SV_ENDDRAGKB
    svSelectKB            = 86 // SV_SELECTKB
    svOpenKB              = 87 // SV_OPENKB
    svContextMenuKB       = 88 // SV_CONTEXTMENUKB
    svContextHelpKB       = 89 // SV_CONTEXTHELPKB
    svTextEditKB          = 90 // SV_TEXTEDITKB
    svBeginSelectKB       = 91 // SV_BEGINSELECTKB
    svEndSelectKB         = 92 // SV_ENDSELECTKB
    svAnimation           = 93 // SV_ANIMATION
    svAnimationSpeed      = 94 // SV_ANIMATIONSPEED
    svMonoIcons           = 95 // SV_MONOICONS
    svKbdAltered          = 96 // SV_KBDALTERED
    svPrintScreen         = 97 // SV_PRINTSCREEN
    svCSysValues          = 98 // SV_CSYSVALUES
)

// wsVisible and related high bits apply to every PM window class.
const (
    wsVisible   = 0x80000000 // WS_VISIBLE
    wsDisabled  = 0x40000000 // WS_DISABLED
    wsMinimized = 0x01000000 // WS_MINIMIZED
    wsMaximized = 0x00800000 // WS_MAXIMIZED
    wsGroup     = 0x10000    // WS_GROUP
    wsTabStop   = 0x20000    // WS_TABSTOP
)

// fsTaskList and the other FS flags describe desktop frame behavior.
const (
    fsTaskList        = 0x0008 // FS_TASKLIST
    fsNoMoveWithOwner = 0x0020 // FS_NOMOVEWITHOWNER
    fsSysModal        = 0x0040 // FS_SYSMODAL
    fsDlgBorder       = 0x0080 // FS_DLGBORDER
    fsBorder          = 0x0100 // FS_BORDER
    fsSizeBorder      = 0x0800 // FS_SIZEBORDER
)

// msActionBar identifies the WC_MENU child serving as the frame's FID_MENU.
const msActionBar = 0x0001 // MS_ACTIONBAR

// miaChecked and miaDisabled are the current menu state, independent of the item type.
const (
    miaChecked  = 0x2000 // MIA_CHECKED
    miaDisabled = 0x4000 // MIA_DISABLED
)

// misSeparator and related flags identify special entries in a PM menu resource.
const (
    misSeparator       = 4      // MIS_SEPARATOR
    misSubmenu         = 16     // MIS_SUBMENU
    misSysCommand      = 0x0040 // MIS_SYSCOMMAND
    misHelp            = 0x0080 // MIS_HELP
    misButtonSeparator = 0x0200 // MIS_BUTTONSEPARATOR places a separate item at the right.
)

// qwlStyle is the unsigned representation of QWL_STYLE (-2) at the 32-bit guest boundary.
const (
    qwlStyle = 0xfffffffe // Window style offset passed to WinQueryWindowULong.
)

// rtPointer and related types select OS/2 resources by type and numeric ID.
const (
    rtPointer      = 1  // RT_POINTER
    rtBitmap       = 2  // RT_BITMAP
    rtMenu         = 3  // RT_MENU
    rtDialog       = 4  // RT_DIALOG
    rtString       = 5  // RT_STRING
    rtAccelTable   = 8  // RT_ACCELTABLE
    rtMessage      = 10 // RT_MESSAGE
    rtHelpTable    = 18 // RT_HELPTABLE
    rtHelpSubTable = 19 // RT_HELPSUBTABLE
)

// kcChar and kcVirtualKey identify valid halves of WM_CHAR. The modifier bits also accompany mouse input.
const (
    kcChar       = 1                   // KC_CHAR
    kcVirtualKey = 2                   // KC_VIRTUALKEY
    kcScanCode   = 4                   // KC_SCANCODE
    kcKeyUp      = 0x40                // KC_KEYUP
    kcPrevDown   = 0x80                // KC_PREVDOWN
    kcLoneKey    = 0x100               // KC_LONEKEY
    scanShift    = wordBits + byteBits // WM_CHAR high byte of mp1.
    kcShift      = 8                   // KC_SHIFT
    kcCtrl       = 16                  // KC_CTRL
    kcAlt        = 32                  // KC_ALT
    singleKey    = 1 << wordBits       // WM_CHAR repeat count in the third byte.
    noCharacter  = 0                   // A virtual key without a CP850 character.
    noVirtualKey = 0                   // A character without a virtual key.
    noModifiers  = 0                   // No Shift, Ctrl or Alt input flags.
)

// afChar and the other AF flags are ACCEL.fs values in PMWIN.H. The key
// selectors and Shift, Ctrl and Alt bits share their KC counterparts.
const (
    afChar       = kcChar       // AF_CHAR
    afVirtualKey = kcVirtualKey // AF_VIRTUALKEY
    afScanCode   = kcScanCode   // AF_SCANCODE
    afLoneKey    = 0x0040       // AF_LONEKEY
    afSysCommand = 0x0100       // AF_SYSCOMMAND
    afHelp       = 0x0200       // AF_HELP
)

// cmdSrcPushButton and related codes identify the source of WM_COMMAND and WM_HELP.
const (
    cmdSrcPushButton  = 1 // CMDSRC_PUSHBUTTON
    cmdSrcMenu        = 2 // CMDSRC_MENU
    cmdSrcAccelerator = 3 // CMDSRC_ACCELERATOR
)

// vkBackspace and related PM virtual keys are independent of PC scan codes and the active code page.
const (
    vkBackspace = 5  // VK_BACKSPACE
    vkTab       = 6  // VK_TAB
    vkBackTab   = 7  // VK_BACKTAB
    vkNewline   = 8  // VK_NEWLINE
    vkShift     = 9  // VK_SHIFT
    vkCtrl      = 10 // VK_CTRL
    vkAlt       = 11 // VK_ALT
    vkEsc       = 15 // VK_ESC
    vkSpace     = 16 // VK_SPACE
    vkPageUp    = 17 // VK_PAGEUP
    vkPageDown  = 18 // VK_PAGEDOWN
    vkEnd       = 19 // VK_END
    vkHome      = 20 // VK_HOME
    vkLeft      = 21 // VK_LEFT
    vkUp        = 22 // VK_UP
    vkRight     = 23 // VK_RIGHT
    vkDown      = 24 // VK_DOWN
    vkInsert    = 26 // VK_INSERT
    vkDelete    = 27 // VK_DELETE
    vkEnter     = 30 // VK_ENTER
    vkF1        = 32 // VK_F1
    vkF9        = 40 // VK_F9
    vkF10       = 41 // VK_F10
    vkF11       = 42 // VK_F11
    vkF12       = 43 // VK_F12
)

// hkHelp identifies the only local PM hook accepted by the runtime.
const (
    hkHelp = 5 // HK_HELP
)

// keyModifiers masks Shift, Ctrl and Alt, which occupy the same bits in KC and AF flags.
const (
    keyModifiers = kcShift | kcCtrl | kcAlt // Bits accepted from the host.
    keyPressed   = 0x8000                   // High bit set by WinGetKeyState and WinGetPhysKeyState.
)

// scanF1 and related values are set 1 make codes used by the virtual keyboard.
const (
    scanF1         = 59 // First of the ten contiguous function key scan codes.
    scanF11        = 87 // The enhanced keyboard puts F11 and F12 after the keypad.
    scanF12        = 88
    scanShiftLeft  = 42 // Left Shift.
    scanShiftRight = 54 // Right Shift.
    scanCtrl       = 29 // Control.
    scanAlt        = 56 // Alt.
)

// sbmpTreePlus and related WinGetSysBitmap indices select built-in PM graphics.
const (
    sbmpTreePlus   = 18 // SBMP_TREEPLUS
    sbmpTreeMinus  = 19 // SBMP_TREEMINUS
    sbmpComboDown  = 47 // SBMP_COMBODOWN
    sbmpCheckBoxes = 48 // SBMP_CHECKBOXES
)

// sptrArrow and related system pointer IDs select a shape without loading a guest resource.
const (
    sptrArrow    = 1  // SPTR_ARROW
    sptrText     = 2  // SPTR_TEXT
    sptrWait     = 3  // SPTR_WAIT
    sptrSize     = 4  // SPTR_SIZE
    sptrMove     = 5  // SPTR_MOVE
    sptrSizeNWSE = 6  // SPTR_SIZENWSE
    sptrSizeNESW = 7  // SPTR_SIZENESW
    sptrSizeWE   = 8  // SPTR_SIZEWE
    sptrSizeNS   = 9  // SPTR_SIZENS
    sptrIllegal  = 18 // SPTR_ILLEGAL
)

// systemPointerBase and the other handle ranges keep system graphics separate from LX resources.
// The low word holds the resource ID or the runtime handle.
const (
    systemPointerBase   = 1 << wordBits // System pointer handle base.
    resourcePointerBase = 2 << wordBits // Pointer loaded from an LX resource.
    systemBitmapBase    = 5 << wordBits // PM system bitmap handle base.
    fileIconBase        = 8 << wordBits // File icon retained by the virtual shell.
    maskPlaneOffset     = 1 << wordBits // Offset from an icon to its monochrome mask.
    colorPlaneOffset    = 2 << wordBits // Offset from an icon to its color bitmap.

    resourceMaskTag  = (resourcePointerBase + maskPlaneOffset) >> wordBits  // Kind byte of a resource mask.
    resourceColorTag = (resourcePointerBase + colorPlaneOffset) >> wordBits // Kind byte of a resource color plane.
    fileMaskTag      = (fileIconBase + maskPlaneOffset) >> wordBits         // High word of a file icon mask.
    fileColorTag     = (fileIconBase + colorPlaneOffset) >> wordBits        // High word of a file icon color plane.
)

// pmRemove removes the retrieved message from the PM queue.
const (
    pmRemove = 1 // PM_REMOVE
)

// hwndDesktop identifies the PM desktop. hwndTop places a window first in Z order.
const (
    hwndDesktop = 1 // HWND_DESKTOP
    hwndTop     = 3 // HWND_TOP
    hwndBottom  = 4 // HWND_BOTTOM
)

// pmFalse and pmTrue encode the OS/2 BOOL results returned through EAX.
// nullHandle denotes a missing PM object, while nullPointer is a guest address.
const (
    pmFalse         = 0
    pmTrue          = 1
    nullHandle      = 0
    nullPointer     = 0
    registeredClass = 0 // A guest class has no predefined WC_* index.
    unusedParam     = 0 // Reserved or unused MPARAM for a PM message.
)

// guestBool encodes a Go predicate as a 32-bit OS/2 Boolean result.
func guestBool(value bool) int {
    if value {
        return pmTrue
    }

    return pmFalse
}
