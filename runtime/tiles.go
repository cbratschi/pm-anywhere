package pm

import "unsafe"

// localTableBit selects the LDT for OS/2 tiles in the low 512 MiB of linear
// space. Guest thunks form the selector from the stack address and set TI.
const (
    localTableBit      = 1 << 2          // Selector bit 2 chooses the local descriptor table.
    ldtBase            = gdt + tileBytes // Private read-only table before the GIS.
    ldtBytes           = tileAddressLimit / tileBytes * descriptorBytes
    globalInfoSelector = gis >> tileSelectorShift | localTableBit // DOSCALLS.217
    localInfoSelector  = lis >> tileSelectorShift | localTableBit // DOSCALLS.216
)

// localTiles contains only data segments. A selector provides address
// translation without mapping any guest pages or changing page rights.
var localTiles = makeLocalTiles()

// makeLocalTiles builds the identical descriptor bytes for every process.
// The first tile is left absent to keep null pointers invalid.
func makeLocalTiles() []byte {
    data := make([]byte, ldtBytes)

    for slot := descriptorBytes; slot < ldtBytes; slot += descriptorBytes {
        base := slot << tileSelectorShift

        access := writableData

        if base == gis || base == lis {
            access = readOnlyData
        }

        copy(data[slot:], segmentBytes(base, access, tileMode))
    }

    return data
}

// installTiles loads the x86 LDT cache so a 32-bit caller can switch to
// its 16-bit stack with LSS, including when it calculated SS itself.
func (c *cpu) installTiles() {
    table := [...]uint64{nullHandle, ldtBase, ldtBytes - 1}

    uc(memMap(c.handle, ldtBase, ldtBytes, readAccess))
    c.write(ldtBase, localTiles)
    uc(regWrite(c.handle, ldtr, unsafe.Pointer(&table)))
}
