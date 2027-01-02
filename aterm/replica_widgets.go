package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
)

// A host's widgets are copied to its peers as a replica set (COI-5810), read-only there.
// See references/widgets.md.
const (
	widgetsReplicaFile = "replica-widgets.json"
	// maxWidgetTombstones is how many removed widgets the set remembers.
	maxWidgetTombstones = 256
)

// widgetMirror is one widget as a peer holds it, and the host that owns it.
type widgetMirror struct {
	Origin string     `json:"origin"`
	View   widgetView `json:"view"`
}

func (d *daemon) widgetKey(origin, id string) string { return origin + ":" + id }

// mirrorWidgets brings this host's entries in the set level with its own widgets.
func (d *daemon) mirrorWidgets(own []widgetView) {
	origin := d.replicaName()
	kept := map[string]bool{}
	for _, view := range own {
		view.SeatEnded, view.Host = false, ""
		value, err := json.Marshal(widgetMirror{Origin: origin, View: view})
		if err != nil {
			continue
		}
		key := d.widgetKey(origin, view.ID)
		kept[key] = true
		if held, ok := d.widgetSet.get(key); ok && bytes.Equal(held, value) {
			continue
		}
		if _, err := d.widgetSet.put(key, value); err != nil {
			d.logf("could not copy widget %s to peers: %v", view.ID, err)
		}
	}
	for _, entry := range d.widgetSet.live() {
		if strings.HasPrefix(entry.Key, origin+":") && !kept[entry.Key] {
			if _, _, err := d.widgetSet.remove(entry.Key); err != nil {
				d.logf("could not remove widget %s from peers: %v", entry.Key, err)
			}
		}
	}
}

// mirroredWidgets is the peers' widgets, which this host holds a copy of. Their seat is
// not one of this host's, so each reads as ended.
func (d *daemon) mirroredWidgets() []widgetView {
	origin := d.replicaName()
	var views []widgetView
	for _, entry := range d.widgetSet.live() {
		var mirror widgetMirror
		if json.Unmarshal(entry.Value, &mirror) != nil || mirror.Origin == "" || mirror.Origin == origin ||
			d.widgetKey(mirror.Origin, mirror.View.ID) != entry.Key {
			continue
		}
		view := mirror.View
		view.Host, view.SeatEnded = mirror.Origin, !view.Builtin
		views = append(views, view)
	}
	return views
}

// removeMirroredWidget puts away a peer's widget for a person. The removal reaches the
// host that owns it, which drops the widget.
func (d *daemon) removeMirroredWidget(id string) bool {
	origin := d.replicaName()
	for _, entry := range d.widgetSet.live() {
		if strings.HasSuffix(entry.Key, ":"+id) && !strings.HasPrefix(entry.Key, origin+":") {
			_, removed, err := d.widgetSet.remove(entry.Key)
			if err != nil {
				d.logf("%v", err)
			}
			return removed
		}
	}
	return false
}

// widgetsReplicated runs after a peer's entries changed the set. A removal of one of
// this host's own widgets is carried out here, then every client is told.
func (d *daemon) widgetsReplicated(changed []replicaEntry) {
	origin := d.replicaName()
	for _, entry := range changed {
		if entry.Deleted && strings.HasPrefix(entry.Key, origin+":") {
			_ = d.removeWidget(strings.TrimPrefix(entry.Key, origin+":"), nil)
		}
	}
	d.pushWidgets()
}

func (d *daemon) loadWidgetsReplica() {
	if d.ledgerDir == "" {
		return
	}
	if err := d.widgetSet.load(filepath.Join(filepath.Dir(d.ledgerDir), widgetsReplicaFile)); err != nil {
		d.logf("peers' widgets start empty: %v", err)
	}
	d.mirrorWidgets(d.ownWidgetViews(nil))
}
