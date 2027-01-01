package pm

import (
    "slices"
    "testing"
)

// TestLibraryImports limits the private lookup to canonical application
// names. Include network and segmented system APIs plus path components.
func TestLibraryImports(t *testing.T) {
    image := addressTestLX("GUEST", false)
    modules := []string{"EMX", "helper.dll", "DOSCALLS", "VIOCALLS", "SO32DLL", "TCP32DLL", "TCPIP32",
        "REXX", "REXXAPI.DLL", "C:\\PRIVATE", "../HIDDEN", "A\x00B", "..", ""}

    le.PutUint32(image[lxImportModules:], uint32(len(image)))
    le.PutUint32(image[lxImportCount:], uint32(len(modules)))

    for _, name := range modules {
        image = append(image, byte(len(name)))
        image = append(image, name...)
    }

    got, err := LibraryImports(image)

    if err != nil || !slices.Equal(got, []string{"EMX.DLL", "HELPER.DLL"}) {
        t.Fatal("unsafe or incomplete host search", got, err)
    }

    if _, err := LibraryImports(image[:len(image) - 1]); err == nil {
        t.Fatal("truncated module table was silently accepted")
    }

    le.PutUint32(image[lxImportCount:], dwordMask)

    if _, err := LibraryImports(image); err == nil {
        t.Fatal("unbounded import count")
    }
}
