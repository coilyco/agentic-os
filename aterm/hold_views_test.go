package main

import (
	"fmt"
	"strings"
	"testing"
)

// A holder keeps the newest maxHeldViews views inside maxHeldViewBytes and refuses a
// page or result past maxViewBytes, which bounds what one session can cost it (COI-2565).
func TestHolderKeepsOnlyABoundedSetOfViews(t *testing.T) {
	h := &holder{}
	for index := 0; index < maxHeldViews+3; index++ {
		h.setView(frame{View: &viewFrame{ID: fmt.Sprintf("v%d", index), HTML: "<p>x</p>"}})
	}
	last := fmt.Sprintf("v%d", maxHeldViews+2)
	if len(h.views) != maxHeldViews || h.views[0].view.ID != "v3" || h.views[maxHeldViews-1].view.ID != last {
		t.Fatalf("held %d views, first %s", len(h.views), h.views[0].view.ID)
	}
	h.setView(frame{View: &viewFrame{ID: "big", HTML: strings.Repeat("x", maxViewBytes+1)}})
	h.setViewUpdate(frame{ViewID: last, ToolResult: make([]byte, maxViewBytes+1)})
	if len(h.views) != maxHeldViews || h.views[maxHeldViews-1].update != nil {
		t.Fatalf("an oversized page or result was kept: %d views", len(h.views))
	}
	h.setViewUpdate(frame{ViewID: last, Cancelled: "gone"})
	h.dropView("v4")
	if len(h.views) != maxHeldViews-1 || h.views[maxHeldViews-2].update == nil || h.views[maxHeldViews-2].update.Cancelled != "gone" {
		t.Fatalf("update or drop did not apply: %d views", len(h.views))
	}
}

// Views at the per-view limit stop at the byte bound before the count bound.
func TestHolderViewsStayUnderTheByteBound(t *testing.T) {
	h := &holder{}
	for index := 0; index < 4; index++ {
		id := fmt.Sprintf("big%d", index)
		h.setView(frame{View: &viewFrame{ID: id, HTML: strings.Repeat("x", maxViewBytes-10)}})
		h.setViewUpdate(frame{ViewID: id, ToolResult: make([]byte, maxViewBytes)})
	}
	total := 0
	for _, v := range h.views {
		total += v.size()
	}
	if total > maxHeldViewBytes || len(h.views) != 2 || h.views[1].view.ID != "big3" {
		t.Fatalf("%d views hold %d bytes, the bound is %d", len(h.views), total, maxHeldViewBytes)
	}
}
