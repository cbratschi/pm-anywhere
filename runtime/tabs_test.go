package pm

import (
    "image"
    "slices"
    "testing"
)

// TestNotebookTabOrder checks both visible edges of a Warp 4 strip. Only
// depth changes when turning a page, including a minor page of a section.
func TestNotebookTabOrder(t *testing.T) {
    const (
        width  = 320 // Room for all three major tabs without navigation arrows.
        height = 140
        first  = 1 // PM page identifiers start at one.
        second = 2
        minor  = 3 // Second sheet of the "Two" section.
        third  = 4
    )

    p := newPresentation()
    book := &notebook{
        pages: []bookPage{
            {tab: "One", style: bkaMajor},
            {tab: "Two", style: bkaMajor},
            {tab: "Two"},
            {tab: "Three", style: bkaMajor},
        },
    }

    for _, style := range []int{bksTabbedDialog, bksTabbedDialog | bksMajorTabBottom} {
        item := dialogItem{Style: style, W: width, H: height}
        outlines := make(map[int][]image.Point)
        bounds := make(map[int]bookTab)

        for _, page := range []int{first, second, minor, third, first} {
            book.active = page
            front := page

            if page == minor {
                front = second
            }

            tabs, _ := p.bookLayout(item, book)
            view := ClientView{Width: width, Height: height}

            p.drawBook(&view, item, book)

            for _, tab := range tabs {
                if tab.part != majorTab {
                    continue
                }

                if tab.front != (tab.page == front) {
                    t.Fatalf("page %d has the wrong front tab: %+v", page, tab)
                }

                tab.front = false

                if before, ok := bounds[tab.page]; ok && before != tab {
                    t.Fatalf("tab %q moved from %+v to %+v", tab.caption, before, tab)
                }

                bounds[tab.page] = tab
                color := tabColors[tab.section]
                path := slices.IndexFunc(view.paths, func(path controlPath) bool {
                    return path.rgb == color
                })

                if path < 0 {
                    t.Fatalf("missing tab %q", tab.caption)
                }

                points := view.paths[path].points

                if before := outlines[color]; before != nil && !slices.Equal(points, before) {
                    t.Fatalf("tab %q changed outline from %v to %v", tab.caption, before, points)
                }

                outlines[color] = points
            }

            if front == first || front == second {
                checkTabOverlap(t, &view, tabs, bounds[second].x, bounds[front], style)
            }
        }
    }
}

// checkTabOverlap compares the rendered pixel at the shared base of two
// neighboring tabs with the first hit in the input dispatcher's paint order.
func checkTabOverlap(
    t *testing.T,
    view *ClientView,
    tabs []bookTab,
    x int,
    front bookTab,
    style int,
) {
    t.Helper()

    const largerDPI = 144 // 150 percent on the Mac.

    bottom := style & bksMajorTabBottom != 0
    y := front.y

    if bottom {
        y += front.h - 1
    }

    hits := 0

    for i := len(tabs) - 1; i >= 0; i-- {
        tab := tabs[i]

        if tab.part == majorTab && tab.hit(x, y, front.h, bottom) {
            if hits == 0 && tab.page != front.page {
                t.Fatalf("hidden tab %q received the first hit", tab.caption)
            }

            hits++
        }
    }

    const neighbors = 2 // Both trapezoids occupy this point.

    if hits != neighbors {
        t.Fatalf("found %d tabs at the overlap", hits)
    }

    for _, dpi := range []int{logicalDPI, largerDPI} {
        layer := view.ControlLayer(dpi)
        px := (x * dpi + logicalDPI / 2) / logicalDPI
        py := ((view.Height - 1 - y) * dpi + logicalDPI / 2) / logicalDPI

        if layer == nil || layer.RGBAAt(px, py) != rasterColor(tabColors[front.section]) {
            t.Fatalf("tab %q is behind its neighbor at %d dpi", front.caption, dpi)
        }
    }
}
