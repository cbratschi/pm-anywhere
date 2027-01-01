package pm

import (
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
