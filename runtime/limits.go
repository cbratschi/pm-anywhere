package pm

import "math"

// logicalDPI defines the guest display. Limit host control surfaces to four
// times the guest density on each axis to bound raster memory.
const (
    logicalDPI    = 96
    maxControlDPI = 4 * logicalDPI
)

// maxSurfaceAxis bounds a single logical dimension or drawing span, in pixels.
// Area limits cap temporary storage separately so a valid width cannot exhaust the renderer.
const (
    maxSurfaceAxis   = 8192       // Maximum width or height of a drawable surface.
    maxSurfacePixels = 16_000_000 // Source bitmap or blit area in pixels.
    maxControlPixels = 4_000_000  // Control backing store or imported pixel buffer.
    maxWindowMarks   = 1024       // Retained drawing operations per window.
    maxSessionMarks  = 4096       // Retained drawing operations per presentation.
)

// maxLXPages and related bounds limit guest-controlled table counts before allocation.
// The application loader and font resource reader use the same LX limits.
const (
    maxLXPages     = 8192 // Logical pages in an LX module.
    maxLXObjects   = 256  // Objects in an LX module.
    maxLXResources = 4096 // Entries in a resource table.
    maxLXImports   = 1024 // Entries in an imported module table.
)

// maxWorkerThreads is the number of stack slots in the guest address arena.
// The process also owns its initial PM or console thread.
const maxWorkerThreads = 16

// workerOverhead and the other memory layout constants are measured in guest bytes.
const (
    workerOverhead     = 2 * page // Two reserved pages per worker in addition to its stack.
    minWorkerStack     = 16 << 10 // Minimum worker stack before rounding up to a page.
    frameScratchSize   = page     // Storage reserved for frame layout and window positions.
    notificationStride = 64       // Space for one nested drawing or control notification.
)

// wordBits and wordMask describe the packed 16-bit halves of an OS/2 message parameter.
// Mask before shifting when the underlying coordinate can be negative.
const (
    wordBits = 16             // Bits in a USHORT.
    wordMask = math.MaxUint16 // Low word of a packed 32-bit value.
    rgbMask  = 0x00ffffff     // Red, green and blue channels without palette flags.
)

// maxFrameButtons and the other UI bounds limit storage for guest controls.
// The toolbar dimensions and offsets are in logical pixels.
const (
    maxStatusHeight   = 128  // Pels reserved for a frame's bottom strip before client layout.
    maxFrameButtons   = 128  // Number of toolbar buttons per frame.
    maxButtonWidth    = 512  // Width of a single toolbar button.
    maxButtonHeight   = 256  // Height of a single toolbar button.
    maxButtonBottom   = 128  // Distance of a button from the toolbar baseline.
    maxDialogChildren = 512  // Children in one dialog template.
    maxMappedPoints   = 4096 // Bound the work of one PM coordinate conversion.
    maxWindowPointers = 256  // Custom mouse pointers per session.
    maxWindowLabels   = 512  // Retained WinDrawText labels.
    maxBookPages      = 256  // Notebook pages per control.
    maxTabWidth       = 512  // Requested tab width in logical pixels.
    maxTabHeight      = 128  // Requested tab height in logical pixels.
)

// maxContainerItems bounds record and field arrays in one container.
// Allocation checks run before multiplying the record stride by the count.
const (
    maxContainerItems  = 4096     // Records or fields in a single list.
    maxContainerBlocks = 256      // Concurrent backing allocations per container.
    maxRecordStride    = 64 << 10 // Maximum bytes per entry including guest data.
    maxContainerBytes  = 4 << 20  // Maximum bytes in one allocation.
    maxContainerGap    = 256      // Maximum line spacing or indentation in logical pixels.
)

// maxBitmaps and the display list limits bound resident and copied image storage.
const (
    maxBitmaps       = 128       // Resident bitmap handles.
    maxPictures      = 128       // Retained image draws.
    maxPicturePixels = 8_000_000 // Total pixels in retained images.
)

// wordBytes and dwordBytes are OS/2 ABI widths, independent of host pointer size.
const (
    byteBits   = 8                   // Bits in one packed guest byte.
    wordBytes  = wordBits / byteBits // USHORT, including 16-bit selectors.
    dwordBits  = 2 * wordBits        // Bit width of ULONG and signed LONG.
    dwordMask  = math.MaxUint32      // All bits in a guest ULONG.
    byteMask   = math.MaxUint8       // Low byte of a guest value.
    dwordBytes = 2 * wordBytes       // ULONG and flat guest pointers.
)
