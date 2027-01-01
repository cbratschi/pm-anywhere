package vp

import (
    "fmt"

    "pmanywhere/examples/pascal"
)

// CommandProcessor compiles PM Cmd offline from the project source and the
// checksum-verified VP distribution. Only the resulting guest LX leaves
// the compiler session. No guest-supplied compiler or source is accepted.
func CommandProcessor(distribution []byte) ([]byte, error) {
    const success = 0 // VPC exit code for a successful compilation.

    files, err := extract(distribution, false, nil)

    if err != nil {
        return nil, err
    }

    //PM Cmd uses only RTL and OS/2 units, which VPC can build in one Make pass
    placeCompilerMessages(files)

    source, err := encodeSource(pascal.CommandSource)

    if err != nil {
        return nil, err
    }

    result, err := buildProgram(files, source, unitOptions)

    if err != nil {
        return nil, err
    }

    if result.Code != success {
        return nil, fmt.Errorf("PM Cmd compilation failed (%d): %s", result.Code, result.Output)
    }

    return result.EXE, nil
}
