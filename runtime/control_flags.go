package pm

// Push-button styles select the default command and whether to draw a rim.
const (
    bsDefault  = 0x400  // BS_DEFAULT
    bsNoBorder = 0x1000 // BS_NOBORDER
)

// bsPushButton and its siblings select how a button draws and reacts to a click.
// bsHelp sends WM_HELP when the button is activated.
const (
    bsPushButton      = 0      // BS_PUSHBUTTON
    bsCheckbox        = 1      // BS_CHECKBOX
    bsAutoCheckbox    = 2      // BS_AUTOCHECKBOX
    bsRadioButton     = 3      // BS_RADIOBUTTON
    bsAutoRadioButton = 4      // BS_AUTORADIOBUTTON
    bs3State          = 5      // BS_3STATE
    bsAuto3State      = 6      // BS_AUTO3STATE
    bsText            = 0x10   // BS_TEXT adds a label to an image button.
    bsBitmap          = 0x40   // BS_BITMAP uses the caption to specify RT_BITMAP.
    bsHelp            = 0x100  // BS_HELP
    bsSysCommand      = 0x200  // BS_SYSCOMMAND posts WM_SYSCOMMAND to the owner.
    bsNoCursorSelect  = 0x2000 // BS_NOCURSORSELECT keeps selection on keyboard focus changes.
)

// BM_QUERYCHECK returns these states in automatic three-state cycle order.
const (
    unchecked = 0
    checked   = 1
    mixed     = 2
)

// buttonKindMask excludes the notebook button bit when comparing button types.
// staticKindMask separates static control kinds from their text format flags.
const (
    buttonKindMask = 0x07 // Low three bits of a WC_BUTTON style.
    staticKindMask = 0x3f // Low six bits of a WC_STATIC style.
)

// bnClicked reports a button activation to the owner through WM_CONTROL.
const (
    bnClicked = 1 // BN_CLICKED
)

// litNone is LIT_NONE before a row has been selected in a list or combo.
const litNone = -1

// lnSelect reports a changed selection. lnEnter reports a separate
// activation by Return, keypad Enter or a double-click on a list item.
const (
    lnSelect = 1 // LN_SELECT
    lnScroll = 4 // LN_SCROLL reports only horizontal motion.
    lnEnter  = 5 // LN_ENTER
)

// ssText and related styles select the content or frame of a static control.
const (
    ssText         = 1  // SS_TEXT
    ssGroupBox     = 2  // SS_GROUPBOX
    ssIcon         = 3  // SS_ICON
    ssBitmap       = 4  // SS_BITMAP
    ssFgndRect     = 5  // SS_FGNDRECT
    ssHalftoneRect = 6  // SS_HALFTONERECT
    ssBkgndRect    = 7  // SS_BKGNDRECT
    ssFgndFrame    = 8  // SS_FGNDFRAME
    ssBkgndFrame   = 10 // SS_BKGNDFRAME
)

// spbsJustLeft and related SPBS flags align the editable part of a spin
// button. SPBS_JUSTDEFAULT has the same left alignment as SPBS_JUSTLEFT.
const (
    spbsJustLeft      = 0x08                         // SPBS_JUSTLEFT
    spbsJustRight     = 0x04                         // SPBS_JUSTRIGHT
    spbsJustCenter    = spbsJustLeft | spbsJustRight // SPBS_JUSTCENTER
    spinAlignmentMask = spbsJustCenter
)

// cbsSimple and related styles select editable and list-only combo boxes.
// cbsCompatible requests the legacy selection behavior.
const (
    cbsSimple       = 1 // CBS_SIMPLE
    cbsDropdown     = 2 // CBS_DROPDOWN
    cbsDropdownList = 4 // CBS_DROPDOWNLIST
    cbsCompatible   = 8 // CBS_COMPATIBLE
)

// mlsWordWrap and related MLS_* flags select the layout and editing
// behavior of a standard WC_MLE.
const (
    mlsWordWrap    = 1    // MLS_WORDWRAP
    mlsVScroll     = 0x04 // MLS_VSCROLL
    mlsHScroll     = 0x08 // MLS_HSCROLL
    mlsReadOnly    = 0x10 // MLS_READONLY
    mlsDisableUndo = 0x40 // MLS_DISABLEUNDO
    mlsScrollbars  = mlsVScroll | mlsHScroll
)

// slsVertical and related flags describe the slider axis, scale and interaction.
// The bottom and top flags correspond to left and right on horizontal sliders.
const (
    slsVertical        = 1     // SLS_VERTICAL
    slsAlignment       = 0x06  // SLS_BOTTOM or SLS_TOP, also SLS_LEFT or SLS_RIGHT.
    slsBottom          = 0x02  // SLS_BOTTOM
    slsTop             = 0x04  // SLS_TOP
    slsSnapToIncrement = 0x08  // SLS_SNAPTOINCREMENT
    slsButtonsBottom   = 0x10  // SLS_BUTTONSBOTTOM
    slsButtonsTop      = 0x20  // SLS_BUTTONSTOP
    slsOwnerDraw       = 0x40  // SLS_OWNERDRAW
    slsReadOnly        = 0x80  // SLS_READONLY
    slsHomeTop         = 0x200 // SLS_HOMETOP
    slsPrimaryScale2   = 0x400 // SLS_PRIMARYSCALE2
)

// Notebook style bits select the tab strip and binding without changing pages.
const (
    bksMajorTabLeft   = 0x20  // BKS_MAJORTABLEFT
    bksMajorTabBottom = 0x80  // BKS_MAJORTABBOTTOM
    bksSpiralBind     = 0x400 // BKS_SPIRALBIND
    bksTabbedDialog   = 0x800 // BKS_TABBEDDIALOG
)

// bkaLast and related selectors locate a page for BKM_QUERYPAGEID.
const (
    bkaLast  = 2  // BKA_LAST
    bkaFirst = 4  // BKA_FIRST
    bkaNext  = 8  // BKA_NEXT
    bkaPrev  = 16 // BKA_PREV
    bkaTop   = 32 // BKA_TOP
)

// bkaMajorTab and bkaMinorTab select which tab dimensions to set.
// bkaMajor marks a page that starts a new group.
const (
    bkaMajorTab     = 1      // BKA_MAJORTAB
    bkaMinorTab     = 2      // BKA_MINORTAB
    bkaMajor        = 0x40   // BKA_MAJOR
    bkaAutoPageSize = 0x0100 // BKA_AUTOPAGESIZE positions and sizes the associated window.
)

// bknPageSelectedPending lets the owner veto a page change before bknPageSelected.
// bknNewPageSize reports changes to the available application page area.
const (
    bknPageSelectedPending = 134 // BKN_PAGESELECTEDPENDING
    bknPageSelected        = 130 // BKN_PAGESELECTED
    bknNewPageSize         = 131 // BKN_NEWPAGESIZE carries the notebook HWND.
)

// dtQueryExtent and related WinDrawText flags also apply to static labels.
const (
    dtQueryExtent = 2      // DT_QUERYEXTENT
    dtUnderscore  = 0x10   // DT_UNDERSCORE
    dtTextAttrs   = 0x40   // DT_TEXTATTRS
    dtCenter      = 0x100  // DT_CENTER
    dtRight       = 0x200  // DT_RIGHT
    dtVCenter     = 0x400  // DT_VCENTER
    dtBottom      = 0x800  // DT_BOTTOM
    dtMnemonic    = 0x2000 // DT_MNEMONIC
    dtWordBreak   = 0x4000 // DT_WORDBREAK
    dtEraseRect   = 0x8000 // DT_ERASERECT
)

// fattrSelItalic and related flags select the requested font variations.
const (
    fattrSelItalic     = 1  // FATTR_SEL_ITALIC
    fattrSelUnderscore = 2  // FATTR_SEL_UNDERSCORE
    fattrSelStrikeout  = 16 // FATTR_SEL_STRIKEOUT
    fattrSelBold       = 32 // FATTR_SEL_BOLD
)

// ccsMiniRecordCore selects the smaller container record layout.
const (
    ccsVerifyPointers = 0x10 // CCS_VERIFYPOINTERS
    ccsMiniRecordCore = 0x40 // CCS_MINIRECORDCORE
)

// cvDetail and cvTree select column and hierarchical container layouts.
const (
    cvDetail = 0x08 // CV_DETAIL
    cvTree   = 0x40 // CV_TREE
)

// caOwnerDraw delegates record painting to the owner. caTreeLine connects nodes.
const (
    caOwnerDraw = 0x4000   // CA_OWNERDRAW
    caTreeLine  = 0x400000 // CA_TREELINE
)

// cmaParent and the other CM_QUERYRECORD selectors traverse the record hierarchy.
const (
    cmaParent     = 1     // CMA_PARENT
    cmaFirstChild = 2     // CMA_FIRSTCHILD
    cmaLastChild  = 4     // CMA_LASTCHILD
    cmaFirst      = 0x10  // CMA_FIRST
    cmaLast       = 0x20  // CMA_LAST
    cmaEnd        = 0x40  // CMA_END
    cmaPrev       = 0x80  // CMA_PREV
    cmaNext       = 0x100 // CMA_NEXT
)

// cmaIcon and cmaText select a record extent. The remaining flags specify
// the search order and intersection rule in QUERYRECFROMRECT.fsSearch.
const (
    cmaIcon      = 0x0800 // CMA_ICON
    cmaText      = 0x1000 // CMA_TEXT
    cmaItemOrder = 0x0001 // CMA_ITEMORDER
    cmaZOrder    = 0x0008 // CMA_ZORDER
    cmaPartial   = 0x2000 // CMA_PARTIAL
    cmaComplete  = 0x4000 // CMA_COMPLETE
)

// cmaFlWindowAttr and the remaining flags select fields to update in CM_SETCNRINFO.
const (
    cmaFlWindowAttr       = 4      // CMA_FLWINDOWATTR
    cmaLineSpacing        = 8      // CMA_LINESPACING
    cmaSlBitmapOrIcon     = 0x80   // CMA_SLBITMAPORICON
    cmaXVertSplitBar      = 0x100  // CMA_XVERTSPLITBAR
    cmaCxTreeIndent       = 0x1000 // CMA_CXTREEINDENT
    cmaSlTreeBitmapOrIcon = 0x4000 // CMA_SLTREEBITMAPORICON
)

// cmaFree releases the storage of removed container records or fields.
const (
    cmaFree = 1 // CMA_FREE
)

// craSelected and related record attributes govern tree visibility and emphasis.
const (
    craSelected = 1      // CRA_SELECTED
    craCursored = 4      // CRA_CURSORED
    craFiltered = 0x10   // CRA_FILTERED
    craExpanded = 0x80   // CRA_EXPANDED
    craDisabled = 0x1000 // CRA_DISABLED
    craIgnore   = 0x8000 // CRA_IGNORE
)

// bsUserButton delegates painting to the owner and retains push-button actions.
const (
    bsUserButton     = 7      // BS_USERBUTTON
    bsNoPointerFocus = 0x0800 // BS_NOPOINTERFOCUS preserves keyboard focus on click.
)

// enChange, enScroll and enOverflow report distinct WC_ENTRYFIELD events.
const (
    enChange   = 4      // EN_CHANGE
    enScroll   = 8      // EN_SCROLL
    enOverflow = 0x0020 // EN_OVERFLOW requests an immediate owner decision.
)

// cbnEFChange and related notifications distinguish typing from a list selection.
const (
    cbnEFChange = 1 // CBN_EFCHANGE
    cbnEFScroll = 2 // CBN_EFSCROLL
    cbnLBSelect = 4 // CBN_LBSELECT
    cbnEnter    = 7 // CBN_ENTER
)

// recordCoreSize and miniRecordCoreSize are the fixed OS/2 record headers in bytes.
// A guest may append its own fields after either header.
const (
    recordCoreSize     = 56 // RECORDCORE
    miniRecordCoreSize = 28 // MINIRECORDCORE
)
