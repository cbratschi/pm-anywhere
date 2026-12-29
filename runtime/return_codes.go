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
    rcSharingViolation      = 32  // ERROR_SHARING_VIOLATION
    rcLockViolation         = 33  // ERROR_LOCK_VIOLATION
    rcSharingBufferExceeded = 36  // ERROR_SHARING_BUFFER_EXCEEDED
    rcOpenFailed            = 110 // ERROR_OPEN_FAILED
    rcDiskFull              = 112 // ERROR_DISK_FULL
    rcInvalidName           = 123 // ERROR_INVALID_NAME
    rcNotLocked             = 158 // ERROR_NOT_LOCKED
    rcNameTooLong           = 206 // ERROR_FILENAME_EXCED_RANGE
    rcEAListInconsistent    = 255 // ERROR_EA_LIST_INCONSISTENT
    rcDirectory             = 267 // ERROR_DIRECTORY
)

// rcNotEnoughMemory and related common APIRET values report validation or resource failures.
const (
    rcNotEnoughMemory      = 8    // ERROR_NOT_ENOUGH_MEMORY
    rcInvalidParameter     = 87   // ERROR_INVALID_PARAMETER
    rcInterrupt            = 95   // ERROR_INTERRUPT
    rcBufferOverflow       = 111  // ERROR_BUFFER_OVERFLOW
    rcInvalidLevel         = 124  // ERROR_INVALID_LEVEL
    rcEnvVarNotFound       = 203  // ERROR_ENVVAR_NOT_FOUND
    rcMessageUnavailable   = 318  // ERROR_MR_UN_ACC_MSGF
    rcCodePageListTooSmall = 473  // ERROR_CPLIST_TOO_SMALL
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
    rcBadEXEFormat        = 193 // ERROR_BAD_EXE_FORMAT
    rcInvalidSignal       = 209 // ERROR_INVALID_SIGNAL_NUMBER
    rcThreadNotTerminated = 294 // ERROR_THREAD_NOT_TERMINATED
    rcInvalidPID          = 303 // ERROR_INVALID_PROCID
    rcInvalidTID          = 309 // ERROR_INVALID_THREADID
    rcNestingTooDeep      = 650 // ERROR_NESTING_TOO_DEEP
)

// rcSemTimeout and related synchronization results describe semaphores, timers and pipes.
const (
    rcSemTimeout       = 121 // ERROR_SEM_TIMEOUT
    rcSemNotFound      = 187 // ERROR_SEM_NOT_FOUND
    rcPipeBusy         = 231 // ERROR_PIPE_BUSY
    rcPipeNotConnected = 233 // ERROR_PIPE_NOT_CONNECTED
    rcDuplicateName    = 285 // ERROR_DUPLICATE_NAME
    rcNotOwner         = 288 // ERROR_NOT_OWNER
    rcAlreadyPosted    = 299 // ERROR_ALREADY_POSTED
    rcAlreadyReset     = 300 // ERROR_ALREADY_RESET
    rcTimerDateTime    = 327 // ERROR_TS_DATETIME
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
    pmerrInvalidHWND       = 0x1001 // PMERR_INVALID_HWND
    pmerrInvalidHMQ        = 0x1002 // PMERR_INVALID_HMQ
    pmerrParameterRange    = 0x1003 // PMERR_PARAMETER_OUT_OF_RANGE
    pmerrResourceNotFound  = 0x100a // PMERR_RESOURCE_NOT_FOUND
    pmerrInvalidStringParm = 0x100b // PMERR_INVALID_STRING_PARM
    pmerrHeapExhausted     = 0x1011 // PMERR_HEAP_OUT_OF_MEMORY
    pmerrInvHDC            = 0x207c // PMERR_INV_HDC
    pmerrInvRegion         = 0x2080 // PMERR_INV_HRGN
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
