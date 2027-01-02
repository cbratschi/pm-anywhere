package pm

// warpMajor and warpMinor are the OS/2 API version bytes for Warp 4.52.
// The final IBM convenience pack still reports 4.50 to command shells.
const (
    warpMajor = 20
    warpMinor = 45
)

// dcwaProcess identifies one child for DosWaitChild. The DCWW wait flags
// are shared by the process, thread and queue APIs in BSEDOS.H.
const (
    dcwaProcess = 0 // DCWA_PROCESS
    dcwwWait    = 0 // DCWW_WAIT
    dcwwNoWait  = 1 // DCWW_NOWAIT
)

// qsvMaxPathLength and related selectors index the one-based DosQuerySysInfo table.
// The virtual machine supplies the limits and version independently of the host.
const (
    qsvMaxPathLength       = 1  // QSV_MAX_PATH_LENGTH
    qsvMaxTextSessions     = 2  // QSV_MAX_TEXT_SESSIONS
    qsvMaxPMSessions       = 3  // QSV_MAX_PM_SESSIONS
    qsvMaxVDMSessions      = 4  // QSV_MAX_VDM_SESSIONS
    qsvBootDrive           = 5  // QSV_BOOT_DRIVE
    qsvDynPriVariation     = 6  // QSV_DYN_PRI_VARIATION
    qsvMaxWait             = 7  // QSV_MAX_WAIT
    qsvMinSlice            = 8  // QSV_MIN_SLICE
    qsvMaxSlice            = 9  // QSV_MAX_SLICE
    qsvPageSize            = 10 // QSV_PAGE_SIZE
    qsvVersionMajor        = 11 // QSV_VERSION_MAJOR
    qsvVersionMinor        = 12 // QSV_VERSION_MINOR
    qsvMSCount             = 14 // QSV_MS_COUNT
    qsvTimeLow             = 15 // QSV_TIME_LOW
    qsvTimeHigh            = 16 // QSV_TIME_HIGH
    qsvTotPhysMem          = 17 // QSV_TOTPHYSMEM
    qsvTotResMem           = 18 // QSV_TOTRESMEM
    qsvTotAvailMem         = 19 // QSV_TOTAVAILMEM
    qsvMaxPrMem            = 20 // QSV_MAXPRMEM
    qsvMaxShMem            = 21 // QSV_MAXSHMEM
    qsvTimerInterval       = 22 // QSV_TIMER_INTERVAL
    qsvMaxCompLength       = 23 // QSV_MAX_COMP_LENGTH
    qsvForegroundFSSession = 24 // QSV_FOREGROUND_FS_SESSION
    qsvForegroundProcess   = 25 // QSV_FOREGROUND_PROCESS
    qsvNumProcessors       = 26 // QSV_NUMPROCESSORS
    qsvMaxHighPrMem        = 27 // QSV_MAXHPRMEM
    qsvMaxHighShMem        = 28 // QSV_MAXHSHMEM
    qsvMaxProcesses        = 29 // QSV_MAXPROCESSES
    qsvVirtualAddressLimit = 30 // QSV_VIRTUALADDRESSLIMIT
    qsvInt10Enabled        = 31 // QSV_INT10ENABLED
)

// openActionOpenIfExists and related DosOpen flags distinguish creation, access and sharing.
// No guest flag grants write access to a host directory.
const (
    openActionOpenIfExists    = 1      // OPEN_ACTION_OPEN_IF_EXISTS
    openActionReplaceIfExists = 2      // OPEN_ACTION_REPLACE_IF_EXISTS
    openActionCreateIfNew     = 16     // OPEN_ACTION_CREATE_IF_NEW
    openAccessReadOnly        = 0      // OPEN_ACCESS_READONLY
    openAccessWriteOnly       = 1      // OPEN_ACCESS_WRITEONLY
    openAccessReadWrite       = 2      // OPEN_ACCESS_READWRITE
    openShareDenyReadWrite    = 0x10   // OPEN_SHARE_DENYREADWRITE
    openShareDenyWrite        = 0x20   // OPEN_SHARE_DENYWRITE
    openShareDenyRead         = 0x30   // OPEN_SHARE_DENYREAD
    openShareDenyNone         = 0x40   // OPEN_SHARE_DENYNONE
    openFailOnError           = 0x2000 // OPEN_FLAGS_FAIL_ON_ERROR
    openDASD                  = 0x8000 // OPEN_FLAGS_DASD, direct access to a virtual device.
)

// fileExisted and related values report which operation DosOpen performed.
const (
    fileExisted   = 1 // FILE_EXISTED
    fileCreated   = 2 // FILE_CREATED
    fileTruncated = 3 // FILE_TRUNCATED
)

// openShareMask and related fields separate DosOpen modes from result flags.
const (
    openShareMask    = 0x70   // Share mode field.
    openAccessMask   = 7      // Access mode including the reserved third bit.
    fileAccessBits   = 3      // Validated low bits retained by the virtual file.
    fileActionFailed = 0xffff // Invalid action when the requested open failed.
    maxOpenFiles     = 64     // Simultaneous regular handles per virtual drive.
    firstFileHandle  = 3      // Standard input, output and error reserve handles zero through two.
)

// JFS and HPFS are the virtual filesystem identities understood by OS/2.
// FORMAT defaults to 4 KiB for JFS. HPFS allocates individual sectors.
const (
    JFS            = "JFS"
    HPFS           = "HPFS"
    diskBlockBytes = 4096 // Default JFS allocation unit in bytes.
)

// stdinHandle and the two output streams occupy the first OS/2 HFILE
// slots. The file table follows the standard handles.
const (
    stdinHandle         = 0
    stdoutHandle        = 1
    stderrHandle        = 2
    seekFromStart       = 0   // FILE_BEGIN, offset from the first byte.
    seekFromEnd         = 2   // FILE_END, the highest valid seek origin.
    guestCodePage       = 850 // Western European OEM session encoding.
    guestPathBytes      = 260 // CCHMAXPATH including the terminator.
    guestComponentBytes = 255 // CCHMAXPATHCOMP excluding the terminator.
)
