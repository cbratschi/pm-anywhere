package program

import (
    "testing"
    "time"
)

// TestWorkspaceMember distinguishes equal executable names even when
// program bytes match. Unique names keep their existing profile identity.
func TestWorkspaceMember(t *testing.T) {
    const (
        first  = "One/Viewer.Exe"
        other  = "Two\\VIEWER.EXE"
        unique = "One/Config.exe"
    )

    archive := resourceArchive(
        t,
        time.Unix(0, 0),
        resourceFixture{name: first, data: []byte("image")},
        resourceFixture{name: other, data: []byte("image")},
        resourceFixture{name: unique, data: []byte("utility")},
        resourceFixture{name: "One/VIEW.CFG", data: []byte("first")},
        resourceFixture{name: "Two/VIEW.CFG", data: []byte("second")},
    )
    cases := []struct {
        member string
        want   string
    }{
        {"one/viewer.exe", first},
        {"TWO\\viewer.exe", other},
        {unique, ""},
    }

    for _, tc := range cases {
        for _, read := range []func([]byte, string) (Companions, error){ArchiveInputs, ArchiveFolder} {
            inputs, err := read(archive, tc.member)

            if err != nil || inputs.WorkspaceMember != tc.want {
                t.Errorf("member %q identified as %q, want %q (%v)", tc.member, inputs.WorkspaceMember, tc.want, err)
            }
        }
    }
}
