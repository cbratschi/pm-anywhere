package pm

import (
    "image"
    "testing"
)

// TestContainerRecordExtents round-trips the displayed tree icon through
// both rectangle messages. Follow-up queries must exclude the prior record.
func TestContainerRecordExtents(t *testing.T) {
    const (
        container        = rasterPage // Synthetic window handle, independent of the guest record addresses.
        first            = rasterPage + page - recordCoreSize
        second           = first - recordCoreSize
        query            = rasterPage
        output           = query + rectBytes + 2 * dwordBytes
        queryExtentBytes = 4 * dwordBytes           // cb, pRecord, fRightSplitWindow, fsExtent.
        querySearchBytes = 2 * dwordBytes + rectBytes // cb, rcl, fsSearch.
        malformed        = -1                       // CM_QUERYRECORDFROMRECT error sentinel.
    )

    m := newAPIMachine(t)
    view := &containerView{
        attributes: cvTree,
        tree: []treeRecord{{
            address: first,
            icon:    image.Rect(4, 8, 20, 24),
            text:    image.Rect(24, 8, 44, 24),
        }, {
            address: second,
            icon:    image.Rect(4, 28, 20, 44),
            text:    image.Rect(24, 28, 52, 44),
        }},
    }
    m.dialogItems = []dialogItem{{
        Handle: container,
        W:      apiSurfaceExtent,
        H:      apiSurfaceExtent,
    }}
    m.containers = map[int]*containerView{container: view}

    m.words(query, queryExtentBytes, first, pmFalse, cmaIcon)

    if m.containerMessage(container, cmQueryRecordRect, output, query) != pmTrue ||
        m.gpiRect(output) != image.Rect(4, 40, 20, 56) {
        t.Fatalf("first icon in bottom-up coordinates: %v", m.gpiRect(output))
    }

    //the vertical stripe intersects only the left side of each icon
    m.words(query, querySearchBytes, 4, 0, 6, apiSurfaceExtent, cmaItemOrder | cmaPartial)

    if m.containerMessage(container, cmQueryRecordFromRect, cmaFirst, query) != first ||
        m.containerMessage(container, cmQueryRecordFromRect, first, query) != second ||
        m.containerMessage(container, cmQueryRecordFromRect, second, query) != nullPointer {
        t.Fatal("partial hit did not advance in tree order")
    }

    m.words(query, querySearchBytes, 4, 0, 6, apiSurfaceExtent, cmaZOrder | cmaComplete)

    if m.containerMessage(container, cmQueryRecordFromRect, cmaFirst, query) != nullPointer {
        t.Fatal("complete match accepted a clipped icon")
    }

    m.words(query, queryExtentBytes)

    if m.containerMessage(container, cmQueryRecordFromRect, cmaFirst, query) != malformed {
        t.Fatal("short query read beyond its declared size")
    }
}
