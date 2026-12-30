package pm

import "testing"

// TestPromptToolIdentity verifies that a replacement at either end of an
// explicit grant cannot change the executable or inherit child access.
func TestPromptToolIdentity(t *testing.T) {
    for _, changed := range []string{"root.exe", "tool.exe"} {
        p := newCallbackMachine(t, []byte{nearReturn})
        p.Drive = NewDrive()

        if err := p.EnableTerminal(); err != nil {
            t.Fatal(err)
        }

        if err := p.EnableCommandSession(); err != nil {
            t.Fatal(err)
        }

        for _, name := range []string{"root.exe", "tool.exe"} {
            if _, err := p.Drive.Put(name, []byte(name)); err != nil {
                t.Fatal(err)
            }
        }

        if err := p.AllowTool("ROOT.EXE", "tool.exe"); err != nil {
            t.Fatal(err)
        }

        if p.permitted("C:\\ROOT.EXE")["C:\\TOOL.EXE"] == nil {
            t.Fatal("missing explicit grant")
        }

        if _, err := p.Drive.Put(changed, []byte("replaced")); err != nil {
            t.Fatal(err)
        }

        if len(p.permitted("C:\\ROOT.EXE")) != 0 || p.AllowTool("ROOT.EXE", "../tool.exe") == nil {
            t.Fatal("unsafe helper grant")
        }
    }
}
