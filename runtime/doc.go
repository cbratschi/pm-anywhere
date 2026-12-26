// Package pm runs 32-bit OS/2 LX executables in a private x86 address space.
//
// # Lifecycle
//
// Use Load to inspect resource and import tables without initializing a CPU.
// To execute a program, call New, arrange for Machine.Close, copy selected input
// files into Machine.Drive and call Machine.Run. The only process-visible paths
// belong to the private C: drive or mounted read-only snapshots. Provide a Choose callback for WinFileDlg.
//
// A console guest typically runs to completion and leaves its output in
// Machine.Console. A PM guest yields when it asks for a message and its queue
// is empty. Inspect the embedded Presentation, then call Machine.Command,
// Machine.Resize or Machine.Quit. Each method runs until the next yield, exit
// or error. Guest window procedures can call other procedures synchronously.
// The host must serialize calls to each Machine.
//
// # Execution boundary
//
// Guest instructions run in Unicorn. LX import fixups target a table of INT3
// stubs. The runtime decodes OS/2 stack arguments, calls a Go implementation,
// writes the return value to EAX and resumes the guest. Unsupported calls and
// exhausted execution budgets end the session with an error.
//
// The private drive, size limits and emulated CPU reduce host exposure. This
// prototype has no additional OS-level isolation for untrusted binaries.
package pm
