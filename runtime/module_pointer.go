package pm

// Every RT_POINTER handle shares a 16-bit ID and an eight-bit slot with
// its two bitmap planes. A frame owns a reference to a linked image, while
// each WinLoadPointer creates a separately releasable copy for the process.
// Only the slot of a retained painter key always names the source module.
const (
    pointerSlotShift   = dwordBits - byteBits
    pointerTagMask     = byteMask << wordBits
    frameResourceBit   = 1 << (pointerSlotShift - 1)
    resourcePointerTag = resourcePointerBase >> wordBits
)

// pointerCopy binds a live WinLoadPointer slot to its original source.
// The creator thread alone can release the process-visible copy.
type pointerCopy struct {
    key, thread int
}

// pointerTag returns the kind independently of the slot and frame marker.
func pointerTag(handle int) int {
    return (handle &^ frameResourceBit) >> wordBits & byteMask
}

// pointerKey resolves a frame reference or a live copy and its derived
// bitmap handles. The result outlives the handle and distinguishes DLLs.
func (p *Presentation) pointerKey(handle int) (int, bool) {
    slot := handle &^ pointerTagMask

    if handle & frameResourceBit != 0 {
        return slot, true
    }

    loaded, ok := p.pointerCopies[slot]

    return loaded.key, ok
}

// pointerResource identifies an icon in the owner's linked images.
// Slot zero denotes the executable. The linker permits up to 32 DLLs.
func pointerResource(module, id int) int {
    return max(0, module - mainModule) << pointerSlotShift | id
}

// pointerData resolves a retained icon or pointer after a guest callback.
// A malformed key or a missing DLL cannot fall back to the executable.
func (im *Image) pointerData(key int) []byte {
    if key < 0 || key & pointerTagMask != 0 {
        return nil
    }

    source := im.moduleImage(mainModule + (key >> pointerSlotShift))

    if source == nil {
        return nil
    }

    return source.Resource(rtPointer, key & wordMask)
}

// pointerFile reads a live HPOINTER or one of its bitmap planes.
func (m *Machine) pointerFile(handle int) []byte {
    key, ok := m.pointerKey(handle)

    if !ok {
        return nil
    }

    return m.Image.pointerData(key)
}

// frameResourcePointer references a frame's default RT_POINTER. Applications
// loading the same ID through WinLoadPointer own separate copies.
func (m *Machine) frameResourcePointer(module, id int) int {
    source := m.dialogModule(module)

    if source == nil || uint(id) > wordMask || source.Resource(rtPointer, id) == nil {
        return nullHandle
    }

    return frameResourceBit | resourcePointerBase | pointerResource(module, id)
}
