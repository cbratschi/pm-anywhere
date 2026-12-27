package pm

import (
    "sort"
    "strconv"
    "strings"
    "time"
    "unicode"

    "golang.org/x/text/encoding/charmap"
)

// dispatch handles process, file, profile and semaphore calls before routing
// the remaining imports to Presentation Manager. Results become guest EAX.
func (m *Machine) dispatch(api string, p params) int {
    if strings.HasPrefix(api, "Dive") {
        return m.diveAPI(api, p)
    }

    if strings.HasPrefix(api, "Uni") {
        return m.unicodeAPI(api, p)
    }

    switch api {
        case "mciSendCommand":
            return m.masterAudio(p)

        case "RexxRegisterFunctionDll", "RexxDeregisterFunction":
            return m.rexxFunction(api, p)

        case "DosGetResource", "DosQueryResourceSize":
            key := resourceID{p[1], p[2]}
            addr, ok := m.Image.resourceAddr[key]

            if !ok {
                return rcResourceNotFound
            }

            if api == "DosQueryResourceSize" {
                addr = len(m.Image.resources[key])
            }

            m.words(p[3], addr)

        case "DosFreeResource":
            // Resources are backed by mapped LX pages for the process lifetime.
            return 0

        case "DosSetPriority":
            // Emulate changes to the calling thread's TIB2. The host scheduler is independent.
            if p[0] != 2 || p[3] != 0 || p[1] > 4 {
                return rcInvalidParameter
            }

            addr := tib + 68

            if m.workerID != 0 {
                addr = m.workerTIB + 68
            }

            class, delta := p[1], int(int32(p[2]))

            if delta < -31 || delta > 31 {
                return rcInvalidParameter
            }

            if class == 0 {
                old := m.word(addr)
                class = old >> 8
                delta += int(int8(old))
            }

            m.words(addr, class << 8 | (min(31, max(-31, delta)) & 255))

        case "DosSuspendThread":
            return m.suspendWorker(p[0])

        case "DosVerifyPidTid":
            return m.verifyThread(p[0], p[1])

        case "DosQueryMem":
            return m.queryMemory(p)

        case "DosQueryProcType":
            return m.queryProcType(p)

        case "DosSetExtLIBPATH", "DosQueryExtLIBPATH":
            return m.extLibraryPath(api, p)

        case "DosAcknowledgeSignalException":
            if p[0] != 1 && p[0] != 3 && p[0] != 4 {
                return rcInvalidSignal
            }

            m.process.pendingSignals &^= 1 << p[0]

        case "DosCreateQueue", "DosOpenQueue", "DosWriteQueue", "DosReadQueue",
            "DosPeekQueue", "DosQueryQueue", "DosPurgeQueue", "DosCloseQueue":
            return m.queueAPI(api, p)

        case "DosEnterMustComplete", "DosExitMustComplete":
            return m.mustComplete(api, p[0])

        case "DosKillProcess":
            return m.killProcess(p[0], p[1])

        case "DosRaiseException", "DosUnwindException":
            return m.exceptionAPI(api, p)

        case "DosGetSharedMem":
            return m.getShared(p[0], p[1])

        case "DosEnumAttribute":
            return m.enumAttributes(p)

        case "DosResetBuffer":
            //virtual files are immediately coherent within the sandbox
            if p[0] != 0xffffffff && p[0] > 2 && m.Drive.handles[p[0]] == nil {
                return rcInvalidHandle
            }

        case "DosWaitThread":
            return m.waitThread(p[0], p[1])

        case "DosKillThread":
            return m.killWorker(p[0])

        case "DosResumeThread":
            return m.resumeWorker(p[0])

        case "DosCreateThread":
            return m.enqueueWorker(p)

        case "DosCreatePipe", "DosDupHandle", "DosCreateNPipe", "DosConnectNPipe",
            "DosPeekNPipe", "DosQueryNPHState", "DosWaitNPipe", "DosDisconnectNPipe":
            //only sessions with an explicitly assigned child can create named pipes
            if api == "DosCreateNPipe" && m.Child == nil {
                return rcAccessDenied
            }

            return m.pipeAPI(api, p)

        case "PrfQueryProfileData", "PrfCloseProfile", "PrfWriteProfileData", "PrfOpenProfile":
            //the sandbox has no system profile or persistent OS/2 INI file
            return 0

        case "PrfQueryProfileSize":
            m.words(p[3], 0)

            return 0

        case "PrfWriteProfileString":
            return 0

        case "DosGetDateTime":
            now := time.Now()
            _, zone := now.Zone()
            year, month, day := now.Date()
            minutes := -zone / 60

            m.write(p[0], []byte{
                byte(now.Hour()),
                byte(now.Minute()),
                byte(now.Second()),
                byte(now.Nanosecond() / 10000000),
                byte(day),
                byte(month),
                byte(year),
                byte(year >> 8),
                byte(minutes),
                byte(minutes >> 8),
                byte(now.Weekday()),
            })

        case "DosQueryDBCSEnv":
            //the virtual CP850 session has no double-byte lead ranges
            if p[0] < 2 {
                return rcBufferOverflow
            }

            m.write(p[2], []byte{0, 0})

        case "DosSetExceptionHandler", "DosUnsetExceptionHandler":
            head := tib

            if m.workerID != 0 {
                head = m.workerTIB
            }

            if api == "DosSetExceptionHandler" {
                m.words(p[0], m.word(head))
                m.words(head, p[0])
            } else if m.word(head) == p[0] {
                m.words(head, m.word(p[0]))
            } else {
                return rcInvalidParameter
            }

        case "DosExitList":
            //exit callbacks are unavailable when the emulated process is released
            return 1

        case "DosQueryCP":
            // The current code page is the only one installed in the virtual session.
            if p[0] < 4 {
                return rcCodePageListTooSmall
            } // ERROR_CPLIST_TOO_SMALL

            m.words(p[1], 850)
            m.words(p[2], 4)

        case "DosScanEnv":
            name := m.text(p[0])

            for pos := env; pos < env + page; {
                entry := m.text(pos)

                if entry == "" {
                    break
                }

                key, _, found := strings.Cut(entry, "=")

                if found && strings.EqualFold(key, name) {
                    m.words(p[1], pos + len(key) + 1)

                    return 0
                }

                pos += len(entry) + 1
            }

            return rcEnvVarNotFound // ERROR_ENVVAR_NOT_FOUND

        case "DosAllocThreadLocalMemory":
            return m.threadMemory(p[0], p[1])

        case "DosFreeThreadLocalMemory":
            return m.freeThreadMemory(p[0])

        case "SplEnumQueue":
            //the sandbox has no printer queues or remote spooler connections
            for _, out := range p[4:7] {
                if out != 0 {
                    m.words(out, 0)
                }
            }

            return 0

        case "DosTrueGetMessage":
            if p[7] != 0 {
                m.words(p[7], 0)
            }

            return rcMessageUnavailable // ERROR_MR_UN_ACC_MSGF

        case "DosQuerySysInfo":
            if p[0] < qsvMaxPathLength || p[1] > qsvInt10Enabled ||
                p[0] > p[1] || p[2] == 0 || p[3] < 4 * (p[1] - p[0] + 1) {
                return rcInvalidParameter
            }

            info := [qsvInt10Enabled + 1]int{
                qsvMaxPathLength:       260,
                qsvMaxTextSessions:     128,
                qsvMaxPMSessions:       32,
                qsvMaxVDMSessions:      1,
                qsvBootDrive:           3,
                qsvDynPriVariation:     1,
                qsvMaxWait:             32,
                qsvMinSlice:            1,
                qsvMaxSlice:            16,
                qsvPageSize:            page,
                qsvVersionMajor:        20,
                qsvVersionMinor:        40,
                qsvTotPhysMem:          physicalMemory,
                qsvTotResMem:           32 << 20,
                qsvTotAvailMem:         32 << 20,
                qsvMaxPrMem:            32 << 20,
                qsvMaxShMem:            32 << 20,
                qsvTimerInterval:       160,
                qsvMaxCompLength:       255,
                qsvForegroundFSSession: 1,
                qsvForegroundProcess:   m.word(pib),
                qsvNumProcessors:       1,
                qsvMaxProcesses:        1 + len(m.toolsRunning),
                qsvVirtualAddressLimit: virtualAddressLimit >> 20,
            }

            now := time.Now()
            info[qsvMSCount] = int(now.UnixMilli() & 0xffffffff)
            info[qsvTimeLow] = int(now.Unix())

            m.words(p[2], info[p[0]:p[1] + 1]...)

        case "DosQueryCollate":
            // Provide byte-order weights for the single-byte guest code page.
            if p[0] < 256 {
                return rcBufferOverflow
            }

            var weights [256]byte

            for i := range weights {
                weights[i] = byte(i)
            }

            m.write(p[2], weights[:])
            m.words(p[3], len(weights))

        case "DosMapCase":
            if p[0] > maxFile {
                return rcInvalidParameter
            }

            data := m.read(p[2], p[0])
            cp := charmap.CodePage850

            for i, b := range data {
                if upper, ok := cp.EncodeRune(unicode.ToUpper(cp.DecodeByte(b))); ok {
                    data[i] = upper
                }
            }

            m.write(p[2], data)

        case "DosSearchPath":
            return m.searchPath(p)

        case "DosSetFileInfo":
            f := m.Drive.handles[p[0]]

            if f == nil {
                return rcInvalidHandle
            }

            return m.setFileInfo(f.key, p)

        case "DosSetPathInfo":
            return m.setFileInfo(m.Drive.resolve(m.text(p[0])), p)

        case "DosQueryFileInfo":
            f := m.Drive.handles[p[0]]

            if f == nil {
                return rcInvalidHandle
            }

            if fileStatusSize(p[1]) == 0 {
                return rcInvalidLevel
            }

            return m.fileInfo(f.key, p)

        case "DosQueryPathInfo":
            return m.pathInfo(p)

        case "DosFindFirst":
            return m.findFirst(p)

        case "DosFindNext":
            return m.findNext(p[0], p[1], p[2], p[3])

        case "DosFindClose":
            if m.searches[p[0]] == nil {
                return rcInvalidHandle
            }

            delete(m.searches, p[0])

        case "DosQueryFSInfo":
            if p[0] == 4 && m.media != nil && m.media.optical && p[1] == 1 && p[3] >= 18 {
                m.words(p[2], 0, 1, cdSectors, 0)
                m.write(p[2] + 16, []byte{0, cdSectorBytes >> 8})

                return 0
            }

            if m.Drive.disk(p[0]) == 0 {
                return rcInvalidDrive
            }

            if p[1] == 1 && p[3] >= 18 {
                used := 0

                for _, data := range m.Drive.files {
                    used += (len(data) + diskBlockBytes - 1) / diskBlockBytes
                }

                blocks := (2 * maxFile + m.Drive.scratch) / diskBlockBytes

                m.words(p[2], 0, 8, blocks, max(0, blocks - used))
                m.write(p[2] + 16, []byte{0, 2})
            } else if p[1] == 2 && p[3] >= 16 {
                m.words(p[2], 0)
                m.write(p[2] + 4, []byte("\x08PMANYWRE\x00"))
            } else {
                return rcInvalidLevel
            }

        case "DosQueryFSAttach":
            k := m.Drive.resolve(m.text(p[0]))

            if len(k) != 3 {
                return rcInvalidDrive
            }

            if m.word(p[4]) < 16 {
                return rcBufferOverflow
            }

            m.write(p[3], []byte{3, 0, 2, 0, 4, 0, 0, 0, k[0], ':', 0, 'H', 'P', 'F', 'S', 0})
            m.words(p[4], 16)

        case "DosGetInfoBlocks":
            return m.infoBlocks(api, p)

        case "DosQueryAppType":
            m.words(p[1], m.Image.kind)

        case "DosExit":
            if p[0] == 0 && m.workerID != 0 {
                panic(workerExit{})
            }

            m.ExitCode = p[1]

            panic(exited{})

        case "DosSetSignalExceptionFocus":
            m.words(p[1], p[0])

        case "DosGiveSharedMem":
            return m.giveShared(p)

        case "DosSetMem":
            return m.setMemory(p)

        case "DosGetNamedSharedMem", "DosAllocMem", "DosAllocSharedMem", "DosFreeMem":
            rc := m.memoryAPI(api, p[0], p[1], p[2])

            if rc == 0 && (api == "DosAllocMem" || api == "DosAllocSharedMem") {
                m.recordAllocation(m.word(p[0]), api, p)
            }

            if rc == 0 && api == "DosAllocSharedMem" && p[3] & 0x100 != 0 {
                if m.process.gettable == nil {
                    m.process.gettable = make(map[int]bool)
                }

                m.process.gettable[m.word(p[0])] = true
            }

            if rc == 0 && api == "DosAllocSharedMem" && p[3] & 0x200 != 0 {
                if m.giveable == nil {
                    m.giveable = make(map[int]bool)
                }

                m.giveable[m.word(p[0])] = true
            }

            return rc

        case "DosSelToFlat":
            a := m.reg(ax)

            if a == 0 {
                return 0
            }

            return m.segment(a >> wordBits) + a & wordMask

        case "DosFlatToSel":
            return m.flatToSel(m.reg(ax))

        case "DosQueryModuleName":
            name := m.Name

            if module := systemModules[p[0]]; module != "" {
                name = "C:\\OS2\\DLL\\" + module + ".DLL"
            } else if p[0] >= 2 {
                if p[0] - 2 >= len(m.Image.libraries) {
                    return rcInvalidHandle
                }

                name = m.Image.libraries[p[0] - 2].name
            }

            m.putText(p[2], name, p[1])

        case "DosQueryProcAddr":
            if p[3] == 0 {
                return rcInvalidParameter
            }

            if systemModules[p[0]] != "" {
                return m.systemProcedure(p)
            }

            if p[0] < 2 || p[0] - 2 >= len(m.Image.libraries) {
                return rcInvalidHandle
            }

            lib := m.Image.libraries[p[0] - 2].image
            ord := p[1]

            if ord == 0 {
                ord = lib.names[m.text(p[2])]
            }

            address := lib.export(ord)

            if address == 0 {
                return rcProcNotFound
            }

            m.words(p[3], address)

        case "DosFreeModule":
            if systemModules[p[0]] != "" {
                return 0
            }

            // Prelinked modules are pinned until the process exits.
            if p[0] < 2 || p[0] - 2 >= len(m.Image.libraries) {
                return rcInvalidHandle
            }

        case "DosLoadModule":
            name := strings.ToUpper(m.text(p[2]))

            if !strings.HasSuffix(name, ".DLL") {
                name += ".DLL"
            }

            if p[3] == 0 {
                return rcInvalidParameter
            }

            for handle, module := range systemModules {
                if name == module + ".DLL" || name == "C:\\OS2\\DLL\\" + module + ".DLL" {
                    m.words(p[3], handle)

                    return 0
                }
            }

            for _, lib := range m.Image.libraries {
                if name == lib.name || "C:\\" + name == lib.name {
                    m.words(p[3], lib.handle)

                    return 0
                }
            }

            //a PMWP probe requires shell associations beyond the static object APIs
            return rcModuleNotFound

        case "DosSelectSession":
            if m.term == nil || !m.term.debugSession || p[0] != terminalPID {
                return rcAccessDenied
            }

            return 0

        case "DosDebug":
            return m.debugDetached(p[0])

        case "DosStartSession":
            return m.startSession(p)

        case "DosExecPgm":
            return m.execGuest(p)

        case "DosWaitChild":
            return m.waitChild(p)

        case "DosSetRelMaxFH":
            delta := int(int32(m.word(p[0])))
            limit := min(64, max(3, m.fileLimit + delta))

            m.words(p[0], limit - m.fileLimit)
            m.words(p[1], limit)

            m.fileLimit = limit

        case "DosQueryFHState":
            if p[0] > 2 && m.Drive.handles[p[0]] == nil {
                return rcInvalidHandle
            }

            m.words(p[1], 2)

        case "DosQueryCtryInfo":
            if p[0] < 12 {
                return rcBufferOverflow
            }

            n := min(p[0], 44)

            //COUNTRYINFO for the virtual US English CP850 session
            data := [44]byte{
                12: '$',
                17: ',',
                19: '.',
                21: '/',
                23: ':',
                26: 2,
                28: ',',
            }

            m.write(p[2], data[:n])
            m.words(p[2], 1, 850, 0)
            m.words(p[3], n)

        case "DosQueryHType":
            m.words(p[1], 0)
            m.words(p[2], 0)

        case "DosPerfSysCall":
            return m.cpuCounters(p)

        case "DosTmrQueryFreq":
            m.words(p[0], 1000000)

        case "DosTmrQueryTime":
            if m.timerOrigin.IsZero() {
                m.timerOrigin = time.Now()
            }

            ticks := time.Since(m.timerOrigin).Microseconds()

            m.words(p[0], int(uint32(ticks)), int(ticks >> 32))

        case "DosDevIOCtl":
            return m.deviceControl(p)

        case "DosPhysicalDisk":
            return m.physicalDisk(p)

        case "DosDevConfig":
            m.write(p[0], []byte{1})

        case "DosCopy":
            return m.Drive.copyPath(m.text(p[0]), m.text(p[1]), p[2])

        case "DosCreateDir":
            return m.createDirectory(m.text(p[0]), p[1])

        case "DosDeleteDir":
            return m.Drive.removeDirectory(m.text(p[0]))

        case "DosDelete", "DosForceDelete":
            return m.Drive.changeFile(m.text(p[0]), "", false)

        case "DosMove":
            return m.Drive.changeFile(m.text(p[0]), m.text(p[1]), true)

        case "DosOpenL":
            //the sandbox cannot allocate files beyond its per-file quota
            if p[4] != 0 || p[3] > max(maxFile, m.Drive.scratch) {
                return rcDiskFull
            }

            copy(p[4:8], p[5:9])

            return m.dispatch("DosOpen", p)

        case "DosOpen":
            name := m.text(p[0])

            if handle := m.openDevice(name, p[6]); handle != 0 {
                m.words(p[1], handle)
                m.words(p[2], 1)

                return 0
            }

            if strings.HasPrefix(strings.ToUpper(name), "\\PIPE\\") {
                return m.pipeAPI(api, p)
            }

            return m.openRegularFile(name, p)

        case "DosSetFileLocksL":
            return m.setFileLocks(p)

        case "DosSetFilePtrL":
            //the high word must be a sign extension in the bounded drive
            if int32(p[2]) != int32(p[1]) >> 31 || p[4] == 0 {
                return rcInvalidParameter
            }

            rc := m.dispatch("DosSetFilePtr", params{p[0], p[1], p[3], p[4]})

            if rc == 0 {
                m.words(p[4] + 4, 0)
            }

            return rc

        case "DosSetFileSizeL":
            if p[2] != 0 {
                return rcDiskFull
            }

            return m.dispatch("DosSetFileSize", params{p[0], p[1]})

        case "DosRead", "DosWrite", "DosSetFileSize", "DosSetFilePtr", "DosClose":
            if m.pipes[p[0]] != nil {
                return m.pipeAPI(api, p)
            }

            if m.media != nil && (p[0] == cdManager || p[0] == cdDrive) {
                return m.opticalIO(api, p)
            }

            return m.fileAPI(api, p[0], p[1], p[2], p[3])

        case "WinRequestMutExSem":
            return m.dispatch("DosRequestMutExSem", p)

        case "WinWaitEventSem":
            return m.dispatch("DosWaitEventSem", p)

        case "DosOpenEventSem", "DosOpenMutExSem":
            return m.openSemaphore(api, p)

        case "DosCreateEventSem":
            if len(m.events) >= 1024 {
                return rcNotEnoughMemory
            }

            if p[0] != 0 {
                return rcInvalidName
            }

            id := m.next()
            m.events[id] = p[3]

            m.words(p[1], id)

        case "DosCloseEventSem", "DosResetEventSem", "DosPostEventSem",
            "DosWaitEventSem", "DosQueryEventSem":
            count, ok := m.events[p[0]]

            if !ok {
                return rcInvalidHandle
            }

            switch api {
                case "DosCloseEventSem":
                    if m.semRefs[p[0]] > 0 {
                        m.semRefs[p[0]]--
                    } else {
                        delete(m.events, p[0])
                    }

                case "DosPostEventSem":
                    m.events[p[0]]++

                    m.signalWorkers(p[0])

                    if count != 0 {
                        return rcAlreadyPosted
                    }

                case "DosWaitEventSem":
                    if count == 0 && p[1] != 0 && m.workerID != 0 && m.atThreadRoot() {
                        m.waitEvent = p[0]

                        if p[1] != 0xffffffff {
                            m.waitUntil = time.Now().Add(time.Duration(uint32(p[1])) * time.Millisecond)
                        }

                        return wait
                    }

                    if count == 0 && p[1] != 0 && m.workerTIB == 0 && len(m.workers) > 0 {
                        until := time.Now().Add(time.Duration(uint32(p[1])) * time.Millisecond)

                        //a worker can yield before the thread posting the event runs
                        for len(m.workers) > 0 && time.Now().Before(until) {
                            m.runWorker()

                            count = m.events[p[0]]

                            if count != 0 {
                                break
                            }
                        }
                    }

                    if count == 0 {
                        return rcTimeout
                    }

                case "DosQueryEventSem":
                    m.words(p[1], count)

                case "DosResetEventSem":
                    m.words(p[1], count)

                    m.events[p[0]] = 0

                    if count == 0 {
                        return rcAlreadyReset
                    }
            }

        case "DosCreateMutExSem":
            if len(m.mutex) >= 1024 {
                return rcNotEnoughMemory
            }

            id := m.next()

            if p[0] != 0 {
                name := strings.ToUpper(m.text(p[0]))

                if m.mutexNames[name] != 0 {
                    return rcDuplicateName
                }

                m.mutexNames[name] = id
            }

            m.mutex[id] = p[3]

            m.words(p[1], id)

        case "DosRequestMutExSem", "DosReleaseMutExSem", "DosCloseMutExSem":
            return m.mutexCall(api, p)

        case "DosSetDefaultDisk":
            letter := m.Drive.disk(p[0])

            if p[0] == 0 || letter == 0 {
                return rcInvalidDrive
            }

            m.Drive.current = letter

        case "DosSetCurrentDir":
            dir := m.Drive.resolve(m.text(p[0]))

            if !m.Drive.dirs[dir] {
                return rcPathNotFound
            }

            m.Drive.cwd[dir[0]] = strings.ReplaceAll(dir[3:], "\\", "/")

        case "DosQueryCurrentDisk":
            m.words(p[0], int(m.Drive.current - 'A') + 1)
            m.words(p[1], m.Drive.mask)

        case "DosQueryCurrentDir":
            letter := m.Drive.disk(p[0])

            if letter == 0 {
                return rcInvalidDrive
            }

            dir := strings.ReplaceAll(m.Drive.cwd[letter], "/", "\\")
            limit := m.word(p[2])

            if limit <= len(dir) {
                m.words(p[2], len(dir) + 1)

                return rcBufferOverflow
            }

            m.words(p[2], m.putText(p[1], dir, limit))

        case "DosSetMaxFH", "DosError", "DosEnterCritSec", "DosExitCritSec", "DosBeep":

        case "DosAsyncTimer", "DosStartTimer":
            if _, ok := m.events[p[1]]; !ok || p[0] <= 0 || len(m.eventTimers) >= 256 {
                return rcInvalidParameter
            }

            if m.eventTimers == nil {
                m.eventTimers = make(map[int]eventTimer)
            }

            id := m.next()
            period := time.Duration(p[0]) * time.Millisecond
            timer := eventTimer{event: p[1], next: time.Now().Add(period)}

            if api == "DosStartTimer" {
                timer.interval = period
            }

            m.eventTimers[id] = timer

            m.words(p[2], id)

        case "DosStopTimer":
            if _, ok := m.eventTimers[p[0]]; !ok {
                return rcTimerDateTime
            }

            delete(m.eventTimers, p[0])

        case "DosSleep":
            if m.workerID != 0 && m.atThreadRoot() {
                if p[0] != 0 && m.parent == nil && len(m.Tools) == 0 && m.term == nil {
                    //loaders can yield repeatedly while waiting for their peers
                    //give the other threads a turn before reporting an idle window
                    if p[0] == 1 && m.shortYields > 0 {
                        m.shortYields--

                        return wait
                    }

                    m.waitUntil = time.Now().Add(time.Duration(uint32(p[0])) * time.Millisecond)

                    return wait
                }

                if len(m.workers) > 0 {
                    return wait
                }
            }

            if m.workerID == 0 && m.workerTIB == 0 && len(m.blocked) > 0 && p[0] != 0 {
                //a callback can wait for a drawing thread to acknowledge a pause
                if m.resumeSleepers(time.Now(), time.Duration(uint32(p[0])) * time.Millisecond) {
                    m.runWorker()
                }
            }

            if m.term != nil {
                if m.term.polls <= 0 {
                    return wait
                }

                m.term.polls--
            }

        case "PrfQueryProfileInt":
            return p[3]

        case "PrfQueryProfileString":
            return m.putText(p[4], m.text(p[3]), p[5]) + 1

        default:
            return m.pmAPI(api, p)
    }

    return 0
}

// memoryAPI manages page-aligned allocations in the private guest heap.
// Named shared memory is local to this machine and disappears on Close.
func (m *Machine) memoryAPI(api string, address, sizeOrName, sharedSize int) int {
    switch api {
        case "DosGetNamedSharedMem":
            addr := m.shared[m.text(sizeOrName)]

            if addr == 0 {
                return rcFileNotFound
            }

            m.words(address, addr)

        case "DosAllocMem", "DosAllocSharedMem":
            n := sizeOrName

            if api == "DosAllocSharedMem" {
                n = sharedSize
            }

            size := (n + page - 1) & -page

            if size == 0 || len(m.alloc) >= 1024 {
                return rcNotEnoughMemory
            }

            start := heap
            keys := make([]int, 0, len(m.alloc))

            for k := range m.alloc {
                keys = append(keys, k)
            }

            if api == "DosAllocSharedMem" && m.parent != nil {
                for k := range m.parent.alloc {
                    keys = append(keys, k)
                }
            }

            sort.Ints(keys)

            for _, k := range keys {
                if k - start >= size {
                    break
                }

                end := k + m.alloc[k]

                if api == "DosAllocSharedMem" && m.parent != nil {
                    end = max(end, k + m.parent.alloc[k])
                }

                start = max(start, end)
            }

            if start + size > heap + 48 << 20 || size > 32 << 20 {
                return rcNotEnoughMemory
            }

            uc(memMap(m.handle, uint64(start), uintptr(size), 3))

            m.alloc[start] = size

            if api == "DosAllocSharedMem" && sizeOrName != 0 {
                m.shared[m.text(sizeOrName)] = start
            }

            m.words(address, start)

        case "DosFreeMem":
            size := m.alloc[address]

            if size == 0 {
                return rcInvalidAddress
            }

            uc(memUnmap(m.handle, uint64(address), uintptr(size)))
            delete(m.alloc, address)
            delete(m.process.pages, address)
            delete(m.process.gettable, address)
            delete(m.nls.blocks, address)
            delete(m.drag.blocks, address)

            if m.nls.types == address {
                m.nls.types = 0
            }

            delete(m.pmErrors.blocks, address)
            delete(m.giveable, address)

            for k, v := range m.shared {
                if v == address {
                    delete(m.shared, k)
                }
            }
    }

    return 0
}

// dosCall1Module and its peers are stable virtual handles. Keep the dynamic
// allowlist separate from the static registry. No host library is loaded.
const (
    dosCall1Module = 0xff01
    helpModule     = 0xff02
    pmctlsModule   = 0xff03
    dosModule      = 0xff04
    pmwinModule    = 0xff05
    pmshapiModule  = 0xff06
)

// lookupByName is the ordinal sentinel for named OS/2 procedure queries.
const lookupByName = 0

// systemModules is the allowlist for dynamic OS/2 module probes. Handles
// are stable within the virtual process and never identify host libraries.
var systemModules = map[int]string{
    0xff01:    "DOSCALL1",
    0xff02:    "HELPMGR",
    0xff03:    "PMCTLS",
    dosModule: "DOSCALLS",
    0xff05:    "PMWIN",
    0xff06:    "PMSHAPI",
}

// systemExport resolves the name of a guest system procedure without
// allocating a callable interrupt stub for type-only queries.
func (m *Machine) systemExport(p params) string {
    module := systemModules[p[0]] + "."

    name := ""

    if p[1] != 0 {
        name = ordinals[module + strconv.Itoa(p[1])]
    } else {
        requested := strings.ToUpper(m.text(p[2]))

        for _, prefix := range []string{"WIN", "DOS", "PRF"} {
            if strings.HasPrefix(requested, prefix + "32") {
                requested = prefix + requested[len(prefix) + 2:]

                break
            }
        }

        for key, api := range ordinals {
            if strings.HasPrefix(key, module) && strings.EqualFold(api, requested) {
                name = api

                break
            }
        }
    }

    return name
}

// systemProcedure resolves OS/2 exports to the same bounded interrupt stubs
// used by statically linked applications. Unknown ordinals return error 127.
func (m *Machine) systemProcedure(p params) int {
    name := m.systemExport(p)

    if name == "" {
        return rcProcNotFound
    }

    for i, api := range m.imports {
        if name == api {
            m.words(p[3], traps + 2 * (i + 1))

            return 0
        }
    }

    if len(m.imports) >= 32000 {
        return rcNotEnoughMemory
    }

    m.imports = append(m.imports, name)
    m.handlers = append(m.handlers, handlerFor(name))

    m.words(p[3], traps + 2 * len(m.imports))

    return 0
}

// openSemaphore acquires another reference to a process-local semaphore.
func (m *Machine) openSemaphore(api string, p params) int {
    id := m.word(p[1])

    if p[0] != 0 {
        if api == "DosOpenEventSem" {
            return rcSemNotFound
        }

        id = m.mutexNames[strings.ToUpper(m.text(p[0]))]

        if id == 0 {
            return rcSemNotFound
        }
    }

    table := m.events

    if api == "DosOpenMutExSem" {
        table = m.mutex
    }

    if _, ok := table[id]; !ok {
        return rcInvalidHandle
    }

    m.semRefs[id]++

    m.words(p[1], id)

    return 0
}

// dosLoadModule resolves a virtual system module or explicitly supplied LX library
// without a host search.
func (m *Machine) dosLoadModule(p params) int {
    name := strings.ToUpper(m.text(p[2]))

    if !strings.HasSuffix(name, ".DLL") {
        name += ".DLL"
    }

    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    for handle, module := range systemModules {
        if name == module + ".DLL" || name == "C:\\OS2\\DLL\\" + module + ".DLL" {
            m.words(p[3], handle)

            return rcOK
        }
    }

    for _, lib := range m.Image.libraries {
        if name == lib.name || "C:\\" + name == lib.name {
            m.words(p[3], lib.handle)

            return rcOK
        }
    }

    //a PMWP probe requires shell associations beyond the static object APIs
    return rcModuleNotFound
}

// dosQueryModuleName copies a system or guest module path to the caller's buffer.
func (m *Machine) dosQueryModuleName(p params) int {
    name := m.Name

    if module := systemModules[p[0]]; module != "" {
        name = "C:\\OS2\\DLL\\" + module + ".DLL"
    } else if p[0] >= firstDLLHandle {
        if p[0] - firstDLLHandle >= len(m.Image.libraries) {
            return rcInvalidHandle
        }

        name = m.Image.libraries[p[0] - firstDLLHandle].name
    }

    m.putText(p[2], name, p[1])

    return rcOK
}

// dosFreeModule checks the handle and keeps prelinked modules pinned until exit.
func (m *Machine) dosFreeModule(p params) int {
    if systemModules[p[0]] != "" {
        return rcOK
    }

    // Prelinked modules are pinned until the process exits.
    if p[0] < firstDLLHandle || p[0] - firstDLLHandle >= len(m.Image.libraries) {
        return rcInvalidHandle
    }

    return rcOK
}

// dosQueryProcAddr returns a bound system trap or the exact address of a guest DLL
// export.
func (m *Machine) dosQueryProcAddr(p params) int {
    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    if systemModules[p[0]] != "" {
        return m.systemProcedure(p)
    }

    if p[0] < firstDLLHandle || p[0] - firstDLLHandle >= len(m.Image.libraries) {
        return rcInvalidHandle
    }

    lib := m.Image.libraries[p[0] - firstDLLHandle].image
    ord := p[1]

    if ord == lookupByName {
        ord = lib.names[m.text(p[2])]
    }

    address := lib.export(ord)

    if address == nullPointer {
        return rcProcNotFound
    }

    m.words(p[3], address)

    return rcOK
}

// dosQueryProcType distinguishes 16-bit and 32-bit guest exports without allocating a
// new trap.
func (m *Machine) dosQueryProcType(p params) int {
    return m.queryProcType(p)
}

// dosQueryAppType writes the executable type from the loaded image.
func (m *Machine) dosQueryAppType(p params) int {
    m.words(p[1], m.Image.kind)

    return rcOK
}

// dosGetResource writes the mapped address of a typed LX resource.
func (m *Machine) dosGetResource(p params) int {
    key := resourceID{p[1], p[2]}
    addr, ok := m.Image.resourceAddr[key]

    if !ok {
        return rcResourceNotFound
    }

    m.words(p[3], addr)

    return rcOK
}

// dosQueryResourceSize returns the byte length of a mapped LX resource.
func (m *Machine) dosQueryResourceSize(p params) int {
    key := resourceID{p[1], p[2]}
    _, ok := m.Image.resourceAddr[key]

    if !ok {
        return rcResourceNotFound
    }

    m.words(p[3], len(m.Image.resources[key]))

    return rcOK
}

// dosFreeResource keeps mapped LX resource pages alive for the lifetime of the
// process.
func (m *Machine) dosFreeResource(_ params) int {
    // Resources are backed by mapped LX pages for the process lifetime.
    return rcOK
}
