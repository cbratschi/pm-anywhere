package pm

// wmNull and the other WM messages are shared by window classes.
// The receiver interprets both MPARAM words according to the message ID.
const (
    wmNull               = 0x00  // WM_NULL
    wmEnable             = 0x04  // WM_ENABLE
    wmShow               = 0x05  // WM_SHOW
    wmAdjustWindowPos    = 0x08  // WM_ADJUSTWINDOWPOS
    wmSetWindowParams    = 0x0a  // WM_SETWINDOWPARAMS
    wmQueryWindowParams  = 0x0b  // WM_QUERYWINDOWPARAMS
    wmActivate           = 0x0d  // WM_ACTIVATE
    wmSetFocus           = 0x0f  // WM_SETFOCUS
    wmSysCommand         = 0x21  // WM_SYSCOMMAND
    wmTimer              = 0x24  // WM_TIMER
    wmPresParamChanged   = 0x2f  // WM_PRESPARAMCHANGED
    wmControl            = 0x30  // WM_CONTROL
    wmVScroll            = 0x31  // WM_VSCROLL
    wmHScroll            = 0x32  // WM_HSCROLL
    wmInitMenu           = 0x33  // WM_INITMENU
    wmMenuEnd            = 0x35  // WM_MENUEND
    wmDrawItem           = 0x36  // WM_DRAWITEM
    wmMeasureItem        = 0x37  // WM_MEASUREITEM
    wmControlPointer     = 0x38  // WM_CONTROLPOINTER
    wmInitDlg            = 0x3b  // WM_INITDLG
    wmSubstituteString   = 0x3c  // WM_SUBSTITUTESTRING
    wmSaveApplication    = 0x3e  // WM_SAVEAPPLICATION
    wmFlashWindow        = 0x40  // WM_FLASHWINDOW
    wmFocusChange        = 0x43  // WM_FOCUSCHANGE
    wmTrackFrame         = 0x45  // WM_TRACKFRAME
    wmSetIcon            = 0x47  // WM_SETICON
    wmQueryIcon          = 0x48  // WM_QUERYICON
    wmSetAccelTable      = 0x49  // WM_SETACCELTABLE
    wmQueryAccelTable    = 0x4a  // WM_QUERYACCELTABLE
    wmQueryTrackInfo     = 0x4c  // WM_QUERYTRACKINFO
    wmQueryBorderSize    = 0x4d  // WM_QUERYBORDERSIZE
    wmWindowPosChanged   = 0x55  // WM_WINDOWPOSCHANGED
    wmRenderFmt          = 0x60  // WM_RENDERFMT
    wmDestroyClipboard   = 0x62  // WM_DESTROYCLIPBOARD
    wmDrawClipboard      = 0x67  // WM_DRAWCLIPBOARD
    wmMouseMove          = 0x70  // WM_MOUSEMOVE
    wmButton1Down        = 0x71  // WM_BUTTON1DOWN
    wmButton1Up          = 0x72  // WM_BUTTON1UP
    wmButton1DblClk      = 0x73  // WM_BUTTON1DBLCLK
    wmButton2Down        = 0x74  // WM_BUTTON2DOWN
    wmButton2Up          = 0x75  // WM_BUTTON2UP
    wmButton3Down        = 0x77  // WM_BUTTON3DOWN
    wmButton3Up          = 0x78  // WM_BUTTON3UP
    wmChar               = 0x7a  // WM_CHAR
    wmButton1MotionStart = 0x411 // WM_BUTTON1MOTIONSTART
    wmButton1MotionEnd   = 0x412 // WM_BUTTON1MOTIONEND
    wmButton1Click       = 0x413 // WM_BUTTON1CLICK
    wmButton2MotionStart = 0x414 // WM_BUTTON2MOTIONSTART
    wmButton2MotionEnd   = 0x415 // WM_BUTTON2MOTIONEND
    wmButton2Click       = 0x416 // WM_BUTTON2CLICK
    wmMouseEnter         = 0x41e // WM_MOUSEENTER, Warp 4.
    wmMouseLeave         = 0x41f // WM_MOUSELEAVE, Warp 4.
    wmContextMenu        = 0x424 // WM_CONTEXTMENU
    wmBeginSelect        = 0x427 // WM_BEGINSELECT
    wmEndSelect          = 0x428 // WM_ENDSELECT
)

// bmClick and related WC_BUTTON messages activate a control or exchange
// its check, highlight and default states. The first argument is a USHORT.
const (
    bmClick           = 0x120 // BM_CLICK
    bmQueryCheckIndex = 0x121 // BM_QUERYCHECKINDEX
    bmQueryHilite     = 0x122 // BM_QUERYHILITE
    bmSetHilite       = 0x123 // BM_SETHILITE
    bmQueryCheck      = 0x124 // BM_QUERYCHECK
    bmSetCheck        = 0x125 // BM_SETCHECK
    bmSetDefault      = 0x126 // BM_SETDEFAULT
)

// emQuerySel and related entry field messages use byte positions in guest text.
const (
    emQuerySel       = 0x141 // EM_QUERYSEL
    emSetSel         = 0x142 // EM_SETSEL
    emSetTextLimit   = 0x143 // EM_SETTEXTLIMIT
    emClear          = 0x146 // EM_CLEAR
    emPaste          = 0x147 // EM_PASTE
    emQueryFirstChar = 0x148 // EM_QUERYFIRSTCHAR
    emSetFirstChar   = 0x149 // EM_SETFIRSTCHAR
    emQueryReadOnly  = 0x14a // EM_QUERYREADONLY
    emSetReadOnly    = 0x14b // EM_SETREADONLY
    emSetInsertMode  = 0x14c // EM_SETINSERTMODE
)

// lmQueryItemCount and the other list box messages address zero-based items.
const (
    lmQueryItemCount      = 0x160 // LM_QUERYITEMCOUNT
    lmInsertItem          = 0x161 // LM_INSERTITEM
    lmSetTopIndex         = 0x162 // LM_SETTOPINDEX
    lmDeleteItem          = 0x163 // LM_DELETEITEM
    lmSelectItem          = 0x164 // LM_SELECTITEM
    lmQuerySelection      = 0x165 // LM_QUERYSELECTION
    lmSetItemText         = 0x166 // LM_SETITEMTEXT
    lmQueryItemTextLength = 0x167 // LM_QUERYITEMTEXTLENGTH
    lmQueryItemText       = 0x168 // LM_QUERYITEMTEXT
    lmSetItemHandle       = 0x169 // LM_SETITEMHANDLE
    lmQueryItemHandle     = 0x16a // LM_QUERYITEMHANDLE
    lmSearchString        = 0x16b // LM_SEARCHSTRING
    lmSetItemHeight       = 0x16c // LM_SETITEMHEIGHT
    lmQueryTopIndex       = 0x16d // LM_QUERYTOPINDEX
    lmDeleteAll           = 0x16e // LM_DELETEALL
    lmInsertMultItems     = 0x16f // LM_INSERTMULTITEMS
    lmSetItemWidth        = 0x660 // LM_SETITEMWIDTH
)

// mmInsertItem and the other menu messages operate on PM menu handles.
// Default-item messages occupy a separate range from the original menu API.
const (
    mmInsertItem          = 0x180 // MM_INSERTITEM
    mmDeleteItem          = 0x181 // MM_DELETEITEM
    mmQueryItem           = 0x182 // MM_QUERYITEM
    mmSetItem             = 0x183 // MM_SETITEM
    mmQueryItemCount      = 0x184 // MM_QUERYITEMCOUNT
    mmRemoveItem          = 0x188 // MM_REMOVEITEM
    mmQueryItemText       = 0x18b // MM_QUERYITEMTEXT
    mmQueryItemTextLength = 0x18c // MM_QUERYITEMTEXTLENGTH
    mmSetItemHandle       = 0x18d // MM_SETITEMHANDLE
    mmSetItemText         = 0x18e // MM_SETITEMTEXT
    mmItemPositionFromID  = 0x18f // MM_ITEMPOSITIONFROMID
    mmItemIDFromPosition  = 0x190 // MM_ITEMIDFROMPOSITION
    mmQueryItemAttr       = 0x191 // MM_QUERYITEMATTR
    mmSetItemAttr         = 0x192 // MM_SETITEMATTR
    mmIsItemValid         = 0x193 // MM_ISITEMVALID
    mmQueryItemRect       = 0x194 // MM_QUERYITEMRECT
    mmQueryDefaultItemID  = 0x431 // MM_QUERYDEFAULTITEMID
    mmSetDefaultItemID    = 0x432 // MM_SETDEFAULTITEMID
)

// sbmSetScrollbar and the other scrollbar requests carry signed 16-bit positions.
// Thumb sizes use unsigned visible and total counts in application units.
const (
    sbmSetScrollbar = 0x1a0 // SBM_SETSCROLLBAR
    sbmSetPos       = 0x1a1 // SBM_SETPOS
    sbmQueryPos     = 0x1a2 // SBM_QUERYPOS
    sbmQueryRange   = 0x1a3 // SBM_QUERYRANGE
    sbmSetThumbSize = 0x1a6 // SBM_SETTHUMBSIZE
)

// mlmSetTextLimit begins the multiline entry field message range.
// These requests operate on the guest’s edit buffer and its current selection.
const (
    mlmSetTextLimit          = 0x1b0 // MLM_SETTEXTLIMIT
    mlmQueryTextLimit        = 0x1b1 // MLM_QUERYTEXTLIMIT
    mlmSetFormatRect         = 0x1b2 // MLM_SETFORMATRECT
    mlmSetWrap               = 0x1b4 // MLM_SETWRAP
    mlmQueryWrap             = 0x1b5 // MLM_QUERYWRAP
    mlmSetReadOnly           = 0x1b8 // MLM_SETREADONLY
    mlmQueryReadOnly         = 0x1b9 // MLM_QUERYREADONLY
    mlmQueryChanged          = 0x1ba // MLM_QUERYCHANGED
    mlmSetChanged            = 0x1bb // MLM_SETCHANGED
    mlmQueryLineCount        = 0x1bc // MLM_QUERYLINECOUNT
    mlmCharFromLine          = 0x1bd // MLM_CHARFROMLINE
    mlmLineFromChar          = 0x1be // MLM_LINEFROMCHAR
    mlmQueryLineLength       = 0x1bf // MLM_QUERYLINELENGTH
    mlmQueryTextLength       = 0x1c0 // MLM_QUERYTEXTLENGTH
    mlmFormat                = 0x1c1 // MLM_FORMAT
    mlmSetImportExport       = 0x1c2 // MLM_SETIMPORTEXPORT
    mlmImport                = 0x1c3 // MLM_IMPORT
    mlmExport                = 0x1c4 // MLM_EXPORT
    mlmDelete                = 0x1c6 // MLM_DELETE
    mlmQueryFormatLineLength = 0x1c7 // MLM_QUERYFORMATLINELENGTH
    mlmQueryFormatTextLength = 0x1c8 // MLM_QUERYFORMATTEXTLENGTH
    mlmInsert                = 0x1c9 // MLM_INSERT
    mlmSetSel                = 0x1ca // MLM_SETSEL
    mlmQuerySel              = 0x1cb // MLM_QUERYSEL
    mlmQuerySelText          = 0x1cc // MLM_QUERYSELTEXT
    mlmQueryUndo             = 0x1cd // MLM_QUERYUNDO
    mlmUndo                  = 0x1ce // MLM_UNDO
    mlmResetUndo             = 0x1cf // MLM_RESETUNDO
    mlmQueryFont             = 0x1d0 // MLM_QUERYFONT
    mlmSetFont               = 0x1d1 // MLM_SETFONT
    mlmQueryFirstChar        = 0x1d6 // MLM_QUERYFIRSTCHAR
    mlmSetFirstChar          = 0x1d7 // MLM_SETFIRSTCHAR
    mlmCut                   = 0x1d8 // MLM_CUT
    mlmCopy                  = 0x1d9 // MLM_COPY
    mlmPaste                 = 0x1da // MLM_PASTE
    mlmClear                 = 0x1db // MLM_CLEAR
    mlmEnableRefresh         = 0x1dc // MLM_ENABLEREFRESH
    mlmDisableRefresh        = 0x1dd // MLM_DISABLEREFRESH
    mlmSearch                = 0x1de // MLM_SEARCH
    mlmQueryImportExport     = 0x1df // MLM_QUERYIMPORTEXPORT
)

// spbmQueryLimits and related spin button messages select a numeric value or a string from the guest array.
const (
    spbmQueryLimits     = 0x201 // SPBM_QUERYLIMITS
    spbmSetTextLimit    = 0x202 // SPBM_SETTEXTLIMIT
    spbmQueryValue      = 0x205 // SPBM_QUERYVALUE
    spbmSetArray        = 0x206 // SPBM_SETARRAY
    spbmSetLimits       = 0x207 // SPBM_SETLIMITS
    spbmSetCurrentValue = 0x208 // SPBM_SETCURRENTVALUE
)

// spbnUpArrow and the remaining spin button notifications occupy the high word of WM_CONTROL.
const (
    spbnUpArrow   = 0x20a // SPBN_UPARROW
    spbnDownArrow = 0x20b // SPBN_DOWNARROW
    spbnEndSpin   = 0x20c // SPBN_ENDSPIN
    spbnChange    = 0x20d // SPBN_CHANGE
    spbnSetFocus  = 0x20e // SPBN_SETFOCUS
    spbnKillFocus = 0x20f // SPBN_KILLFOCUS
)

// cmAllocDetailFieldInfo starts the container message range dispatched by the runtime.
// Records and detail fields retain guest addresses across requests.
const (
    cmAllocDetailFieldInfo      = 0x330 // CM_ALLOCDETAILFIELDINFO
    cmAllocRecord               = 0x331 // CM_ALLOCRECORD
    cmFreeDetailFieldInfo       = 0x335 // CM_FREEDETAILFIELDINFO
    cmFreeRecord                = 0x336 // CM_FREERECORD
    cmInsertDetailFieldInfo     = 0x338 // CM_INSERTDETAILFIELDINFO
    cmInsertRecord              = 0x339 // CM_INSERTRECORD
    cmInvalidateDetailFieldInfo = 0x33a // CM_INVALIDATEDETAILFIELDINFO
    cmInvalidateRecord          = 0x33b // CM_INVALIDATERECORD
    cmQueryCnrInfo              = 0x33d // CM_QUERYCNRINFO
    cmQueryDetailFieldInfo      = 0x33e // CM_QUERYDETAILFIELDINFO
    cmQueryRecord               = 0x340 // CM_QUERYRECORD
    cmQueryRecordEmphasis       = 0x341 // CM_QUERYRECORDEMPHASIS
    cmQueryRecordFromRect       = 0x342 // CM_QUERYRECORDFROMRECT
    cmQueryRecordRect           = 0x343 // CM_QUERYRECORDRECT
    cmQueryViewportRect         = 0x344 // CM_QUERYVIEWPORTRECT
    cmRemoveDetailFieldInfo     = 0x345 // CM_REMOVEDETAILFIELDINFO
    cmRemoveRecord              = 0x346 // CM_REMOVERECORD
    cmSetCnrInfo                = 0x349 // CM_SETCNRINFO
    cmSetRecordEmphasis         = 0x34a // CM_SETRECORDEMPHASIS
    cmCollapseTree              = 0x34e // CM_COLLAPSETREE
    cmExpandTree                = 0x34f // CM_EXPANDTREE
    cmInsertRecordArray         = 0x351 // CM_INSERTRECORDARRAY
    cmMoveTree                  = 0x352 // CM_MOVETREE
)

// bkmCalcPageRect begins the notebook range. The control class disambiguates IDs that overlap other controls.
const (
    bkmCalcPageRect        = 0x353 // BKM_CALCPAGERECT
    bkmInsertPage          = 0x355 // BKM_INSERTPAGE
    bkmTurnToPage          = 0x357 // BKM_TURNTOPAGE
    bkmQueryPageCount      = 0x358 // BKM_QUERYPAGECOUNT
    bkmQueryPageID         = 0x359 // BKM_QUERYPAGEID
    bkmQueryPageData       = 0x35a // BKM_QUERYPAGEDATA
    bkmQueryPageWindowHWND = 0x35b // BKM_QUERYPAGEWINDOWHWND
    bkmQueryTabBitmap      = 0x35c // BKM_QUERYTABBITMAP
    bkmQueryTabText        = 0x35d // BKM_QUERYTABTEXT
    bkmSetDimensions       = 0x35e // BKM_SETDIMENSIONS
    bkmSetPageData         = 0x35f // BKM_SETPAGEDATA
    bkmSetPageWindowHWND   = 0x360 // BKM_SETPAGEWINDOWHWND
    bkmSetStatusLineText   = 0x361 // BKM_SETSTATUSLINETEXT
    bkmSetTabBitmap        = 0x362 // BKM_SETTABBITMAP
    bkmSetTabText          = 0x363 // BKM_SETTABTEXT
    bkmSetNotebookColors   = 0x364 // BKM_SETNOTEBOOKCOLORS
    bkmQueryPageStyle      = 0x365 // BKM_QUERYPAGESTYLE
    bkmQueryStatusLineText = 0x366 // BKM_QUERYSTATUSLINETEXT
    bkmSetPageInfo         = 0x367 // BKM_SETPAGEINFO
    bkmQueryPageInfo       = 0x368 // BKM_QUERYPAGEINFO
)

// vmQueryItem and related value set messages address cells by row and column.
const (
    vmQueryItem         = 0x375 // VM_QUERYITEM
    vmQuerySelectedItem = 0x378 // VM_QUERYSELECTEDITEM
    vmSelectItem        = 0x379 // VM_SELECTITEM
    vmSetItem           = 0x37a // VM_SETITEM
)

// slmAddDetent and the other slider messages set the scale, ticks and current position.
const (
    slmAddDetent       = 0x369 // SLM_ADDDETENT
    slmQueryScaleText  = 0x36b // SLM_QUERYSCALETEXT
    slmQuerySliderInfo = 0x36c // SLM_QUERYSLIDERINFO
    slmQueryTickSize   = 0x36e // SLM_QUERYTICKSIZE
    slmSetScaleText    = 0x370 // SLM_SETSCALETEXT
    slmSetSliderInfo   = 0x371 // SLM_SETSLIDERINFO
    slmSetTickSize     = 0x372 // SLM_SETTICKSIZE
)

// helpMessageFirst and helpMessageLast bound the Help Manager requests routed to the guest help instance.
const (
    helpMessageFirst = 0x220 // First reserved help message.
    helpMessageLast  = 0x24f // Last reserved help message.
)
