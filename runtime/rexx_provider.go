package pm

// rexxProcedure returns only a flat, executable guest entry point. A
// data export, missing image or missing name cannot supply an SAA procedure.
func (im *Image) rexxProcedure(symbol string) int {
    if im == nil || symbol == "" {
        return nullPointer
    }

    ordinal := im.names[symbol]

    if ordinal <= lookupByName || ordinal > len(im.entries) {
        return nullPointer
    }

    entry := im.entries[ordinal - 1]

    if entry.gate || entry.object <= nullHandle || entry.object > len(im.objects) {
        return nullPointer
    }

    obj := im.objects[entry.object - 1]

    if obj.flags & (bigObject | executeAccess) != bigObject | executeAccess ||
        entry.offset < 0 || entry.offset >= len(obj.data) {
        return nullPointer
    }

    return obj.addr + entry.offset
}
