package pm

// wsClipChildren prevents implicit propagation to child windows. An explicit
// TRUE in the PM API still requests a recursive update.
const wsClipChildren = 0x20000000 // WS_CLIPCHILDREN
