package pm

// pmAnchor and pmQueue are the virtual HAB and HMQ for a PM session.
// hwndObject and hwndDesktop are the OS/2 object and desktop windows.
const (
    pmAnchor          = 16
    pmQueue           = 17
    hwndObject        = 2   // HWND_OBJECT
    maxQueuedMessages = 256 // Bound pending events before returning to guest code.
)
