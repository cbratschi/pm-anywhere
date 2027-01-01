package pm

// lxSignature and the following offsets locate little-endian DWORD fields in an LX header.
// Table offsets are relative to the LX header unless explicitly marked as file offsets.
const (
    lxSignature        = 0   // Signature and byte order.
    lxModuleFlags      = 16  // Module type and Presentation Manager flags.
    lxPageCount        = 20  // Number of logical pages.
    lxEntryObject      = 24  // One-based entry object number.
    lxEntryOffset      = 28  // Initial EIP relative to the entry object.
    lxStackObject      = 32  // One-based stack object number.
    lxStackOffset      = 36  // Initial ESP relative to the stack object.
    lxPageSize         = 40  // Logical page size in bytes.
    lxPageShift        = 44  // Shift count for physical page offsets.
    lxObjectTable      = 64  // Object table offset.
    lxObjectCount      = 68  // Number of objects.
    lxPageTable        = 72  // Object page map offset.
    lxResourceTable    = 80  // Resource table offset.
    lxResourceCount    = 84  // Number of resource records.
    lxResidentNames    = 88  // Resident name table offset.
    lxEntryTable       = 92  // Export entry table offset.
    lxFixupPages       = 104 // Page offsets into the fixup record table.
    lxFixupRecords     = 108 // Fixup record table offset.
    lxImportModules    = 112 // Imported module name table offset.
    lxImportCount      = 116 // Number of imported modules.
    lxImportProcedures = 120 // Imported procedure name table offset.
    lxDataPages        = 128 // File offset of the data pages.
    lxNonresidentNames = 136 // File offset of the nonresident name table.
    lxNonresidentSize  = 140 // Nonresident name table size in bytes.
)

// lxLittleEndian and related format constants apply to both program modules and font resources.
const (
    lxLittleEndian   = 0x584c // LX signature followed by two zero byte-order markers.
    lxInternalDone   = 0x0010 // Internal fixups applied at the preferred object addresses.
    lxDLLFlag        = 0x8000 // Module is a dynamic link library.
    lxResourceObject = 0x0008 // OBJRSRC in the LX object flags.
    lxObjectBytes    = 24     // Bytes per object table entry.
    lxPageEntryBytes = 8      // Bytes per object page map entry.
    lxZeroPage       = 3      // Page initialized with zeroes and no physical data.
)
