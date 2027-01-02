package pm

import (
    "fmt"
    "io"
    "iter"
    "runtime"
    "strings"
    "time"
)

// maxChildProcesses reserves a bounded set of executable contexts until
// DosWaitChild collects each result. maxCallbackDepth limits recursive PM
// calls, each of which owns a saved CPU context.
const (
    maxChildProcesses = 4
    maxCallbackDepth  = 20
    initialFileLimit  = 20 // OS/2 initial per-process open-file allowance.
    exitPending       = -1 // No guest exit code is available yet.
)

// windowAPI is the LX application type requiring Presentation Manager.
const windowAPI = 3

// interactiveCallLimit and related budgets limit work in a single host turn.
// An instruction slice bounds uninterrupted emulation between host polls.
// A call budget covers the entire action, including nested guest callbacks.
const (
    interactiveCallLimit    = 12_000                // Ordinary input without an active timer.
    interactiveInstructions = 3_000_000             // Enough for a normal PM callback.
    encodingInstructions    = 8_000_000             // Bounded compute turn for a PM worker or image filter.
    batchCallLimit          = 180_000               // Compiler pass or child-process turn.
    batchInstructions       = 30_000_000            // Longer uninterrupted CLI computations.
    hostSlice               = 45 * time.Millisecond // Return control during startup or background work.
    frameInstructions       = 262_144               // Bound guest work between interactive host polls.
)

// Machine owns one guest and its private drive. Use it from one goroutine.
// A host can set Trace and Choose before calling Run, then deliver UI events
// until ExitCode becomes non-negative. System language affects host-supplied
// captions only. Always call Close when done.
type Machine struct {
    cpu
    Child           *ChildProgram                // Optional prelinked tool, used by the Pascal IDE.
    TerminalRefresh func()                       // Optional VIO repaint before a synchronous compiler call.
    Tools           map[string][]byte            // Additional guest executables keyed by absolute virtual path.
    ToolLibraries   map[string][]byte            // Explicit guest DLLs for this tool set, including its authorized helpers.
    ToolChildren    map[string]map[string][]byte // Direct tool path to the only helper images it may launch.
    Profile         LaunchProfile                // Optional limits and virtual devices. Set before first execution.
    command         *commandSession              // Only an explicitly selected command interpreter may execute virtual files.
    parent          *Machine
    giveable        map[int]bool
    toolsRunning    [maxChildProcesses]*Machine // Slots stay reserved until DosWaitChild collects their results.
    toolUntil       time.Time                   // End of a child main thread's turn, zero outside the tool scheduler.
    resumeAt        time.Time                   // Earliest useful host resume during a virtual device wait.
    childPending    bool
    childCode       int
    childReason     int // Termination class kept after a prelinked child is released.
    pipes           map[int]*pipe
    network         socketState // Private descriptors, per-thread results and optional host transport.
    queues          queueTable
    drag            dragState
    pendingWindow   func()          // Synchronous PM query before the next queued input event.
    clientPress     clientPress     // Shared by all task windows, including suspended owners.
    pendingRelease  *pointerRelease // First release received during a suspended CPU job.
    clipboard       privateClipboard
    desktop         *liveDesktop    // Accessible only to members of this guest system.
    observer        desktopObserver // Virtual frame notifications belong to this process.
    desktopPID      int             // Immutable namespace for external PM handles on this drive.
    alarm           int             // Pending WinAlarm type plus one. Zero means no sound at this yield.
    services        guestServices   // Machine-local PM, multimedia and scripting state.
    apiBridge       apiBridgeState
    apiThunk        apiThunkState
    glFast          glFastState // Optional native scalar GL interrupt batches.
    opengl          glState     // Process-local IBM OpenGL contexts and current thread bindings.
    workplace       workplaceState
    process         processState
    term            *terminal     // Non-nil for interactive sessions.
    console         *terminal     // Shared far-call device, including redirected output.
    audit           *Observations // Optional counters for this machine, including late imports.
    *Presentation                 // Window state, valid between calls to Run.

    StandardDialogs bool   // Show interactive PM file and message dialogs on the host UI thread.
    SystemLanguage  string // "de" for German system dialogs. The default is English.

    Image         *Image // Read-only LX resources and import metadata.
    Drive         *Drive // Private C: and any mounted snapshots.
    Name          string // Canonical guest path of the executable.
    Calls         int    // OS/2 import calls observed since startup.
    LastAPI       string // Most recently dispatched call, for fault diagnostics.
    DeniedThreads int    // Requests outside the guest worker limits.
    ExitCode      int    // -1 while running or faulted, otherwise the guest exit status.

    // Trace receives API names and the first five raw stack words when set.
    Trace io.Writer
    // MediaWarning receives at most one end-of-disk warning per virtual
    // disk for this session and its helpers. Do not reenter the guest.
    MediaWarning func(string)
    // Choose handles WinFileDlg. Return a virtual path or "" to cancel.
    // It may import a file into Drive but must not re-enter Run.
    Choose func() string
    // ChooseSave handles a virtual Save As picker, including a new name.
    // If nil, Choose serves both open and save requests.
    ChooseSave   func() string
    AsyncFiles   bool // Yield WinFileDlg to a host that cannot block while picking a path.
    AsyncStartup bool // Yield between startup calls until the host can display the first view.
    AsyncFrames  bool // Let a host poll during worker jobs and software frame rendering.
    AsyncWorkers bool // Host accepts input between worker turns after startup.
    pump         framePump
    interactive  interactiveQueue
    fileRequest  string // Pending virtual picker mode, empty when idle.
    fileReply    string // Path passed back to the suspended WinFileDlg call.

    media       *virtualMedia  // Read-only disks available to an explicit benchmark tool session.
    queueInput                 // Initial PM queue's message sample and code page.
    wallClock   guestWallClock // Private date and zone, independent of scheduler deadlines.
    timerOrigin time.Time      // Monotonic boot time shared by the guest process tree.
    usage       cpuUsage       // Guest CPU activity across host requests.

    // Resource accounting spans all synchronous callbacks in a single Run.
    deadline           time.Time
    windowAllowance    time.Duration // Time reserved for the first window created during a PM input event.
    frameReserve       int           // One-time dispatch reserve for creating the initial top-level PM frame.
    readAllowance      time.Duration // One first-read extension, cleared on input or growing output.
    outputWait         time.Duration // Additional time after a growing file write, zero for ordinary input.
    budget             int
    instructions       uintptr
    workerInstructions uintptr       // Per-turn allowance at a background PM thread's root.
    rasterFrame        *Presentation // Full client image posted in this message loop turn.
    rasterPending      bool          // A polling GPI client has handed a completed image to the host.
    resume             func() (error, bool)
    stopModal          func()
    yieldUI            func(error) bool
    canOpenModal       bool
    depth              int
    stopped            bool
    initialized        bool
    contexts           [maxCallbackDepth]uintptr // Saved CPU state at each nested callback depth.
    imports            []boundImport             // LX order followed by late system procedure bindings.
    procedures         map[*flatExport]int       // First guest address per export, created on demand.
    defaultProc        int                       // WinDefWindowProc guest trap, zero when not imported.

    sound            soundBlaster
    releasePorts     func()
    parallel         *processorGroup // Nil for a single-processor guest.
    workers          []worker
    blocked          []worker // Suspended or waiting for a semaphore.
    pmErrors         pmErrorState
    matchedFonts     fontCatalog // Process-local identities returned in FONTMETRICS.lMatch.
    storage          threadStorage
    nls              unicodeState
    workerStacks     map[int]int        // Reserved stack bytes per guest worker.
    threadSlots      int                // Bit set for each currently mapped worker stack.
    nestedWorkers    int                // Workers waiting on synchronous sends to the PM owner.
    workerDepth      int                // Callback depth of the interrupted owner when a worker starts.
    workerTIB        int                // Active worker's thread information block, even in a cross-thread call.
    mainSP           int                // Main thread's saved stack pointer for synchronous messages.
    eventTimers      map[int]eventTimer // DOS timers keyed by process-local handle.
    preempted        bool               // The worker yielded between imports to a timer waiter.
    atoms            atomTables
    pendingReadQueue *dosQueue             // Worker waiting at a DosReadQueue or DosPeekQueue import.
    mainReadQueue    *dosQueue             // Initial thread's queue, retried only on data or close.
    pendingPipe      *pipeRequest          // Worker pipe wait, transferred to its saved context on yield.
    mainPipe         *pipeRequest          // Main-thread pipe import to retry on the next turn.
    waitEvent        int                   // Semaphore that stopped the current worker.
    mainEvent        *eventWait            // Event semaphore blocking the initial thread.
    workerQueues     map[int]*threadQueue  // Private HMQ state by secondary guest thread ID.
    waitUntil        time.Time             // Current worker's semaphore timeout or DosSleep deadline.
    shortYields      int                   // Remaining one-millisecond worker yields in this turn.
    mutexNames       map[string]int        // Named mutexes are private to this guest.
    semRefs          map[int]int           // Additional open references to a semaphore.
    muxes            map[int]*muxSemaphore // Process-local sets of event or mutex handles.
    pendingInput     terminalWait          // Device requested by the currently executing worker.
    mainMux          *muxWait              // Main thread request retried after yielding.
    muxOutput        int                   // Guest key address while suspending a worker.
    fileLimit        int                   // Advertised number of file slots, including standard streams.
    jobEnd           time.Time             // Hard deadline for a batch of workers or an interactive export.
    extended         bool                  // A single worker extension is allowed per interactive request.
    computing        bool                  // A CPU-intensive job yielded without reaching a message wait.
    sliceEnd         time.Time             // Next cooperative refresh for an explicit tool session.
    streams          map[int]*mediaStream  // Bounded MMIO views of guest data.
    sequence         sequencer             // MMPM/2 playlist, independent of the DART mixer.
    element          mediaElement          // File-backed MCI device on the virtual drive.
    audio            audioMixer            // Per-process MMPM/2 playback state.
    display          diveDisplay           // Private direct video mapping for this guest.
    workerID         int
    nextTID          int
    workerCtx        uintptr
    searches         map[int]*search         // Open directory enumeration handles.
    alloc            map[int]int             // Guest base address to allocation size in bytes.
    fileDialogLists  map[int]bool            // PAPSZ blocks owned by WinFreeFileDlgList.
    shared           map[string]int          // Session-local name to guest allocation.
    events           map[int]int             // Event semaphore post counts, local to this process.
    mutex            map[int]*mutexSemaphore // Process-local recursive mutex semaphores.
    outputBytes      []byte
    row              int // Previous VIO row, used when converting screen writes to lines.
}

// New maps an LX executable under name on a new C: drive.
// args is the guest command line. No host paths are mounted.
func New(name string, data []byte, args string) (m *Machine, err error) {
    return NewWithLibraries(name, data, args, nil)
}

// NewWithLibraries loads explicit OS/2 DLLs by base filename. Dependencies
// are resolved in guest memory only. No host search path is consulted.
// The guest starts with DefaultProcessors unless overridden before Run.
func NewWithLibraries(name string, data []byte, args string, libraries map[string][]byte) (m *Machine, err error) {
    return NewWithDirectory(name, data, args, libraries, nil)
}

// NewWithDirectory loads the same LX modules as NewWithLibraries. A
// non-nil directory becomes the private working directory for the program,
// its sibling DLLs and its relative file accesses. No files reach the host.
func NewWithDirectory(
    name string,
    data []byte,
    args string,
    libraries map[string][]byte,
    directory map[string][]byte,
) (*Machine, error) {
    return newMachineInFolder(name, data, args, libraries, directory, "")
}

// newMachineInFolder installs a new package directory or preserves the
// existing session folder before relocating DLL paths and writing the PIB.
// Independent sessions copy their documents after loading the original code.
func newMachineInFolder(
    name string,
    data []byte,
    args string,
    libraries map[string][]byte,
    directory map[string][]byte,
    sessionFolder string,
) (m *Machine, err error) {
    drive, err := NewSystemDrive()

    if err != nil {
        return nil, err
    }

    defer func() {
        if err != nil {
            drive.Close()
        }
    }()

    if directory != nil {
        if err := drive.installApplication(name, directory); err != nil {
            return nil, err
        }
    } else if sessionFolder != "" {
        drive.cwd['C'] = sessionFolder
    }

    program, err := drive.Put(name, data)

    if err != nil {
        return nil, err
    }

    locations := make(map[string]string, len(libraries))

    for filename, b := range libraries {
        path, err := drive.Put(filename, b)

        if err != nil {
            return nil, err
        }

        locations[strings.ToUpper(filename)] = path
    }

    return drive.startImage(program, data, args, libraries, locations, nil)
}

// startImage maps an LX program and its selected DLLs without modifying
// their directory entries, contents, timestamps or extended attributes.
// Both package launches and installed programs use this startup path.
func (d *Drive) startImage(
    name string,
    data []byte,
    args string,
    libraries map[string][]byte,
    locations map[string]string,
    loader *linker,
) (m *Machine, err error) {
    if !guestPathFits(name) {
        return nil, fmt.Errorf("program path outside OS/2 code page 850: %q", name)
    }

    im, err := linkProcess(data, libraries, loader)

    if err != nil {
        return nil, err
    }

    m = &Machine{
        Image:        im,
        Drive:        d,
        Name:         name,
        timerOrigin:  time.Now(),
        Presentation: newPresentation(),
        alloc:        map[int]int{},
        shared:       map[string]int{},
        events:       map[int]int{},
        mutexNames:   map[string]int{},
        semRefs:      map[int]int{},
        fileLimit:    initialFileLimit,
        mutex:        map[int]*mutexSemaphore{},
        ExitCode:     exitPending,
    }

    //an explicit error return clears the named machine before cleanup runs
    defer func(starting *Machine) {
        if err != nil {
            starting.Close()

            m = nil
        }
    }(m)
    defer fault(&err)

    for i := range im.libraries {
        lib := &im.libraries[i]
        path := locations[strings.TrimPrefix(lib.name, "C:\\")]

        if path == "" || !guestPathFits(path) {
            return nil, fmt.Errorf("invalid OS/2 library path for %q", lib.name)
        }

        lib.name = path
    }

    flags := m.bindImports(im.Imports)
    m.canOpenModal = flags & mayOpenModal != 0

    if flags & startsSession != 0 && m.process.source == nil {
        if err := m.setSessionSource(m.Name, data, libraries); err != nil {
            return nil, err
        }
    }

    m.setup(im, m.Name, args)

    for i := range m.imports {
        m.installAPIThunk(i)
    }

    check(m.bindImageData(im), "cannot allocate system data for executable")

    for _, lib := range im.libraries {
        check(m.bindImageData(lib.image), "cannot allocate system data for %s", lib.name)
    }

    m.installFarImports(im.farImports)

    must(m.SetProcessors(DefaultProcessors()))

    m.sound.resetMixer()

    if im.portIO {
        m.releasePorts = attachPorts(m.handle, &m.sound)
    }

    return m, nil
}

// Stopped is true after an exit or a fatal CPU error. Validation errors
// from host controls leave the machine available for another event.
func (m *Machine) Stopped() bool {
    return m.stopped
}

// Close releases an independent system window or the guest's socket operations,
// atom tables, saved callback contexts and emulated processor. Closing either
// a PM startup launcher or its linked child releases both machines. An
// application drive may serve several machines. Its owner calls Drive.Close
// after the last Machine.Close to release any temporary native files.
func (m *Machine) Close() {
    m.LeaveDesktop()

    if pair := m.process.relatedPM; pair != nil {
        pair.launcher.process.relatedPM = nil
        pair.child.process.relatedPM = nil

        if m == pair.child {
            pair.launcher.Close()
        } else {
            pair.child.Close()
        }
    }

    m.network.close()

    if m.Presentation != nil && m.find != nil {
        m.stopped = true
        m.ExitCode = rcOK

        return
    }

    if reader := m.independentViewer(); reader != nil {
        reader.views.Close()

        if m.Drive != nil {
            m.Drive.Close()
        }

        if m.viewer == nil {
            m.Presentation = m.previous
        }

        m.viewer = nil
        m.stopped = true
        m.ExitCode = rcOK

        return
    }

    m.process.sourceStorage.release()

    m.process.sourceStorage = nil
    m.process.source = nil

    if m.handle == 0 {
        return
    }

    m.stopped = true
    m.interactive = interactiveQueue{}

    if m.stopModal != nil {
        m.stopModal()
    }

    for i, child := range m.toolsRunning {
        if child != nil {
            child.Close()

            m.toolsRunning[i] = nil
        }
    }

    for handle, s := range m.pipes {
        if s != nil && s.named != nil {
            m.closePipe(handle, s)
        }
    }

    m.element.views.Close()

    if m.term != nil {
        m.term.launchViews.Close()

        if m.term.help != nil {
            m.term.help.Close()
        }
    }

    if m.command != nil {
        if child := m.foregroundGuest(); child != nil {
            child.Close()
        }

        m.command.foreground = nil

        m.command.views.Close()
    }

    if m.releasePorts != nil {
        defer m.releasePorts()
    }

    defer m.cpu.Close()

    m.atoms = atomTables{}

    if m.parallel != nil {
        m.parallel.pool.close()
    }

    for _, list := range [][]worker{m.workers, m.blocked} {
        for _, w := range list {
            if w.ctx != 0 {
                freeContext(w.ctx)
            }
        }
    }

    if m.workerCtx != 0 {
        freeContext(m.workerCtx)
    }

    for _, ctx := range m.contexts {
        if ctx != 0 {
            freeContext(ctx)
        }
    }
}

// traceArgumentCount is the historical prefix of the OS/2 stack shown in a trace.
const traceArgumentCount = 5

// wait retries a blocking import after the next input event or polling slice.
const wait = -2

// exited unwinds all nested window callbacks on DosExit without reporting a fault.
type exited struct{}

// runLimits bounds a single guest request, including nested callbacks and
// pauses for a host repaint. Creating a window or reading a file can add
// time once per request. Only a growing virtual file can renew the wait
// between successive blocks. Background PM worker roots can use a larger
// instruction count without granting more time to the host request.
type runLimits struct {
    frame    int           // Total call limit available if startup reaches WinCreateStdWindow.
    action   time.Duration // Time to reach the first input wait or output checkpoint.
    window   time.Duration // One extra interval for building controls after startup.
    read     time.Duration // One extra interval when a request reads data from a virtual file.
    progress time.Duration // Allowed gap between writes, zero to disable extensions.
    total    time.Duration // Hard limit including extensions, zero for the normal job limit.
    worker   uintptr       // Root worker instructions per import, zero to use the ordinary limit.
}

// Run handles pending system window events or advances the guest until it
// needs a message, keyboard input or a timer, exits or faults. A fault is
// terminal. Resume a busy tool with Run and a suspended console prompt
// with ConsoleKey. Hosts using RunStartup must continue startup slices
// with RunStartup. A PM application gets extra time to build its first
// frame on a slow CPU.
// A later event can use the same allowance if it creates new windows.
// On return to the same interactive client, deliver any deferred mouse release.
func (m *Machine) Run() error {
    if m.Presentation != nil && m.find != nil {
        m.find.dispatch()

        return nil
    }

    if viewer := m.independentViewer(); viewer != nil {
        viewer.dispatch()

        return nil
    }

    if err := m.runStep(); err != nil {
        return err
    }

    if m.stopped && m.process.relatedPM != nil && m.process.relatedPM.child == m {
        return m.finishPresentation()
    }

    if release := m.pendingRelease; release != nil && !m.Busy() {
        m.pendingRelease = nil

        return m.finishRelease(release)
    }

    return nil
}

// runStep advances one guest request or resumes its existing execution
// budget. It returns the guest error before any further input is processed.
func (m *Machine) runStep() error {
    const (
        actionTime     = 3 * time.Second  // Ordinary input without window creation.
        frameTime      = 10 * time.Second // Extra work during WM_CREATE and initial layout.
        callsPerColumn = 32               // Allow periodic paint and resize to overlap at each pixel column.
    )

    if m.manualFrame {
        return m.run(manualFrameLimits(), frameCalls, interactiveInstructions)
    }

    calls := interactiveCallLimit
    limits := runLimits{action: actionTime}

    //Existing GL contexts can issue tens of thousands of immediate vertex calls
    //per frame. Retain a finite, separate per-turn allowance for these clients.
    if m.opengl.current[mainThreadID] != nullHandle {
        calls = max(calls, glFrameCalls)
        limits.action = frameTime
    }

    //a software client polling between complete copies also builds a whole frame
    if m.rasterPending && m.rasterClient() {
        limits.action = frameTime
    }

    //the first WM_CREATE and WM_PAINT can include an entire directory tree
    if m.parent == nil && !m.Profile.TimedJobs && m.Image != nil && m.Image.kind == windowAPI {
        //compute threads can compress a whole image between two calls
        limits.worker = encodingInstructions

        if m.initialized {
            limits.window = frameTime - limits.action
        } else {
            limits.frame = frameCalls
            limits.action = frameTime
        }
    }

    if m.WakeDelay() > 0 {
        //a resize can coincide with a periodic repaint, each sampling and
        //drawing every column through several device and graphics calls
        width := m.sizes[m.clientHWND][0]
        calls = max(calls, callsPerColumn * min(width, maxSurfaceAxis))
    }

    return m.run(limits, calls, interactiveInstructions)
}

// batchLimits bounds a compiler pass on slow hosts. A job without output
// always has a one-minute limit. WebAssembly allows longer gaps between
// library blocks. No job can extend its original six-minute deadline.
func batchLimits() runLimits {
    const (
        nativeProgress = 30 * time.Second // Maximum silence between native output writes.
        batchSilence   = time.Minute      // Initial wait and maximum gap on WebAssembly.
        batchDeadline  = 6 * time.Minute  // Absolute cap even for jobs producing constant output.
    )

    progress := nativeProgress

    if runtime.GOOS == "js" {
        progress = batchSilence
    }

    return runLimits{
        action:   batchSilence,
        progress: progress,
        total:    batchDeadline,
    }
}

// RunBatch grants an explicitly selected batch job a longer, still finite
// slice for CPU-intensive work such as compiling and linking a large unit.
// Growing output can renew the wait up to the absolute batch limit.
// Interactive calls keep the usual limits, including after this call returns.
func (m *Machine) RunBatch() error {
    if m.independentViewer() != nil || m.Presentation != nil && m.find != nil {
        return m.Run()
    }

    return m.run(batchLimits(), batchCallLimit, batchInstructions)
}

// RunBatchWithEvents runs a synchronous batch on the caller's thread. Between
// CPU slices it lets the host service its own events without reentering the
// guest. The original execution limits cover all slices, including time spent
// in poll. A nil poll uses RunBatch directly. Both paths return guest errors.
func (m *Machine) RunBatchWithEvents(poll func()) error {
    if poll == nil {
        return m.RunBatch()
    }

    previous := m.AsyncStartup
    m.AsyncStartup = true

    defer func() {
        m.AsyncStartup = previous
    }()

    for {
        if err := m.RunBatch(); err != nil {
            return err
        }

        if !m.Busy() {
            return nil
        }

        poll()
    }
}

// Busy reports whether a guest yielded to the host with its call still
// active. Resume it with Run or cancel with Close before another PM event.
func (m *Machine) Busy() bool {
    return m.computing
}

// yieldJob returns control to the host without resetting the job budget.
// Canceling the iterator unwinds the active guest stack.
func (m *Machine) yieldJob() {
    m.computing = true

    resume := m.yieldUI(nil)

    m.computing = false

    if !resume {
        panic(exited{})
    }
}

// run shares one deadline and API budget across all nested guest callbacks.
func (m *Machine) run(limits runLimits, calls int, instructions uintptr) error {
    now := time.Now()

    m.usage.begin(now)

    defer m.usage.end()
    defer m.placeChildDrawings()

    //a filter may repaint its owner during the next dialog interaction
    //resuming a published band also needs a fresh surface for the next write
    for p := m.Presentation; p != nil; p = p.ModalOwner() {
        p.bandSurface = nil
    }

    if m.BackgroundReady() {
        if m.pendingWindow == nil && m.pump.work == waitingFrame {
            m.pump.work = activeFrame
        }

        m.sliceEnd = now.Add(hostSlice)
    } else if !m.computing && (m.mainPipe == nil || m.parent == nil) {
        m.extended = false
        jobLimit, _ := m.Profile.jobLimits()

        if limits.total > 0 && !m.Profile.TimedJobs {
            jobLimit = limits.total
        }

        m.jobEnd = now.Add(jobLimit)
        m.deadline = now.Add(limits.action)
        m.windowAllowance = limits.window
        m.frameReserve = max(0, limits.frame - calls)
        m.readAllowance = limits.read
        m.outputWait = limits.progress
        m.budget = calls
        m.instructions = instructions
        m.workerInstructions = limits.worker
        m.sliceEnd = now.Add(hostSlice)
    }

    if m.pendingWindow == nil {
        m.pump.workerPending = false
        m.pump.ranWorker = false

        if m.AsyncWorkers && !m.computing && (m.parallel != nil || m.interactive.enabled) {
            m.sliceEnd = now.Add(inputSlice)
        }
    }

    workerFrames := runtime.GOOS == "js" && m.AsyncFrames && (m.parallel != nil || m.rasterClient())
    mediaWaits := runtime.GOOS == "js" && m.Profile.VirtualMedia && m.Profile.PaceMedia

    if !m.interactive.enabled && !m.canOpenModal && !m.AsyncStartup &&
        !workerFrames && !mediaWaits && !m.Profile.TimedJobs {
        return m.runSlice()
    }

    if m.resume == nil {
        m.resume, m.stopModal = iter.Pull(m.runInteractive)
    }

    m.pump.driving = m.AsyncFrames && !m.AsyncStartup && !m.Profile.TimedJobs

    m.beginInteractiveTurn(now, limits, calls)

    result, ok := m.resume()

    m.endInteractiveTurn()

    m.pump.driving = false

    if !ok || result != nil {
        m.stopModal()

        m.resume, m.stopModal = nil, nil
    }

    return result
}

// useAllowance adds a one-time interval to the current request and clears
// the reservation. Creating controls or rereading the same bytes cannot
// keep an unresponsive guest alive or restart an expired request.
func (m *Machine) useAllowance(now time.Time, allowance *time.Duration) {
    extra := *allowance
    *allowance = 0

    if extra <= 0 || m.Profile.TimedJobs || !now.Before(m.deadline) {
        return
    }

    m.deadline = m.deadline.Add(extra)

    if m.deadline.After(m.jobEnd) {
        m.deadline = m.jobEnd
    }
}

// extendOutputDeadline gives a growing virtual file time to produce its
// next block. The absolute job deadline and API budget never move.
func (m *Machine) extendOutputDeadline(now time.Time) {
    if m.outputWait <= 0 || m.Profile.TimedJobs || !now.Before(m.deadline) {
        return
    }

    m.readAllowance = 0

    next := now.Add(m.outputWait)

    if next.After(m.jobEnd) {
        next = m.jobEnd
    }

    if next.After(m.deadline) {
        m.deadline = next
    }
}

// runInteractive preserves the guest's nested callback stack while a modal
// dialog waits for input. It services window queries at the same wait.
// Close stops the iterator before freeing CPU contexts.
func (m *Machine) runInteractive(yield func(error) bool) {
    m.yieldUI = func(err error) bool {
        for yield(err) {
            if m.answerWindowQuery() {
                //leave the interrupted message wait at the same yield
                err = nil

                continue
            }

            m.deliverInputFocus()

            return true
        }

        return false
    }

    if err := m.runSlice(); err != nil {
        yield(err)
    }

    m.yieldUI = nil
}

// runSlice advances to a blocking import, processor exit or guest fault.
func (m *Machine) runSlice() (err error) {
    const (
        extendedScratchBytes = 128 * bytesPerMiB // Independent of physical RAM and capped to the virtual drive budget.
        shortYieldLimit      = 8                 // One-millisecond worker sleeps allowed per host turn.
    )

    if m.stopped {
        return fmt.Errorf("process stopped")
    }

    defer func() {
        if x := recover(); x != nil {
            m.stopped = true

            m.network.close()

            if _, ok := x.(exited); !ok {
                err = fmt.Errorf("%s: %v", m.Name, x)

                if m.LastAPI != "" {
                    err = fmt.Errorf("%w (API #%d, %s)", err, m.Calls, m.LastAPI)
                }
            }
        }
    }()

    //unwind worker and callback contexts before running thread one's exit list
    defer m.finishProcessExit()

    if !m.initialized {
        if err := m.prepareGuestDirectories(); err != nil {
            return err
        }

        m.initialized = true

        if m.Profile.ExtendedScratch && !nativeHeap {
            m.Drive.scratch = extendedScratchBytes
        }

        if m.Profile.VirtualMedia {
            m.media = &virtualMedia{}
        }

        m.initLibraries()
    }

    m.shortYields = shortYieldLimit

    if m.answerWindowQuery() {
        return nil
    }

    if change := m.pendingClientPosition; change.window != nullHandle {
        m.pendingClientPosition = positionChange{}

        m.reportPosition(change)
    }

    m.deliverInputFocus()

    m.rasterFrame = nil
    m.rasterPending = false
    m.display.pending = false
    m.display.clockWake = time.Time{}

    m.pollTimers(time.Now())
    m.wakeInputReaders()
    m.completeAudio(time.Now())
    m.playElement(time.Now())
    m.playMusic(time.Now())

    //a periodic invalidation can share the queued resize paint
    if len(m.blocked) > 0 && m.resumeSleepers(time.Now()) &&
        len(m.queue) > 0 && m.queue[len(m.queue) - 1].event[1] == paint {
        m.runWorker()
    }

    for m.toolUntil.IsZero() || time.Now().Before(m.toolUntil) {
        if !m.process.mainSuspended && !m.waitingForMessage() {
            m.mainReadQueue = nil

            if m.execute() {
                m.endProcess(rcOK)

                break
            }

            if m.pendingLayout {
                m.formatControls()

                continue
            }
        }

        if m.display.pending || m.rasterPending {
            if len(m.workers) > 0 {
                m.runFrameWorker()
            }

            break
        }

        if m.pump.workerPending {
            break
        }

        //the initial thread can post to a sleeping PM thread and wait for its reply in one turn
        if len(m.workers) == 0 && (m.mainEvent != nil || m.mainReadQueue != nil) && len(m.blocked) != 0 {
            m.waitingForMessage()
        }

        if len(m.workers) == 0 {
            m.pump.work = noFrameWork

            break
        }

        //return to WinGetMsg before offering the host another input turn
        m.runFrameWorker()
    }

    if !m.stopped && m.toolUntil.IsZero() {
        m.syncFrameClient()
        m.prepareContainers()
        m.prepareOwnerLists()
        m.prepareMenuLabels()
    }

    return nil
}

// invoke calls a guest window procedure synchronously. Save the interrupted
// registers, arrange a system calling convention stack and return its EAX.
func (m *Machine) invoke(proc int, args ...int) int {
    if proc == nullPointer {
        return unhandledMessage
    }

    defer m.restoreCallback(m.saveCallback())

    stack := m.reg(sp) - dwordBytes * (1 + len(args)) // Return trap followed by the arguments.

    m.words(stack, append([]int{traps}, args...)...)
    m.set(sp, stack)
    m.set(ip, proc)
    m.execute()

    return m.reg(ax)
}

// saveCallback preserves the interrupted CPU at the next nesting level.
// Flat PM procedures and segmented signal callbacks share the depth limit.
func (m *Machine) saveCallback() uintptr {
    check(m.depth < len(m.contexts), "callback depth limit")

    // Nested PM calls need separate contexts. Reuse them across messages.
    if m.contexts[m.depth] == 0 {
        uc(ctxAlloc(m.handle, &m.contexts[m.depth]))
    }

    ctx := m.contexts[m.depth]

    uc(ctxSave(m.handle, ctx))

    m.depth++

    return ctx
}

// restoreCallback restores the registers and nesting of an interrupted caller.
func (m *Machine) restoreCallback(ctx uintptr) {
    m.depth--

    uc(ctxRestore(m.handle, ctx))
}

// maxArgumentWords includes WinCreateWindow's final pPresParams pointer.
// Keep PM_FLAT_ARGUMENTS in the native import snapshot in sync. Each guest
// parameter in this call occupies one ULONG on the x86 stack.
const maxArgumentWords = 13

// params holds the OS/2 arguments in declaration order. Pointers stay in
// the guest address space until explicitly read or written.
type params [maxArgumentWords]int

// arguments fetches the OS/2 call frame in one transfer. The stack starts just
// below the end of its LX object, so an early call may have fewer words.
func (m *Machine) arguments() (p params) {
    start := m.reg(sp) + dwordBytes // Skip the flat return address.
    n := len(p) * dwordBytes

    if start <= m.Image.stack {
        n = min(n, m.Image.stack - start)
    }

    raw := m.read(start, n)

    for i := range n / dwordBytes {
        p[i] = int(le.Uint32(raw[i * dwordBytes:]))
    }

    return p
}

// rootDepth is the outermost guest turn, outside nested OS/2 callbacks.
const rootDepth = 0

// atMainRoot reports whether the main thread can yield without suspending
// a nested callback or a worker.
func (m *Machine) atMainRoot() bool {
    return m.workerID == mainThreadID && m.depth == rootDepth
}

// rasterClient identifies the main PM loop of a client with a persistent
// display DC. Popup callbacks, workers and video have independent schedules.
func (m *Machine) rasterClient() bool {
    return m.atMainRoot() && m.parent == nil && !m.Profile.TimedJobs && !m.manualFrame &&
        m.Image != nil && m.Image.kind == windowAPI && m.Presentation != nil &&
        !m.workerFrame && m.modal == nil && m.liveWindow(m.clientHWND) &&
        m.windowDCs[m.clientHWND] && m.parents[m.clientHWND] == m.frameHWND &&
        !m.renderingVideo()
}

// extendRaster lets a PM main loop build the next frame from its own pixels.
// Count each completed CPU slice against the same finite filter allowance.
// Only a guest import resets the count. The job deadline stays unchanged.
func (m *Machine) extendRaster(limit, maximum uintptr) bool {
    if limit != interactiveInstructions || maximum < limit || !m.rasterClient() {
        return false
    }

    m.display.uninterrupted += limit

    return m.display.uninterrupted <= maximum - limit
}

// traceImport formats a copy of the guest parameters only when tracing is
// active. Ordinary calls keep their parameter array on the stack.
func (m *Machine) traceImport(name string, p params) {
    fmt.Fprintf(m.Trace, "%s%s %x\n", strings.Repeat("  ", m.depth), name, p[:traceArgumentCount])
}

// execute runs the current thread until a return or wait. Interactive frames
// and bounded workers can resume across multiple instruction slices without
// losing registers or extending the enclosing execution deadline.
// The backend chooses a time or count limit once per entry into the CPU.
// A two-byte INT3/RET stub for each import yields to the host. A synchronous
// WinSendMsg can re-enter the guest while the caller's CPU context is saved.
func (m *Machine) execute() bool {
    const (
        cooperativeInstructions = 1_000_000              // Bound UI polling latency during concurrent work.
        filterInstructions      = 64_000_000             // Initial allowance for long native image filters.
        transferInstructions    = 65_536                 // Short turns while threads compete for a device.
        workerCallLimit         = 900_000_000            // Long, multi-pass file and memory benchmark jobs.
        toolTimeout             = time.Minute            // One bounded turn for a child job before it yields.
        timerPollMask           = 256 - 1                // Check scheduled DOS events every 256 iterations.
        workerPollMask          = 1024 - 1               // Sample worker fairness and the guest clock every 1024 iterations.
        workerSlice             = time.Millisecond       // Prevent foreground I/O from starving timer workers.
        filterSlice             = 250 * time.Millisecond // Publish progress during long synchronous filters.
    )

    owner := m

    if m.parent != nil {
        owner = m.parent
    }

    cooperative := !m.process.exiting && owner.Profile.TimedJobs &&
        owner.yieldUI != nil &&
        (m.parent != nil || m.workerID != mainThreadID)
    limit := m.instructions

    //long image filters can run for many blocks between PM calls
    interactive := m.manualFrame && !cooperative && m.yieldUI != nil

    polling := interactive && m.pump.driving
    computing := !cooperative && !m.manualFrame && m.workerID != mainThreadID &&
        m.atThreadRoot() && m.workerInstructions > limit

    //a text program can compute between VIO calls without entering a PM callback
    consoleMain := limit == interactiveInstructions && m.atMainRoot() &&
        m.parent == nil && !m.manualFrame && !m.process.exiting &&
        m.console != nil && m.Image != nil && m.Image.kind != windowAPI
    commandBatch := limit == batchInstructions && m.command != nil && m.atMainRoot() &&
        m.parent == nil && m.toolUntil.IsZero() && !m.Profile.TimedJobs && m.outputWait > 0

    //a synchronous PM startup may unpack its program before creating a
    //message queue. Charge each slice to the same finite launch budget.
    startup := m.process.startingPM && !m.interactive.enabled && !m.manualFrame &&
        !m.Profile.TimedJobs && m.depth == rootDepth && m.atThreadRoot()

    if computing {
        limit = m.workerInstructions
    } else if consoleMain {
        limit = batchInstructions
    } else if polling {
        limit = frameInstructions
    } else if runtime.GOOS == "js" && m.atMainRoot() && m.renderingVideo() {
        //allow audio refills and key releases during expensive software rendering
        limit = min(limit, frameInstructions)
    } else if interactive && runtime.GOOS == "js" {
        //keep the desktop responsive during compression on slower Wasm engines
        limit = cooperativeInstructions
    } else if m.manualFrame {
        limit = max(limit, filterInstructions)
    }

    if cooperative {
        limit = cooperativeInstructions

        if (m.workerID != mainThreadID && m.media != nil && len(m.media.ready) > 0) ||
            (!m.toolUntil.IsZero() && (m.workerID != mainThreadID || len(m.workers) > 0)) {
            //give competing threads time to run between device transfers
            limit = transferInstructions
        }

        if !owner.extended {
            owner.extended = true
            owner.deadline = time.Now().Add(toolTimeout)
            owner.budget = batchCallLimit

            if owner.deadline.After(owner.jobEnd) {
                owner.deadline = owner.jobEnd
            }

            if m.workerID != mainThreadID && m.parent == nil {
                //timed file and memory suites run several passes in one worker
                owner.budget = workerCallLimit
                owner.deadline = owner.jobEnd
            }
        }
    }

    isolated := cooperative && m.parent != nil && m.workerID == mainThreadID && len(m.workers) == 0
    timeout, count := cpuSlice(limit, isolated)
    quantum := count

    //modal support alone does not let a synchronous console host resume a yield
    if (computing || consoleMain && (m.AsyncStartup || m.interactiveTurn())) && m.yieldUI != nil {
        _, quantum = cpuSlice(cooperativeInstructions, false)
    }

    pc := m.reg(ip)
    started := time.Now()
    ran := false
    workerRoot := m.workerID != mainThreadID && m.atThreadRoot()
    parallel := m.parallel != nil && workerRoot
    frameWorker := m.pump.dispatch && workerRoot

    for {
        if m.command != nil && m.command.related != 0 && m.atMainRoot() && m.budget & workerPollMask == 0 {
            m.advanceSessions(nil, false)
        }

        if m.process.queuedSignals != 0 && m.atMainRoot() && !m.process.exiting &&
            m.process.mustComplete[mainThreadID] == 0 {
            m.deliverSignals()

            pc = m.reg(ip)
        }

        now := time.Now()

        //a frame worker must run a bounded guest step before it can yield
        if (polling || m.AsyncStartup && m.yieldUI != nil) &&
            (!frameWorker || ran) && now.After(m.sliceEnd) {
            if frameWorker {
                m.pump.work = activeFrame
                m.preempted = true

                return false
            }

            m.pump.incomplete = polling

            m.yieldJob()

            m.pump.incomplete = false

            now = time.Now()
            started = now
            m.sliceEnd = now.Add(hostSlice)
        }

        if ran && m.atMainRoot() && m.yieldVideo(started, now) {
            return false
        }

        if m.interactiveTurn() && (m.budget <= 0 || !now.Before(m.deadline)) {
            //yield instead of terminating a guest that used its per-action allowance
            m.yieldJob()

            now = time.Now()
            started = now
        }

        if !parallel || m.parallel.current.remaining == 0 {
            m.budget--
        }

        reading := m.media != nil && len(m.media.ready) != 0

        check(m.budget >= 0 && now.Before(m.deadline), "execution budget exceeded")

        if len(m.audio.waiting) != 0 && m.atMainRoot() && m.reg(cs) == flatCodeSelector {
            m.completeAudio(now)
        }

        if (len(m.eventTimers) > 0 || len(m.blocked) > 0) &&
            m.atThreadRoot() && (cooperative || m.budget & timerPollMask == 0) {
            before := len(m.workers)

            m.pollTimers(now)

            if m.workerID != mainThreadID && len(m.workers) > before {
                m.preempted = true

                return false
            }
        }

        if ran && m.atThreadRoot() && !m.toolUntil.IsZero() &&
            (!now.Before(m.toolUntil) || (m.workerID == mainThreadID && len(m.workers) > 0)) {
            //the creator and its workers each get a turn before the next process
            m.preempted = m.workerID != mainThreadID

            return false
        }

        if reading && m.atThreadRoot() && m.pauseForRead(now) {
            return false
        }

        if cooperative && ran && m.workerID != mainThreadID && m.atThreadRoot() &&
            (len(m.workers) > 0 || !m.toolUntil.IsZero()) &&
            (m.budget & workerPollMask == 0 || now.Sub(started) >= workerSlice) {
            //a foreground I/O loop can otherwise starve its timer worker
            m.preempted = true

            return false
        }

        if cooperative && m.budget & workerPollMask == 0 {
            //the global information segment exposes a live millisecond clock
            m.writeGlobalInfo(m.wallClock.at(now), m.uptimeMS(now))
        }

        if cooperative && now.After(owner.sliceEnd) {
            m.presentVideo()
            m.presentRaster()

            owner.yieldJob()

            started = time.Now()
            owner.sliceEnd = started.Add(hostSlice)

            continue
        }

        size := count
        probe := false

        if parallel {
            size, probe = m.turnSize(count)
        }

        var rc int32
        var apiFrame nativeAPIFrame

        batched, crossedImport := false, false

        glHook := !parallel && !cooperative && !computing && m.Image.thunkMode != "1" && m.glFastEligible()
        thunks := m.prepareAPIThunks(!parallel && !cooperative && !computing && !polling && !glHook)

        if glHook {
            code, after, _, limited := m.glFastTurn(pc, size)

            if code >= 0 {
                rc, pc, batched = code, after, true

                if limited && rc == ucSuccess {
                    ran = true

                    continue
                }
            }
        }

        if !batched {
            chunk := quantum

            if runtime.GOOS == "js" && m.AsyncFrames && m.yieldUI != nil && m.rasterClient() {
                //use the same polling granularity for a GPI client as for DIVE
                _, chunk = cpuSlice(frameInstructions, false)
            }

            if size > chunk && m.yieldUI != nil {
                rc = m.emulateSlices(pc, size, chunk)
                pc = m.reg(ip)
            } else if m.nativeBridgeEnabled() {
                rc, apiFrame = nativeAPITurn(m, pc, timeout, size)
                pc = int(apiFrame.pc)

                m.apiBridge.turns++

                if apiFrame.valid != 0 {
                    m.apiBridge.frames++
                }
            } else {
                rc = m.emulate(uint64(pc), timeout, size)
                pc = m.reg(ip)
            }

            if rc == ucSuccess && m.apiThunk.mapped &&
                (thunks || !parallel && !cooperative && !computing && !interactive) {
                apiFrame.valid = 0
                rc, pc = m.finishAPIThunk(pc, timeout)
            }

            if thunks {
                crossedImport = m.drainAPIThunks()

                if crossedImport && rc == ucSuccess {
                    //replay already charged the imports, so release the unused interrupt reservation
                    m.budget++
                }
            }
        }

        ran = true
        addr := pc - breakpointBytes

        if probe && rc == ucSuccess && pc != nullPointer {
            m.parallel.current = computeTurn{
                remaining: count - size,
                eligible:  true,
            }

            if runtime.GOOS == "js" {
                m.parallel.current.entry = pc
                m.parallel.current.stack = m.reg(sp)
            }

            m.preempted = true

            return false
        }

        //a translation block may end before the next PM call
        if rc == ucSuccess && pc != nullPointer && computing && m.canRotateWorker() {
            //a runnable PM worker can rotate without blocking its input thread
            m.preempted = true

            return false
        }

        if rc == ucSuccess && pc != nullPointer && !m.process.exiting {
            //the next iteration still checks the dispatch budget and deadline
            if commandBatch || startup {
                continue
            }

            if !cooperative && !interactive && !crossedImport && !m.extendVideo(limit) &&
                !m.extendRaster(limit, filterInstructions) && !m.extendAdapterScan(size) {
                check(m.interactiveTurn(), "guest stopped or instruction budget reached at %#x", pc)

                //keep normal event delivery atomic until a computation outlasts its CPU turn
                if !time.Now().Before(m.sliceEnd) {
                    m.yieldJob()

                    started = time.Now()
                }
            }

            if interactive && limit > encodingInstructions {
                //subsequent chunks bound host latency during a long encoding pass
                limit = encodingInstructions
                timeout, count = cpuSlice(limit, false)
            }

            if interactive && !polling && time.Since(started) >= filterSlice {
                m.yieldJob()

                started = time.Now()
                m.sliceEnd = started.Add(hostSlice)
            }

            continue
        }

        if rc == ucSuccess {
            panic(fmt.Errorf("guest stopped or instruction budget reached at %#x", pc))
        }

        // UC_ERR_EXCEPTION is expected for the INT3 import stubs.
        if rc != ucException {
            panic(fmt.Errorf("CPU stopped at %#x (%s)", pc, errorString(rc)))
        }

        if addr == traps || addr == farSignalReturn && m.process.inSignal && m.reg(cs) == m.segments[traps] {
            return true
        }

        if m.console != nil && addr >= firstFarInterrupt && addr < farStubEnd &&
            m.reg(cs) == m.segments[traps] {
            index, valid := farInterruptIndex(addr)

            check(valid, "unexpected guest far interrupt at %#x", addr)

            code := m.termCall(index)

            if code == wait {
                m.set(ip, addr - farInterruptDelta)

                return false
            }

            m.set(ax, code)

            continue
        }

        slot := m.importAt(addr)

        if slot == nil {
            panic(fmt.Errorf("unexpected guest interrupt at %#x", addr))
        }

        m.Calls++

        if m.display.uninterrupted != 0 && m.atMainRoot() {
            m.display.uninterrupted = 0
        }

        m.LastAPI = slot.name

        var p params

        if apiFrame.valid != 0 {
            p = apiFrame.decoded()
        } else {
            p = m.arguments()
        }

        if m.Trace != nil {
            m.traceImport(slot.name, p)
        }

        if m.apiThunk.mapped {
            switch slot.name {
                case "DosRequestMutExSem", "WinRequestMutExSem", "DosReleaseMutExSem":
                    m.apiThunk.mutexCandidate = p[0]
            }
        }

        result := slot.invoke(m, p)

        if slot.flags & restoresContext != 0 {
            //an unwind may already have consumed the return address
            pc = m.reg(ip)
        }

        if result == wait && slot.flags & fullWordResult == 0 {
            check(m.atThreadRoot(), "nested wait unsupported")
            m.set(ip, addr)

            return false
        }

        if m.mainPipe != nil && m.atMainRoot() {
            m.mainPipe = nil
        }

        m.set(ax, result)

        if m.rasterPending && m.atMainRoot() {
            return false
        }

        if m.opengl.workerPause {
            m.preempted = true

            return false
        }
    }
}

// output sends unredirected tool diagnostics to the owning session. Pipes
// and files are handled before this point. A prelinked IDE child retains its
// independent transcript. The root console enforces the session quota.
func (m *Machine) output(b []byte) {
    if m.parent != nil && m.parent.Child == nil {
        if m.parent.term != nil {
            m.parent.videoTTY(b)
        } else {
            m.parent.output(b)
        }

        return
    }

    const maxConsoleBytes = 1 << 20 // Cap redirected guest output retained in memory.

    check(len(m.outputBytes) + len(b) <= maxConsoleBytes, "console output limit")

    m.outputBytes = append(m.outputBytes, b...)
}

// Console returns accumulated CP850 output as UTF-8 with control characters
// removed except for line feeds and tabs. Reading it leaves the buffer intact.
func (m *Machine) Console() string {
    const omit = -1 // strings.Map drops a rune for a negative return value.

    return strings.Map(func(c rune) rune {
        if c >= ' ' && c != '\x7f' || c == '\n' || c == '\t' {
            return c
        }

        return omit
    }, decode(m.outputBytes))
}
