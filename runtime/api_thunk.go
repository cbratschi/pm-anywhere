package pm

import (
    "os"
    "runtime"
    "strings"
    "time"
)

// The optional flat ABI uses space between the existing trap tile and heap.
// Each import has a fixed code address; tables and the command ring are
// separated into RX, read-only and RW mappings respectively.
const (
    apiThunkBase         = traps + tileBytes
    apiThunkBytes        = 256
    apiThunkSlots        = 8192 // Bounded generated entry table; later imports fall back.
    apiThunkCodeBytes    = apiThunkSlots * apiThunkBytes
    apiThunkTables       = apiThunkBase + apiThunkCodeBytes
    apiThunkChars        = 256 // Fast path for the low Unicode code units.
    apiThunkTableBytes   = apiThunkChars * dwordBytes
    apiThunkTableCount   = 64 // Allow the known LIBUNI ordinals through 60.
    apiThunkConfig       = apiThunkTables + apiThunkTableCount * apiThunkTableBytes
    apiThunkRing         = apiThunkConfig + page
    apiThunkLimit        = apiThunkConfig
    apiThunkArrayBase    = apiThunkConfig + dwordBytes
    apiThunkArrayStride  = apiThunkArrayBase + dwordBytes
    apiThunkArrayCount   = apiThunkArrayStride + dwordBytes
    apiThunkVertexBytes  = 3 * dwordBytes
    apiThunkUnicode      = 0xff // Pure scalar result already returned by guest.
    apiThunkCapacity     = 1024
    apiThunkEntryShift   = 5 // Eight ULONGs per entry.
    apiThunkEntryBytes   = 1 << apiThunkEntryShift
    apiThunkHeaderBytes  = 2 * dwordBytes
    apiThunkMutexDepth   = apiThunkRing + dwordBytes
    apiThunkMutexHandle  = apiThunkArrayCount + dwordBytes
    apiThunkMutexRequest = 0xfe
    apiThunkMutexRelease = 0xfd
    apiThunkData         = apiThunkRing + apiThunkHeaderBytes
    apiThunkRingBytes    = (apiThunkHeaderBytes + apiThunkCapacity * apiThunkEntryBytes + page - 1) & -page
    apiThunkStackArgs    = 5 * dwordBytes // Return address and four saved registers/flags.
    apiThunkSavedResult  = 3 * dwordBytes // Saved EAX below EDX, ECX and status.
)

// apiThunkMode selects only explicitly requested Apple silicon experiments.
func apiThunkMode() string {
    if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
        mode := os.Getenv("PMANYWHERE_API_THUNKS")

        if mode == "unicode" || mode == "1" || mode == "leaf" {
            return mode
        }
    }

    return ""
}

// apiThunkSpec identifies only handlers whose result is a pure scalar or
// whose void commands can safely be replayed in the original order.
func apiThunkSpec(mode string, spec *flatExport) (args, unicodeArg int, ok bool) {
    if mode == "" || spec == nil {
        return 0, -1, false
    }

    if strings.HasPrefix(spec.key, "LIBUNI.") {
        switch spec.name {
            case "UniTolower", "UniToupper":
                return 1, 0, true

            case "UniTransLower", "UniTransUpper", "UniQueryXdigit", "UniQuerySpace",
                "UniQueryPrint", "UniQueryGraph", "UniQueryCntrl", "UniQueryAlpha",
                "UniQueryUpper", "UniQueryPunct", "UniQueryLower", "UniQueryDigit", "UniQueryAlnum":
                return 2, 1, true
        }
    }

    if mode != "unicode" && (strings.HasPrefix(spec.key, "DOSCALLS.") || strings.HasPrefix(spec.key, "PMWIN.")) {
        switch spec.name {
            case "DosRequestMutExSem", "WinRequestMutExSem":
                return 2, -1, true

            case "DosReleaseMutExSem":
                return 1, -1, true
        }
    }

    if mode == "1" && strings.HasPrefix(spec.key, "OPENGL.") {
        op := glFastOpcode(spec.name)

        if op != 0 {
            return int(op &^ glFastArrayFlag) - 1, -1, true
        }
    }

    return 0, -1, false
}

// apiEntryAddress returns the stable guest entry, not the fallback interrupt.
func apiEntryAddress(mode string, index int, spec *flatExport) int {
    if _, _, ok := apiThunkSpec(mode, spec); ok && index < apiThunkSlots {
        return apiThunkBase + index * apiThunkBytes
    }

    return trapAddress(index)
}

// apiThunkState records process-local mappings and bounded ring accounting.
type apiThunkState struct {
    mapped         bool
    limit          int
    batches        int
    calls          int
    array          [3]int
    mutexCandidate int // Most recent ordinary mutex handle.
    mutexHandle    int
    mutexDepth     int
    bindings       []byte // Encoded GL argument count or Unicode marker, indexed by import.
}

// apiThunkCode emits a flat x86 cdecl thunk. The opcode bytes below are
// Intel instruction encodings, not virtual OS/2 identifiers. The fallback
// preserves the original argument frame, flags and registers.
func apiThunkCode(index, args, unicodeArg, ordinal int, op byte) []byte {
    address := apiThunkBase + index * apiThunkBytes

    var code []byte

    emit := func(b ...byte) { code = append(code, b...) }
    imm := func(value int) { code = le.AppendUint32(code, uint32(value)) }

    var fallback []int

    branch := func(op byte) {
        emit(0x0f, op + 0x10) // Near conditional branch.

        fallback = append(fallback, len(code))

        imm(0)
    }

    //Arithmetic instructions affect only the six arithmetic flags.
    //LAHF/SETO preserve them without POPFD's control-state boundary.
    emit(0x50, 0x0f, 0x90, 0xc0, 0x9f, 0x50, 0x51, 0x52) // PUSH EAX; SETO AL; LAHF; PUSH EAX; PUSH ECX; PUSH EDX.

    if unicodeArg >= 0 {
        emit(0x0f, 0xb7, 0x54, 0x24, byte(apiThunkStackArgs + unicodeArg * dwordBytes)) // MOVZX EDX, WORD [ESP+arg].
        emit(0x81, 0xfa)
        imm(apiThunkChars) // CMP EDX, character limit.
        branch(0x73)       // JAE fallback.
    }

    emit(0xa1)
    imm(apiThunkRing) // MOV EAX, [count].
    emit(0x3b, 0x05)
    imm(apiThunkLimit)                               // CMP EAX, [limit].
    branch(0x73)                                     // JAE fallback.
    emit(0x89, 0xc1, 0xc1, 0xe1, apiThunkEntryShift) // MOV ECX,EAX; SHL ECX,entryShift.
    emit(0x81, 0xc1)
    imm(apiThunkData) // ADD ECX, entries.
    emit(0xc7, 0x01)
    imm(index) // MOV [ECX], binding index.

    if unicodeArg >= 0 {
        emit(0x8b, 0x14, 0x95)
        imm(apiThunkTables + ordinal * apiThunkTableBytes) // MOV EDX,[EDX*4+table].
    } else if op == apiThunkMutexRequest || op == apiThunkMutexRelease {
        emit(0x8b, 0x54, 0x24, apiThunkStackArgs) // MOV EDX,[ESP+handle].
        emit(0x85, 0xd2)                          // TEST EDX,EDX.
        branch(0x74)                              // JE fallback.
        emit(0x3b, 0x15)
        imm(apiThunkMutexHandle)     // CMP EDX,[mirrored handle].
        branch(0x75)                 // JNE fallback.
        emit(0x89, 0x51, dwordBytes) // MOV [ECX+handle],EDX.

        if op == apiThunkMutexRequest {
            emit(0x8b, 0x54, 0x24, apiThunkStackArgs + dwordBytes) // MOV EDX,[ESP+timeout].
            emit(0x89, 0x51, 2 * dwordBytes)                       // MOV [ECX+timeout],EDX.
        }

        emit(0x8b, 0x15)
        imm(apiThunkMutexDepth) // MOV EDX,[mirror depth].

        if op == apiThunkMutexRequest {
            emit(0x81, 0xfa)
            imm(maxMutexRequests) // CMP EDX,maxDepth.
            branch(0x73)          // JAE fallback.
            emit(0x42)            // INC EDX.
        } else {
            emit(0x85, 0xd2) // TEST EDX,EDX.
            branch(0x74)     // JE fallback.
            emit(0x4a)       // DEC EDX.
        }

        emit(0x89, 0x15)
        imm(apiThunkMutexDepth) // MOV [mirror depth],EDX.
        emit(0x31, 0xd2)        // XOR EDX,EDX: rcOK.
    } else if op & glFastArrayFlag != 0 {
        //Only the bounded, position-only packed float array uses this path.
        emit(0x8b, 0x44, 0x24, apiThunkStackArgs) // MOV EAX,[ESP+index].
        emit(0x3b, 0x05)
        imm(apiThunkArrayCount)      // CMP EAX,[validated index count].
        branch(0x73)                 // JAE fallback, including signed negatives and disabled arrays.
        emit(0x89, 0x41, dwordBytes) // Save index in ring.
        emit(0x0f, 0xaf, 0x05)
        imm(apiThunkArrayStride) // IMUL EAX,[stride].
        emit(0x03, 0x05)
        imm(apiThunkArrayBase) // ADD EAX,[base].

        for i := range apiThunkVertexBytes / dwordBytes {
            emit(0x8b, 0x50, byte(i * dwordBytes))     // MOV EDX,[EAX+component].
            emit(0x89, 0x51, byte((i + 2) * dwordBytes)) // MOV [ECX+snapshot],EDX.
        }

        emit(0xa1)
        imm(apiThunkRing) // Reload ring count.
        emit(0x31, 0xd2)  // XOR EDX,EDX: virtual void result.
    } else {
        for i := range args {
            emit(0x8b, 0x54, 0x24, byte(apiThunkStackArgs + i * dwordBytes)) // MOV EDX,[ESP+arg].
            emit(0x89, 0x51, byte((i + 1) * dwordBytes))                     // MOV [ECX+arg],EDX.
        }

        emit(0x31, 0xd2) // XOR EDX,EDX: virtual void result.
    }

    emit(0x89, 0x54, 0x24, apiThunkSavedResult) // MOV [ESP+saved EAX],EDX.
    emit(0x40, 0xa3)
    imm(apiThunkRing)                                          // INC EAX; MOV [count],EAX: publish last.
    emit(0x5a, 0x59, 0x58, 0x04, 0x7f, 0x9e, 0x58, nearReturn) // POP EDX; POP ECX; POP EAX; ADD AL,127 (OF); SAHF; POP EAX; RET.

    for _, offset := range fallback {
        le.PutUint32(code[offset:], uint32(len(code) - offset - dwordBytes))
    }

    emit(0x5a, 0x59, 0x58, 0x04, 0x7f, 0x9e, 0x58, 0xe9) // Restore original frame and arithmetic flags; JMP rel32.
    imm(trapAddress(index) - address - len(code) - dwordBytes)
    check(len(code) <= apiThunkBytes, "API thunk too large")

    return code
}

// installAPIThunk generates code and authoritative character data only for
// allowlisted imports. The ordinary two-byte trap stays intact.
func (m *Machine) installAPIThunk(index int) {
    spec := m.imports[index].flatExport
    args, unicodeArg, ok := apiThunkSpec(m.Image.thunkMode, spec)

    if !ok || index >= apiThunkSlots {
        return
    }

    if !m.apiThunk.mapped {
        check(apiThunkRing + apiThunkRingBytes <= video, "API thunk mapping overlaps video memory")
        uc(memMap(m.handle, apiThunkBase, apiThunkCodeBytes, trapPermissions))
        uc(memMap(m.handle, apiThunkTables, apiThunkTableCount * apiThunkTableBytes, readAccess))
        uc(memMap(m.handle, apiThunkConfig, page, readAccess))
        uc(memMap(m.handle, apiThunkRing, apiThunkRingBytes, dataPermissions))

        m.apiThunk.mapped = true
    }

    if unicodeArg >= 0 {
        check(spec.ordinal < apiThunkTableCount, "Unicode table ordinal out of range")

        table := make([]byte, apiThunkTableBytes)

        for char := range apiThunkChars {
            var p params

            p[unicodeArg] = char

            le.PutUint32(table[char * dwordBytes:], uint32(spec.call(m, p)))
        }

        m.write(apiThunkTables + spec.ordinal * apiThunkTableBytes, table)
    }

    if len(m.apiThunk.bindings) <= index {
        m.apiThunk.bindings = append(m.apiThunk.bindings, make([]byte, index + 1 - len(m.apiThunk.bindings))...)
    }

    if unicodeArg >= 0 {
        m.apiThunk.bindings[index] = apiThunkUnicode
    } else {
        switch spec.name {
            case "DosRequestMutExSem", "WinRequestMutExSem":
                m.apiThunk.bindings[index] = apiThunkMutexRequest

            case "DosReleaseMutExSem":
                m.apiThunk.bindings[index] = apiThunkMutexRelease

            default:
                m.apiThunk.bindings[index] = glFastOpcode(spec.name)
        }
    }

    m.write(apiThunkBase + index * apiThunkBytes, apiThunkCode(index, args, unicodeArg, spec.ordinal, m.apiThunk.bindings[index]))
}

// prepareAPIThunks keeps command deferral off for any observable tracing,
// concurrent execution, timer or worker activity.
func (m *Machine) prepareAPIThunks(allowed bool) bool {
    if !m.apiThunk.mapped {
        return false
    }

    limit := 0

    if allowed && m.Trace == nil && m.audit == nil && m.workerID == mainThreadID && m.workerTIB == nullPointer && m.parent == nil &&
        len(m.workers) == 0 && len(m.blocked) == 0 &&
        len(m.eventTimers) == 0 && len(m.audio.waiting) == 0 && m.toolUntil.IsZero() && !m.display.pending {
        limit = min(apiThunkCapacity, max(0, m.budget))
    }

    if limit != m.apiThunk.limit {
        m.words(apiThunkLimit, limit)

        m.apiThunk.limit = limit
    }

    var array [3]int

    if limit != 0 && m.Image.thunkMode == "1" {
        if g := m.opengl.contexts[m.opengl.current[m.workerID]]; g != nil {
            _, _, drawable := m.glWindow(g.window)
            a := g.arrays.vertex

            if drawable && a.enabled && !g.arrays.normal.enabled && !g.arrays.color.enabled &&
                !g.arrays.texture.enabled && a.kind == glFloatType && a.components == 3 &&
                a.stride > 0 && a.address > 0 && a.address < virtualAddressLimit {
                span := m.memorySpan(a.address, virtualAddressLimit - a.address)

                if span.flags & (pagGuard | pagCommit | readAccess) == pagCommit | readAccess &&
                    span.end - a.address >= apiThunkVertexBytes {
                    array = [3]int{a.address, a.stride, (span.end - a.address - apiThunkVertexBytes) / a.stride + 1}
                }
            }
        }
    }

    if m.apiThunk.array != array {
        m.words(apiThunkArrayBase, array[:]...)

        m.apiThunk.array = array
    }

    handle, depth := 0, 0

    if limit != 0 && m.Image.thunkMode != "unicode" {
        candidate := m.apiThunk.mutexCandidate

        if sem := m.mutex[candidate]; sem != nil && !sem.abandoned &&
            (!sem.owned() || sem.tid == m.mutexTID()) {
            handle, depth = candidate, sem.depth
        }
    }

    if m.apiThunk.mutexHandle != handle {
        m.words(apiThunkMutexHandle, handle)

        m.apiThunk.mutexHandle = handle
    }

    if m.apiThunk.mutexDepth != depth {
        m.words(apiThunkMutexDepth, depth)

        m.apiThunk.mutexDepth = depth
    }

    return limit != 0
}

// drainAPIThunks applies committed commands before another ordinary API or
// observable CPU yield. Unicode results are already computed in guest code.
func (m *Machine) drainAPIThunks() {
    used := m.word(apiThunkRing)

    check(used >= 0 && used <= m.apiThunk.limit, "invalid API command count")

    if used == 0 {
        return
    }

    data := m.read(apiThunkData, used * apiThunkEntryBytes)

    m.words(apiThunkRing, 0)

    m.apiThunk.batches++

    m.apiThunk.calls += used
    m.budget -= used

    check(m.budget >= 0 && time.Now().Before(m.deadline), "execution budget exceeded")

    clear(m.glFast.spans[:])

    m.glFast.vertexEpoch++

    var g *glContext

    checkedGL := false

    for i := range used {
        const deadlinePoll = 64 // Bound host replay time between deadline checks.

        if i % deadlinePoll == 0 {
            check(time.Now().Before(m.deadline), "execution budget exceeded")
        }

        record := data[i * apiThunkEntryBytes:]
        index := int(le.Uint32(record))

        check(index < len(m.apiThunk.bindings), "invalid API command index")

        slot := &m.imports[index]
        op := m.apiThunk.bindings[index]

        check(op != 0, "invalid API command")

        m.Calls++

        m.LastAPI = slot.name

        if op == apiThunkMutexRequest || op == apiThunkMutexRelease {
            p := params{int(le.Uint32(record[dwordBytes:])), int(le.Uint32(record[2 * dwordBytes:]))}

            check(p[0] == m.apiThunk.mutexHandle && slot.invoke(m, p) == rcOK, "invalid deferred mutex")

            m.apiThunk.mutexDepth = m.mutex[p[0]].depth
        } else if op != apiThunkUnicode {
            if !checkedGL {
                g = m.glCurrent()
                checkedGL = true
            }

            var p params

            for j := range int(op &^ glFastArrayFlag) - 1 {
                p[j] = int(le.Uint32(record[(j + 1) * dwordBytes:]))
            }

            switch slot.name {
                case "glArrayElement":
                    check(g != nil && m.apiThunk.array[1] > 0, "invalid deferred GL array")

                    var snapshot glFastCall

                    snapshot.readMask = 1

                    copy(snapshot.arrays[0][:], record[2 * dwordBytes:2 * dwordBytes + apiThunkVertexBytes])
                    m.glArrayElementContext(g, p, &snapshot)

                case "glBegin":
                    if g != nil {
                        m.glBeginContext(g, p)
                    }

                case "glEnd":
                    if g != nil {
                        m.glEndContext(g)
                    }

                default:
                    m.glFast.vertexEpoch++

                    check(slot.invoke(m, p) == unusedParam, "unexpected deferred scalar result")
            }
        }
    }

    check(time.Now().Before(m.deadline), "execution budget exceeded")

    if m.atMainRoot() {
        m.display.uninterrupted = 0
    }
}

// insideAPIThunk recognizes an interrupted generated code sequence.
func insideAPIThunk(pc int) bool {
    return pc >= apiThunkBase && pc < apiThunkBase + apiThunkCodeBytes
}

// boundEntryAddress preserves static and late procedure pointer identity.
func (m *Machine) boundEntryAddress(index int, spec *flatExport) int {
    if m.Image == nil {
        return trapAddress(index)
    }

    return apiEntryAddress(m.Image.thunkMode, index, spec)
}

// fallbackAPIAddress recognizes a generated entry for segmented conversion.
func (m *Machine) fallbackAPIAddress(addr int) int {
    if m.apiThunk.mapped && insideAPIThunk(addr) && (addr - apiThunkBase) % apiThunkBytes == 0 {
        index := (addr - apiThunkBase) / apiThunkBytes

        if index < len(m.imports) && m.boundEntryAddress(index, m.imports[index].flatExport) == addr {
            return trapAddress(index)
        }
    }

    return addr
}

// APIThunkStats reports host-only diagnostics for generated ABI execution.
type APIThunkStats struct {
    Calls   int // Guest calls consumed by generated code rather than traps.
    Batches int // Committed ring drains.
}

// APIThunkStats returns the process-local totals, including non-GL calls.
func (m *Machine) APIThunkStats() APIThunkStats {
    return APIThunkStats{Calls: m.apiThunk.calls, Batches: m.apiThunk.batches}
}
