package pm

// maxSemaphores applies independently to event and recursive mutex tables.
// The timer bound limits scheduled notifications against those events.
const (
    maxSemaphores  = 1024
    maxEventTimers = 256
    semImmediate   = 0          // SEM_IMMEDIATE_RETURN in milliseconds.
    semIndefinite  = 0xffffffff // SEM_INDEFINITE_WAIT has no expiration.
)
