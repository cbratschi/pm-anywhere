package desktop

import (
    "slices"
    "testing"
)

// TestSystemSelection checks that row actions cannot grant host paths or
// enable guest commands while the second dialog is just choosing a handler.
func TestSystemSelection(t *testing.T) {
    const (
        rows     = 2 // Import and program pickers both contain two items.
        files    = true
        handlers = false
    )

    choice, err := systemSelection("import\n/a space/x.exe\n/b/y.wpi", rows, files)

    if err != nil || !slices.Equal(choice.Files, []string{"/a space/x.exe", "/b/y.wpi"}) || choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("register\n1\nFile tools", rows, files)

    if err != nil || choice.Row != 1 || choice.Title != "File tools" || choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("open\n0\ncommands", rows, files)

    if err != nil || !choice.Commands {
        t.Fatal(choice, err)
    }

    choice, err = systemSelection("open\n0\nnormal", rows, handlers)

    if err != nil || choice.Commands {
        t.Fatal(choice, err)
    }

    for _, action := range []string{
        "import\n/a.exe", "register\n1\nTest", "open\n0\ncommands",
    } {
        if _, err := systemSelection(action, rows, handlers); err == nil {
            t.Errorf("handler accepted %q", action)
        }
    }

    for _, action := range []string{
        "", "cancel\ncommands", "import\n", "import\nfile\n", "import\nfile\rname",
        "register\n1\n ", "open\n-1\nnormal", "open\n2\nnormal", "open\n0\n",
        "open\n0\ncommands\nnormal", "open\n0\nunexpected",
    } {
        if _, err := systemSelection(action, rows, files); err == nil {
            t.Errorf("file picker accepted %q", action)
        }
    }
}
