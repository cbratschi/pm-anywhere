//go:build !js

package pm

import "sync"

// hookMissingPages combines the three missing-memory notifications from
// Unicorn 2. The callback returns true only after mapping a permitted page.
const (
    hookMissingRead          = 1 << 4 // UC_HOOK_MEM_READ_UNMAPPED.
    hookMissingWrite         = 1 << 5 // UC_HOOK_MEM_WRITE_UNMAPPED.
    hookMissingFetch         = 1 << 6 // UC_HOOK_MEM_FETCH_UNMAPPED.
    hookMissingPages         = hookMissingRead | hookMissingWrite | hookMissingFetch
    resumeAccess     uintptr = 1 // Tell Unicorn to retry the memory operation.
    rejectAccess     uintptr = 0 // Leave the fault for the process CPU.
)

// installPageHandler attaches the host callback. The registry associates
// engine handles with Go functions without passing pointers to foreign code.
var (
    installPageHandler func(uintptr) int32
    pageHandlers       sync.Map // Engine handle to func(int) bool for a page-aligned guest address.
)

// supplyPage dispatches a native memory fault to the owning processor.
// Reject unknown engines and addresses outside the virtual machine before
// converting the full-width host argument to a guest page address.
func supplyPage(handle, address uintptr) uintptr {
    raw, ok := pageHandlers.Load(handle)

    if !ok || address >= virtualAddressLimit {
        return rejectAccess
    }

    install := raw.(func(int) bool)
    base := int(address) & -page

    if !install(base) {
        return rejectAccess
    }

    return resumeAccess
}
