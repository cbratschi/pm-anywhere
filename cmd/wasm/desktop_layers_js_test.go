package main

import (
    "testing"

    pm "pmanywhere/runtime"
)

// TestDesktopLayerOrder checks that changing the relative order of the
// keyboard window and its owner survives the browser transfer. Independent
// layers are separate, including those behind the front passive window.
func TestDesktopLayerOrder(t *testing.T) {
    const (
        rear    = 17 // Guest HWNDs in deliberately unsorted creation order.
        owner   = 10
        focus   = 13
        badge   = 15
        lowest  = 1 // Back-to-front PM desktop order.
        lower   = 2
        higher  = 3
        highest = 4
        single  = 1 // One sibling or owner in each group.
    )

    client := &pm.ClientView{
        Tip: &pm.PopupView{
            Handle: badge,
            Order:  lower,
            Behind: []*pm.PopupView{{Handle: rear, Order: lowest}},
        },
        Popup: &pm.PopupView{
            Handle:  focus,
            Order:   higher,
            Parents: []*pm.PopupView{{Handle: owner, Order: highest}},
        },
    }
    batch := &paintBatch{}
    data := make(map[string]any)

    batch.desktopLayers(data, client)

    popup := data["popup"].(map[string]any)
    parents := popup["parents"].([]any)
    tip := data["tip"].(map[string]any)
    behind := tip["behind"].([]any)

    if popup["handle"] != focus || popup["order"] != higher || len(parents) != single ||
        parents[0].(map[string]any)["handle"] != owner || parents[0].(map[string]any)["order"] != highest {
        t.Errorf("focused group lost its stacking order: %v", popup)
    }

    if tip["handle"] != badge || tip["order"] != lower || len(behind) != single ||
        behind[0].(map[string]any)["handle"] != rear || behind[0].(map[string]any)["order"] != lowest {
        t.Errorf("independent group lost its stacking order: %v", tip)
    }

    batch.desktopLayers(data, &pm.ClientView{})

    if data["popup"] != nil || data["tip"] != nil {
        t.Fatalf("stale desktop layers after dismissal: %v", data)
    }
}
