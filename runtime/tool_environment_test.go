package pm

import (
    "bytes"
    "testing"
)

// TestToolEnvironment verifies OS/2 inheritance, an explicit replacement
// crossing a page boundary and isolation from bytes following the block.
func TestToolEnvironment(t *testing.T) {
    const (
        inherited = "PROJECT=parent"
        supplied  = "PROJECT=child\x00TARGET=x86\x00\x00"
        trailing  = "PRIVATE=unrelated"
        boundary  = env - len(inherited)
    )

    parent := newCallbackMachine(t, []byte{nearReturn})
    child := newCallbackMachine(t, []byte{nearReturn})

    if err := parent.SetEnvironment([]string{inherited}); err != nil {
        t.Fatal(err)
    }

    if parent.copyToolEnvironment(child, nullPointer) != rcOK ||
        !bytes.Contains(child.read(env, page), []byte(inherited + "\x00\x00")) {
        t.Fatal("tool lost its inherited guest environment")
    }

    parent.write(boundary, []byte(supplied + trailing))

    if rc := parent.copyToolEnvironment(child, boundary); rc != rcOK {
        t.Fatal("explicit environment", rc)
    }

    want := make([]byte, page)

    copy(want, supplied)

    if !bytes.Equal(child.read(env, page), want) {
        t.Fatal("copied unrelated bytes or retained stale variables")
    }

    parent.write(rasterPage, bytes.Repeat([]byte{'X'}, page))

    if parent.copyToolEnvironment(child, rasterPage) != rcInvalidData ||
        parent.copyToolEnvironment(child, virtualAddressLimit) != rcInvalidAddress ||
        !bytes.Equal(child.read(env, page), want) {
        t.Fatal("an invalid environment changed the child's data")
    }
}

// TestToolProcessSlots keeps live and uncollected children in a shared PID
// range. A helper gets its immediate parent's ID and a bounded deadline.
func TestToolProcessSlots(t *testing.T) {
    const (
        result    = rasterPage       // RESULTCODES.codeTerminate contains the asynchronous PID.
        parentPID = pib + dwordBytes // PIB.pib_ulppid follows the process ID.
    )

    root := newCallbackMachine(t, []byte{nearReturn})
    tool := newCallbackMachine(t, []byte{nearReturn})
    helper := newCallbackMachine(t, []byte{nearReturn})
    sibling := newCallbackMachine(t, []byte{nearReturn})
    root.jobEnd = root.deadline
    tool.parent = root
    helper.parent = tool
    sibling.parent = root

    if root.queueTool(tool, result) != rcOK || tool.queueTool(helper, result) != rcOK {
        t.Fatal("queue nested helper")
    }

    pid := helper.word(pib)

    if pid == tool.word(pib) || helper.word(parentPID) != tool.word(pib) ||
        helper.deadline.IsZero() || helper.deadline.After(tool.deadline) {
        t.Fatal("invalid child identity or deadline")
    }

    helper.stopped = true
    helper.ExitCode = rcOK

    if root.queueTool(sibling, result) != rcOK || sibling.word(pib) == pid {
        t.Fatal("reused a nested PID before its parent collected the result")
    }
}
