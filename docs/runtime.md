# Embedding PM Anywhere

The public Go package lives at `pmanywhere/runtime` and its package name is `pm`. It has no dependency on Tk. The native desktop, browser, console launcher and tests all use the same machine API.

## Preserve the guest interface

Implement PM and GPI calls and render the controls, text, layout and artwork requested by the executable. Keep application commands in guest code. Do not add host actions to the guest toolbar, menu bar or client area. Put PM Anywhere features such as drive mounting and imports in the macOS application menu or, on other hosts, the system menu. Test changes with the original binary on both hosts.

## Starting a program

```go
// runViewer opens the first bitmap and requests a clean shutdown at idle.
func runViewer() error {
    name, exe, err := program.Read("apps/bitmap.zip", "")

    if err != nil {
        return err
    }

    machine, err := pm.New(name, exe, "C:\\SPIRAL.BMP")

    if err != nil {
        return err
    }

    defer machine.Drive.Close()
    defer machine.Close()

    if _, err := program.Import(machine.Drive, "apps/SPIRAL.BMP"); err != nil {
        return err
    }

    if err := machine.Run(); err != nil {
        return err
    }

    if machine.ExitCode < 0 {
        fmt.Println(machine.Title())

        return machine.Quit()
    }

    fmt.Print(machine.Console())

    return nil
}
```

Import `fmt`, `pmanywhere/program` and `pm "pmanywhere/runtime"`. For a complete host loop, see [desktop.Run](../internal/desktop/desktop.go). The runnable API examples are in [example_test.go](../runtime/example_test.go).

1. **Load.** `program.Read` accepts a user-selected EXE or ZIP and returns an in-memory copy. No archive path is extracted. `pm.Load` can inspect the image without initializing an emulator.
2. **Initialize.** `pm.New` maps the LX objects and process structures. Give it only guest arguments. Import selected input files into `Machine.Drive` before starting. Bitmap Viewer 1.20 expects a full guest path so it can construct the next Open mask.
3. **Run.** `Run` returns when the program exits, waits for a message, or faults. Handle errors first. A nonnegative `ExitCode` is final. An idle guest retains its CPU context and private drive.
4. **Interact.** Read `Title()`, `Menu`, `MenuState(id)`, `Buttons` and `Drawing`. Drain `TakeDialogs()` once. Submit menu IDs through `Command` and new client dimensions through `Resize`. They resume the guest synchronously and return at the next idle or exit boundary.
5. **Close.** `Quit` delivers WM_CLOSE. `Machine.Close` frees CPU memory and saved callback contexts, including on error paths. Keep each machine on one goroutine. The drive owner calls `Drive.Close` after the last machine closes to release temporary native files. The example registers the drive cleanup first because deferred calls run in reverse order.

The `Choose` callback may present virtual filenames or import a user-selected host file. Return the canonical virtual name from `Drive.Put` or an empty string to cancel. Avoid calling `Run` inside this callback. Time spent in the picker is excluded from the guest budget.

### OS/2 REXX and the System Object Model

The [REXX provider](../runtime/rexx_provider.go) maps OS/2 SAA imports to
named procedures in a guest interpreter. Supply the OS/2 `REGINA.DLL` and
its dependencies to `NewWithLibraries`. A program can import procedures by
name or ordinal or query an address with `DosQueryProcAddr`. An explicitly
linked original `REXX.DLL` takes precedence. On an installed drive the
loader searches the guest's `LIBPATH` for the interpreter and its DLLs.
Guest x86 code runs the script and calls back into the application on its
original thread. The loader never searches the host for these libraries.

Regina supplies its own SAA services. With an OS/2 interpreter and no
separate `REXXAPI.DLL`, the [process registry](../runtime/rexx_api.go)
accepts external functions and system exits. Registrations can refer to
guest routines or named DLL exports. Exit queries return the caller's
saved eight bytes of user data. The built-in macrospace is empty and
cannot load macros. A linked service DLL retains its own implementation.

The [REXX utility adapter](../runtime/rexx_util.go) supplies named
`SysIni` and `SysSearchPath` functions when a guest interpreter is present.
An explicitly loaded or installed utility DLL on `LIBPATH` takes precedence.
`SysIni` shares binary values with PM's profile APIs, including embedded
NULs. It can read, write, enumerate names into REXX stem variables and
delete keys or applications. See the [IBM REXX reference](https://www.bitsavers.org/pdf/ibm/pc/os2/OS2_2.x/IBM_OS2_2.0_Technical_Library_1992/S10G-6268-00_OS2_2.0_Procedures_Language_2_REXX_Reference_199203.pdf#page=139).
`SysSearchPath` searches guest environment lists only. Other REXXUTIL
functions still require a guest implementation.

An in-store script can supply source and a tokenized image. If the tokens
belong to another interpreter, the runtime passes the source to Regina.
With only foreign tokens it reports error 3 so the caller can retry with
source. Two null strings keep the macrospace lookup convention.

The [SOM implementation](../runtime/som_classes.go) supports the older
single-inheritance bindings. It provides per-process identifiers, class
registration, object allocation, method and data tokens, parent calls and
overrides. A replaceable callback such as `SOMFree` lives in a writable
guest cell. Static LX fixups and dynamic address queries use the same cell.
The implementation has no dependency on IBM's SOM DLLs. Multiple inheritance,
interface repositories and distributed SOM remain outside this subset.

The [calculator test](../runtime/vx_rexx_test.go) uses private copies of
`CALC.EXE` from the VX-REXX example, `VROBJ.DLL` 2.1d, `REGINA.DLL` 3.9.7,
`LIBCN0.DLL` and `GCC1.DLL`. Set `PMANYWHERE_TEST_VXREXX` to the directory
containing these five files. The tests check the displayed results, all
23 keys, shutdown, and source and token execution on the two CPU adapters.

```sh
go test ./runtime -run 'TestReginaInStore|TestVXREXXCalculator'
GOOS=js GOARCH=wasm go test -exec "node $PWD/scripts/wasm-exec.cjs" ./runtime -run 'TestReginaInStore|TestVXREXXCalculator'
```

In a checkout, placing the files in `release/guest/vxcalc` enables
`sh examples/run.sh vxcalc`. The optional `--web` route also needs a
prepared private offline page. The public demo and packages omit the
calculator, interpreter and supporting libraries.

The [desktop tools test](../runtime/desktop_tools_test.go) reads
`pmhexed.zip`, `hexedit2.zip`, `fm2-3_02.zip` and `INIEDIT.EXE` from
`PMANYWHERE_TEST_DESKTOP_TOOLS`. It checks their digests and runs each in a
disposable guest with generated data. Run `TestDesktopTools` with the same
native and WebAssembly commands as the calculator. These private fixtures
exercise document loading, directory navigation, OS/2 profile windows and
shutdown. They stay outside the public packages.

The optional [WarpIN script test](../runtime/warpin_rexx_test.go) uses
`PMANYWHERE_TEST_WARPIN` for WIC 1.0.26, WPIRTL.DLL, WARPIN.HLP, WARPIN.TMF
and PM Cmd as CMD.EXE. Set `PMANYWHERE_TEST_ANPM` to a separate private
directory with `klibccfg_1_0_2_1.exe` and `anpm_1_1_2.exe`. Its `engine`
subdirectory takes the tester's licensed May 1999 Object REXX files
`REXX.DLL`, `REXXCRT.DLL`, `REXXSOM.DLL`, `REXXUTIL.DLL`, `REXX.IMG`,
`REX.MSG` and `REXH.MSG`. The test checks the original file hashes and
installs in memory without host mounts or network access. See the
[installation options and outstanding UI check](os2-checks-1.4.md#warpin-comparison).

```sh
go test -count=1 ./runtime -run '^TestWarpINScriptedInstall$'
GOOS=js GOARCH=wasm go test -count=1 -exec "node $PWD/scripts/wasm-exec.cjs" ./runtime -run '^TestWarpINScriptedInstall$'
```

## Outgoing TCP/IP

Native callers can grant a single guest Internet access with
`pm -internet program.exe` or by calling `Machine.EnableInternet()`
before the first `Run`. The flag is off by default. The two native
[text browser demos](text-browsers.md) pass it automatically unless you use
`-offline`. The launcher does not save it in workspaces, and child machines
do not inherit it. Static
inspection, audit sessions and WebAssembly guests have no transport.
Offline code can still create a virtual descriptor, convert an address
or query the built-in service table.

The [native transport](../runtime/socket_native.go) accepts outgoing
TCP and UDP to public IPv4 endpoints. It asks the host resolver for
absolute DNS names and checks the numeric address again before dialing.
It rejects loopback, private, link-local, shared, multicast, reserved and
directly attached IPv4 ranges, including public addresses on local
interfaces. The filters use the [IANA special-purpose address registry](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry.xhtml).
They cannot determine where a remote proxy forwards data or how a VPN
routes a public address. Only enable access for trusted code. Mount only
files the program may transmit. No incoming listener, raw socket, IPv6,
TLS provider or automatic proxy is available.

The [flat imports](../runtime/socket_abi.go) support `TCPIP32` and the
older `SO32DLL` and `TCP32DLL` layouts. The transport uses one remote
peer per socket. UDP can select its peer on the first `sendto`.
The libraries implement initialization, error reporting, connection setup,
send, receive, shutdown, name and address conversion, and local protocol
and service tables. The older `SO32DLL.select` and `TCPIP32.os2_select`
[use arrays of handles](../runtime/socket_select.go). `FIONBIO` enables
asynchronous connect and receive readiness. `FIONREAD` reports buffered
input. A short stream read preserves the remaining bytes. A write can
still yield while its data reaches the host socket. Transfers accept zero
flags. The runtime limits each process to 64 descriptors, each stream
operation to 64 KiB and each UDP payload to 65,507 bytes. Each DNS lookup,
connection, read or write has a 30-second timeout.

[Pending calls](../runtime/socket_wait.go) save their continuation on the
guest thread. Only copied data and host connections cross to an I/O
goroutine. The emulator rechecks output buffers on resumption and keeps
errors and network database records private to the calling thread.
Console hosts can resume pending network calls and timed muxwaits while
`ConsoleIOWaiting()` is true, using `WakeDelay()` and `Run()`. Interactive
VIO sessions use `TerminalKey` with a zero key on timer wakeups. PM workers
use the normal timer path. A nested callback cannot suspend a second caller on the same CPU
context. Closing a descriptor interrupts its pending operations. Closing
the guest releases the connections without waiting on the server.

The main thread of a windowed VIO program can return a busy screen while
it computes. With interactive scheduling enabled, use `TerminalWakeDelay`
and pass a zero key to `TerminalKey` on the next turn. A synchronous
command session can continue through multiple CPU slices under the same
batch deadline and dispatch budget. PM callbacks, workers,
child tools and exit handlers keep their own limits. `DosDupHandle` can
redirect a standard descriptor to an open virtual file, save console output
under another number and restore it later. File aliases share the seek
position and locks. Each alias has its own mutable handle flags. Only the
last close of a writable open file can signal completed output.

See [the Pascal samples](pascal.md#tcpip-examples) for a native browser
and an offline VIO check. For optional [echo tests](../runtime/socket_test.go)
set `PMANYWHERE_TEST_ECHOCLNT` and `PMANYWHERE_TEST_ECHOC1ST` to their
respective unmodified [IBM Toolkit executables](https://github.com/bitwiseworks/os2tk45/tree/c0ec7250eded133e9152416a7ae8906c319f7dd6/samples/tcpiptk/echosamp/echoclnt).
Set `PMANYWHERE_TEST_PMHTTP` to a locally compiled `PMHTTP.EXE` for
[direct, proxy and stalled-server tests](../runtime/http_probe_test.go).
These tests use private in-memory peers. Keep the binaries out of Git.

Before claiming OS/2 parity, compare both echo clients on an isolated
OS/2 system with a controlled echo server. Check the UDP source address,
port and length, errors on double close, and output at end of input.
Test NetCheck on the old and new socket libraries. In PM HTTP, compare
an HTTP/1.0 page with a relative link, then Back, an explicit proxy,
Help while waiting and closing during an incomplete response.

## Execution path

The [architecture overview](architecture.svg) follows an executable into a private session. The [Afterglow sequence diagram](paint-path.svg) follows one mouse movement through the window procedure and back to the host. In the bundled `COAST.EXE`, `PMWIN.743` resolves to `WinFillRect`. Run `./pm -apis web/demos/pascal/COAST.EXE` in an extracted Unix package, or `.\examples\pm.cmd -apis web\demos\pascal\COAST.EXE` in PowerShell, to inspect its other imports.

The first `Machine.Run` call gives a Presentation Manager application ten seconds to reach its first wait. The LX header identifies a windowed application with the `WINDOWAPI` flag. A standard frame can create a directory tree and draw its contents during that call. Startup still has a limit of 12,000 dispatch iterations. A guest that builds its own frame with `WinCreateWindow` uses the [manual frame limits](#pmview-pro) described below.

Later input starts with a three-second allowance. An event that opens a new page of controls can take as long as the initial frame. For example, File Browser creates child windows when you enter `about:settings(general)` in the address field. The first `WinCreateWindow` or `WinCreateStdWindow` in the event adds seven seconds. Nested callbacks and all subsequent controls share that deadline and the original call budget. The reserve expires with the event. Text programs, child tools and sessions with `LaunchProfile.TimedJobs` receive no window reserve. Authorizing a helper leaves the parent’s ordinary input limits in place.

| File | Responsibility |
| --- | --- |
| [program/read.go](../program/read.go) | Open an explicitly selected host file and select a single EXE member |
| [runtime/lx.go](../runtime/lx.go) | Validate LX objects, resources, page maps, iterated pages, entry bundles, named imports and ordinal relocations |
| [runtime/exepack.go](../runtime/exepack.go) | Expand one compressed page, including overlapping backreferences |
| [runtime/cpu.go](../runtime/cpu.go) | Construct x86 descriptors and build OS/2 startup memory |
| [runtime/link.go](../runtime/link.go) | Link guest DLLs and assign guest addresses to unresolved system references |
| [runtime/ordinals.go](../runtime/ordinals.go) and [imports.go](../runtime/imports.go) | Register each 32-bit system export, bind it once, and validate the guest trap address |
| [runtime/machine.go](../runtime/machine.go) | Execute guest code, call the selected adapter, and save nested procedure state |
| [runtime/worker.go](../runtime/worker.go) | Schedule bounded guest workers at PM idle points |
| [runtime/browser.go](../runtime/browser.go) | Collect PMApp text, pointer copies, address and status and dispatch input |
| [runtime/mount.go](../runtime/mount.go) | Validate and install drive snapshots with host-selected access |
| [runtime/doscalls.go](../runtime/doscalls.go) | Resolve virtual module handles and dynamic procedure requests |
| [runtime/dos_files.go](../runtime/dos_files.go), [dos_io.go](../runtime/dos_io.go), and [dos_memory.go](../runtime/dos_memory.go) | Translate DOS file, stream, and memory calls into operations on the current session |
| [runtime/drive.go](../runtime/drive.go) | Resolve virtual names, enforce limits and maintain per-handle seek offsets |
| [runtime/pm.go](../runtime/pm.go), [pm_queue.go](../runtime/pm_queue.go) and [pm_messages_api.go](../runtime/pm_messages_api.go) | Keep presentation state, filter queued messages and deliver them to the guest |
| [runtime/pm_window_data.go](../runtime/pm_window_data.go) and [pm_update.go](../runtime/pm_update.go) | Store window data and track which parts of each window need painting |
| [runtime/bitmap.go](../runtime/bitmap.go) | Decode bitmap information headers, palettes and pixel buffers |
| [runtime/segmented.go](../runtime/segmented.go) | Decode far Pascal calls for DOS, VIO, KBD, MOU and MON in an LX process |
| [runtime/cpu_js.go](../runtime/cpu_js.go) | Bridge a Go WebAssembly process to Unicorn.js |
| [cmd/wasm](../cmd/wasm/) | Handle browser events and transfer PM state and changed pixels |
| [internal/chrome](../internal/chrome/) | Rasterize the same controls for the desktop and the browser at device resolution |
| [internal/desktop](../internal/desktop) | Present the frame and convert host input to guest events |

An imported call reaches a two-byte INT3 and RET stub. The runtime resolves the address, reads the OS/2 argument block in one transfer and puts the result in EAX. A synchronous window callback saves and restores the interrupted processor state. Each nesting depth reuses its own saved context. A blocking queue call can retry the same stub when input arrives. A nested window procedure keeps its guest stack while the host waits for input.

`WinGetMsg` and `WinPeekMsg` select the first queued message addressed to
the requested HWND or a descendant. A null HWND accepts any destination,
including a post to the queue itself. The ULONG message bounds are inclusive.
Two zeroes allow every ID, and reversed bounds exclude an interval. Skipped
messages keep their original order. Mouse capture determines the target of
a pending physical release at retrieval time. It leaves an application's
explicitly posted release addressed to its original window.

A successful peek records the selected post's desktop coordinates and
millisecond timestamp in `QMSG.ptl` and `QMSG.time`, even with `PM_NOREMOVE`.
`WinQueryMsgPos` and `WinQueryMsgTime` retain this sample across an empty
poll. `WinGetMsg` removes the match and returns false for `WM_QUIT`.
`WinPeekMsg` reports a matching quit like any other message. `WinWaitMsg`
waits for a matching post since the last inspection without consuming it.
Posts in the same millisecond have distinct positions in the queue. See the
IBM Toolkit `PM2.INF` topics 1078, 1682 and 3548 and `PM3.INF` topic 4772.

The Windows renderer retains the source Direct2D texture while resizing. Direct2D and the GDI fallback share a top-down Windows bitmap. The renderer reuses this storage for equal source dimensions. This also avoids missing scan lines when GDI rejects a buffer that spans multiple allocations. If Windows cannot allocate the bitmap, Tk can still display the image. Set `PMANYWHERE_RENDER_TRACE=1` for backend diagnostics. Other desktop hosts use Tk photos. The browser reuses a Canvas backing buffer and changes the scale with a CSS transform. The browser decides whether to use hardware composition. Geometry changes are coalesced before crossing into guest code. The guest chooses the drawing rectangle. The host converts the bottom-left PM origin to top-left coordinates.

For browser uploads, the [Wasm adapter](../cmd/wasm/view_js.go) copies packed pixels with straight alpha directly into a browser-owned array. It can do the same for opaque RGBA frames because premultiplication leaves opaque colors unchanged. Crops with padding, translucent premultiplied images and other color models go through Go's image conversion. The browser never retains a pointer to guest or Go memory.

A guest can move an image window without sending any new pixels. Before returning control to the host, the [bitmap code](../runtime/bitmap.go) checks the final parent offsets and client height. A move updates the positions of the retained image and its selection together. They keep their pixel buffers. A filter can also draw into the document during dialog initialization. A newly suspended window displays that first preview before showing the dialog.

## Browser scheduling

The [Wasm bridge](../web/wasm.js) binds the high-frequency memory, register and execution calls to typed imports. It looks up the current engine on every call and recreates memory views for each transfer. Both heaps can grow. Use this loader for the desktop, the Pascal compiler and the [Node test runner](../scripts/wasm-exec.cjs).

When an original application uses a secondary PM frame, its message loop can be ready for the next click while a worker is still computing. [The frame scheduler](../runtime/frame_work.go) saves a worker at a safe boundary, restores the UI thread and gives input priority. PMView can then show the file names while it decodes thumbnails. A synchronous callback still has to finish before the host replaces the previous frame. Each turn shares the same deadline and call budget. The browser can service a message between turns. It cannot interrupt an x86 call already in progress.

The desktop moves the frame during a resize drag. It sends the client size when the pointer pauses for 120 ms, on release, on cancellation or on focus loss. When a dialog closes, the host measures the restored owner and avoids forwarding the temporary dialog geometry. The application still determines the pixels after a resize.

On the first PMView launch, an [unpack worker](../web/unpack.js) checks the trial archive and prepares its files while the session starts. The open desktop reuses that result for the same archive in memory. Each guest receives its own files and private drive. If the worker cannot start, the session can verify and unpack the original installer itself. See the [measurements](performance.md) for the difference between first launch, repeat launch and file scanning.

## Multiple processors in one OS/2 process

Native sessions use the smaller of the logical CPU count and Go's `GOMAXPROCS`, up to 16 processors in the worker stack arena. Browser desktops with Web Workers use the reported `navigator.hardwareConcurrency`, capped at four to limit the memory needed by separate Wasm heaps. Hosts without worker support use one processor. Engines start on demand. A native `pm -cpus 4 APP.EXE` requests four processors and `-cpus 1` runs serially. In Go, call `m.SetProcessors(n)` before the first `Run` to override the default. [Try the Pascal examples](performance.md#run-the-same-os2-program-on-multiple-cpus).

OS/2 programs often gave the PM thread a small job. It read messages, updated the window and handed longer tasks to workers. With the system's single input queue, spending too long in a window procedure could stall input for other programs. The [PMApp example](../examples/pascal/PMTHREAD.PAS) uses that pattern. Only the owner draws. Workers send progress and results with `WinPostMsg`.

1. **Find work.** `DosCreateThread` queues a thread. At a message wait, event wait or explicit join, the [scheduler](../runtime/worker.go) can run its peers. A short code path stays on the process CPU. After 2,048 instructions without an import, a worker can run alongside a peer. Applications with manually assembled PM frames use a longer probe of 65,536 instructions to avoid breaking up short paint and layout operations.
2. **Run the workers.** The [native pool](../runtime/processor_pool_native.go) and [browser pool](../runtime/processor_pool_js.go) use isolated Unicorn engines. The process CPU waits while the engines execute. Each starts with its thread's registers and takes [private copies](../runtime/worker_pages.go) of guest pages. Import stubs and guest code keep their permissions. A worker can reload `FS` and still address its own thread information block. On the web, [worker messages](../web/processors.js) carry page snapshots and CPU state. The browser can process UI events while the owner waits. A missing page can require another round trip.
3. **Check shared memory.** Before committing a worker’s writes, the scheduler compares its snapshots of writable pages against the process image, including pages the worker only read. Read-only mappings stay fixed throughout the group. If an earlier worker changed one of those pages, the later worker retries from its saved registers on the process CPU. Separate fields on the same page can cause a retry. A repeated conflict at the same instruction keeps that worker on the process CPU there. Unavailable mappings and oversized working sets also fall back to the original engine.
4. **Return to PM.** Imports, callbacks and OS/2 handle tables remain under one owner. The process CPU dispatches each import once. A long turn rotates behind other waiting threads. Retries share the existing instruction, API and wall-clock limits. The desktop checks for input between compute groups when no message matches `WinGetMsg`. Each newly runnable thread gets its first turn before the host can switch documents. A wake advances at least one worker even if the PM owner has already used the eight-millisecond input slice. A single guest call can still take longer.

`DosQuerySysInfo(QSV_NUMPROCESSORS)` reports the configured count. `DosPerfSysCall` can return one `CPUUTIL` record per processor. These are virtual counters. Read `m.ParallelStats()` between host calls to inspect accepted turns, replays and the overlap in host wall time. A host scheduler can pause a worker during that interval, so use operating system CPU accounting to check physical parallelism.

**Limits.** Memory changes become visible between turns. Programs that spin on a live shared word, rely on exact instruction interleaving or require kernel SMP services can behave differently. A single hot thread cannot occupy several engines. Child tools inherit the parent's processor count. Device I/O, unsupported page accesses, failed worker startup and unsafe turns fall back to the process CPU. A synchronous browser call that cannot yield stays on its owner. A blocking window procedure can still stall input.

The [mutex implementation](../runtime/mutex.go) records the owning process,
thread and recursive request count for `DosQueryMutexSem`. The last release
passes ownership to the first waiting worker whose deadline has not expired.
If the owner exits, waiters receive `ERROR_SEM_OWNER_DIED` and the query can
still identify the former owner. On the main thread a blocking request can
run a ready peer. Named mutexes are local to one emulated process.

## From executable to browser controls

The launcher fetches the runtime and the optional [demo assets](../web/demos/README.md). `program.BitmapArray` writes BA headers with file-relative pixel offsets and an offset to the next member. Both hosts put that array in `C:\GALLERY.BMP` alongside the two original files.

[WinCreateMenu and WinLoadMenu](../runtime/pm_system.go) use the same packed
[menu decoder](../runtime/menu.go). The Warp PM Programming Reference,
volume 2, chapter 31 describes a 16-bit length and version. Version 1 adds
a presentation parameter offset. Each nested template has its own byte
extent and code page. The active FID_MENU follows the live frame child
when a bar is replaced or temporarily moved to the object window.

The browser [menu adapter](../web/menus.js) reads the decoded RT_MENU. The [caption adapter](../web/chrome.js) requests shared artwork at device resolution. The [application loop](../web/app.js) translates lower-left toolbar coordinates, obtains bitmap resources from the guest and forwards input. For example Bitmap Viewer asks for three 25-pixel buttons at x = 6, 41 and 66. The right arrow issues WM_COMMAND 202. Guest code reads the second member and changes the enabled state. The host paints the new buffer at the requested destination.

Each fatal runtime diagnostic preserves the guest name, raw failure and last OS/2 call if available. The last call can help locate a fault without proving its cause. Release the machine after a fatal error. The browser also replaces the Unicorn module after a trap because linear memory can be unusable even for a new guest.

## File Browser and mounted folders

A: and B: are empty removable devices. Their drive types identify a 3½-inch and a 5¼-inch diskette drive respectively. Opening a disk without media returns `ERROR_NOT_READY`. C: is a virtual JFS volume by default. D: through Z: are available for snapshots.

### Unicode volume names

[OS/2 JFS](https://en.ecomstation.ru/showarticle.php?id=94) stores names
in Unicode. PM Anywhere follows that distinction between storage and a
program's code page on both native and web drives. `DosQueryFSAttach`
reports JFS by default. The guest sees 4 KiB allocation blocks with
512-byte sectors, following the [IBM JFS default](https://retro.kab00m.ru/Operating%20Systems/OS2/eCS%201.00/CD2/ecs/books/WSeb-sg245393.pdf#page=163).
Use `-filesystem HPFS` or `?filesystem=hpfs` for HPFS identity and
512-byte allocation units. Both choices share the same name handling,
metadata and permissions. Changing the choice leaves all stored files in
place. Neither choice formats a disk, reads disk images or runs a journal.

The [volume key](../internal/drivequota/paths.go) uses NFC and simple Unicode
uppercase. A decomposed host accent and its precomposed form resolve to
the same key. Mounts reject collisions before installing any entries.
The native synchronizer keeps the host's exact spelling and verifies its
identity separately. Host tools can import, persist and export names such
as `東京.TXT` even when the current guest cannot encode them.

[DosQueryCp](https://www.edm2.com/index.php/DosQueryCp) returns the
current process code page followed by the prepared pages, CP850 and CP437.
[DosSetProcessCp](https://www.edm2.com/index.php/PMGuide_-_Appendices)
selects one for the calling process. The PM queue and VIO display stay
independent. A process starts on CP850. Executable and DLL paths must fit
the startup encoding. File contents and EA bytes never pass through name
conversion.

The [filename converter](../runtime/path_encoding.go) counts bytes for DOS
buffers. If the uppercase form cannot be encoded, a representable lowercase
form that resolves to the same key can still reopen the file. For example,
byte `E3` opens `Ò.TXT` on CP850 and `π.TXT` on CP437. Directory searches
and file pickers omit names that cannot round-trip. They never substitute a
wildcard. On an OS/2 or eCS VM, compare a mixed directory on JFS under both
prepared pages, changing pages during a search. Check the spelling of pi,
the handling of unrepresentable names, exact buffer sizes and
`WinFileDlg` choices with an independent PM queue code page.

The macOS application menu and the system menu on other hosts offer **Drives…** and **Import…** whenever a session has a virtual drive. The native host takes a snapshot of a folder chosen by the user. The web adapter sends relative paths and file bytes from the directory picker. `m.Mount` validates the snapshot before changing the mask. It cannot mount over an existing volume, open the new drive, simulate a keystroke or refresh the guest tree. For a read-only mount before startup, use `program.Snapshot` and `m.Drive.Mount`. Only the host can request a writable virtual copy through `m.Drive.MountMode`. The [native workspace](#native-persistent-profiles) handles synchronization separately. Pass the initial path on the guest command line. After startup navigate with the guest’s own controls. `m.EnterAddress` is an explicit automation operation.

`DosCreateThread` queues a worker. The scheduler can run it when a thread waits for a message, an event or another thread to exit. The runtime saves the main thread, maps a bounded stack and switches FS to the worker's thread information block. It restores the main thread on worker exit. The worker shares the guest heap, files, window handles and execution budget. A blocking `WinGetMsg` or `WinWaitMsg` saves the worker's CPU context. A matching post to the corresponding presentation queue makes it runnable again.

`DosSleep` applies to its caller. A sleeping main thread gives ready workers
a turn, including inside a window procedure receiving a synchronous message.
The sender keeps its saved stack and register state. Zero milliseconds
yields to runnable peers. A worker can yield on a one-millisecond request
up to eight times per turn for short handshakes. Longer waits record the
individual thread's wake time. A later sleep cannot advance that deadline.

`Machine.WakeDelay()` reports pending worker activity. During an interactive
callback, `ResumeDelay()` tells the host when to resume a suspended turn.
VIO input and timer processing use `TerminalWakeDelay()`. The host can paint
and accept input while the guest waits. Each host keeps one outstanding wake.

When a timer and a resize coincide, the worker can invalidate the same queued paint. A sampled trace can make several device and drawing calls per column. A session with a pending sleep scales its call allowance with the client width, up to 262,144 calls within the same three-second deadline. Event timers are polled during execution. Deadlines and finite call budgets still apply.

`WM_UPDATEFRAME` schedules a frame layout pass. The original frame procedure handles `WM_QUERYFRAMECTLCOUNT` and `WM_FORMATFRAME`, updates the client rectangle and appends window positions for the toolbar, status bar and tree. [frame.go](../runtime/frame.go) applies the returned SWP records. `WM_WINDOWPOSCHANGED` lets PMApp compute the group separators. [gpi.go](../runtime/gpi.go) records clipped rectangles, solid lines and dotted connectors for both hosts.

For an active session call `m.Mount(letter, entries)`. File Browser builds its tree on construction. Mounting a drive changes the virtual filesystem only. To rebuild an open tree, use **View → Show tree** in the guest directory's context menu to close and reopen it. Expanding or selecting a node sends `WM_BUTTON1CLICK` to the tree window. No host code enumerates files to populate the tree. The EXE executes its own `DosFindFirst` and `DosFindNext` requests.

`m.Browser()` returns the current PM text, status fields and icon placements. The guest creates a memory presentation space and combines the mask and color planes of its RT_POINTER resources. The runtime tracks the color pass and final GpiWCBitBlt copy. The two renderers reuse the decoded source crop for repeated rows. `m.Click` converts client coordinates to PM coordinates, `m.Scroll` delivers scrollbar messages and `m.EnterAddress` sends Enter to the guest entry field. The host receives a new paint after the guest runs.

### Virtual file metadata

[File status](../runtime/file_status.go) records creation, last access and last write times separately. The guest sees local `FDATE` and `FTIME` fields in two-second steps. Files extracted from supported ZIP archives retain their modification time. Generated files such as `AUTOEXEC.BAT` start at the session clock. A successful transfer updates access time. Writes also update the last write time and archive bit.

Directory searches and file status queries report the data length and allocated size separately. Allocation rounds up to a whole block of the selected file system. Empty files use no data sectors. File status changes validate the dates and attributes before applying them. A zero timestamp leaves the corresponding field unchanged.

The [virtual drive](../runtime/drive.go) keeps packed OS/2 extended attribute lists alongside guest files. File status queries report the list size. [DosEnumAttribute](../runtime/extended_attributes.go) returns names and value lengths by handle or guest path, with a one-based starting index and a caller-supplied byte limit. A move carries the list to the new name. Deleting a file removes the list.

A [native workspace](#native-persistent-profiles) preserves OS/2 metadata across launches. A transient session discards its copy on exit. A direct download copies the file contents. [ZIP export](../program/zip_attributes.go) retains OS/2 EAs using the [Info-ZIP extra field](https://github.com/LuaDist/zip/blob/master/proginfo/extrafld.txt) with ID `0x0009`. The central directory records the uncompressed size. The local field also contains the method, CRC-32 and stored or deflated FEA2LIST. The reader bounds expansion, validates both headers and checks the CRC before the virtual drive validates the original packed records. An invalid list fails the import. EAs never become native executable permissions or host extended attributes.

### Binary OS/2 profiles

The [profile API](../runtime/profile.go) stores the user and system databases
at `C:\OS2\OS2.INI` and `C:\OS2\OS2SYS.INI`. The guest environment exposes
`USER_INI` and `SYSTEM_INI`. A combined query searches the user file first,
then the system file. A combined write updates the user file. Sharing a
virtual drive shares its profile bytes. A new private workspace has its
own settings and cannot edit a different program's workspace implicitly.

On a new drive the user profile contains [five desktop font entries](https://web-docs.gsi.de/~kraemer/COLLECTION/OS2/gg244201.pdf#page=194)
and [control panel values](https://www.bitsavers.org/pdf/ibm/pc/os2/OS2_3.x/G25H-7191-00_OS2_WARP_V3_Presentation_Manager_Programming_Reference_Volume_2_Oct94.pdf#page=988)
from the guest's initial system metrics. The system profile contains the
spool directory, spool count and logical port settings from IBM's
[INISYS.RC example](https://web-docs.gsi.de/~kraemer/COLLECTION/OS2/gg244201.pdf#page=108).
These defaults describe a subset of an OS/2 installation. No printer driver,
physical port or host spooler is connected. A profile write affects later
Prf queries. It does not reconfigure already drawn windows.

Run `sh examples/run.sh pmini` to inspect the profiles. User and System show
the paths returned by [PrfQueryProfile](https://www.edm2.com/os2api/Prf/PrfQueryProfile.html).
To inspect another database, enter its path and choose **Open / create**.
Use **Revert** to return to the current path and discard pending edits.

The [binary codec](../runtime/profile_disk.go) uses the
[documented community layout](https://old-file-viewer.bobpritchett.com/docs/os2-ini-format).
It checks the linked records, absolute offsets, duplicate lengths and
terminated names before writing. Values remain opaque, including embedded
zeros. Unsupported or damaged files cannot be silently converted to a new
profile. The current limits are 4,096 entries, 8 MiB of decoded data and
65,535 bytes per encoded value. Verify interoperability with original
OS/2 tools using the [comparison checklist](os2-checks-1.4.md).

### File Browser system information

`about:system` reads [virtual system values](../runtime/dos_system.go). The native runtime reports host RAM up to the 3 GiB guest address ceiling. The browser reports 64 MiB. Both reserve 16 MiB for the system. Committed pages reduce free physical memory. An uncommitted reservation only consumes address space. The largest private or shared block also depends on the remaining virtual address gaps. `QSV_VIRTUALADDRESSLIMIT` uses MiB, including when the application displays the number as bytes. `QSV_MS_COUNT` counts milliseconds since virtual boot. The two wall-clock fields hold seconds since the Unix epoch.

`about:pm` reads [PM system values](../runtime/metrics.go). Timer availability, cursor and pointer visibility and insert mode reflect session state. Input assignments describe the supported virtual mouse and keyboard. Unsupported settings can read as zero. These pages report the virtual environment independently of the host hardware.

## Text measurement and popup windows

[pmfont](../internal/pmfont/font.go) keeps a CP850 advance table for each logical font size. The runtime resolves inherited `PP_FONTNAMESIZE` and the logical set selected in the current presentation space. `GpiQueryTextBox`, `GpiQueryFontMetrics`, `WinDrawText` and the two renderers share those advances. See the [IBM PM reference for FONTMETRICS](https://www.bitsavers.org/pdf/ibm/pc/os2/OS2_3.x/G25H-7191-00_OS2_WARP_V3_Presentation_Manager_Programming_Reference_Volume_2_Oct94.pdf#page=784) for the field layout. The PM display stays at 96 logical dpi. Host DPI changes the output raster without changing the guest layout.

For a fixed-pitch font request without an explicit match number, the
[logical font selector](../runtime/metrics.go) reads `lMaxBaselineExt`
and `lAveCharWidth` from a complete `FATTRS` record. It measures the
substitute at supported sizes, first matching cell height and then average
advance. A zero leaves the axis unspecified. The search preserves physical
strikes, proportional fonts and requests for outline or transformable fonts.
A subsequent `GpiSetCharBox` can still change the character dimensions.

The [optional importer](../cmd/warpfont/main.go) reads type 1000 resources 300 through 303 from a resource-only LX display DLL. It validates the OS/2 FOCA metrics, converts the first 256 column-major glyphs to row masks and stores both weights and sizes in a private cache. The reader validates the entire family before enabling it. A square 12-pixel em selects the 96 dpi strike and a 15-pixel em selects the 120 dpi strike. Bold requests use `FATTR_SEL_BOLD` or the face name. `GpiQueryFontMetrics` widens the physical font fields into the guest structure while reporting the supported CP850 range.

With that cache, the [outline builder](../internal/pmfont/warp_vector.go) derives stroke placement, weight, round joins and counters from the selected strike. The reconstructed outlines exist only in memory. [Pair positioning](../internal/pmfont/warp_spacing.go) adjusts ink within the first cell of a pair while preserving both advances. The shared painter retains fractional device positions and the process-local font exposes the same offsets through an OpenType `GPOS` table. Explicitly selected fonts keep their own metrics.

Without a private cache, [Workplace Sans](../internal/pmfont/workplace.go) supplies measurements from its embedded EBLC/EBDT bitmaps at the same sizes. At every host scale, the painter uses its scalable outlines and fits them to the selected advances and baseline. Go Regular and Go Mono handle remaining proportional and fixed-pitch requests. The renderer caches masks by metric table, character and fractional position. The Warp 4 frame uses a bold strip from the same painter. Editable text and toolkit controls can still differ from OS/2.

The [font collection](../internal/pmfont/collection.go) can also resolve explicit sfnt faces by family, full name, bold and italic attributes. The first selected family supplies PM's default. For outline faces, advances, vertical metrics and underline placement come from the selected font. A failed selection leaves the last valid set intact. Both hosts establish fonts before starting a guest so the layout and painted glyphs remain in sync.

The native launcher loads the selected files or private cache once. The loopback launcher advertises the selection on the demo manifest response and supplies it to the Wasm module before guest startup. This request requires a custom header, uses a same-origin browser fetch and carries `Cache-Control: no-store`. Any local process able to reach the loopback port could also request the data. Use `-workplace` to disable the endpoint. A static build needs no private files or extra request. See [screen fonts](guide.md#screen-fonts) for installation.

[PM timers](../runtime/window_timer.go) retain their HWND, identifier and deadline. The queue selects eligible timers under the current message filter. Both hosts use the next deadline to wake an idle guest. The application controls when to change an image, show a tip or clear a status line after the pointer leaves.

File Browser uses a memory bitmap for tree icons. On hover it sends several translated `GpiWCBitBlt` calls per tick. The [pointer renderer](../runtime/browser.go) clips the copies to the bitmap and retains each completed frame independently. Both hosts display the resulting guest pixels.

File Browser creates a custom combo containing a `WC_ENTRYFIELD`. Its window procedure draws the border and the `SBMP_COMBODOWN` system glyph. The Address label issues a separate `GpiLine`, which uses the full measured string including its trailing space. The renderer adds no underline on hover. Standard underscoring through `DT_UNDERSCORE`, `CHS_UNDERSCORE` and `FATTR_SEL_UNDERSCORE` follows the font baseline.

[popup.go](../runtime/popup.go) exposes the focused guest desktop child as `BrowserView.Popup`. The original EXE owns the list and its order. Toolbar presses, moves, releases and keys go to the actual guest control. A combo can open on press while a caption in the same strip can wait for release or cancel when the pointer leaves. The host does not issue a command based on the caption. `PopupClick` accepts coordinates relative to the popup's top-left corner. `PopupKey` forwards virtual keys and returns focus to the entry on dismissal. When File Browser hides a popup and later reuses the same window handle, the focus transition schedules a fresh paint before the pointer moves.

For a right-click in Bookmarks, both hosts pass the menu handle and the position within the scrolled menu to `PopupContextAt`. The runtime converts that point to PM coordinates, delivers the secondary button events, and processes any resulting focus changes before sending `WM_CONTEXTMENU`. File Browser builds the context menu and handles its commands. Escape returns to the parent menu. Standard PM popup menu handling remains incomplete.

The [pointer path](../runtime/pointer.go) maps a frame point to the visible descendant or the current capture window. The first drag message carries the original press point. The queued desktop coordinates and time are retained separately from each local message parameter. Releasing capture can post a new motion to a different child. It does not erase an inverted border. Two matching `DB_DESTINVERT` draws restore the original pixels, even if the owner released capture between them. The [client painter](../runtime/client_paint.go) composes the affected text, icons and GPI marks at device density before inversion.

A host pointer query that needs a guest `WM_HITTEST` runs through the [bounded guest loop](../runtime/machine.go). Transparent siblings share one execution limit. A query during a modal wait leaves the interrupted callback suspended. A capture or focus change from inside the guest reuses its active turn. The [hit test checks](../runtime/input_query_test.go) cover idle input, nested waits and fault propagation.

`WM_DESTROY` runs while the window can still inspect its children and release its presentation spaces. The [lifetime checks](../runtime/window_destroy_test.go) also exercise a child removed explicitly during its parent's callback and a detached owned window.

A `BS_USERBUTTON` owner decides what to draw in response to `BN_PAINT`. The [toolbar painter](../runtime/toolbar_surface.go) preserves the guest's fills, bitmap destinations and text runs, including an intentionally blank face. Standard buttons use the same control drawing code inside a dialog and in a toolbar. See the [OS/2 comparison log](os2-checks-1.3.md) for the message and pixel checks that still need a reference machine.

### Guest clipboard and menu tracking

Each [PM clipboard](../runtime/clipboard.go) belongs to one machine. Its
windows and threads can exchange OS/2 data in formats the application
supports. Separate native launches and separate WebAssembly instances keep
independent clipboards. Paste into a host-backed text field can use the
platform's editing bindings. That action leaves the PM clipboard separate
from the host clipboard.

The guest can assign one viewer with `WinSetClipbrdViewer`. The viewer
and data owner may be different windows. A change triggers a single
`WM_DRAWCLIPBOARD` when the opening thread closes the clipboard. The viewer
can then reopen it. Requesting an advertised format sends `WM_RENDERFMT`
to the owner if the data is still missing. A transferred pointer remains
live while any format references it. The application remains responsible
for `CFI_OWNERFREE` data. See [GP30 through GP32](os2-checks-1.3.md#graphics-and-system-interfaces)
for the remaining comparisons, including owner display and termination.

The [menu model](../runtime/context.go) accepts both compiled resources and
guest-created `WC_MENU` windows. `MM_INSERTITEM` links cascades by handle.
The [desktop](../internal/desktop/menus.tcl) and [web](../web/menus.js)
present checked, disabled and default items using the guest's commands.
A conditional cascade executes its default when the caption is selected.
Its arrow opens the submenu. On Aqua, clicks in a non-key popup can change
Tk's native mouse target while the editor retains keyboard focus. The
release handler reasserts the editor before dispatching the command.

## Dialogs, keyboard input and hardware

`Machine.Key` encodes host characters in the queue's code page (CP850 by default or CP437 after `WinSetCp`). The shared [accelerator lookup](../runtime/accelerator.go) checks the dialog client, the frame and the guest-installed queue table in order. Shortcuts can generate `WM_COMMAND`, `WM_SYSCOMMAND` or `WM_HELP`. A disabled matching menu item consumes the key as `WM_NULL`.

`WinTranslateAccel` translates a matching `WM_CHAR` in the caller's `QMSG`. It uses the supplied table, or the window's current table when the handle is null, falling back to the queue table if the window has none. The time, desktop pointer coordinates and reserved field stay intact. An unmatched message is unchanged. The caller decides whether to dispatch the result.

A client that explicitly assigns its frame as owner can send File commands to the frame while the editor receives typing. `Machine.Canvas` combines the client's own GPI output, caret and status bar. Hosts can provide `ChooseSave` for FDS_SAVEAS_DIALOG and use `Drive.CopyFile` for an explicit copy out of virtual C:.

[WinSubstituteStrings](../runtime/pm_substitute.go) handles literal `%%` and
sends `WM_SUBSTITUTESTRING` with a decimal index for each `%0` through `%9`.
A reply is a guest pointer. Each replacement is copied before the next
callback. During dialog creation the dialog procedure can supply text
before `WM_INITDLG` and before PM sizes a child entry field. The 256-character
template limit applies to child strings containing a percent sign. GP38 and
GP39 track the exact limits and the response to a null pointer on OS/2.

Some programs build dialogs at run time. File Browser's Bookmark editor calls `WinCreateStdWindow` with `FCF_DLGBORDER` and creates each control separately. The runtime subtracts frame and title dimensions before the guest lays out the client. The border determines the host frame size. It supplies no control template. The same live child hierarchy drives painting and input in a fixed or resizable client, including standard controls inside custom panels. PM retains each label by handle because static labels can share an ID. `WinProcessDlg` suspends the owner while the client handles commands. `WinDismissDlg` returns the result to the guest, which destroys its own frame.

The top-level modeless dialog loader reads DLGTEMPLATE records, creates the child handles, then delivers WM_INITDLG. A subclass that sets its range with `SBM_SETSCROLLBAR` can keep using the standard scroll bar. Controls that paint their own level meters retain their PM button events and artwork. Standard controls use the same logical rectangles and text in both hosts. Dialog geometry uses a fixed two pixels per dialog unit. [Tab traversal](../runtime/dialog_focus.go) follows visible, enabled PM tab stops and the current notebook page in either direction. A focused push button has a dotted outline. Help retains Tab and Shift+Tab for its own links and Enter follows the selected topic. Nested notebooks remain incomplete.

The themed hosts use the shared [file](../runtime/file_dialog.go),
[font](../runtime/font_dialog.go) and [message](../runtime/message_box.go)
dialogs. The file dialog sees only the virtual drive and explicitly imported
files. In the file list, a single selection updates the file name. Return,
keypad Enter and a double-click confirm it through the same virtual path
checks as the dialog's default button. The font picker loads the chosen
physical face for the preview and returns a reusable PM font match. On
macOS the picker also indexes supported system fonts locally. No system
font files enter the web package.

With `FDS_MULTIPLESEL`, [WinFileDlg](../runtime/file_dialog_list.go) returns
the first selected path in `szFullFile` and a null-terminated array of paths
in display order. The paths refer to the virtual drive. A typed name returns
only the inline path. Cancel leaves the original path intact. The guest calls
`WinFreeFileDlgList` with the array address to release the entire selection.
Passing a single string, an unrelated allocation or a previously freed list
fails without changing guest memory.

### Paint clipping

[Window updates](../runtime/pm_update.go) track damage in the window’s local coordinates. Overlapping invalidations share a queued `WM_PAINT`. Removing the message leaves its region available to `WinQueryUpdateRect` and `WinQueryUpdateRegion`. Validation can remove part of the damage. A new invalidation during a paint belongs to the next paint.

[WinValidateRegion](../runtime/pm_update.go) removes the requested bands
from the pending update without changing the caller's HRGN. A later
invalidation survives another validation using the same stale snapshot.
`WinExcludeUpdateRegion` removes the damaged pixels from a presentation
space's clip. It leaves both the pending paint and the query state intact.
GP33 through GP35 cover descendant coordinates, stale queries, and the
clip's lifetime on OS/2.

A [window presentation space](../runtime/pm_paint.go) has a separate HPS and HWND. Concurrent calls to `WinGetPS` create independent micro presentation spaces. Each starts with the default indexed palette and resolves its initial font through the window's presentation parameters. Released handles can be reused. A change to direct RGB in one space cannot turn a later fill using color index 15 into a nearly black rectangle.

`WinBeginPaint` takes the pending damage. With a null HPS, it borrows a fresh space until `WinEndPaint`. With a supplied HPS, the [paint association](../runtime/clip_window.go) temporarily targets the window, preserving the caller's drawing state, device, selected memory bitmap and saved levels. The application clip, update region and system exclusions remain separate. A fully covered drawing region is empty. An unrestricted drawing region has no mask.

[Window clipping](../runtime/window_clip_flags.go) uses the registered class and window styles or the explicit flags supplied to `WinGetClipPS`. A live PS follows a resize. Moving a sibling [invalidates newly exposed areas](../runtime/window_exposure.go). The compositor clips retained client surfaces to their ancestor windows. A circle fully inside the union of exposed rectangles remains a circle when scaled. The [OS/2 comparison log](os2-checks-1.3.md) tracks immediate drawing over overlapping windows, parent limits, and the exact order of callbacks on real PM.

Ordinary windows and embedded frames share a [sibling order](../runtime/window_services.go). `WinBeginEnumWindows` snapshots the immediate children from front to back. `WinGetNextWindow` signals the end with a null handle and starts the next pass at the top of that snapshot. Pointer input and context menus honor transparent hit results. A subclass can call its saved `WC_STATIC` procedure for the original behavior of a group box or frame. An explicit call to `WinDefWindowProc` still follows the default window rules.

[Dialog traversal](../runtime/dialog_order.go) follows `QW_TOP` and `QW_NEXT` in the same front-to-back order. Templates and stock dialogs place each child behind its predecessor. A `WS_GROUP` marker begins a group of adjacent siblings. Moving a button across the next marker changes which [radio buttons](../runtime/radio.go) it can deselect. `WinEnumDlgItem` resolves a descendant to the immediate child of the dialog. A stale child selects the first child. An invalid dialog reports `PMERR_INVALID_HWND`. The [PM Controls sample](../web/demos/pascal/CONTROLS.PAS) uses PMApp's `SetZOrderBottom` to restore declaration order after creating the controls.

### Window activation and taskbar buttons

When a standard frame activates with no current focus, PM Anywhere sends `WM_ACTIVATE` before focusing the enabled `FID_CLIENT`. A guest procedure can select a different control, clear focus explicitly or destroy the client during that callback. Both hosts honor that decision, including for OpenGL clients.

For a guest request with `SWP_SIZE`, the application can query the updated frame and client rectangles during the size callback. The runtime accounts for frame trim and child scrollbars. The host consumes each pending drawing surface size once. Both hosts allow an explicit initial size smaller than the default tracking minimum. Compare [UI105 and UI106](os2-checks-1.3.md#drawing-services-and-conversions) on OS/2.

A new web session measures and paints its first frame while it is hidden. The desktop shows a busy task button until the guest has a client, its initial theme and its final bounds. A program that opens a dialog during startup can size its owner first. Both windows appear together. A session that finishes starting in the background leaves the current task in front.

When a modeless dialog closes, the runtime delivers `WM_SAVEAPPLICATION` while the original window object is still valid. A synchronous `WinSendMsg` can enter the inactive document and query its sender’s bounds. This lets Editor+ release its calculator and reopen it later. A suspended document keeps a still image of its controls with the caret hidden.

The Windows example scripts call the GUI executable with `-launch`. A [short-lived launcher](../internal/desktop/taskbar_windows.go) starts the same executable with the guest arguments, requests foreground permission for that process and waits for its first input loop, up to five seconds. The script can then exit while the guest keeps running. Opening the executable directly skips the launcher. Windows can [decline activation](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setforegroundwindow), for example when the user switches applications during startup.

A document frame gets one taskbar button. An owned dialog uses a tool window, with its immediate parent disabled until dismissal. Switching to or from host decorations can replace the Win32 window handles. The adapter restores the owner links and taskbar flags on the new handles. The task switcher keeps the document icon while the PM caption follows the guest's own `WM_SETICON` requests, including an explicit clear.

### Control rendering

Fixed PM dialog templates control their own client dimensions. On Windows a modal dialog has its own [Tk interpreter and owned top-level window](../internal/desktop/dialog_windows.go). On macOS a separate [Aqua interpreter and child window](../internal/desktop/dialog_darwin.go) preserve the owner and its editors while the child is active. The disabled owner remains visible at the same position. Dismissing the dialog releases the child and reactivates the immediate owner. Fixed frames retain their resize policy. The portable adapter preserves owner bounds and client images. A modeless window can have an independent frame on the web desktop.

[Control outlines](../runtime/control_layer.go) share the paint order of ordinary GPI fills. The runtime samples curves and slanted edges at the host DPI. Text runs and hit testing retain PM units. The bitmap loader also decodes OS/2 BCA_RLE24 resources, including the Editor+ About logo.

The painter clips dotted focus outlines to the individual checkbox or radio button. A guest subclass or owner can consume `WM_CHAR` before the default procedure selects a sibling. Keyboard navigation and mouse clicks share the guest's focus and selection state. See [radio groups](../runtime/radio.go) and checks UI103 and UI104.

Tk and the browser use one [row painter](../runtime/choice_rows.go) for
ordinary `WC_LISTBOX` text and the open list of a `WC_COMBOBOX`. The adapter
reports the visible rows and any clipped portion of the top row. PM draws
the text, field and selection colors and dotted focus rectangle at device
resolution. Pointing to another drop-down row previews the choice until
the user accepts it or presses Esc. This painter skips owner-drawn lists.

A [simple combo box](../runtime/combo.go) with `CBS_SIMPLE` keeps its full-width
editor above a permanent list. The list begins one dialog unit to the
right of the editor and reserves a scrollbar even when it is empty.
`CBID_EDIT` and `CBID_LIST` keep the same handles across a resize. Both
children share the parent's text, selection and tab stop. A single click
selects a row, updates the text and sends `CBN_LBSELECT` with the parent
handle. Return, keypad Enter and a double-click on a selected item send
`CBN_ENTER`. The list ignores `CBM_SHOWLIST` and reports its visibility
through `CBM_ISLISTSHOWING`. The Toolkit describes these rules in
*Combination Box Control Styles*, *WM_CONTROL (in Combination Boxes)*
and *CBM_SHOWLIST*.

The [selection logic](../runtime/list_selection.go) keeps the cursor, the
range anchor and the selected rows separate. Space toggles the cursor row
in a multiple-selection list. `LS_EXTENDEDSEL` enables Shift ranges and
Ctrl toggles. `LM_QUERYSELECTION` can enumerate selected rows or return
the cursor even when that row is unselected. A standalone list sends
`LN_SELECT` for a change and `LN_ENTER` for activation. Both notifications
go to its owner through `WM_CONTROL`.

[`LM_SEARCHSTRING`](../runtime/list_search.go) searches the list or combo
without changing its selection. The low word specifies a case-sensitive
exact, prefix or substring match. The signed high word gives the previous
item, or `LIT_FIRST` to start at the first item. A search wraps once.
The Toolkit's *LM_SEARCHSTRING* reference requires `LSS_CASESENSITIVE`.
Requests that omit it retain default processing. The result of such requests
and how typed prefixes complete in an editable combo still need comparison
with OS/2.

A frame with `FCF_VERTSCROLL` reserves the system scrollbar width outside
the client. The [scrollbar implementation](../runtime/scrollbar.go) interprets
the signed positions in the low and high words of the range. It uses the
same geometry for painting, hit testing and dragging. `SBM_SETTHUMBSIZE`
supplies the visible and total units for a proportional slider. The application
still owns its data and paints each new position in response to `WM_VSCROLL`.
Both adapters keep the lower arrow clear of the resize grip. File Browser's
column view has its own horizontal control and receives `WM_HSCROLL`.

The SysBench reference uses 14 logical pixels for the bar and 17 for each
arrow button's height. Both scale with the monitor. `ScrollLayer` renders
a narrow strip at device resolution. The two arrows use vector triangles
and the slider ridges stay on a fixed device grid to avoid changing contrast
when the thumb moves. Only the ridges snap to that grid. The thumb itself
tracks the pointer in PM coordinates.

A press sends the first line or page command immediately. The host arms a
one-shot timer using `ClientView.ScrollDelay` and sends `RepeatScroll` only
while the same part is engaged. The guest updates the range after each
command. Leaving the arrow, reaching a limit or paging up to the pointer
stops repetition. Releasing the button ends the gesture with `SB_ENDSCROLL`.

[Notebook layout](../runtime/notebook.go) follows the style bits in the compiled dialog. In Warp 4, `BKS_TABBEDDIALOG` selects a [single strip of overlapping tabs](../runtime/tabs.go). The strip reserves space for both font weights. All tabs keep the same shape and the active tab paints last. Its arrows scroll by section without selecting a page. The folded corner turns pages through the guest's page selection notifications. The [original Mixomat Settings window](https://bratschi.net/mixomat/settings.gif) shows the reference design. Warp 3 uses the older side tabs. CandyBarZ and eComStation use the Warp 4 notebook, with the lighter dialog background in eComStation. Host mode leaves the OS/2 client intact.

The shared painter handles PM buttons, checkboxes, radio buttons, spin buttons, static labels, group frames, field borders and value sets. Text entry, list interaction, combo popups and host file pickers still involve browser or Tk widgets. Their focus feedback, fonts and scroll bars can vary by platform. Guest-drawn controls such as Mixomat's meters keep their original drawing commands.

The [icon decoder](../runtime/icon.go) reads the bitmap array in RT_POINTER. Application icons prefer full-size color art, while GPI pointer copies keep their 32-pixel source coordinates. WM_SETICON can replace a dialog's default icon after startup.

### Memory files and MIDI headers

[MMIO](../runtime/mmio.go) supports existing, fixed-length `FOURCC_MEM` files in caller-supplied guest memory. Specify a null filename, the buffer and capacity, no storage growth and no translation or custom IOProc. Reads and writes advance a shared cursor. A nonzero `adwInfo[1]` sets the logical end within the buffer. Transfers stop at that limit. They check the actual guest pages first, copy overlapping ranges safely and fail without advancing if permissions change. Releasing the storage invalidates its open memory-file handles.

MIDI over memory retains an independent read-only snapshot. `mmioQueryHeaderLength` and `mmioGetHeader` agree on the current header representation. The file header is 14 bytes. The packed OS/2 MIDI header is 30 bytes. Header and data translation are independent and header requests preserve the read position. Compare [the memory file and MIDI cases](os2-checks-1.3.md#application-comparisons) on OS/2 before extending the implementation to writable formats, creation or growth.

## Audio playback and Mixomat

LX 286 call-gate fixups resolve to 16-bit aliases in guest memory. The IN and OUT hooks dispatch to a virtual [Sound Blaster 16 mixer and DSP](../runtime/sb16.go) at 220h. The guest performs the reset, version handshake and register indexing. The single-byte ADC request returns unsigned silence. Unconnected ports return an open bus on reads and discard writes. These aliases provide no physical I/O, recording, DMA or interrupt controller.

The [DART output path](../runtime/mixer.go) accepts unsigned 8-bit or signed little-endian 16-bit mono and stereo PCM. It copies submitted buffers and schedules completion callbacks on the guest thread. The [sequencer](../runtime/sequencer.go) supports a subset of MCI and [MMIO](../runtime/mmio.go). A [software synthesizer](../internal/midi/player.go) renders 16 MIDI channels with up to 32 simultaneous voices. Instruments approximate their MIDI programs. Device emulation and timing are partial. Empty end-of-stream buffers complete in FIFO order without emitting samples. Music and queued output continue while a modal window is active. Fresh mixer levels start at unity gain.

[Playback](../runtime/playback.go) applies the CT1745 stereo Master, Voice, MIDI, Output Gain, Bass and Treble controls plus the OS/2 master percentage. Interactive native sessions share those 13 bytes through `PM Anywhere/mixer.bin` under the user's cache directory. Sessions in the same browser desktop share them in memory. Mixer changes affect subsequent audio chunks and leave the host volume and mute state alone. Each guest keeps its own DSP state.

Native players use Audio Queue Services on macOS, waveOut on Windows and the optional `libpulse-simple.so.0` on Linux. The [browser](../web/audio.js) schedules the two streams with Web Audio after user interaction. The runtime sends 20 ms chunks with a target of 60 ms of queued audio. Browser music uses 100 ms to tolerate longer drawing operations. Input-triggered effects keep the shorter target. Headless tests need no sound device. [Try the sliders](guide.md#control-playback-with-mixomat).

The [MCI command string interface](../runtime/mci_strings.go) dispatches `MDM.2` commands on one process-local file alias. It handles open, cue, asynchronous play, stop and close, quoted names, completion and cancellation notifications. The [WAVE reader](../runtime/wave.go) accepts whole frames of uncompressed 8-bit unsigned or 16-bit signed mono or stereo PCM. Standard MIDI files use the same sequencer as other MIDI clients. Unsupported codecs, flags and blocking play requests return errors. Paths resolve only on a virtual drive.

A player can run entirely through a PM object window. The native and browser adapters keep the message loop active, deliver queued audio and let the original program receive `MM_MCINOTIFY` and exit. The browser offers a user gesture when Web Audio is suspended. Closing an audio session releases its output. QPlay is an example of this windowless model.

[mciGetErrorString](../runtime/mci_error.go) handles `MDM.3` for the
virtual devices. The low word of the result selects the message and the
high word identifies an open device, or zero for a common message.
PM Anywhere provides English and German descriptions of its supported
[MCI results](https://www.edm2.com/index.php/MMProgRef_-_Return_Codes).
Other driver messages and the full OS/2 language catalogs are unavailable.
An unknown code returns `MCIERR_OUTOFRANGE`. A closed device or invalid
buffer also returns an error and leaves guest memory unchanged. The
[OS/2 interface](https://www.edm2.com/index.php/MciGetErrorString) uses
a 16-bit buffer length. Allow 128 bytes for the entire CP850 string.
A shorter buffer can end before the terminating NUL.

## DOOM for OS/2 and ZIP working directories

The [native catalog](../internal/catalog/catalog.go) and [browser catalog](../web/downloads.js) identify the complete [Warp 1.9b shareware ZIP](https://ecsoft2.org/system/files/repository/dmos219s.zip) by its 2,437,561 bytes and SHA-256 `cb2f8ef6e806dc7b05d156c5f0a148966e5d49e4b4b6e990fd654238f4bc81d5`. The native host uses eCSoft/2. The browser can fetch the same bytes from the [Internet Archive mirror](https://archive.org/cors/hobbes-archive-2020-02/os2/games/action/doom/dmos219s.zip). A top-level `?launch=doom` request checks local storage first. Only a desktop click can trigger an external transfer. No game archive is served by Pages.

When the selected executable has a sibling WAD, [archive selection](../program/resources.go) validates the subtree containing the executable. The expanded input is limited to 16 MiB. Links, unsafe paths, case collisions and failed ZIP checksums reject the selection. The [virtual drive](../runtime/mount.go) installs a writable private copy in a directory named for the executable, including nested entries and file dates. The program and its sibling DLLs load from the same directory. The working copy never writes back to the archive.

For other data layouts the browser's **Open ZIP as folder…** command, the native `-zip-folder` flag and a local launcher catalog entry with `"ZIPFolder": true` request the same validation and copy explicitly. Selection starts at the directory of the chosen EXE. A sibling of that directory stays outside the drive. An ordinary program ZIP still uses the original selection rules. The [shared ZIP list](../program/archive_members.go) displays at most 128 regular EXEs. The chooser passes the original entry name into both loaders. If different folders contain equally named executables, the workspace fingerprint includes the selected member. A previously ambiguous profile cannot be silently assigned to one of them. Unique programs keep the original binding. Layout changes use separate workspace identities.

[Video input](../runtime/video_input.go) preserves scan codes and character values through key release. Mouse presses and releases go to the video client. Losing focus or opening a modal dialog releases held input on the owner. The selected OS/2 program handles the keys and its display sizes.

## PMView Pro

The launcher uses the [English OS/2 evaluation installer from Hobbes](https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe). Its SHA-256 matched the [OS2Site copy](https://www.os2site.com/sw/graphics/viewer/old/pmvos2e_323.exe) during testing. These hashes identify the tested files. They do not establish a publisher signature.

| File | SHA-256 |
| --- | --- |
| `pmvos2e_323.exe` | `ee4af351f3a68621e1b77ee7e8ddaf8976555287f5b1b9b9c25614516a690f80` |
| `PMVIEW.EXE` inside the installer | `6e7ec252d81a4ea23bb9faace5a6337aea76acbf2b29e620ac7d9e60352567e1` |

[The loader](../program/pmview.go) accepts this exact WarpIN package, decompresses the one executable in memory and verifies its bytes before launch. The guest retains its trial banner and original English resources. No installation directory, registration files or host registry are imported. The [private offline build](release.md#private-offline-desktop) can embed the verified program and its help files for local use.

The original PMView shortcut and **Start → PMView Pro** request the complete, unchanged Hobbes installer from GitHub Pages on first use. The offline desktop can use the same download while connected. SysBench uses a [preserved Hobbes ZIP](https://archive.org/cors/hobbes-archive-2020-02/os2/util/benchmark/sysb095d.zip). If a download is unavailable, the desktop accepts an original local file.

The [browser host](../web/downloads.js) checks file size and SHA-256 on download and on reads from persistent storage. Both the hosted and file-based desktops try IndexedDB first. HTTP and HTTPS pages also support Cache Storage as a fallback. If the browser denies persistent storage, the desktop keeps the archive in memory until the tab closes or reloads. The native and loopback launchers check `apps/` and the per-user cache before retrieving an original from Hobbes. Guest network access stays disabled.

PMView builds its own WC_FRAME. The guest subclasses the controls, loads its menu, lays out a nested image window and draws the status line. WinDrawBitmap copies clipped strips from temporary GPI bitmaps into a retained surface. The guest supplies the origin, dimensions and zoom. WM_WINDOWPOSCHANGED lets the guest recalculate them on resize. The host converts the bottom-left coordinates to the top-left origin once.

When the pointer crosses an owner-drawn image, [MovePointer](../runtime/pointer.go) checks the visible child and delivers `WM_MOUSEMOVE` in that child's coordinates. `WinQueryPointerPos` still reports the desktop position. The default procedure asks the owner for a pointer through `WM_CONTROLPOINTER` unless the program supplied one explicitly. PMView decides which handles resize its selection and which points move it. Both hosts can update just the pointer. No grip geometry is inferred from the pixels.

For a click, the [input queue](../runtime/input.go) resolves the physical button release after the guest handles the press. If a bitmap child captured the mouse in the meantime, it receives the release in its own coordinates. Messages posted by the guest keep their explicit destination. A click that dismisses a system menu never starts an image selection.

PMView can reopen **View → Show → Selection Info** while a selection is active. Its [modeless tool](../runtime/tool_window.go) leaves the image interactive. Closing the tool preserves the selection. Click in the image outside the rectangle to clear it. If the host loses focus during a drag, it finishes the gesture at the last reported position. A release that arrives during a CPU time slice waits for the same client to resume.

Both hosts cache a displayed image until the runtime supplies a different surface. A repaint can interrupt a series of `WinDrawBitmap` calls. At each [execution boundary](../runtime/machine.go), the runtime detaches the writable surface of the dialog and its owners. The first subsequent strip copies the previous pixels and adds the new band. The host can keep showing the previous image safely. A move without a repaint reuses the same pixels.

A [manually created frame](../runtime/frame_create.go) gets an initial allowance of 80,000 dispatch iterations. Creating the frame and handling a later command use the same time limits. Decoding a directory of thumbnails and writing a compressed image have different costs.

| Manual frame operation | Native host | Browser |
| --- | ---: | ---: |
| Initial request | 30 seconds | 60 seconds |
| One extra interval on the first nonempty file read | 30 seconds | 60 seconds |
| Wait after a write grows a virtual file | 30 seconds | 150 seconds |
| Maximum time for the request, including all extensions | 4 minutes | 15 minutes |

The first growing write clears any unused read allowance. Seeking, overwriting an existing block, reading the same file again or resuming a paused job adds no time. A write can extend the deadline only while the request is still running. File size, memory and dispatch limits still apply.

The [toolbar](../runtime/userbutton.go) follows the guest's reparented WC_BUTTON windows. BN_PAINT asks the original owner to paint each face. GpiBitBlt supports three-point copies and mask composition into those buttons. Native and WebAssembly hosts reuse the painted surfaces. This does not implement arbitrary raster operations between all presentation spaces.

Each [modal loop](../runtime/modal.go) retains its immediate owner, drawing and placement. Both resource dialogs and program-built dialogs give runnable PM threads a turn while waiting for messages. A thread that belongs to a dialog can then process its controls while they still exist. On Windows the document keeps its original window handle throughout File Save and the nested format options. Live previews update the owner's image without rebuilding the frame. A covered Direct2D target can fall back to the bitmap path. The browser keeps an inactive view at each depth. Dialog input still runs the LX window procedures.

When an entry loses focus, its owner can repaint the entire dialog before the browser delivers the press to the next entry. The web host retains live editors, lists and their overlays when the control handle, position in the field list, content and layout are unchanged. It inserts changed fields in the order supplied by PM. This keeps the click, selection and keyboard focus on the same element throughout the transfer. Frame and dialog changes start with fresh controls.

The [selection overlay](../runtime/picture_overlay.go) applies the guest's invert operation to the displayed image. It can erase and redraw a shrinking rectangle without changing the saved pixels. Mouse capture stays with the originating PM child. The [modeless selection tool](../runtime/tool_window.go) retains its controls while the user drags the rectangle. A change to an accelerator or a checkmark updates the existing menu. The [native themed popup](../internal/desktop/menus.tcl) tracks pointer movement, delayed submenus, keyboard navigation and the checkmark column without a blocking host menu loop. File Browser's custom bookmark windows use their own PM paint and timer messages.

The file selector uses [container records](../runtime/container_tree.go) in guest memory. The control sends expansion, selection and owner-draw notifications to PMView. Its handler selects the drive and folder bitmaps and combines their masks. The [blitter](../runtime/bitmap_blit.go) accounts for inclusive world coordinates, exclusive device rectangles, per-band clipping and the original pattern origin. Editable dropdowns expose PM's entry field and keep pending edits through focus changes. A waiting thumbnail worker resumes on its own stack. The palette editor draws its slider shafts through the same PM callback path and receives intermediate tracking notifications before a final change.

Context menus track the clicked child. File information can open above the selector and return to it. The rename field follows the lifetime of its guest editor. Opening a slideshow replaces the image in the main frame. PMView supplies its own File, View and Help menus, a separate controller, the button bitmaps and the thumbnail preview. Stored thumbnails travel with the document's extended attributes. The guest timer advances playback. Closing the controller releases its controls without requiring a file pane.

The [graphics state](../runtime/graphics_space.go) separates draw controls and path brackets from the stack saved by GpiSavePS. Each snapshot includes the model transform, page viewport, primitive attributes, local IDs, clip and selected palette. Bitmap readback supports bottom-up 1-, 4-, 8-, 16-, 24- and 32-bit rows. The [shared font painter](../internal/pmfont/font.go) applies character shear at the requested DPI while preserving the baseline advance.

The OS/2 C runtime uses absolute TIB and global information selectors, CP850 conversion and the Unicode character predicates. The sandbox provides a partial system environment. It supports up to 16 worker stacks, [separate memory arenas](#guest-memory-and-native-file-mappings) and bounded execution for manually assembled frames. A worker waiting indefinitely for an event keeps its own stack and registers. Posting the semaphore makes it runnable at the next idle point. Synchronous window messages use the receiving main thread's stack and information block. The scheduler is cooperative. The selected workspace or system drive owns the guest profiles.

[GpiErase](../runtime/graphics_erase.go) resolves CLR_BACKGROUND through the current color table. The default follows SYSCLR_WINDOW. A loaded palette uses index zero and RGB mode uses literal black. The device clip limits the affected area. An explicit erase takes effect immediately, even during segment recording. DCTL_ERASE controls clearing before retained playback. An erase during a recording does not become a retained order. [GpiQueryPel](../runtime/graphics_pel.go) samples painted bitmap layers before underlying marks. See GP13 through GP18 in the [eCS comparison log](os2-checks-1.3.md#graphics-and-system-interfaces) for the outstanding palette, metafile, text and error checks.

### Case conversion and message substitution

[WinUpper and WinUpperChar](../runtime/upper.go) keep each translated character in its original byte position. The default process code page is 850. Selecting a different keyboard page with WinSetCp leaves that process setting unchanged. The [single-byte tables](../runtime/pm_codepage.go) cover CP437, 850, 852, 857, 860, 861, 863, 865 and 1004. The case functions also accept Windows-1252. They use simple Unicode uppercase mappings with Turkish casing on CP857. A letter with no single-byte uppercase equivalent stays unchanged. These conversions do not read a guest COUNTRY.SYS file. WinUpper scans up to one MiB for the terminator. DosMapCase instead uses a byte count and the second ULONG of COUNTRYCODE to select a table.

[WinCpTranslateChar and WinCpTranslateString](../runtime/pm_translate.go) use explicit page IDs. The nine PC pages above work in both directions. EBCDIC 37 and 500 are output only. Other EBCDIC pages are still missing. These tables follow [IBM CPGID 01004](https://public.dhe.ibm.com/software/globalization/gcoc/attachments/CP01004.txt) for the desktop publishing page, including accents at low byte positions. An unavailable character becomes FF. Translation stops at NUL and accepts overlapping buffers. The implementation counts NUL against the destination capacity until the Toolkit example can be checked on eCS. GP23 compares the two interpretations with guard bytes.

[WinNextChar and WinPrevChar](../runtime/pm_translate.go) advance or retreat one byte on the installed pages. An unknown page uses the same single-byte behavior as the PM queue. The functions stop at NUL and at the start respectively. The reserved country field is ignored. DBCS and nonzero country behavior remain open for GP24.

[DosInsertMessage](../runtime/message_insert.go) accepts a counted byte string and a table of guest pointers. The substitutions described in the [OS/2 Control Program reference](https://www.edm2.com/index.php/DosInsertMessage) apply only to the original format. The runtime leaves unknown fields intact and adds no implicit line ending or NUL. On truncation, the implementation reports the number of bytes copied. It bounds each insert at one MiB including the terminator and the format and expanded output at 16 MiB each. An excessive count uses the localized [SYS0320 diagnostic](https://www.bitsavers.org/communications/3Com/3%2BOpen/5150-00_3%2BOpen_Messages_Guide_Aug89.pdf#page=40). For [DosGetMessage](../runtime/message_catalog.go), a guest MKMSGF v2 catalog takes precedence over the built-in subset of `OSO001.MSG`. Bare names search the boot root, current directory and guest `DPATH`. Records of class E or W include the provider and four-digit number. DBCS substitutions still need verification. See [GP11 and GP12](os2-checks-1.3.md#graphics-and-system-interfaces) for the comparison with an installed system.

### Runtime translations

The [embedded catalogs](../internal/nls/catalog.go) provide OS/2 system
messages, standard controls and host menu labels. Add a key with the same
mnemonic and substitution fields to [English](../internal/nls/en.json) and
[German](../internal/nls/de.json). Regional language tags select the base
language, with English as the fallback. `go test ./internal/nls` checks
both sets. Each guest still owns its original strings, dialog resources,
accelerators and message catalogs. New host labels should use stable keys.
Only the host's known menu captions use the reverse lookup.

### Full client raster copies

The [bitmap transfer path](../runtime/bitmap_blit.go) can snapshot a large, in-bounds, non-stretched source copy into disjoint visible bands. It checks the combined image, pixel and stroke limits before painting any band. A full repaint can retire a previously larger image after a resize. A partial repaint must preserve surrounding pixels. Later changes to a source leave prior drawing intact.

Operations requiring destination readback retain their smaller limit. [Readback tests](../runtime/raster_shape_test.go) cover circular ink, gaps between dots and reversed borders. [Transfer tests](../runtime/raster_quality_test.go) exercise exhausted display budgets, clipped sources and window resizing.

Some clients draw an entire frame before an empty, unfiltered `WinPeekMsg`. For a main window with its own DC, the runtime can execute several ordinary CPU slices within one bounded turn. After the copy it can return to the host at that poll with the original false result and the queue unchanged. The browser yields between CPU slices to process host events. This path leaves DIVE frame delivery, callback budgets, blocking waits and filtered queries separate. See the [raster loop and clipping tests](../runtime/raster_poll_test.go).

## Unicode strings and conversion

[LIBUNI](../runtime/uconv_transfer.go) copies fixed-length UCS-2 fields
with `UniStrncpy`. It pads a short source with NULs and preserves every
requested unit when the source fills the field. [UCONV](../runtime/uconv.go)
keeps byte order, substitution and PC display settings on each open
converter. The [OS/2 Toolkit declarations](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/h/uconv.h)
define the four-argument `UniStrToUcs` and `UniStrFromUcs` calls. Their
capacities include the terminator and count UniChars and bytes respectively.
`UniMapCpToUcsCp` also counts UniChars. The streaming calls preserve the
unconverted input when a buffer fills or a strict mapping fails.

The supported tables are IBM-437, IBM-850, IBM-1252 and IBM-1208 (UTF-8).
A process can open 128 converters. Each call handles up to 1,048,576
elements. The [UTF-8 converter](../runtime/uconv_utf8.go) maps one OS/2
UCS-2 unit per character. Four-byte sequences, surrogate pairs, DBCS,
stateful conversions and CDRA control mapping are outside this subset.

Use `GpiSetCp` with code page 1208 to draw UTF-8 text in the default
character set of a presentation space. The [Pascal sample](../web/demos/pascal/UTF8.PAS)
spells multibyte sequences as byte constants in ASCII source. VP2, window
messages and file names retain their existing code pages. The default
CP850 maps byte `D5` to the euro sign following the
[OS/2 euro update](https://www.borgendale.com/euro.htm).

## Bitmap transfers and clipping

[GpiSetBitmapBits](../runtime/bitmap_upload.go) replaces complete scan lines
in the selected memory bitmap, starting at the bottom. The presentation
space transform and clip region do not affect this transfer. `GpiDrawBits`
uses four points. The destination in world coordinates includes the upper
right pel. The source in bitmap coordinates excludes it. Clipping, scaling
and raster operations follow the bitmap blitter. A retained segment keeps
a private copy of the source and charges it against the segment size limit.

Uploads accept uncompressed 1, 4, 8, 16, 24 and 32-bit pixels with a 12, 16,
40 or 64-byte header. Compressed uploads, `BBO_PAL_COLORS` and recording
bitmap payloads in a MET file remain unsupported.

[GpiSetBitmapDimension and GpiQueryBitmapDimension](../runtime/bitmap_device.go)
store and read the physical size in tenths of a millimeter. Both dimensions
start at zero. Setting them leaves the raster unchanged. `GpiQueryNearestColor`
uses the device palette or pixel format independently of the logical color
table. [GpiQueryPel](../runtime/graphics_pel.go) returns a direct RGB value,
an exact logical table index or `CLR_NOINDEX` when no entry matches.
`GpiSetPel` applies the line color and foreground mix without moving the pen.

[GpiSetGraphicsField and GpiQueryGraphicsField](../runtime/graphics_field.go)
use an inclusive page rectangle. Changing the viewport remaps the field to
the device while preserving the original page coordinates. The default
unbounded field uses the full signed 32-bit range. The exact default returned
by an eComStation display driver still needs a comparison on the original OS.

[GpiIntersectClipRectangle](../runtime/clip_rectangle.go) transforms an
inclusive world rectangle into device coordinates and intersects it with
the selected region. A first intersection creates a region. Deselecting it
returns its handle for the application to reuse or destroy. `GpiQueryClipBox`
measures the visible bands after applying the page field, paint damage and
device limits. These temporary restrictions leave the selected region intact.
Rotated and sheared rectangles use a bounded scan of up to 8,192 rows.

A [device region](../runtime/region_query.go) excludes its right and top
edges. A clip box includes its last world pel. The query maps the corners
of each visible band back to world coordinates before accumulating the box.
This avoids adding hidden corners under shear. The [enumerator](../runtime/region_enumerate.go)
works in device coordinates. An array request advances the one-based
cursor. A count-only request resets it and reports the relation of a
supplied bounding rectangle to the region. GP42 through GP47 in the
[comparison checklist](os2-checks-1.3.md) cover the exact boundary,
rounding and cursor behavior to compare on eCS.

## Retained drawing and metafiles

The [segment chain](../runtime/segments.go) stores an ordered picture in each presentation space. Drawing modes control immediate output and retention. Each order captures its tag, model and drawing attributes. Replay applies the current view and routes output to the associated device. Correlation tests visible and detectable geometry for a hit and returns segment and tag pairs. `GpiQuerySegmentNames` lists retained segment IDs in a requested range. [GpiResetPS](../runtime/graphics_space.go) resets attributes, segments or all logical resources while preserving the selected device and bitmap. Arbitrary segment calls and general path retention remain outside this subset.

[GpiDrawChain, GpiDrawFrom and GpiDrawSegment](../runtime/segment_output.go) begin one boundary measurement per accepted draw, after any implicit erase. A range follows priority order and includes its last segment. Invalid starting segments and failed implicit erases preserve the preceding bounds. GpiQueryBoundaryData checks the entire RECTL before writing and rejects an output-only metafile. GP13 and GP15 cover the distinction between a reset rectangle and a measured one on eCS. The empty rectangle's exact coordinate values remain unverified.

An OD_METAFILE or OD_METAFILE_NOQUERY device records output separately from the display. [DevCloseDC](../runtime/device.go) returns a guest metafile handle. [GpiSaveMetaFile](../runtime/metafile.go) creates a new virtual file and consumes the handle only after the save succeeds. Copies share their bytes until edited. Guests can query a file's length, read a byte range and overwrite or extend the data. The [writer](../runtime/metafile_output.go) uses the [OS/2 interchange format, Appendix F](https://www.bitsavers.org/pdf/ibm/pc/os2/OS2_3.x/G25H-7191-00_OS2_WARP_V3_Presentation_Manager_Programming_Reference_Volume_2_Oct94.pdf#page=966) and [PMORD.H graphics orders](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/h/pmord.h) for unrotated boxes, cosmetic lines and CP850 strings. Its RGB table and coordinates are independent of the host display. Up to eight open recorders share a 16 MiB order budget.

[GpiPlayMetaFile](../runtime/metafile_play.go) validates a single Intel32 graphics object before drawing or retaining it. The [reader](../runtime/metafile_input.go) decodes indexed and RGB colors, logical fonts and page units. Supported [orders](../runtime/metafile_orders.go) include polylines, rectangular boxes, full ellipses, single-contour fills and continued CP850 text. The runtime limits graphics data to about 2 MiB and charges segment headers, primitives and contour vertices against a 16,384-entry budget. Unsupported orders, image objects and multiple pages fail without drawing a partial picture. Host printer queues are unavailable.

[Playback tests](../runtime/metafile_play_test.go) cover generated metafiles and malformed input. Set `PMANYWHERE_TEST_MET` to the Toolkit's [GRAPHIC.MET sample](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/samples/pm/graphics/graphic.met) to check reset, suppression, font and color loading, and six retained segments. Set `PMANYWHERE_TEST_PMTREE` to the original PMTREE.EXE beside its library and DLL to exercise [Save to Metafile and playback](../runtime/hobbes_test.go).

## Help Manager

The [Help Manager](../runtime/help.go) associates a help instance with a guest window. An application can request a numbered topic, a named panel, the contents or general help. For keyboard shortcuts, the manager asks the owning window for the panel ID. F1 and a dialog's Help button use the [OS/2 help table](https://www.bitsavers.org/pdf/ibm/pc/os2/OS2_3.x/G25H-7191-00_OS2_WARP_V3_Presentation_Manager_Programming_Reference_Volume_2_Oct94.pdf#page=607) to find a control or window topic when the guest delegates the request.

The [IPF reader](../internal/ipf/book.go) reads compiled HSP version 2 HLP and INF books. Its [dictionary, cell and keyword tables](https://www.edm2.com/0308/inf.html) resolve headings, fixed-width examples, local topic links, original primary and secondary keywords and indexed illustrations. [Extended panel records](https://github.com/open-watcom/open-watcom-v2/blob/master/bld/wipfc/cpp/toc.hpp) can specify an authored width and search exclusions. When a parent defines an [automatic split and dependent article](https://github.com/open-watcom/open-watcom-v2/blob/master/bld/wipfc/cpp/link.cpp), the viewer keeps a short navigation list in place and scrolls the article at the supplied percentage width. Other layouts expose local panel links without recursive window creation. Each file is limited to 16 MiB. Each article has a two-million-pixel illustration budget.

The [Help Manager window](../runtime/help_window.go) is modal. A suspended editor regains its selection and pending edit when the original field still has the same guest value. PMView supplies PMVIEW.HLP and uses the common Help Manager. PMTree uses it with PMTREE.HLP. The guest owns topic selection and the text of the book.

The [standalone viewer](../runtime/help_viewer.go) opens a snapshot of a single book without an LX executable, CPU or suspended owner. Run `release/pm path/to/book.hlp` or `release/pm -inspect path/to/book.inf` from a built tree. On the browser desktop choose **Start → Open help file…** or drop files on the desktop. Several selected books open in separate sessions.

Both readers use the standard PM push buttons and the [PMHELP.H control IDs](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/h/pmhelp.h). The [Warp 4 Help window](https://guidebookgallery.org/pics/gui/system/features/help/os2warp4.png) shows **Previous**, **Search...**, **Print...** and **Index**. The compiled HSP header identifies online documents, which also have **Contents**, **Back** and **Forward**. Back and Forward follow visible headings in table-of-contents order. **Previous** or **Esc** restores the prior topic, dependent panel and scroll position. On the first application help page, Previous closes Help. **F3** and the title-bar close button exit directly. Tab and Enter follow links. Page Up and Page Down scroll the article.

The [reader menus](../runtime/help_actions.go) implement a subset of the [Toolkit IPF Reference](https://github.com/bitwiseworks/os2tk45/blob/c0ec7250eded133e9152416a7ae8906c319f7dd6/book/ipfref.inf) actions. **Ctrl+C** opens Contents, **Ctrl+I** opens the keyword index and **Ctrl+H** lists the last 50 viewed articles in order. Index falls back to sorted visible headings when a compiled index is unavailable. English and German change the reader's controls.

Choose **Services → Search...** or press **Ctrl+S** to open the [Search dialog](../runtime/help_search.go). Type a word or phrase, select a scope and choose **Search**. **This section** highlights matching text in the current article. **All sections** scans body text, skips sections excluded by the author and reports incomplete scans. **Index** searches compiled keywords. A blank index query displays all entries. The search accepts `*` and `?` wildcards. Marked sections and searches across libraries are unavailable.

Printing is disabled. The reader does not implement custom control areas, independently movable article windows, external books or executable actions. It never follows a host path or URL from a book.

## WebAssembly CPU

[packweb](../cmd/packweb/cpu.go) splits the pinned Unicorn.js 2.1.4 bundle into `cpu.js` and `cpu.wasm`. It verifies the upstream bundle, decoded module and packaged engine by SHA-256. It also checks each Wasm instruction pattern and makes the nine diagnostic source paths relative. The original guest programs stay unchanged.

Long basic blocks in a Virtual Pascal initializer caused a translation trap in the Wasm interpreter. The packager caps a translated block at 16 x86 instructions in the compiled equivalent of [tb_gen_code](https://github.com/unicorn-engine/unicorn/blob/2.1.4/qemu/accel/tcg/translate-all.c). The scheduler rounds each allowance down to whole units of 16 instructions. A worker and its owner share that accounting unit.

The [block counter](../cmd/packweb/instructions.go) charges the number of decoded x86 instructions before running a block. For instance, one unit covers eight turns of a two-instruction loop. Charging the maximum for every short block used to stop some calculations before their instruction allowance ran out. A block that would cross the limit stays pending at its original address. This can leave up to 15 unused instructions at the end of a turn. The execution deadline and API call limits still apply.

The private Unicorn block hook receives the translator's instruction count. Counts outside 1 through 16 cost a full unit. The translator checks this before emitting the hook because Unicorn skips a hook whose size is zero. The [loader](../cmd/packweb/transfers.js) selects this counter for ordinary CPU calls and restores the previous mode when a call returns or throws. Older cached modules and the DIVE integer interpreter keep counting each block as one full unit. When updating the engine, verify both modes with the stop and resume tests in [test-web.cjs](../scripts/test-web.cjs).

For active DIVE clients, the [integer execution path](../web/x86.js) handles bounded runs of flat 32-bit code on the main guest thread. It checks segment state, copies data pages into private memory and decodes only read-only executable pages. [Frequently used paths](../web/x86-wasm.js) can run as short Wasm functions under the same block budget. Mapping changes and runtime writes invalidate cached code.

The translator skips an arithmetic flag calculation when the same block replaces those flags before any reader. If an intervening load or store faults, the exit path reconstructs the flags from the saved operands and result. Forward `REP MOVS` transfers stop at either page boundary or the block limit. Copies that propagate new bytes through overlapping regions still run one element at a time. The final zero-count check consumes its own turn. A verified `INT3` advances the instruction pointer by one byte and returns the same exception as Unicorn. Unsupported instructions, invalid operands and faults resume on Unicorn at the affected instruction. The [CPU comparisons](../scripts/check-x86.cjs) check registers, flags, memory and restart behavior against the packaged engine.

Native sessions retain instruction counting for normal programs and compiler calls. Isolated benchmark helpers run in 15 ms slices using Unicorn's native timer. Both backends return control periodically during long jobs and retain the overall time and dispatch limits.

## Adding support for an API

Keep the OS/2 spelling next to each numeric API value so contributors
can search the source for names from the toolkit. [PM messages](../runtime/pm_messages.go),
[window and input identifiers](../runtime/pm_identifiers.go),
[control flags](../runtime/control_flags.go) and [return codes](../runtime/return_codes.go)
have separate definitions. [Internal presentation state](../runtime/pm_values.go)
and [runtime limits](../runtime/limits.go) describe implementation choices.
The [LX offsets](../runtime/lx_layout.go) are shared by the executable and
font resource readers.

1. Use `.\examples\pm.cmd -trace -member FBROWSER.EXE apps\fbrowser.zip` to reproduce a missing call. The trace prints five raw stack words for context. Some words can belong to the caller.
2. Verify the module, ordinal, exported spelling, and argument layout against the OS/2 import library and the calling code. Check the size and signedness of every field. The same ordinal can mean different things in two DLLs.
3. Implement a method on `*Machine` next to the operations it uses. A flat adapter takes `params` and returns the guest result as an `int`. Validate output capacities and keep all pointers in guest address space. Route file operations through `Drive`.
4. Register the method in the appropriate module in [ordinals.go](../runtime/ordinals.go). For example, `pmwin.add(743, "WinFillRect", (*Machine).winFillRect)` connects the export to [its implementation](../runtime/pm_paint.go). The catalog checks duplicate ordinals and ambiguous names during initialization. Use a binding flag only if startup, message tracing, or procedure lookup needs it.
5. For a 16-bit Pascal import, use [segmented.go](../runtime/segmented.go). Record the number of argument bytes popped by the far return. Read the packed words through `farArgs` in stack order. A far pointer occupies two words.
6. Add an independent test for the guest result and an error path. The [dispatch tests](../runtime/dispatch_test.go) check that the registered names select the intended methods. The [segmented tests](../runtime/segmented_test.go) also check the instruction bytes and stack cleanup. Run the original program on Windows and in WebAssembly to verify the interaction.

## Native instruction limits

An OS/2 program can run a long calculation without calling a single OS/2 API. I still need to get control back at a predictable instruction boundary. On the native host, PM Anywhere passes that limit to `uc_emu_start`. Stock Unicorn 2.1.4 normally installs a callback for each instruction in a counted run.

The [native build](../third_party/unicorn/README.md) charges the number of x86 instructions in each translated block as it starts. That includes direct jumps to cached blocks. If a block would cross the limit, the engine returns to its dispatcher at the same guest address and translates a shorter block for the remaining instructions. A subsequent call can resume with the same registers, flags and segment base. There is no change to the application's LX code, the OS/2 API bridge, or the instruction budget.

For example, a loop with four instructions and a limit of six runs one full iteration and two instructions of the next. A budget of six blocks would run much farther. The [resume test](../runtime/cpu_native_test.go) checks two partial iterations followed by an OS/2 import trap.

Writable executable pages, memory-mapped I/O and tracing callbacks use Unicorn's instruction hook. PM Anywhere's isolated worker CPUs may still page in guest memory through their three missing-page callbacks. These callbacks install a private page without modifying the saved instruction pointer. Each CPU has its own budget. Timeout-only helpers retain their separate time limit.

The [browser](#webassembly-cpu) uses the pinned Unicorn.js build and its own block limit. The native patch has no effect on that build.

### Interactive PM queues

Each secondary thread that creates a [message queue](../runtime/pm_threads.go)
has a distinct HMQ. A post follows its window's queue or an explicit
`WinPostQueueMsg` target. A thread retains its own pending message filter,
last QMSG time and position, and code page. A queue timer with no HWND
belongs to the creating thread. Destroying a queue discards its pending
posts and timers. A main thread waiting for an event semaphore yields to
the host while a PM worker handles input. A post followed by a reset still
releases the waiting thread.

During initial PM startup, the first top-level `WinCreateStdWindow` can use
the remaining portion of the 80,000-call frame budget. Registering classes
or making an invalid request does not replenish that budget. A private
class that delegates `WM_CREATE` to a standard procedure keeps its class
name and window words while acquiring the standard control's behavior.

[Interactive scheduling](../runtime/interactive.go) lets an ordinary PM
calculation resume after it uses its turn. The Mac, Windows and Linux
desktop and the browser opt in when they can drive the suspended guest
again. A yield keeps the instruction pointer, callback stack and pending
message. The desktop can service another session or close this one.
It never dispatches a second input event into the busy procedure.
After three seconds of uninterrupted work away from input, the host can
append **[Not responding]** to its caption. The guest title stays intact
and the notice clears when the session can take input again.

The instruction count bounds each turn and lets the host save a precise
continuation. Only returning control to the host can renew a turn.
Unattended runs, timed jobs, child tools, manual-frame operations and
exit handlers retain their separate limits. A fault remains a fault.
A long synchronous host call can still delay a queue.

An independent worker can also yield to the PM thread on one CPU.
Synchronous sends, nested callbacks and critical sections retain the
thread. `DosEnterCritSec` and `DosExitCritSec` share one recursive owner
and a 16-bit depth across serial and parallel scheduling. A worker exit
releases its critical section and must-complete state. The
[queue tests](../runtime/interactive_test.go) check exact resumption,
unrelated session progress, cancellation and worker input. The
[critical section tests](../runtime/critical_test.go) check nesting and
cleanup on termination.

## Native dependency

[The native CPU bridge](../runtime/cpu_native.go) validates the library path and resolves all Unicorn functions once before the first guest starts. On 64-bit Windows it uses `syscall.SyscallN`. On Unix it uses cgo, `dlopen` and typed C calls. The C wrapper passes the cache size to the variadic `uc_ctl` as a 32-bit value. Guest pointers stay in emulated memory. A foreign call can read or write the host buffer only for the duration of that call.

The desktop passes guest strings to `Tcl_EvalObjv` as distinct objects. Only embedded host scripts use script evaluation. Windows loads Tcl/Tk from `tk` beside the launcher or the absolute directory in `PMANYWHERE_TK_DIR`. [The staging script](../scripts/build-tk.ps1) extracts the pinned native runtime from `modernc.org/tk9.0@v1.80.4` and checks the two payload hashes. The Go toolkit bindings are excluded. The Windows runtime uses Tcl, Tk, zlib and LibTomMath. Preserve the associated notices, including the licenses inside the script archives. On Unix, [hostlib](../internal/hostlib/path.go) resolves executable symlinks and checks for `lib/pm-anywhere/` beside the host. Packaged builds load Unicorn and Tcl from this directory, set the Tcl and Tk script paths and load the matching Tk library through the interpreter. A missing component in a packaged installation is an error. Builds without this directory use the system loader. An absolute `PMANYWHERE_UNICORN` override takes precedence for CPU testing.

[check-deps.ps1](../scripts/check-deps.ps1) checks the module files and the packages selected for Windows, Linux, macOS and WebAssembly. It guards against pulling Apache-2.0-licensed `purego` into distributions with the GPLv2 CPU backend. See the [Apache Software Foundation's compatibility note](https://www.apache.org/licenses/GPL-compatibility.html). This check covers that specific dependency. It does not audit every redistribution requirement.

Windows uses the [Unicorn 2.1.4 sources](https://github.com/unicorn-engine/unicorn/tree/2.1.4) with the x86 backend. The local build commits the translation cache up front, avoiding the lazy Windows fault handler during Go execution. The runtime requests an 8 MiB translation cache. The exact source replacement, checksum and compiler switches are recorded in [build-unicorn.ps1](../scripts/build-unicorn.ps1).

## Offline browser desktop

[The offline packager](../scripts/offline.py) embeds the two Wasm binaries, the session template, worker code and selected guest data in `offline-data.js`. The HTML, styles and host scripts remain separate. [The transport](../web/transport.js) supplies fresh response bodies from this data, creates child documents using `srcdoc` and starts the compiler in a Blob worker. The desktop and each session share the data bundle but have separate guest machines and virtual drives. The offline session and playground block network access. The desktop allows explicit downloads from three fixed archive URLs. The four bundled applications and VP need no network connection. A hosted build keeps its HTTP fetches and same-origin messaging.

[Launch progress](../web/transport.js) belongs to the host. Each transfer hands its indicator to the session that consumes the bytes. The first complete frame, a failed transfer or a closed session clears it. A short delay keeps quick launches quiet. Catalog sizes and checksums still gate optional programs.

The [browser adapter](../cmd/wasm/main_js.go) opts into `Machine.AsyncStartup` when opening an application. While the guest assembles its frame, the runtime checks whether it can yield between calls roughly every 45 ms. The browser can repaint the desktop, switch tasks or close the session. The adapter publishes the first full view when the guest is ready. It then applies any language or theme changes and sends the client size before accepting the first menu command. A long translated instruction block can delay a yield.

All four edges and corners capture resize drags outside the iframe. The opposite edges stay in place as the client reaches its minimum size. The session's resize observer sends bounds to the guest. Both hosts remeasure after a busy CPU slice so the final pointer position reaches the application.

A dialog template supplies its client dimensions. The hosts add the current frame and caption around that client and refit each suspended owner on a theme change. The browser can scale an oversized fixed dialog as one unit, keeping its PM drawing and mouse coordinates intact. Fixed dialogs, maximized windows and full-screen displays hide the grips.

The offline compiler keeps its local script URL alive until its first reply, a load error or termination. This lets a worker start on engines that read the script asynchronously.

### Touch and keyboard input

[Touch handling](../web/touch.js) leaves ordinary taps and native text
fields to the browser. After a small movement it chooses between a vertical
swipe on a scrollable document and the normal PM drag sequence. Starting
on the scrollbar keeps the pointer on the slider. A stationary press
requests the guest's context menu. Losing the pointer ends the active drag.

The [on-screen keyboard](../web/keyboard.js) sends key events through the
same paths used by the PM client and the VIO terminal. Changing layouts
or moving the keyboard leaves the client size and the 80 × 25 terminal
grid intact. The keyboard belongs to one session. Closing it clears any
pending modifiers.

## Import dispatch and graphics workers

When a program loads, the [linker](../runtime/link.go) checks the application’s supplied DLLs first. A guest export stays in x86 code. For each remaining 32-bit system import, the loader binds the [registered method](../runtime/ordinals.go) to a slot in that program’s [import table](../runtime/imports.go). A slot holds a Go method and optional observation state. Two programs can call the same method with different memory, files, and windows.

During execution, the CPU stops at the guest stub. The runtime checks the address and alignment, computes the slot index, and invokes the method with the current machine and stack arguments. This path requires no API name comparison. The guest never receives a host function pointer. An unrecognized import retains its LX key so a failed call can identify the missing entry.

`DosQueryProcAddr` reuses the first matching slot or adds one for a newly resolved export. A type-only query allocates no stub. The [dynamic module allowlist](../runtime/doscalls.go) is separate from the export catalog. Adding a static mapping grants no access to host libraries. The two DOSCALLS data selectors and the [16-bit Pascal stubs](../runtime/segmented.go) follow separate paths.

A registered entry identifies a callable adapter. Support for individual flags, messages, devices, or drawing modes still depends on that adapter. The [assessment guide](assessment.md#observe-trusted-guest-code) explains how to see which calls a real workflow reaches.

Use `go test ./runtime -run '^$' -bench BenchmarkImportDispatch -benchmem` to measure trap validation and the bound mutex call together. [BenchmarkStartup, BenchmarkPMCommand, and BenchmarkBitmapResize](../runtime/benchmark_test.go) exercise the original Bitmap Viewer. Those measurements exclude host window drawing. Use `npm run benchmark -- --host both --drag` to include the native and browser hosts.

[Worker graphics](../runtime/raster.go) render lines, boxes, text and bitmap transfers into a bounded software surface. Bitmap writes preserve existing pixels when converting a decoded image into a writable surface. Retraced lines use the same pixels in both directions. The halftone symbol uses alternating foreground and background pixels anchored at the GPI reference point. Other hatch and density patterns remain approximations. Text with an overpaint background replaces the entire character cell.

The host presents intermediate updates during long computations. On the web desktop a temporary graphics window requests the original guest dimensions. The browser scales it down if space is limited and restores the owner’s bounds when the worker closes. This avoids blending a one-pixel pattern into a solid color on a sufficiently large display at 100% zoom.

[DIVE](../runtime/dive.go) exposes a virtual 1280 × 800 BGR4 framebuffer with open, close, query, acquire, release and bank operations. The initial pixels come from the guest client. The mapping grants guest read and write access only. The runtime never reads the host screen.

Guests can [allocate or associate image buffers](../runtime/dive_buffer.go), load RGB2 palettes and [blit](../runtime/dive_blit.go) LUT8, BGR4 or RGB4 input to BGR4 or RGB4 buffers. The physical layout of the virtual screen stays BGR4. The fourth byte of a direct-color pixel is reserved. Scaling uses nearest-neighbor samples. The blitter handles clipped rectangles and reflection, updates the guest framebuffer and publishes a separate snapshot for the host. The macOS host can position an input-transparent Core Animation layer over the Tk client. The browser uploads opaque frames directly to the canvas. [Video input](../runtime/video_input.go) forwards keyboard make and break events and releases held keys when the client loses focus. Other video formats and physical display access remain unsupported.

A direct-color DIVE client can spend several host turns preparing a
software-rendered scene. Its main thread gets a cumulative limit of four
billion instructions between imports. The normal turn size, callback,
worker and indexed-display limits still apply to their respective paths.
The original 2012 BillardGL build used about 63 MiB during startup and
ran for up to 3.23 billion emulated instructions between imports in a
local test. Selecting **Yes** in the acceleration prompt exercises this
path. DIVE presents the frames while the bundled renderer draws them.

The desktop and browser convert pointer positions to guest client pels.
Adjacent mouse moves may replace one another until a program inspects
the message. A button transition preserves its position in the queue.
When a DIVE image replaces a PM drawing surface, the host clears old PM
drawing commands even when the replacement supplies only a bitmap.
SysBench DIVE Fun can still show the original client inside the animation
because the guest reads the virtual screen.

Set `PMANYWHERE_TEST_BILLARDGL` to a private copy of `bgl_120131.zip` and
run `go test -count=1 -run '^TestOriginalBillardGL$' ./runtime` to verify
that the scene reaches two live frames. The [test](../runtime/billardgl_test.go)
checks the archive digest. On OS/2, compare the orientation and colors
of the loading screen, table and text. Check both single-axis values of
`SETUP_BLITTER.fInvert` against a four-color square.

## Benchmark scope

`BenchmarkStartup` includes LX decoding, processor initialization, first idle and teardown. `BenchmarkPMCommand` toggles Stretch. `BenchmarkBitmapResize` alternates the client width by one pixel with a bitmap loaded. The latter two exclude Tk drawing and display refresh. Use the same host, CPU library and guest version when comparing results.
## OS/2 tools and VIO

[Application library selection](../program/libraries.go) collects regular DLL entries in the selected ZIP directory. For a raw program, supply its DLLs in the same drop, selection or command. The native CLI also accepts one explicit [shared DLL directory](text-browsers.md#use-shared-dlls-with-another-program) with `-libpath`. The runtime never searches the host's own library paths. It validates leaf names and rejects duplicates. The module count is limited to 32. Archive and browser input budgets remain in effect. Native raw LX files can use larger private mappings. System API imports go to runtime handlers.

[The linker](../runtime/link.go) resolves explicit LX DLLs by ordinal or name, rebases their objects in a common guest address space and calls initializers in dependency order. A module remains pinned for the process lifetime. `DosLoadModule` can locate these prelinked application modules and the [virtual system modules](../runtime/doscalls.go) named `DOSCALLS`, `DOSCALL1`, `HELPMGR`, `PMCTLS`, `PMWIN`, `PMSHAPI`, `DIVE`, `TCPIP32`, `SO32DLL` and `TCP32DLL`. `DosQueryProcAddr` supplies interrupt stubs for supported exports by ordinal or name. Missing exports and unapproved library paths fail inside the guest. A module handle alone says nothing about how much of the API is implemented. Ordinary sessions keep their interactive budgets.

### Guest memory and native file mappings

The [LX loader](../runtime/lx.go) places executable objects, zero-filled
sections and relocated DLLs below 64 MiB. The former descriptor table at
32 MiB overlapped large fixed-address images. The [process map](../runtime/cpu.go)
places descriptors, import traps and the other reserved areas above those
objects. [Native file views](../internal/hostfile/file.go) can read a page
from a file offset beyond that region. File length and guest memory footprint
are independent. The loader maps a private read-only snapshot of a large
native LX file. Truncating or replacing the original cannot change executable
bytes during loading. Only the selected LX pages reach the guest CPU.

The low arena starts at 80 MiB. Native hosts reserve space below 512 MiB
for DIVE and worker stacks. A flat program can request `OBJ_ANY` to use
the [high arena](../runtime/memory_capacity.go) up to 3 GiB. `OBJ_TILE`
keeps a request in the low arena for 16-bit selectors. A guest
`VIRTUALADDRESSLIMIT` directive can lower the upper boundary on an
installed system. Reserve and commit are separate, including across
decommit, recommit and worker snapshots. Host RAM, guest rights and
available contiguous ranges constrain each allocation. The browser keeps
an 80 MiB heap, 32 MiB per allocation and a 512 MiB address ceiling.

The [Lynx and Links examples](text-browsers.md)
exercise this layout with the original EMX runtime. Their 16-bit thunks
can form local selectors for stack tiles. The [suballocator](../runtime/suballoc.go)
supports aligned blocks, sparse pages, growth and coalescing within an
existing guest allocation.

On normal exit, [DosExitList](../runtime/exit_list.go) runs registered
callbacks on thread one with the OS/2 `TC_EXIT` reason. Lower order values
run first, with the newest entry first among ties. Owned mutexes pass to
the cleanup thread. See [IBM's termination rules](https://bitsavers.trailing-edge.com/pdf/ibm/pc/os2/OS2_2.x/IBM_OS2_2.0_Technical_Library_1992/S10G-6263-00_OS2_2.0_Control_Program_Programming_Reference_199203.pdf#page=112).
PM Anywhere limits registration to 256 entries. All callbacks share at
most 4,096 dispatch iterations and 250 ms checked between guest turns,
with at most 1,048,576 instructions between calls. The existing action
budget can end sooner. This lets guest libraries flush buffered output
while bounding a stuck cleanup routine. A forced host close or guest
fault bypasses these callbacks. Test ordinary exit, reversed registration
order at equal priority and buffered console output on OS/2. Exercise
infinite loops only in the bounded emulator tests.

`RunBatch` gives a batch request 60 seconds, 180,000 dispatch iterations and 30 million instructions per uninterrupted CPU call. A compiler writing a growing library gets up to 30 seconds from its last append on native hosts and 60 seconds in the browser. The total batch limit is six minutes on both hosts. This lets the first PMApp build finish on slow systems while the compiler continues to produce new output. Rewrites, empty writes, preallocation and console output do not extend the wait. The next interactive request starts with its own limits.

[Segmented imports](../runtime/segmented.go) use selectors for 64 KiB guest memory tiles. An interrupt stub decodes arguments at SS:SP, then a far return removes the Pascal arguments. Each invocation has its own import counter. This bridge supports mixed 16-bit and 32-bit calls from an LX application. It does not load standalone NE files.

### Protected OS/2 files

Each guest sees a [common system catalog](../runtime/system_catalog.go)
under `C:\OS2`. The runtime resolves these names for DOS file searches,
module loading and Workplace queries. Ordinary `DIR` lists these files as
read-only. The catalog blocks writes, renames, replacement by imports and
attribute changes. The entries use no space in a saved C: drive.
Applications can still install separate files in the same directories.

| Guest path | Available when | Contents |
| --- | --- | --- |
| `C:\OS2\DLL\*.DLL` | The loader provides the corresponding module | Callable exports. API-only entries have zero length and reject raw opens. |
| `C:\OS2\SYSTEM\OSO001.MSG` | At startup | A readable OS/2 message file built from the runtime's localized DOS messages. |
| `C:\OS2\VIEW.EXE` | A windowed VIO session requests the viewer | Built-in IPF reader with no executable image. |
| `C:\OS2\CMD.EXE` | An authorized command session supplies an interpreter | An immutable OS/2 LX image. The Workplace builds PM Cmd from source with the verified VP distribution. |

The command image supplies the default `COMSPEC` and `OS2_SHELL` in that
session. Giving a file the same name never grants command execution.
System DLL entries describe the supported API subset. A program that
needs the original DLL's binary contents still needs its own guest copy.

`CONFIG.SYS`, `OS2.INI` and `OS2SYS.INI` are writable files on the guest
drive. The defaults set `TMP` and `TEMP` to `C:\TEMP`. An installed system
can use [SET DESKTOP](https://www.edm2.com/index.php/DESKTOP) to move
the default `C:\DESKTOP` to another directory on C:. The runtime resolves
`<WP_DESKTOP>` through the Workplace object APIs and the user profile's
`PM_Workplace:Location` entry. These directories exist before guest library
initialization. No host desktop or temporary directory is mounted.

### Windowed text sessions

Use `pm -vio` for an interactive 80 by 25 text display. The guest gets
an exclusive VIO screen and a private environment with `TERM=ansi`.
`-env NAME=value` adds or replaces one CP850 entry before startup.
[ANSI output](../runtime/terminal_ansi.go) can span multiple writes.
The [keyboard queue](../runtime/terminal_wait.go) resumes a blocked worker
on its original stack. [Muxwait semaphores](../runtime/mux.go) can combine
event notifications from keyboard workers and [named pipes](../runtime/pipe_event.go).
[Signals](../runtime/signals.go) are delivered on the recipient's first
guest thread. A virtual PID never selects a host process.

The [virtual VIEW command](../runtime/terminal_help.go) is visible to
windowed VIO applications as a system entry at `C:\OS2\VIEW.EXE`. A file
called `VIEW.EXE` in the current directory wins a bare-name lookup.
The runtime leaves the drive image untouched.
`WinStartApp` and `DosStartSession` can request the shared IPF reader, with
the first available INF or HLP volume in a plus-separated list. Bare book
names use the current directory, then guest `BOOKSHELF`, `HELP` and `DPATH`.
An optional search term selects a named panel, index term or heading. The
reader owns a copy of the book. Closing it returns to the same terminal.
The browser VIO response carries the book's name, bytes and keyword in
`help` so a separate PM session can load it with the keyword in `arguments`.
This service cannot start a host executable. Combined indexes and cross-book
navigation still need verification against the OS/2 viewer.

[Console programs](../runtime/console.go) pause on a blocking `KbdCharIn` with no key queued. A host can query `Machine.ConsoleWaiting()` and resume one character at a time with `Machine.ConsoleKey`. The native CLI requires `-stdin` before it forwards any input. Auditing stops at the prompt and records `waitingForKey` without reading standard input.

[Local named pipes](../runtime/named_pipe.go) live in one guest machine. A
server creates an instance with `DosCreateNPipe` and starts listening with
`DosConnectNPipe`. A nonblocking listener returns
`ERROR_PIPE_NOT_CONNECTED` until a client opens the instance. A client can
use `DosWaitNPipe` to wait for availability. Opening the instance gives each
end a separate input queue. A duplex exchange cannot read back its own
request.

[Pipe I/O](../runtime/pipe_io.go) supports byte streams, message boundaries
and partial message reads. `DosResetBuffer` waits for the other end to
consume pending output. A blocked worker resumes after a state change or
timeout. A nested synchronous callback cannot park and returns
`ERROR_INTERRUPT`. The machine allows up to 16 pipe handles and requested
queue sizes up to 64 KiB. Independent sessions, host pipes and LAN clients
cannot connect to these names.

[VP integration](../internal/vp/vp.go) creates an isolated compiler session or enables the [VIO terminal](../runtime/terminal.go). A VIO adapter reads the actual character and attribute bytes and converts keyboard events to OS/2 scan codes. The optional IDE can launch a single explicitly configured guest tool. The compiler runs on the calling thread. When an inherited output pipe fills, the IDE can drain it before the compiler resumes with its original execution limits. The browser keeps VPC on a worker. The native adapter uses `RunBatchWithEvents` to service Tk between CPU slices on the same thread. It preserves the batch deadline and blocks input to the suspended editor. Files share the virtual drive, standard handles can point to a bounded in-memory pipe, and the compiler can give a result segment to its suspended parent. There is no host process, system pipe or network access from these calls. These are limited compatibility implementations. The compiler integration and known limits are described in [Virtual Pascal](pascal.md).

[DosQueryModFromEIP](../runtime/module_address.go) locates an address in a
loaded guest EXE or DLL and returns the module handle, short name, zero-based
object number and byte offset within the object. When the LX resident name
is absent, the runtime uses the virtual file name without its extension.
It checks every output buffer before writing any results.

## Independent PM sessions

[SessionStarts](../runtime/session.go) reserves a bounded set of session
IDs during a user command. A menu choice, a click in a live popup or a
confirmation key can authorize one or more requests up to that limit.
Unused reservations expire with the action. Startup, timer ticks and
headless commands have no reservation. The VP IDE has its own limited
path for a compiled program.

Each accepted 60-byte `STARTDATA` request consumes one ID. The caller can
request a foreground session with the default or PM session type.
Relaunching the same program accepts one existing ordinary file by its
absolute virtual C: path. A [packaged companion](../runtime/session_programs.go)
can receive its own argument string. The guest command block preserves
those arguments without running a host shell. Path, type and icon queries
can see approved executables in the caller's directory. A writable file
can shadow a lookup but cannot supply replacement code to a new session.
Parent inheritance requires the original working directory and standard
environment with no inherited open handles.

The [native host](../internal/desktop/sessions.go) uses one UI thread. Each standard document window has a separate Tcl interpreter and event queue. The host visits the queues in turn and blocks in Tcl when all are empty. A modal window can suspend one frame while other sessions continue to process input. The [browser desktop](../web/desktop.js) gives the new task a fresh Wasm instance. Each desktop limits the number of independent programs to eight.

Both hosts start the selected LX or its approved companion with the original application DLLs. The new process receives copies of ordinary files on virtual C: with their timestamps, attribute flags and extended attributes. Guest handles, mounts and additional EXE, DLL and RUN files stay in the parent. The native host clears `Options.Workspace` before opening a `DosStartSession` child. Its drive is temporary and it cannot synchronize the parent’s files. This guest API starts no host process. The [native launcher](../cmd/pm/launcher.go) starts a separate host process for a program the user selects.

The [Workplace Shell Find command](../runtime/workplace_find.go) uses the
same user action and session slots. For example, FBCenter sends
`MENUITEMSELECTED=8` to the desktop for **Search → Files**.
[Find Objects](../runtime/workplace_find_window.go) searches a snapshot
of the caller's virtual file and folder names. It supports case-insensitive
`*` and `?` masks, starting folders and an optional recursive search.
The results contain full virtual paths. Return to the search to refine
the mask. The snapshot grants no file contents or new host access.
Opening a result, locating it in a folder, advanced criteria and saving
the search are still unavailable.

File Browser's New Window command creates another standard frame within the existing process. The [native host](../internal/desktop/documents.go) keeps the two widget trees alive and activates the correct PM frame before delivering an event. Closing a frame releases its widgets while the other documents keep their shared virtual drive. Host changes to the theme, language and macOS scale repaint sibling frames without changing which document receives input.

## OS/2 command interpreter

The [Pascal command interpreter](../examples/pascal/PMCMD.PAS) shares VIO display cells, keyboard
events and the native terminal window with text applications. It interprets
a [documented command subset](text-browsers.md#interactive-command-prompt)
on a temporary or explicitly selected [workspace drive](#workspace-command-prompts).
Executables run in separate guest CPUs
and share the virtual files. File handles and working directories are local
to each process. [A command session](../runtime/prompt_process.go) lets the selected root
use synchronous `DosExecPgm` for text programs from virtual C:. A windowed
workspace prompt can also launch PM applications. Private system libraries
are resolved using the selected drive’s guest library search path.
Helper grants depend on the original caller and helper images. Standard
console output from a tool goes to its parent unless redirected or owned
by the separate prelinked IDE session.

## Benchmark devices and processes

[DosPerfSysCall](../runtime/cpu_usage.go) returns one `CPUUTIL` record per configured virtual processor. Child tools sample their parent's counters. Each record contains four cumulative 64-bit counters in microseconds for elapsed, idle, busy and interrupt time. Interrupt time stays zero. The process CPU counts guest execution and runtime calls as busy. Additional processors account for worker intervals. Re-enabling the counters preserves the running totals. These counters describe guest activity and cannot measure physical host utilization.

Each new machine starts with synthetic `CONFIG.SYS`, `STARTUP.CMD` and `AUTOEXEC.BAT` files on virtual C:. Changes last for that session. The host never executes these scripts. [Configuration drivers](../runtime/config_device.go) report only virtual resources. `TESTCFG$` reports an ISA bus and a bounded, blank adapter ROM. `OEMHLP$` reports the virtual display buffer, an unknown chip and an empty PCI bus. `RESMGR$` enumerates an empty list of registered resource nodes. Unsupported queries return an OS/2 error.

The host can set [Machine.Profile](../runtime/launch_profile.go) before
the first `Run` or `RunBatch`. `TimedJobs` selects worker scheduling and
job deadlines. `ExtendedScratch` lets the browser reserve another 128 MiB
for temporary files and create a single scratch file up to that size.
Native files use [host capacity](#native-storage-limits). `VirtualMedia`
attaches read-only devices. The SysBench launchers request these three
options through `pm.BenchmarkProfile()`. Selecting a benchmark never
enables `PaceMedia`.

`Machine.Tools` authorizes helper images by absolute virtual path. A profile
alone grants no executable access. The host can supply guest DLL images in
`Machine.ToolLibraries` for the tools in that set. `Machine.ToolChildren`
maps each direct tool's path to the exact additional images it may launch.
The latter tools cannot delegate again. A file on a mounted drive does
not grant execution. The [EMX GCC test](text-browsers.md#emx-and-gcc-tests)
allows the linker alone to run its binder.

All levels share the virtual process slot limit. Uncollected results retain
their PIDs. Each process has its own CPU, handle table and destination for
the OS/2 environment. An explicit double-NUL-terminated `DosExecPgm` block
replaces the inherited guest environment within the reserved page. Nested
tools inherit the caller's deadline as an upper bound and receive no host
environment, host process access or network permission.

[The archive loader](../program/sysbench.go) selects the seven CPU benchmarks, `DISKIT.EXE` and `SBCPUSE.RUN` from the supplied SysBench ZIP. The last file is an LX executable. SysBench starts it synchronously before and after each disk and CD CPU-load test. The helper reads the counters and exchanges samples through files on the private drive. Copying another executable onto that drive does not authorize its execution.

[Child execution](../runtime/child.go) supports up to four outstanding tools. `EXEC_SYNC` waits for the requested child and stores its result in the caller's buffer. A result from `EXEC_ASYNCRESULT` remains available for `DosWaitChild`. Each process has a private CPU, threads, handles and process ID. Only a direct child with an explicit helper grant can launch a further tool. While the parent calls `DosWaitChild`, the scheduler advances runnable children in turn. The parent can collect their exit codes separately, in any order. Closing the session also closes uncollected children. Ordinary helpers stay within the launching action’s time and dispatch limits. Timed jobs use one overall deadline and finite dispatch budgets. Native sessions allow 45 minutes per job and five minutes per helper. Timed WebAssembly sessions allow two hours per job and ten minutes per helper. The extra wall time accommodates slower guest CPU loops. It does not change the guest clock, test durations or scoring formulas. A helper cannot outlive the job deadline.

[Virtual media](../runtime/media.go) supplies zero-filled, read-only sectors when `LaunchProfile.VirtualMedia` is enabled. Two 1 GiB disks each have 1,024 cylinders, 16 heads and 128 sectors of 512 bytes per track. The 625 MiB optical device is available when D: is free. A mounted D: takes precedence. Regular file I/O uses the separate virtual file system.

**Raw reads have no artificial delay by default.** The disk and CD
serve zeroes from memory. A legacy benchmark can overflow its own
32-bit counters at these speeds. To reproduce the earlier timing model,
pass `-pace-media` to the native launcher or add `pace-media=1` to the
desktop URL. An embedding host must explicitly set `LaunchProfile.PaceMedia`.
The flag cannot attach devices or change normal file I/O. A native
diagnostic or browser console message reports when the model is active.

The controller rejects a read beyond the last cylinder and warns the
host once per disk per session. This preserves the guest error code.
On a fast host the two original `DISKIT.EXE` helpers each read a 512-byte
probe and 16,384 blocks of 64 KiB before their ten-second timers expired.
The next read requested cylinder 1,024 on a disk numbered from 0 to 1,023.
Both helpers reported `Disk read error.` and exited with status zero.
SysBench displayed `0.000` for both rates. This particular failure occurred
at the end of the disk, well before a 32-bit byte counter could wrap.

The following timings apply only with pacing enabled.

| Device | Transfer limit | Additional seek time |
| --- | --- | --- |
| Disk | 32 MiB/s | 8 ms for moves of more than one cylinder |
| CD | 8 MiB/s | 60 ms for nonsequential reads |

When threads compete for CPU time, the model reserves the port transfer time at 64 MiB/s for programmed I/O. Other threads can run during the remaining device wait. A single CD read can fill a buffer larger than the 128 KiB transfer window. Pacing is charged once per read. The browser schedules delayed resumes through its event loop. The guest uses its own timers and calculates every score. Scheduling, browser throttling and other host workloads can change the results, especially the CPU-load estimate. No physical device is opened.

## Experimental IBM OpenGL 1.1 PGL

The private OpenGL prototype registers a deliberately incomplete set of
IBM Gold OPENGL.DLL name/ordinal pairs. The OS/2 PGL ABI selects a guest
VISUALCONFIG, creates a process-local indirect context, binds it to a live PM
window and guest thread, and publishes a separately retained RGBA frame on
swap (or flush for single-buffer visuals). Native and Go/Wasm use the same
software rasterizer and PM canvas, without requiring host GPU libraries.
It supports a 32-bit RGBA visual and 24-bit depth, immediate-mode geometry,
modelview/projection matrices, homogeneous clipping, smooth and flat colors,
culling, alpha/depth testing, and RGB/RGBA byte readback at the default pack
alignment. Unsupported visual configurations are rejected; do not use this
prototype as a claim of full OpenGL 1.x support.

The private original OGFViewer 2012-07-31 PGL/GL11 executable and supplied
DevIL, ILU and LIB3DS guest libraries now load the original 2101.3DS model.
Phase two implements material and light state (including eye-space light
capture), client arrays, basic 2D texture upload and filtering with pixel unpack
alignment, texture environment and blend factors. The original viewer reaches
idle after its first buffer swap, draws 9,327 reported polygons, and responds
to the original mode switch, zoom/orbit, and window resize on native Apple
silicon and local Chrome using the same Go/Wasm runtime. Its clock import
TCPIP32.102 does not enable sockets or any guest network access.

Phase three adds six display-list exports, accumulation-buffer operations,
and polygon rasterization mode: 100 verified IBM Gold OpenGL name/ordinal
bindings and one clock call. List definitions capture decoded client-array,
matrix, material, light, and texture-image values rather than guest pointers.
Compile-only lists leave rendering state untouched; nested call-list names
resolve at replay. Explicit name, command, texture-memory, depth, and replay
time limits bound the private software implementation. An optional RGBA
accumulation visual has independent signed normalized storage. Polygon line
and point modes use clipped boundaries instead of exposing triangulation
diagonals.

Phase four runs the original GL Logo executable with the unmodified IBM GLUT
guest DLL and its three original source-data files. For a private test,
copy the original `gllogo.zip` and append `GLUT.DLL` from the IBM kit to
the copy. Keep the original local ZIP headers. OS/2 stores compressed
extended attributes there and only a size in the central directory.
Recreating local headers from that directory loses all five attribute lists.
Set `PMANYWHERE_GL_FIXTURES` to the folder containing the resulting
`gllogo-ibm-glut.zip`. `TestOpenGLLogoWindow` verifies the fixture hash,
loads the full folder, checks all five lists and exercises mouse input.

The historical IBM OpenGL implementation was not thread-aware.
The shared renderer accepts
GL operations from a legacy unbound worker when the main thread owns the only
current context; explicit worker unbind and ambiguous context bindings prevent
this fallback. Explicit context queries remain thread-bound. The original
8 MiB GLUT worker stack is supported while retaining the previous 16 MiB
process-wide stack reservation bound. A published worker frame yields at its
import boundary and is scheduled by the normal guest wake path; the original
busy poll is bounded at an outer critical-section exit only after that worker
has published a real frame. This preserves independent thread handling and
does not extend the startup or per-turn execution budgets. The original logo
renders and responds to mouse rotation and browser window resize; OGFViewer
remains the independent PGL presentation control.

The [immediate-mode decoders](../runtime/opengl_immediate.go) handle the
98 scalar and packed forms of `glColor`, `glNormal`, `glTexCoord` and
`glVertex`. Scalar byte and short arguments occupy padded stack words.
Vector commands read exactly the published component widths and capture
values when the display list is recorded. Integer colors and normals
follow [OpenGL 1.1, Table 2.6](https://registry.khronos.org/OpenGL/specs/gl/glspec11.pdf).
Current color retains the original values until vertex processing.

Texture names occupy a separate pool of 1,024 nonzero names per context.
Reserving a name costs no texture pixels. The four-million-texel limit
still covers all stored levels. A triangle wholly inside the clip volume
can skip clipping. Bilinear sampling uses the row stride directly when
the four texels are inside the texture. The general path handles borders
and wrapping. Rendering workers subtract time spent drawing from the
next frame wait. Repeated idle polls back off from one millisecond to
one frame and reset after a swap.

See [BillardGL measurements](performance.md#billardgl-and-x87-arithmetic)
for the IBM OpenGL and WarpMesa executables. Mipmap level
selection/minification, texture filtering details, additional display-list
and renderer state, and complete original toolkit operation remain
outstanding. The original OGFViewer's filled and wireframe modes were visually
checked; general textured-model correctness and other platforms remain to
be tested. See the private phase-one through phase-four research reports
for pinned inputs and reproducible results.

The original IBM TK Wave Demo exercises [PGL visual lists](../runtime/opengl_visual.go),
three-component color and vertex pointers and the periodic half-angle used by
`gluPerspective`. A field of view of 450 degrees produces the same frustum as
90 degrees. The fixed-function path accepts unsigned-byte luminance and
luminance-alpha textures. [Texture coordinate generation](../runtime/opengl_texgen.go)
applies object planes, eye planes and sphere maps per enabled component.
Display lists capture plane data by value. An eye plane uses the model-view
at execution time. The [fixture instructions](coverage-1.3.md#original-ibm-opengl-samples)
describe the tested keyboard and rendering paths.

Phase five avoids repeated Retina resampling of a complete, opaque GL
raster on the native desktop. The immutable guest image is transferred
only when the frame or point extent changes; normal PM text and icon
layers are painted above it. Clipped or composite clients retain the
existing painter. Pending adjacent pointer samples may be consolidated
for plain GL clients, without dropping the press, release or key events.
The standard PM frame gives initial focus to its client after activation.
An explicit guest focus request during activation takes priority. This also
applies when the application deliberately leaves keyboard focus unset.
A GL raster has no special keyboard or mouse routing in the guest.
The optional native Tk regression sends the original viewer twelve
Right Arrow events through the Aqua event queue and verifies twelve
different frames, in addition to twelve original GL Logo drag frames.
The native image transfer is faster, but this remains a CPU software
OpenGL renderer. Hardware rasterization is a separate implementation.

Phase six offers an opt-in Apple silicon Metal raster backend
(`PMANYWHERE_GL_GPU=metal`). It uses the same original guest geometry,
clipping, lighting, polygon assembly and host PM window. The native GPU
draws the supported color, depth, and source-alpha blend primitives in
bounded batches and reads color back into the retained PM framebuffer.
Consecutive complete color/depth clears start a new batch.
Unsupported fragment state, partial clears, readback and accumulation
finish prior work before using the reference CPU path; failed device
submissions replay the original clipped primitives in software. Explicit
depth equality and inequality use software because the Metal depth
texture's precision is not identical to the 24-bit reference. The
fragment and readback tests exercise depth and blend transitions and
software replay. No guest shaders, host files or raw guest pointers enter
the GPU backend. WebAssembly and other hosts remain on the software path.

The original OGFViewer and GL Logo were verified with actual GPU
submissions. A fill-heavy 1024 by 768 projected-triangle benchmark on
Apple M3 Max took approximately 80.24 ms using the CPU and 2.54 ms using
Metal including readback. This excludes x86 emulation, guest API dispatch,
lighting and host display; it is not an application frame-rate claim.
The original viewer still issues about 47,000 guest API calls each redraw.

AppKit activates the native GL window at launch and on a click. The shared
PM activation path delivers the initial focus. A native event-queue test
with and without a preceding click verifies repeated original orbit and C/V
zoom input across independent launches. Optional `PMANYWHERE_GL_INPUT_TRACE=1`
reports only window-local event delivery, not typed text.

Phase seven adds an explicit Apple silicon native experiment
(`PMANYWHERE_GL_FAST=1`) to reduce repeated CGo/Unicorn import
transitions in plain GL workloads. A bounded native INT3 hook captures
only selected scalar void GL operations and the exact client-array
bytes read at their original interrupt, not guest pointers for later
reading. Every other API stops the engine at its existing trap and
uses ordinary dispatch. The original handlers retain their order,
errors, recorded call count and execution budget. APIs invoking guest callbacks,
cooperative jobs, worker turns, tracing, auditing and unsupported
contexts keep the reference route. Guest memory protection spans and
position-only unlit vertices are reused within one immutable-state
batch; they are discarded at ordinary API boundaries, and captured
array bytes are compared before vertex reuse. Independent x86 tests
change guest array data, invalidate page permissions with DosSetMem,
and exhaust the call budget while verifying the original results.

A retained PM mark owns each published PGL image. An opaque PM repaint
releases the image. Resizing replaces
the old drawable atomically within the same PM image budget.

The Metal backend reuses its bounded command arrays. If a later software
draw needs depth, it replays the original depth-writing geometry once at
guest precision without changing the current colors. A full depth clear
discards this work. This preserves equal-depth passes across host readback,
buffer swaps and color-only clears.

On Apple M3 Max, twenty original 640×420 wireframe rotations measured
18.1 fps with native batching disabled and 54.0 fps with it enabled.
The final images were byte-identical and each frame made 46,853 guest
API calls. The separate native Tk/AppKit A/B, including idle drawing,
measured roughly 68 ms versus 31 ms per changed orbit frame. Actual
display-presented frame intervals and physical keyboard repeat cadence
are distinct from either measurement. Optional GL input diagnostics
record local event timing and completed-frame counters without typed
text. This is not a claim of 60 or 120 fps on the desktop.

### Generated guest ABI and bounded commands

Phase eight introduces a second, explicitly opt-in Apple silicon interface
(`PMANYWHERE_API_THUNKS=1`). The LX linker binds eligible flat imports to
generated ordinary x86 instructions in a separate read/execute region.
Original program files and the reference INT3/RET entries are unchanged.
The normal trap remains available for unsupported arguments, invalid handles,
full command buffers and disabled acceleration. Segmented entry points keep
the original ABI, and late flat procedure lookups reuse existing entries.

The bounded, 1,024-entry guest command buffer carries scalar GL calls, exact
call-time copies of supported three-component float position arrays, and
uncontended main-thread mutex requests/releases. Low Unicode code units use
read-only results generated by the existing character handlers; other code
units fall back. The host validates binding identifiers, replays deferred
mutations in order, and charges the same logical API call budget before the
next ordinary trap or visible yield. Array bounds and semaphore handles are
refreshed at ordinary boundaries; worker activity, timers, trace/audit and
cooperative work keep the normal interface. The generated code preserves
registers and the six arithmetic flags and does not disable JIT write
protection. No host pointers enter guest memory.

`PMANYWHERE_API_THUNKS=leaf` enables the Unicode and mutex subset without
replacing the phase-seven GL hook; `unicode` enables only Unicode. The
instrumentation is available through host-only APIThunkStats. Other
platforms and the default route are unchanged.

The original Mesh Tool at 640×420 completed twenty headless orbit frames
at 56.5–60.9 fps in two measurements (58.6 fps in the final regression
run). It retained 46,853 logical API calls per frame and collected 935,480
calls into 1,100 buffer drains. The reference Metal-only image and generated
ABI image matched byte for byte. Native Tk input without a preceding click
changed all twelve orbit frames plus both zoom frames, with approximately
30–32 ms per normal changed frame including idle drawing. That is a distinct
measurement from headless throughput and does not establish physical display
refresh at 60 Hz. The original PMView trial passed its two image editing,
undo, resize and dialog regression cases. Independent x86 fixtures cover
Unicode table results and fallback, all arithmetic flag combinations,
mutex recursion/query/release, changed array contents, protection changes,
buffer rollover, tracing/audit fallback and logical accounting.

In a separate three-run startup comparison (without detailed auditing and
before the final flag-save optimization), Mesh Tool median execution fell
from 392 ms to 280 ms with the generated ABI, with 267,386 of 270,439 calls
consumed in the guest. The Unicode/mutex-only PMView median fell from 134 ms
to 128 ms. These numbers are workload-specific, not universal API speedups.

The ordinary flat API path on Apple silicon also combines Unicorn execution,
stop-PC inspection and validated stack-frame capture in one native call.
Go still dispatches the same handler, and partial or invalid stack reads,
segmented calls, worker quanta and unsupported CPU backends retain the
reference behavior. Set `PMANYWHERE_API_BRIDGE=reference` to compare with
the original independent native calls. Five-run median unaudited startups
for File Browser, PMView and Mesh Tool were 31.0→30.4 ms, 125.8→123.6 ms and
381.5→358.1 ms respectively with generated thunks disabled. Logical API
counts and titles matched in each pair. The fused path is a modest general
improvement, not a replacement for the generated batch interface.

A native input timing split after the fused bridge measured median 16.9 ms
in guest dispatch (including GPU execution and readback), 0.34 ms in host
refresh (of which image upload was roughly 0.1 ms), and another 13.0 ms
in the test's synchronous Tk/AppKit idle-draw wait. The 30.5-ms median is
therefore not evidence that the image copy itself costs 13 ms, nor a
measurement of physical display refresh. The next presentation experiment
should decouple rendering from synchronous display waits and measure
completed frames separately. Direct GPU presentation remains unimplemented;
it must preserve the CPU reference image and required synchronous readback.

## Related graphical startup

The native and browser hosts use [RunStartup](../runtime/pm_session.go)
for the initial launch. A PM program can unpack a second LX on its
virtual C: and request a related background session with `DosStartSession`.
To transfer the display, the launcher must have no active main window
and block in `DosReadQueue` on its own termination queue. A nonblocking
poll or a read from another queue leaves the launcher active.

Keep the machine returned by each startup slice. The child owns a separate
CPU and PM queue. It shares virtual files and receives its guest environment
without inheriting an internet or command grant. On exit, the parent receives
`CHILDINFO` on the original queue and resumes its own cleanup. The handoff
covers one initial PM child. Independent documents and interactive new
sessions use their existing host controls.

### WarpIN error 43010

The original 1.0.26 self-extractor reached the child program. Its splash
window was created, then `GpiLoadBitmap` returned a null handle for
`WPIRTL.DLL` resource 170. WarpIN destroyed the window and reported 43010
from `dlghCreateDlg`. The missing input was a 207 × 56 indexed bitmap
with a 12-byte OS/2 core header, 256 BGR triples and 208-byte padded rows.
The old core resource reader accepted only four-bit artwork.

The [indexed decoder](../runtime/bitmap_resource.go) validates the header,
palette and pixel extent before allocating storage. GPI and standard PM
controls use the same original indices and colors. Loading the bitmap lets
WarpIN query its dimensions and start its own splash timer. The guest
creates the wizard, draws the package tree and runs the installation.
The [regression tests](verification.md#shared-installation-and-drive-modes)
exercise the original binaries without a host implementation of WPI scripts.

## Shared system drive

A normal archive launch remains isolated. For programs intended to share
one installation, create a [system drive](../runtime/system_drive.go) with
`pm.NewSystemDrive()`. Call `drive.StartProgram(name, args)` for each
launch, close the machine before starting another and close the drive last.
Each process has its own current directory, file handles and loader. The
guest sees the preceding program's C: files, binary extended attributes,
profile data and installation records. Use different drives for unrelated
trust domains.

Each boot reads `C:\CONFIG.SYS` in the guest code page. Bare programs
search the current directory and `PATH`. The loader uses `LIBPATH`,
including a dot for the current directory, for imports and for
[DosLoadModule](../runtime/installed_module.go). OS/2 system modules
use the built-in registry. A dynamically loaded DLL can reference its
own object selectors. The loader installs these before the initializer
runs, preserving live process selectors and each object's access rights.
Failed initialization removes the new descriptors and allows a retry.
New segmented API stubs and port I/O hooks still require process startup.

`SET USER_INI` and `SET SYSTEM_INI` select separate files, initially
`C:\OS2\OS2.INI` and `C:\OS2\OS2SYS.INI`. `VIRTUALADDRESSLIMIT` can
reduce the native high memory range. Startup processing does not execute
`RUN`, install host drivers or start host commands.

On a native host, `-system-drive <directory>` locks a separate workspace
for one launch. Supply `-import` once for each file. Subsequent launches
resolve a **guest name** rather than a host executable. Conflicting
reimports fail. Writable host mounts are unavailable in this mode.
The [4OS/2 installation example](text-browsers.md#install-4os2-on-a-shared-system)
shows the command sequence and the private inputs.

For WebAssembly, use the [host adapter](../cmd/wasm/system_js.go) in a
worker. `pmAction('loadInstalled', options, ...files)` accepts a `program`,
optional `arguments` and an explicit `mode`. Each additional file is a
relative name followed by a `Uint8Array`.

| Program | Explicit API mode without commands | Explicit API mode with OS/2 commands |
| --- | --- | --- |
| Presentation Manager | `pm` | `pm-command` |
| Text mode | `vio` | `command` |

For an installed PM program, the direct CLI equivalent of `pm-command` is
`-guest-commands` with `-system-drive`. The grant enables the supplied
OS/2 interpreter and guest tools. A custom WebAssembly host can include
`commandArchive` as a `Uint8Array` containing the unchanged `vp21b279.zip`.
The browser Workplace supplies it automatically when commands are allowed.
The host shell is never involved. Command permissions do not persist in
a saved drive.

When a response has `busy` set, send
`pmAction('resume')` on the next worker turn. For a pending timer, send
`pmAction('workerWake')` after `workerDelay` milliseconds. Both paths keep
the VIO rows and cursor. Finish the program before calling `pmAction('saveSystem')`.
Pass that result as `options.system` at the next launch. The data supports
structured cloning across workers. It contains binary file and status
records for C: only. The recipient validates the full volume before use.
Transient desktop launches stay separate. **Shared C:…** is an explicit
opt-in. See [installing programs](text-browsers.md#shared-c-in-the-workplace).
On native hosts the launcher locks the shared workspace and reopens it
between processes. It never inherits application-specific host mounts.
The browser saves a shortcut catalog and volume in one IndexedDB transaction.
Only a matching revision can replace the volume. Ordinary Workplace launches
on Shared C: supply the OS/2 command processor to the selected program,
including installed shortcuts and WPI handlers. The host makes this choice
at launch. A guest object cannot enable commands for a private workspace
or a live desktop session. Direct API callers still select a mode explicitly.

The shared [program catalog](../runtime/workplace_program.go) reads
WPProgram objects on the current system. It resolves document associations
using the shell's file filters and the file's .TYPE extended attribute.
Multiple matches require a choice. The launcher revalidates the selected
object, startup directory and arguments at launch. Program names and
arguments never become native shell commands. Shadows do not create extra
program entries.

Browser folders arrive as explicit file selections. Host directory snapshots
require a stable directory handle. On JavaScript and Plan 9, [Go's directory
roots](https://pkg.go.dev/os#Root) follow a reused name after a rename, so
the snapshot API returns `errors.ErrUnsupported` on those targets.

The [Workplace Shell object store](../runtime/workplace_store.go) preserves
the supported `WPFolder`, `WPProgram` and `WPShadow` registrations across
boots. They describe guest objects only. An installer creating objects
does not establish that the desktop can activate every target.

## Workspace command prompts

The native launcher can open PM Cmd on a saved private drive or the guest
system drive. Here `pm` is the native executable and each folder identifies
a PM Anywhere workspace, including its database.

```sh
pm -cmd -workspace "/path/to/private-profile"
pm -cmd -system-drive "/path/to/system-profile"
```

An initialized private workspace can reopen without the original archive.
For a new one, the Workplace prepares the same package, libraries and sample
files as the normal first launch. The profile owner holds its usual lock.
A prompt opened from a running program reuses the open drive
and its existing mount permissions. It never reopens the host directory.

[StartCommandPrompt](../runtime/workspace_prompt.go) starts the project’s
Pascal interpreter as a protected, process-local `C:\OS2\CMD.EXE`.
The interpreter image stays out of saved volumes. Each prompt owns its
handles and current directories. The drive shares file data, metadata and
sharing checks across windows. Only the selected shell can request a fresh
executable from guest C: through the synchronous command interface. This
does not grant the caller or child unrestricted command or network access.

A synchronous `DosExecPgm` suspends the caller. A VIO process borrows the
screen, history and keyboard until exit. A PM process gets its own window.
Other programs keep receiving input. Closing a PM child returns its result
to the interpreter once. The final window releases the workspace. A normal
exit saves persistent files under the existing synchronization rules.
The [browser adapter](../cmd/wasm/command_window_js.go) ties each borrowed
window to its caller and keeps the owning Wasm instance alive until the
last window closes. The standalone Pascal compiler worker has its own
private build environment outside the desktop workspace.

## Live desktop preview

The [desktop](../runtime/live_desktop.go) belongs to one locked system
volume. The opt-in flags are `-launcher -live-desktop` and `?liveDesktop=1`.
Registered PM programs share files, open-file restrictions, profiles and
a text clipboard. Each keeps its own address space, handles and queues.
A guest can request another registered PM executable via `DosStartSession`.
The host hands it a separate CPU turn after the initiating call returns.
The selected inheritance mode governs the working directory, environment
and inheritable guest handles. No host shell, network grant or folder
mapping passes through this channel.

The native launcher sends fixed-size object keys down a private pipe to
the first host. That host resolves each key against the current system.
A per-program stop is handled between events. A separate watchdog can
terminate the whole host if dispatch stalls. In the browser, the first
iframe retains the Wasm instance until the last program closes. One
successful final close commits the volume against its original revision.
An interrupted member prevents a partial shared state from replacing the
last good checkpoint on either host.

The [switch list](../runtime/live_switch.go) and [window queries](../runtime/live_discovery.go)
identify a foreign frame by its owning guest and local window handle.
A task switch activates the existing window. The clipboard transfers
`CF_TEXT` bytes, never pointers. [Frame notifications](../runtime/live_hooks.go)
cover a subset of `HK_SENDMSG`. Delivery runs on the observer's next PM
turn. General synchronous cross-process messages, arbitrary hooks and a
full Workplace Shell remain outside this preview.

To exercise a second native process, build `./cmd/pm` as
`release/pm-live-test` (add `.exe` on Windows) and run
`PMANYWHERE_TEST_LIVE_UI=1 go test -count=1 -run TestLiveWorkplaceProcess ./cmd/pm`
on an interactive host. The test registers the original panel and browser
from `apps/fbrowser.zip` in a temporary system. For the offline desktop
test, set `PMANYWHERE_TEST_LIVE_DESKTOP` to the extracted folder containing
`FBCENTER.EXE`, `FBROWSER.EXE`, `FBCHOOK.DLL`, `FBSCRIPT.DLL` and `gbm.dll`.
Run `PM_TEST_APPS=sharedDesktop node scripts/test-offline.cjs demo --desktop`
after regenerating the local demo.

## Native persistent profiles

Each [running session](../internal/workspace/sessions.go) holds a kernel
lock on a random launch identifier outside the guest drive. A later
Workplace can list live sessions without opening guest files. An emergency
stop targets one identifier. A watcher in that process can exit even when
guest message dispatch has stalled. The host process ID is display-only.
The normal close path still calls the guest and saves the drive. A confirmed
emergency stop skips final synchronization. Browser sessions discard pending
changes to their current engine and retain the last saved volume.

[Workspace recovery](../internal/workspace/reset.go) takes the same
exclusive profile lock as startup. It can set aside a damaged database
without opening it. The archive includes the C: files, metadata and pending
synchronization state. Restore saves the current state before installing a
previous copy. An interrupted move blocks ordinary startup until the user
finishes recovery in **Files & Drives**.

The [native launcher](guide.md#native-application-launcher-and-saved-workspaces)
selects one profile per persistent program. A
[profile lock](../internal/workspace/profile.go) prevents simultaneous
launches or management of the same profile. A prepared profile may hold
mount choices before first launch. The [command-line host](../cmd/pm/main.go)
binds it to the executable name and a SHA-256 digest covering the selected
input and linked DLL names and bytes. Each launch loads the original program,
restores C: into private storage, applies explicit imports and reads the mounts.
An explicit mount replaces the saved choice for its drive letter unless
that letter has pending changes.

The launcher reads activity, settings and the local program list from
[bounded snapshots](../program/read.go) inside the launcher directory.
On Windows an in-progress read can finish on the old file while a child
process publishes its next activity update.

Windows of the same guest share its drives. A
[separate guest session](../runtime/session.go) gets a temporary copy of
C: documents. This excludes the running program and EXE, DLL and RUN files.
The [native host](../internal/desktop/sessions.go) keeps the parent's profile
and mount choices out of the child session.

### Native storage limits

Ordinary sessions share 128 files and 256 directories across volumes,
including startup files, roots and implicit parents. Native regular files
have no configured per-file byte cap. Above 16 MiB, the [drive](../runtime/file_storage.go)
switches to private temporary files. Guest reads and writes transfer
bounded chunks. The `L` variants of open, seek, resize and status APIs
preserve high words, including on sparse files above 4 GiB. File length
is limited by signed 64-bit offsets, allocation rounding, host storage
and the guest API in use. Formats and decoders such as ZIP still enforce
their own input and expansion budgets.

`DosQueryFSInfo` uses the space available to the current host account on
the workspace, the selected mount or the temporary volume. If a volume
has too many blocks for the two 32-bit `FSALLOCATE` counts, the reporting
unit doubles until the counts fit. Per-file allocation still uses the
selected block size. `-disk-limit-mib N` sets an optional shared budget
for C: and writable mounts. The default of zero uses host space alone.
A temporary snapshot can also need free space on the scratch volume.
A sparse file can have a much larger logical length than the RAM in use.
The browser keeps its portable per-file and total byte budgets.

Relative paths must fit 230 UTF-16 units after [normalization](#unicode-volume-names).
A supplementary character uses two units. Host filesystem component
limits also apply when writing C: or a writable mount. Each packed EA list
is limited to 64 KiB. The SysBench example does not accept `-workspace`.

### Files and metadata

Version 3 of the workspace keeps [ordinary files](../internal/workspace/native_drive.go)
in `C/` and [SQLite metadata](../internal/workspace/database.go) in
`workspace.db`. Separate BLOBs hold OS/2 status and exact FEA2 lists.
A stable file identity can preserve C: metadata through host renames.
Writable mount metadata belongs to one profile, letter and guest path.
A guest rename carries it along. An external edit at the same path keeps
the record, while a host rename can lose that association. The host keeps
guest EAs separate from host extended attributes on mounted files.

### Saving changes

A checkpoint saves C: and stages writable mount changes.
Explicit sync or a successful exit applies them to the selected folders.
A headless interactive run also syncs at its first input wait. The guest
operates only on virtual paths. The host checks the saved directory identity,
rejects a mount that overlaps the profile and skips symlinks and special
files during enumeration. [Writeback](../internal/workspace/writeback.go)
checks the current tree before changing files. For writable folders, the
[identity checks](../internal/workspace/file_guard.go) cover the actual
host path, stable identifier, permissions and supported host metadata of
each file and directory. Replacing a file with an identical copy changes
its identity. A directory with a skipped entry or changed attributes blocks
a planned removal before the first child is deleted. The host rechecks the
directory before removing it. It can also refuse hard-linked files,
protected attributes or permissions it cannot preserve. Replacing
one file is atomic. A rename can involve deletion and creation, and a
multi-file operation can stop partway through. Another process can still
race the last check and the filesystem operation. Keep the selected tree
private to the session during synchronization.

On Windows a reader that omits `FILE_SHARE_DELETE` can temporarily block
the final replacement. For an access denial or sharing violation at that
step, PM Anywhere waits up to 2.55 seconds in total per file. After each
wait it checks the staged file and the host document again, including
identity, metadata and contents. A changed file or persistent denial stops
the save and leaves the pending guest data available for recovery.

### Recovering an interrupted save

Before applying changes, the host stores ordinary `base/` and `desired/`
trees under a private `.recovery-*` directory. SQLite records
the location, target identity, per-entry checks and [digests of both trees](../internal/workspace/guard.go).
A verified retry accepts a mix of old and intended entries from a partial
save. Each remaining original must still match its stored identity. A
verified older journal without those checks permits export but cannot
replace or delete an existing entry. Conflicts retain the pending copies. The host retries pending C:
writes at startup. A conflict here can block the launch.
A missing external folder leaves its mapping unresolved. The
[workspace manager](../internal/workspace/manage.go) can preview and export
verified pending files within the session limits, even for an absent
mount. Preview and export leave the pending writes in place.
An unverified journal requires manual recovery.
