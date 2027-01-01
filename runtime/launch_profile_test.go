package pm

import (
    "bytes"
    "runtime"
    "testing"
    "time"
)

// TestLaunchProfileResources starts a one-call guest under each independent
// policy. Only configured virtual media may open, and D: remains reserved
// when the caller supplies its own snapshot.
func TestLaunchProfileResources(t *testing.T) {
    const (
        exitLoop      = 1          // Return to the exit stub after one iteration.
        extendedFile  = 128 << 20  // Original 128 MiB virtual scratch allowance.
        diskCountCall = 1          // PHYS_GET_NUMORDISKS.
        diskOut       = rasterPage // Guest USHORT.
        noDisks       = 0          // Ordinary sessions have no physical disk handles.
        opticalMode   = openDASD | openAccessReadOnly
        result        = diskOut + dwordBytes
        command       = result + 2 * dwordBytes // RESULTCODES precedes the guest path.
        asyncResult   = 2                     // EXEC_ASYNCRESULT.
    )

    type launchCase struct {
        name     string
        profile  LaunchProfile
        tools    map[string][]byte
        scratch  bool
        disks    int
        snapshot bool
    }

    cases := []launchCase{{
        name:  "helper authorization",
        tools: map[string][]byte{"C:\\HELPER.EXE": {nearReturn}},
    }, {
        name:    "timed",
        profile: LaunchProfile{TimedJobs: true},
    }, {
        name:    "scratch",
        profile: LaunchProfile{ExtendedScratch: true},
        scratch: true,
    }, {
        name:    "media",
        profile: LaunchProfile{VirtualMedia: true},
        disks:   diskCount,
    }, {
        name:    "benchmark without tools",
        profile: BenchmarkProfile(),
        scratch: true,
        disks:   diskCount,
    }, {
        name:     "benchmark with mounted D",
        profile:  BenchmarkProfile(),
        tools:    map[string][]byte{"C:\\HELPER.EXE": {nearReturn}},
        scratch:  true,
        disks:    diskCount,
        snapshot: true,
    }}

    for _, test := range cases {
        m := interactiveLoop(t, exitLoop)
        m.manualFrame = false
        m.canOpenModal = false
        m.Profile = test.profile
        m.Tools = test.tools

        if test.snapshot {
            if err := m.Drive.Mount("D", map[string][]byte{"LOCAL.TXT": []byte("local")}); err != nil {
                t.Fatal(err)
            }
        }

        if err := m.Run(); err != nil {
            t.Fatalf("%s: %v", test.name, err)
        }

        if m.Drive.fits("C:\\CACHE", extendedFile) != (nativeHeap || test.scratch) ||
            m.Drive.fits("C:\\CACHE", extendedFile + 1) != nativeHeap {
            t.Fatalf("%s: unexpected guest write allowance %d", test.name, m.Drive.scratch)
        }

        rc := callOrdinal(t, m, "DOSCALLS.287", diskCountCall, diskOut, wordBytes)

        if count := le.Uint16(m.read(diskOut, wordBytes)); rc != rcOK || int(count) != test.disks {
            t.Fatalf("%s: physical disk count %d, return code %d", test.name, count, rc)
        }

        handle := m.openDevice("D:", opticalMode)
        optical := test.disks != noDisks && !test.snapshot

        if (handle == cdDrive) != optical || (optical && m.rejectOpticalWrite(handle) != rcAccessDenied) {
            t.Fatalf("%s: unexpected optical device access %#x", test.name, handle)
        }

        m.putText(command, "C:\\OTHER.EXE", guestPathBytes)

        args := params{2: asyncResult, 5: result, 6: command}

        if rc := m.execGuest(args); rc != rcAccessDenied {
            t.Fatalf("%s: unapproved program returned %d", test.name, rc)
        }
    }
}

// TestLaunchProfileScheduling checks that only timed jobs get the separate
// benchmark limits. A helper grant alone still uses the ordinary batch cap.
func TestLaunchProfileScheduling(t *testing.T) {
    const (
        jobLimit       = 45 * time.Minute
        helperLimit    = 5 * time.Minute
        webJobLimit    = 2 * time.Hour
        webHelperLimit = 10 * time.Minute
        exitLoop       = 1 // Return after one iteration.
    )

    for _, timed := range []bool{false, true} {
        m := interactiveLoop(t, exitLoop)
        m.Profile = LaunchProfile{TimedJobs: timed}

        if !timed {
            m.Tools = map[string][]byte{"C:\\HELPER.EXE": {nearReturn}}
        }

        wantJob, wantHelper := jobLimit, helperLimit

        if runtime.GOOS == "js" && timed {
            wantJob, wantHelper = webJobLimit, webHelperLimit
        }

        job, helper := m.Profile.jobLimits()

        if job != wantJob || helper != wantHelper {
            t.Fatalf("timed %v: job and helper limits %v, %v", timed, job, helper)
        }

        if !timed {
            wantJob = batchLimits().total
        }

        started := time.Now()

        if err := m.RunBatch(); err != nil {
            t.Fatal(err)
        }

        if m.jobEnd.Before(started.Add(wantJob)) || m.jobEnd.After(time.Now().Add(wantJob)) {
            t.Fatalf("timed %v: batch limit %s, want %s", timed, m.jobEnd.Sub(started), wantJob)
        }
    }
}

// TestLaunchProfileHelper runs an authorized synthetic helper with and without
// media. Collecting an existing child does not depend on a later helper grant.
func TestLaunchProfileHelper(t *testing.T) {
    const (
        result     = rasterPage // Guest RESULTCODES.
        exitLoop   = 1          // One loop iteration followed by a normal exit.
        normalExit = 0          // TC_EXIT.
        success    = 0          // Synthetic process return code.
        shortJob   = time.Second
        timeLeft   = shortJob / 2
    )

    for _, profile := range []LaunchProfile{{}, BenchmarkProfile()} {
        m := newAPIMachine(t)
        m.Profile = profile
        m.budget = interactiveCallLimit
        m.instructions = interactiveInstructions
        m.deadline = time.Now().Add(timeLeft)
        m.jobEnd = time.Now().Add(shortJob)

        t.Cleanup(m.Close)

        child := interactiveLoop(t, exitLoop)
        child.parent = m
        child.manualFrame = false

        if rc := m.queueTool(child, result); rc != rcOK {
            t.Fatalf("queue returned %d", rc)
        }

        if child.deadline.After(m.jobEnd) || child.Profile != profile ||
            child.Tools != nil || child.Child != nil {
            t.Fatal("helper escaped its launch profile")
        }

        if !profile.TimedJobs && (child.deadline.After(m.deadline) ||
            child.budget > m.budget || child.instructions > m.instructions) {
            t.Fatal("ordinary helper received extra execution time")
        }

        pid := m.word(result)
        wait := params{2: result, 4: pid}

        if rc := m.waitChild(wait); rc != rcOK ||
            m.word(result) != normalExit || m.word(result + dwordBytes) != success {
            t.Fatalf("wait for helper %d returned %d", pid, rc)
        }

        if (child.media != nil) != profile.VirtualMedia || m.waitChild(wait) != rcNoChildren {
            t.Fatal("incorrect child media or result collected twice")
        }
    }
}

// TestMediaPacingOptIn verifies that a benchmark launch alone cannot
// insert delays, even for a raw timed job with a running helper.
func TestMediaPacingOptIn(t *testing.T) {
    const (
        transfer = 2 * sectorBytes      // A small synthetic two-sector request.
        seek     = 8 * time.Millisecond // One modeled cylinder seek.
    )

    m := &Machine{Profile: BenchmarkProfile(), media: &virtualMedia{}}
    m.toolUntil = time.Now().Add(time.Second)

    m.scheduleRead(transfer, diskRate, seek)

    if len(m.media.ready) != 0 || !m.resumeAt.IsZero() {
        t.Fatal("default raw media read requested a modeled delay")
    }

    m.Profile.PaceMedia = true
    earliest := time.Now().Add(seek + time.Second * transfer / diskRate)

    m.scheduleRead(transfer, diskRate, seek)

    if m.media.ready[mainThreadID].Before(earliest) {
        t.Fatal("explicit pacing omitted the seek or transfer")
    }
}

// The physical read probes use OS/2 Toolkit IOCTL numbers independently
// of the controller's dispatch definitions.
const (
    testPhysicalDisk = 0x09 // IOCTL_PHYSICALDISK
    testReadTrack    = 0x64 // PDSK_READPHYSTRACK
)

// TestVirtualDiskEnd reports a child's failed request on its owning host
// once per disk, leaving the guest error and console output untouched.
func TestVirtualDiskEnd(t *testing.T) {
    const (
        packet   = rasterPage
        noLength = nullPointer // No optional return count.
        turns    = 2           // A repeated attempt must not duplicate the warning.
    )

    var reports []string

    owner := &Machine{media: &virtualMedia{}}
    owner.MediaWarning = func(message string) {
        reports = append(reports, message)
    }

    m := newAPIMachine(t)
    m.parent = owner
    m.media = &virtualMedia{}

    //TRACKLAYOUT for the first sector of cylinder 1024 with a one-entry sector table
    layout := []byte{0, 0, 0, 0, 4, 0, 0, 1, 0, 1, 0, 0, 2}
    destination := packet + len(layout)

    m.write(packet, layout)

    for index := range diskCount {
        m.media.disks[index] = true

        request := params{
            diskHandle + index, testPhysicalDisk, testReadTrack,
            packet, len(layout), noLength, destination, sectorBytes, noLength,
        }

        for range turns {
            if m.dosDevIOCtl(request) != rcInvalidParameter {
                t.Fatal("read beyond the advertised geometry")
            }
        }
    }

    if len(reports) != diskCount || reports[0] == reports[1] ||
        owner.Console() != "" || m.Console() != "" {
        t.Fatal("host reports or guest transcript changed", reports)
    }
}

// TestDiskTransferProtection checks the read-only physical disk interface
// before a controller can update the current track or charge a transfer.
func TestDiskTransferProtection(t *testing.T) {
    const (
        allocation   = rasterPage
        packet       = allocation + dwordBytes
        acquire      = 2 // INFO_GETIOCTLHANDLE
        diskName     = "1:"
        targetTrack  = 7             // A non-adjacent cylinder in this TRACKLAYOUT.
        span         = 2 * page      // A writable page followed by a read-only page.
        guard        = 0x58          // An untouched byte differs from a zero-filled sector.
        returned     = 0x55aa        // A sentinel that cannot be a whole sector count.
        firstDisk    = 0             // Index of physical drive 1.
        firstTrack   = 0             // Initial cylinder on a newly attached disk.
        sectorEntry  = 2 * wordBytes // TRACKLAYOUT sector number and sector size.
        dataPointer  = 6             // DosDevIOCtl pData argument.
        countPointer = 8             // DosDevIOCtl pcbDataLen argument.
    )

    //one sector on head zero, with the first TRACKTABLE entry selecting sector one
    request := []byte{0, 0, 0, targetTrack, 0, 0, 0, 1, 0, 1, 0, 0, 2}
    untouched := bytes.Repeat([]byte{guard}, sectorBytes)
    m := newAPIMachine(t)
    m.Profile = BenchmarkProfile()
    m.media = &virtualMedia{}
    m.toolUntil = time.Now().Add(time.Minute)

    if m.dosAllocMem(params{allocation, span, pagCommit | dataPermissions}) != rcOK {
        t.Fatal("could not prepare track buffers")
    }

    base := m.word(allocation)
    protected := base + page
    length := base + sectorBytes

    m.write(packet, []byte(diskName))

    if m.dosSetMem(params{protected, page, readAccess}) != rcOK {
        t.Fatal("could not protect the second page")
    }

    open := params{acquire, protected, wordBytes, packet, len(diskName)}

    if m.dosPhysicalDisk(open) != rcInvalidAddress || m.media.disks[firstDisk] {
        t.Fatal("opened a disk with a protected handle result")
    }

    open[1] = base

    if m.dosPhysicalDisk(open) != rcOK {
        t.Fatal("could not open a virtual disk")
    }

    handle := int(le.Uint16(m.read(base, wordBytes)))

    m.write(packet, request)

    for _, paced := range []bool{false, true} {
        m.Profile.PaceMedia = paced
        m.media.track[firstDisk] = firstTrack

        clear(m.media.ready)
        m.words(length, returned)
        m.write(base, untouched)

        read := params{handle, testPhysicalDisk, testReadTrack, packet, len(request), nullPointer, base, sectorBytes, length}

        for _, index := range []int{dataPointer, countPointer} {
            bad := read
            bad[index] = protected

            if rc := m.dosDevIOCtl(bad); rc != rcInvalidAddress ||
                m.word(length) != returned || !bytes.Equal(m.read(base, sectorBytes), untouched) ||
                m.media.track[firstDisk] != firstTrack || len(m.media.ready) != 0 {
                t.Fatalf("protected output %d, paced=%v: status %d", index, paced, rc)
            }
        }

        if rc := m.dosDevIOCtl(read); rc != rcOK || m.word(length) != sectorBytes ||
            !bytes.Equal(m.read(base, sectorBytes), make([]byte, sectorBytes)) ||
            m.media.track[firstDisk] != targetTrack || (len(m.media.ready) != 0) != paced {
            t.Fatalf("track read paced=%v: status %d", paced, rc)
        }
    }

    //the header fits, but the sector descriptor would cross into an uncommitted page
    header := request[:len(request) - sectorEntry]
    layout := protected - len(header)

    if m.dosSetMem(params{protected, page, pagDecommit}) != rcOK {
        t.Fatal("could not release the sector table page")
    }

    clear(m.media.ready)
    m.write(layout, header)
    m.words(length, returned)
    m.write(base, untouched)

    read := params{handle, testPhysicalDisk, testReadTrack, layout, len(request), nullPointer, base, sectorBytes, length}

    if m.dosDevIOCtl(read) != rcInvalidAddress || m.word(length) != returned ||
        !bytes.Equal(m.read(base, sectorBytes), untouched) || len(m.media.ready) != 0 {
        t.Fatal("incomplete track table changed the transfer")
    }
}

// TestOpticalTransfer checks a single DosRead spanning several reusable
// buffers. Pacing can affect time only, including across an end-of-disc read.
func TestOpticalTransfer(t *testing.T) {
    const (
        allocated = rasterPage
        actual    = allocated + dwordBytes
        amount    = 2 * mediaChunkBytes + cdSectorBytes
        boundary  = 1 // Unaligned byte guard at each end.
        capacity  = amount + 2 * boundary
        sentinel  = 0x5a // Distinguish an untouched byte from a zero sector.
        flags     = pagCommit | dataPermissions
    )

    m := newAPIMachine(t)
    m.Profile = BenchmarkProfile()
    m.media = &virtualMedia{optical: true}
    m.toolUntil = time.Now().Add(time.Second)

    if m.dosAllocMem(params{allocated, capacity, flags}) != rcOK {
        t.Fatal("cannot allocate CD transfer area")
    }

    base := m.word(allocated)
    request := params{cdDrive, base + boundary, amount, actual}
    untouched := bytes.Repeat([]byte{sentinel}, capacity)
    zeros := make([]byte, amount)

    for _, paced := range []bool{false, true} {
        m.Profile.PaceMedia = paced
        m.media.offset = opticalBytes - amount
        m.media.nextCD = 0

        m.write(base, untouched)

        if rc := m.dosRead(request); rc != rcOK || m.word(actual) != amount || m.media.offset != opticalBytes {
            t.Fatalf("CD transfer paced=%t: status %d, count %d, offset %d", paced, rc, m.word(actual), m.media.offset)
        }

        data := m.read(base, capacity)

        if data[0] != sentinel || data[capacity - boundary] != sentinel || !bytes.Equal(data[boundary:boundary + amount], zeros) {
            t.Fatal("incorrect transfer boundary")
        }

        if scheduled := len(m.media.ready) > 0; scheduled != paced {
            t.Fatalf("unexpected delay for pacing %t", paced)
        }

        if rc := m.dosRead(request); rc != rcOK || m.word(actual) != 0 {
            t.Fatal("reading at end of disc", rc)
        }
    }

    //leave one page beyond the validated buffer and confirm no partial transfer
    m.media.offset = opticalBytes - amount
    request[1] += page

    m.write(base, untouched)

    if m.dosRead(request) != rcInvalidParameter || m.media.offset != opticalBytes - amount ||
        !bytes.Equal(m.read(base, capacity), untouched) {
        t.Fatal("out-of-range request changed guest data or disc position")
    }
}
