package main

import (
    "bytes"
    "encoding/json"
    "errors"
    "testing"

    pm "pmanywhere/runtime"
)

// TestAssessmentCounts checks that repeated calls and unknown imports
// are counted separately even when a command aborts with an error.
func TestAssessmentCounts(t *testing.T) {
    a := assessment{
        Observations: &pm.Observations{
            Imports: []pm.Import{{
                Key:   "PMWIN.920",
                Name:  "WinSendMsg",
                Calls: 100,
            }, {
                Key:   "UNKNOWN.1",
                Calls: 1,
            }, {
                Key: "UNKNOWN.2",
            }},
        },
        Stage: "command",
    }

    var output bytes.Buffer

    if err := a.write(&output, errors.New("unsupported")); err != nil {
        t.Fatal(err)
    }

    var got assessment

    if err := json.Unmarshal(output.Bytes(), &got); err != nil {
        t.Fatal(err)
    }

    if got.Static != 3 || got.Reached != 2 || got.Unmapped != 2 ||
        got.ReachedUnmapped != 1 || got.Failure != "unsupported" {
        t.Fatalf("unexpected assessment: %+v", got)
    }
}
