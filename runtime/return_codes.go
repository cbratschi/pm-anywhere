package pm

// rcOK is the OS/2 APIRET success value (NO_ERROR).
const rcOK = 0

// rcFileNotFound and related file system return codes describe errors in the virtual drive.
// Values are OS/2 APIRET results and never host errno values.
const (
    rcInvalidFunction       = 1   // ERROR_INVALID_FUNCTION
    rcFileNotFound          = 2   // ERROR_FILE_NOT_FOUND
    rcPathNotFound          = 3   // ERROR_PATH_NOT_FOUND
    rcTooManyOpenFiles      = 4   // ERROR_TOO_MANY_OPEN_FILES
    rcAccessDenied          = 5   // ERROR_ACCESS_DENIED
    rcInvalidHandle         = 6   // ERROR_INVALID_HANDLE
    rcInvalidAccess         = 12  // ERROR_INVALID_ACCESS
    rcInvalidDrive          = 15  // ERROR_INVALID_DRIVE
    rcCurrentDirectory      = 16  // ERROR_CURRENT_DIRECTORY
    rcNoMoreFiles           = 18  // ERROR_NO_MORE_FILES
    rcNotReady              = 21  // ERROR_NOT_READY
    rcWriteFault            = 29  // ERROR_WRITE_FAULT
    rcReadFault             = 30  // ERROR_READ_FAULT
    rcSharingViolation      = 32  // ERROR_SHARING_VIOLATION
    rcLockViolation         = 33  // ERROR_LOCK_VIOLATION
    rcSharingBufferExceeded = 36  // ERROR_SHARING_BUFFER_EXCEEDED
    rcOpenFailed            = 110 // ERROR_OPEN_FAILED
    rcDiskFull              = 112 // ERROR_DISK_FULL
    rcInvalidVerifySwitch   = 118 // ERROR_INVALID_VERIFY_SWITCH
    rcInvalidName           = 123 // ERROR_INVALID_NAME
    rcNegativeSeek          = 131 // ERROR_NEGATIVE_SEEK
    rcNotLocked             = 158 // ERROR_NOT_LOCKED
    rcNameTooLong           = 206 // ERROR_FILENAME_EXCED_RANGE
    rcEAListInconsistent    = 255 // ERROR_EA_LIST_INCONSISTENT
    rcDirectory             = 267 // ERROR_DIRECTORY
)

// rcNotEnoughMemory and related common APIRET values report validation or resource failures.
const (
    rcNotEnoughMemory      = 8    // ERROR_NOT_ENOUGH_MEMORY
    rcInvalidData          = 13   // ERROR_INVALID_DATA
    rcInvalidParameter     = 87   // ERROR_INVALID_PARAMETER
    rcInterrupt            = 95   // ERROR_INTERRUPT
    rcBufferOverflow       = 111  // ERROR_BUFFER_OVERFLOW
    rcProtectionViolation  = 115  // ERROR_PROTECTION_VIOLATION
    rcInvalidCategory      = 117  // ERROR_INVALID_CATEGORY
    rcInvalidLevel         = 124  // ERROR_INVALID_LEVEL
    rcEnvVarNotFound       = 203  // ERROR_ENVVAR_NOT_FOUND
    rcMessageTooLong       = 316  // ERROR_MR_MSG_TOO_LONG
    rcMessageNotFound      = 317  // ERROR_MR_MID_NOT_FOUND
    rcMessageUnavailable   = 318  // ERROR_MR_UN_ACC_MSGF
    rcMessageFormat        = 319  // ERROR_MR_INV_MSGF_FORMAT
    rcInvalidInsertCount   = 320  // ERROR_MR_INV_IVCOUNT
    rcNLSNoCtryCode        = 398  // ERROR_NLS_NO_CTRY_CODE
    rcInvalidCodePage      = 472  // ERROR_INVALID_CODE_PAGE
    rcCodePageListTooSmall = 473  // ERROR_CPLIST_TOO_SMALL
    rcCodePageNotMoved     = 474  // ERROR_CP_NOT_MOVED
    rcCodePageNotFound     = 476  // ERROR_CODE_PAGE_NOT_FOUND
    rcInvalidAddress       = 487  // ERROR_INVALID_ADDRESS
    rcTimeout              = 640  // ERROR_TIMEOUT
    rcResourceNotFound     = 1814 // Resource name missing in the mapped LX.
)

// rcModuleNotFound and related process results cover module lookup, scheduling and child lifetimes.
const (
    rcModuleNotFound      = 126 // ERROR_MOD_NOT_FOUND
    rcProcNotFound        = 127 // ERROR_PROC_NOT_FOUND
    rcNoChildren          = 128 // ERROR_WAIT_NO_CHILDREN
    rcChildNotComplete    = 129 // ERROR_CHILD_NOT_COMPLETE
    rcMaxThreads          = 164 // ERROR_MAX_THRDS_REACHED
    rcInvalidEXESignature = 191 // ERROR_INVALID_EXE_SIGNATURE
    rcBadEXEFormat        = 193 // ERROR_BAD_EXE_FORMAT
    rcInvalidSignal       = 209 // ERROR_INVALID_SIGNAL_NUMBER
    rcThreadNotTerminated = 294 // ERROR_THREAD_NOT_TERMINATED
    rcInitRoutineFailed   = 295 // ERROR_INIT_ROUTINE_FAILED
    rcInvalidPID          = 303 // ERROR_INVALID_PROCID
    rcInvalidTID          = 309 // ERROR_INVALID_THREADID
    rcCriticalOverflow    = 484 // ERROR_CRITSEC_OVERFLOW
    rcCriticalUnderflow   = 485 // ERROR_CRITSEC_UNDERFLOW
    rcNestingTooDeep      = 650 // ERROR_NESTING_TOO_DEEP
)

// rcTooManySemRequests and related synchronization results describe semaphores, timers and pipes.
const (
    rcTooManySemRequests = 103 // ERROR_TOO_MANY_SEM_REQUESTS
    rcSemOwnerDied       = 105 // ERROR_SEM_OWNER_DIED
    rcBrokenPipe         = 109 // ERROR_BROKEN_PIPE
    rcSemTimeout         = 121 // ERROR_SEM_TIMEOUT
    rcSemNotFound        = 187 // ERROR_SEM_NOT_FOUND
    rcBadPipe            = 230 // ERROR_BAD_PIPE
    rcPipeBusy           = 231 // ERROR_PIPE_BUSY
    rcNoData             = 232 // ERROR_NO_DATA
    rcPipeNotConnected   = 233 // ERROR_PIPE_NOT_CONNECTED
    rcMoreData           = 234 // ERROR_MORE_DATA
    rcDuplicateName      = 285 // ERROR_DUPLICATE_NAME
    rcNotOwner           = 288 // ERROR_NOT_OWNER
    rcTooManyOpens       = 291 // ERROR_TOO_MANY_OPENS
    rcAlreadyPosted      = 299 // ERROR_ALREADY_POSTED
    rcAlreadyReset       = 300 // ERROR_ALREADY_RESET
    rcSemBusy            = 301 // ERROR_SEM_BUSY
    rcTimerDateTime      = 327 // ERROR_TS_DATETIME
)

// rcQueueNotOwned and related queue results distinguish ownership, configuration and read failures.
const (
    rcQueueNotOwned        = 330 // ERROR_QUE_PROC_NOT_OWNED
    rcQueueDuplicate       = 332 // ERROR_QUE_DUPLICATE
    rcQueueNoElement       = 333 // ERROR_QUE_ELEMENT_NOT_EXIST
    rcQueueNoMemory        = 334 // ERROR_QUE_NO_MEMORY
    rcQueueInvalidName     = 335 // ERROR_QUE_INVALID_NAME
    rcQueueInvalidPriority = 336 // ERROR_QUE_INVALID_PRIORITY
    rcQueueInvalidHandle   = 337 // ERROR_QUE_INVALID_HANDLE
    rcQueuePrevAtEnd       = 340 // ERROR_QUE_PREV_AT_END
    rcQueueEmpty           = 342 // ERROR_QUE_EMPTY
    rcQueueNameNotFound    = 343 // ERROR_QUE_NAME_NOT_EXIST
    rcQueueInvalidWait     = 433 // ERROR_QUE_INVALID_WAIT
)

// rcVIOInvalidMask and related VIO results apply to the virtual text screen and its buffers.
const (
    rcVIOInvalidMask   = 349 // ERROR_VIO_INVALID_MASK
    rcVIOPointer       = 350 // ERROR_VIO_PTR
    rcVIOMode          = 355 // ERROR_VIO_MODE
    rcVIORow           = 358 // ERROR_VIO_ROW
    rcVIOCol           = 359 // ERROR_VIO_COL
    rcVIONoPopup       = 405 // ERROR_VIO_NO_POPUP
    rcVIOExistingPopup = 406 // ERROR_VIO_EXISTING_POPUP
    rcVIOInvalidParams = 421 // ERROR_VIO_INVALID_PARMS
    rcVIOInvalidHandle = 436 // ERROR_VIO_INVALID_HANDLE
    rcVIOInvalidLength = 438 // ERROR_VIO_INVALID_LENGTH
    rcVIOFont          = 467 // ERROR_VIO_FONT
)

// rcKeyParameter and related input results describe keyboard, monitor and mouse operations.
// A nonblocking mouse read can report no data without failing the device.
const (
    rcKeyParameter          = 373 // ERROR_KBD_PARAMETER
    rcKeyInvalidWait        = 375 // ERROR_KBD_INVALID_IOWAIT
    rcKeyInvalidLength      = 376 // ERROR_KBD_INVALID_LENGTH
    rcKeyInvalidEchoMask    = 377 // ERROR_KBD_INVALID_ECHO_MASK
    rcKeyInvalidInputMask   = 378 // ERROR_KBD_INVALID_INPUT_MASK
    rcMonitorInvalidParams  = 379 // ERROR_MON_INVALID_PARMS
    rcMonitorInvalidDevice  = 380 // ERROR_MON_INVALID_DEVNAME
    rcMonitorInvalidHandle  = 381 // ERROR_MON_INVALID_HANDLE
    rcMonitorBufferTooSmall = 382 // ERROR_MON_BUFFER_TOO_SMALL
    rcMonitorEmpty          = 383 // ERROR_MON_BUFFER_EMPTY
    rcMonitorDataTooLarge   = 384 // ERROR_MON_DATA_TOO_LARGE
    rcMouseNoDevice         = 385 // ERROR_MOUSE_NO_DEVICE
    rcMouseInvalidMask      = 392 // ERROR_MOUSE_INV_MASK
    rcMouseNoData           = 393 // NO_ERROR_MOUSE_NO_DATA
    rcMouseInvalidWait      = 435 // ERROR_MOUSE_INVALID_IOWAIT
)

// pmerrInvalidHWND and related PM errors occupy the low word of ERRORID.
// The PM error path supplies the severity and stores it for the calling thread.
const (
    pmerrInvalidHWND        = 0x1001 // PMERR_INVALID_HWND
    pmerrInvalidHMQ         = 0x1002 // PMERR_INVALID_HMQ
    pmerrParameterRange     = 0x1003 // PMERR_PARAMETER_OUT_OF_RANGE
    pmerrResourceNotFound   = 0x100a // PMERR_RESOURCE_NOT_FOUND
    pmerrInvalidStringParm  = 0x100b // PMERR_INVALID_STRING_PARM
    pmerrHeapExhausted      = 0x1011 // PMERR_HEAP_OUT_OF_MEMORY
    pmerrInvalidFlag        = 0x1019 // PMERR_INVALID_FLAG
    pmerrInvalidHAccel      = 0x101a // PMERR_INVALID_HACCEL
    pmerrInvalidSrcCodepage = 0x101d // PMERR_INVALID_SRC_CODEPAGE
    pmerrInvalidDstCodepage = 0x101e // PMERR_INVALID_DST_CODEPAGE
    pmerrInvalidParm        = 0x1303 // PMERR_INVALID_PARM
    pmerrBitmapInUse        = 0x2008 // PMERR_BITMAP_IN_USE
    pmerrBitmapIsSelected   = 0x2009 // PMERR_BITMAP_IS_SELECTED
    pmerrCoordinateOverflow = 0x2014 // PMERR_COORDINATE_OVERFLOW
    pmerrDosOpenFailure     = 0x2024 // PMERR_DOSOPEN_FAILURE
    pmerrDosReadFailure     = 0x2025 // PMERR_DOSREAD_FAILURE
    pmerrDuplicateSegment   = 0x2027 // PMERR_DUP_SEG
    pmerrIncompatibleMet    = 0x203b // PMERR_INCOMPATIBLE_METAFILE
    pmerrIncorrectDCType    = 0x203c // PMERR_INCORRECT_DC_TYPE
    pmerrInsufficientDisk   = 0x203d // PMERR_INSUFFICIENT_DISK_SPACE
    pmerrInvBitBltMix       = 0x2046 // PMERR_INV_BITBLT_MIX
    pmerrInvBitBltStyle     = 0x2047 // PMERR_INV_BITBLT_STYLE
    pmerrInvCodepage        = 0x2052 // PMERR_INV_CODEPAGE
    pmerrInvColorOptions    = 0x2057 // PMERR_INV_COLOR_OPTIONS
    pmerrInvColorStartIndex = 0x2058 // PMERR_INV_COLOR_START_INDEX
    pmerrInvCoordinate      = 0x205b // PMERR_INV_COORDINATE
    pmerrInvDCType          = 0x2060 // PMERR_INV_DC_TYPE
    pmerrInvGraphicsField   = 0x207a // PMERR_INV_GRAPHICS_FIELD
    pmerrInvHBitmap         = 0x207b // PMERR_INV_HBITMAP
    pmerrInvHDC             = 0x207c // PMERR_INV_HDC
    pmerrInvHMF             = 0x207e // PMERR_INV_HMF
    pmerrInvHPS             = 0x207f // PMERR_INV_HPS
    pmerrInvRegion          = 0x2080 // PMERR_INV_HRGN
    pmerrInPath             = 0x208b // PMERR_INV_IN_PATH
    pmerrInSegment          = 0x208d // PMERR_INV_IN_SEG
    pmerrInvInfoTable       = 0x208f // PMERR_INV_INFO_TABLE
    pmerrInvLengthOrCount   = 0x2092 // PMERR_INV_LENGTH_OR_COUNT
    pmerrInvMetafile        = 0x209d // PMERR_INV_METAFILE
    pmerrInvMetafileLength  = 0x209e // PMERR_INV_METAFILE_LENGTH
    pmerrInvMetafileOffset  = 0x209f // PMERR_INV_METAFILE_OFFSET
    pmerrInvMicroPS         = 0x20a1 // PMERR_INV_MICROPS_FUNCTION
    pmerrInvPlayOption      = 0x20b8 // PMERR_INV_PLAY_METAFILE_OPTION
    pmerrInvRect            = 0x20bd // PMERR_INV_RECT
    pmerrInvRegionControl   = 0x20be // PMERR_INV_REGION_CONTROL
    pmerrInvRegionMix       = 0x20bf // PMERR_INV_REGION_MIX_MODE
    pmerrInvResetOptions    = 0x20c2 // PMERR_INV_RESET_OPTIONS
    pmerrInvRGBColor        = 0x20c3 // PMERR_INV_RGBCOLOR
    pmerrInvScanStart       = 0x20c4 // PMERR_INV_SCAN_START
    pmerrInvSegmentName     = 0x20c8 // PMERR_INV_SEG_NAME
    pmerrInvSetID           = 0x20ca // PMERR_INV_SETID
    pmerrNoBitmapSelected   = 0x20e4 // PMERR_NO_BITMAP_SELECTED
    pmerrPelClipped         = 0x20ef // PMERR_PEL_IS_CLIPPED
    pmerrPelUnavailable     = 0x20f0 // PMERR_PEL_NOT_AVAILABLE
    pmerrRegionIsClip       = 0x20f8 // PMERR_REGION_IS_CLIP_REGION
    pmerrResourceDepletion  = 0x20f9 // PMERR_RESOURCE_DEPLETION
    pmerrSegmentNotChained  = 0x20ff // PMERR_SEG_NOT_CHAINED
    pmerrSegmentNotFound    = 0x2100 // PMERR_SEG_NOT_FOUND
    pmerrSetIDInUse         = 0x2102 // PMERR_SETID_IN_USE
    pmerrTooManyMetafiles   = 0x2106 // PMERR_TOO_MANY_METAFILES_IN_USE
    pmerrPSNotAssociated    = 0x210c // PMERR_PS_NOT_ASSOCIATED
    pmerrInvHPAL            = 0x2111 // PMERR_INV_HPAL
)

// pmerrInvalidHAtomTbl and related atom errors cover the PM atom table
// and class names shared by WinRegisterClass and the window creation APIs.
const (
    pmerrInvalidHAtomTbl    = 0x1013 // PMERR_INVALID_HATOMTBL
    pmerrInvalidAtom        = 0x1014 // PMERR_INVALID_ATOM
    pmerrInvalidAtomName    = 0x1015 // PMERR_INVALID_ATOM_NAME
    pmerrInvalidIntegerAtom = 0x1016 // PMERR_INVALID_INTEGER_ATOM
    pmerrAtomNameNotFound   = 0x1017 // PMERR_ATOM_NAME_NOT_FOUND
)

// diveInvalidInstance and related DIVE results describe access to the virtual linear framebuffer.
const (
    diveInvalidInstance   = 0x1000 // No matching open DIVE instance.
    diveSourceFormat      = 0x1001 // DIVE_ERR_SOURCE_FORMAT
    diveDestinationFormat = 0x1002 // DIVE_ERR_DESTINATION_FORMAT
    diveNotSetup          = 0x1003 // DIVE_ERR_BLITTER_NOT_SETUP
    diveBufferTooSmall    = 0x1004 // Insufficient capability or format storage.
    diveAlreadyOpen       = 0x1005 // The virtual display already has an owner.
    diveInvalidOpen       = 0x1006 // Unsupported open mode or missing output pointer.
    diveBankUnavailable   = 0x1007 // A linear framebuffer has no switchable bank.
    diveNotAcquired       = 0x1009 // Release requested before acquisition.
    diveAlreadyAcquired   = 0x100a // The caller still holds its previous acquisition.
    diveInvalidPalette    = 0x100e // DIVE_ERR_INVALID_PALETTE
    diveInvalidRects      = 0x100f // DIVE_ERR_INVALID_DESTINATION_RECTL
    diveInvalidPlane      = 0x1010 // DIVE_ERR_INVALID_BUFFER_NUMBER
    diveBufferBusy        = 0x1012 // DIVE_ERR_BUFFER_ALREADY_ACCESSED
    diveBufferIdle        = 0x1013 // DIVE_ERR_BUFFER_NOT_ACCESSED
    diveTooManyBuffers    = 0x1014 // DIVE_ERR_TOO_MANY_BUFFERS
    diveAllocationError   = 0x1015 // DIVE_ERR_ALLOCATION_ERROR
    diveInvalidStride     = 0x1016 // DIVE_ERR_INVALID_LINESIZE
    diveOutOfRange        = 0x101b // DIVE_ERR_OUT_OF_RANGE
)
