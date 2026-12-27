package pm

// qwpProc and qwsID are reserved negative offsets in flat OS/2 guest arguments.
// Keep these unsigned like qwlStyle and separate from internal presentation keys.
const (
    qwpProc = 0xfffffffd // QWP_PFNWP, read-only procedure address.
    qwsID   = 0xffffffff // QWS_ID, the 16-bit child identifier.
)

// maxClassBytes bounds a guest instance to one 64 KiB segment. The per-frame
// budget includes space reserved for future writes so many small controls
// cannot exceed the same memory bound. These are sandbox limits.
const (
    maxClassBytes = tileBytes
    maxFieldBytes = 4 << 20
)

// systemFieldBytes covers built-in controls from QWL_USER through the last
// documented frame pointer QWL_PSTATBLK, inclusive of the pointer itself.
const systemFieldBytes = 0x50 + dwordBytes
