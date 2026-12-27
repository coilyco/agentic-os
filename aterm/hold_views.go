package main

import (
	"fmt"
	"os"
	"slices"
)

// A holder keeps far fewer views than the daemon shows, since each is up to 2 MiB of
// page and 2 MiB of result and the holder's memory is the seat's to spare (COI-2565).
const (
	maxHeldViews     = 4
	maxHeldViewBytes = 8 << 20
)

// heldView is a captured view the holder keeps for the next daemon, in memory only
// since a result can carry what the tool read.
type heldView struct {
	view   viewFrame
	update *viewUpdate
}

// setView keeps a view the daemon captured, newest last, replacing one of that id.
func (h *holder) setView(message frame) {
	view := message.View
	if view == nil || view.ID == "" {
		return
	}
	if len(view.HTML)+len(view.ToolInput) > maxViewBytes {
		fmt.Fprintf(os.Stderr, "treehouse hold: view %s is over %d bytes, so a daemon restart would drop it\n", view.ID, maxViewBytes)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.views = slices.DeleteFunc(h.views, func(v heldView) bool { return v.view.ID == view.ID })
	h.views = append(h.views, heldView{view: *view})
	h.trimLocked()
}

// size is what a view costs the holder: its page, its input and its result.
func (v heldView) size() int {
	size := len(v.view.HTML) + len(v.view.ToolInput)
	if v.update != nil {
		size += len(v.update.ToolResult) + len(v.update.Cancelled)
	}
	return size
}

// trimLocked drops the oldest views until the newest fit the count and byte bounds.
func (h *holder) trimLocked() {
	total := 0
	for _, v := range h.views {
		total += v.size()
	}
	drop := 0
	for drop < len(h.views) && (len(h.views)-drop > maxHeldViews || total > maxHeldViewBytes) {
		total -= h.views[drop].size()
		drop++
	}
	if drop > 0 {
		h.views = slices.Clone(h.views[drop:])
	}
}

// setViewUpdate keeps the latest result or cancellation of a held view.
func (h *holder) setViewUpdate(message frame) {
	update := viewUpdate{ToolResult: message.ToolResult, Cancelled: message.Cancelled}
	if len(update.ToolResult) > maxViewBytes {
		return
	}
	if len(update.Cancelled) > maxViewBytes {
		update.Cancelled = update.Cancelled[:maxViewBytes]
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for index := range h.views {
		if h.views[index].view.ID == message.ViewID {
			h.views[index].update = &update
		}
	}
	h.trimLocked()
}

func (h *holder) dropView(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.views = slices.DeleteFunc(h.views, func(v heldView) bool { return v.view.ID == id })
}

// replayViews sends an attaching daemon each held view, then its latest update, in
// the order they were captured. The caller holds h.mu.
func (h *holder) replayViews(c *conn, session string) error {
	for _, held := range h.views {
		view := held.view
		if err := c.write(frame{Type: "view_set", Session: session, View: &view}); err != nil {
			return err
		}
		if held.update != nil {
			if err := c.write(frame{Type: "view_update_set", Session: session, ViewID: view.ID,
				ToolResult: held.update.ToolResult, Cancelled: held.update.Cancelled}); err != nil {
				return err
			}
		}
	}
	return nil
}
