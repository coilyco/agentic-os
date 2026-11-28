package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// An ended seat's files stay openable this long, within this many bytes across the
// host, oldest evicted first (COI-3857). Variables so a test can lower them.
var (
	endedMediaKeep     = 24 * time.Hour
	maxEndedMediaBytes = int64(1 << 30)
	endedMediaSweep    = time.Hour
)

// mediaIndexFile names a seat's ring beside its copies, so a restart can rebuild it.
const mediaIndexFile = "index.json"

type mediaIndex struct {
	Session string      `json:"session"`
	Started time.Time   `json:"started"`
	Ended   time.Time   `json:"ended,omitzero"`
	Items   []mediaView `json:"items"`
}

// endedRing is a seat's kept files after it ended, keyed by its directory name.
type endedRing struct {
	session string
	started time.Time
	ended   time.Time
	items   []mediaItem
}

func writeMediaIndex(dir string, index mediaIndex) {
	if index.Items == nil {
		index.Items = []mediaView{}
	}
	encoded, err := json.Marshal(index)
	if err != nil {
		return
	}
	temporary := filepath.Join(dir, mediaIndexFile+".tmp")
	if os.WriteFile(temporary, encoded, mediaFilePerm) == nil {
		_ = os.Rename(temporary, filepath.Join(dir, mediaIndexFile))
	}
}

func viewsOf(items []mediaItem) []mediaView {
	views := make([]mediaView, len(items))
	for i, item := range items {
		views[i] = item.mediaView
	}
	return views
}

// writeIndexLocked records the live ring. Caller holds s.mediaMu.
func (s *ptySession) writeIndexLocked(root string) {
	writeMediaIndex(filepath.Join(root, imageDirName(s)), mediaIndex{Session: s.name, Started: s.started, Items: viewsOf(s.media)})
}

// keepEnded moves an ended seat's ring to the host's ended set, instead of deleting it.
func (d *daemon) keepEnded(s *ptySession, items []mediaItem, now time.Time) {
	dir := filepath.Join(d.mediaRoot, imageDirName(s))
	if len(items) == 0 {
		_ = os.RemoveAll(dir)
		return
	}
	writeMediaIndex(dir, mediaIndex{Session: s.name, Started: s.started, Ended: now.UTC(), Items: viewsOf(items)})
	d.mediaKeepMu.Lock()
	if d.endedMedia == nil {
		d.endedMedia = map[string]*endedRing{}
	}
	d.endedMedia[imageDirName(s)] = &endedRing{session: s.name, started: s.started, ended: now, items: items}
	d.mediaKeepMu.Unlock()
	d.trimEndedMedia(now)
}

// trimEndedMedia drops rings past endedMediaKeep, then the oldest items until the
// ended set fits maxEndedMediaBytes, and tells subscribers which went.
func (d *daemon) trimEndedMedia(now time.Time) {
	var closed []frame
	d.mediaKeepMu.Lock()
	for name, ring := range d.endedMedia {
		if now.Sub(ring.ended) < endedMediaKeep {
			continue
		}
		for _, item := range ring.items {
			closed = append(closed, frame{Type: "media_closed", Session: ring.session, MediaID: item.ID})
		}
		delete(d.endedMedia, name)
		_ = os.RemoveAll(filepath.Join(d.mediaRoot, name))
	}
	for {
		var total int64
		var oldestRing string
		oldest := -1
		for name, ring := range d.endedMedia {
			for i, item := range ring.items {
				total += item.Size
				if oldest < 0 || item.At.Before(d.endedMedia[oldestRing].items[oldest].At) {
					oldestRing, oldest = name, i
				}
			}
		}
		if total <= maxEndedMediaBytes || oldest < 0 {
			break
		}
		ring := d.endedMedia[oldestRing]
		item := ring.items[oldest]
		ring.items = slices.Delete(ring.items, oldest, oldest+1)
		_ = os.Remove(item.path)
		closed = append(closed, frame{Type: "media_closed", Session: ring.session, MediaID: item.ID})
		dir := filepath.Join(d.mediaRoot, oldestRing)
		if len(ring.items) == 0 {
			delete(d.endedMedia, oldestRing)
			_ = os.RemoveAll(dir)
			continue
		}
		writeMediaIndex(dir, mediaIndex{Session: ring.session, Started: ring.started, Ended: ring.ended.UTC(), Items: viewsOf(ring.items)})
	}
	d.mediaKeepMu.Unlock()
	for _, message := range closed {
		d.pushMedia(message)
	}
}

// endedMediaItems is every ended ring's items with its session name, by name then age.
func (d *daemon) endedMediaItems() []sessionMedia {
	d.mediaKeepMu.Lock()
	defer d.mediaKeepMu.Unlock()
	var out []sessionMedia
	for _, ring := range d.endedMedia {
		for _, item := range ring.items {
			out = append(out, sessionMedia{session: ring.session, item: item})
		}
	}
	slices.SortStableFunc(out, func(a, b sessionMedia) int {
		if c := strings.Compare(a.session, b.session); c != 0 {
			return c
		}
		return a.item.At.Compare(b.item.At)
	})
	return out
}

type sessionMedia struct {
	session string
	item    mediaItem
}

// restoreMedia rebuilds rings from their indexes once holders are adopted: an adopted
// seat's as live, any other as ended. references/media-daemon.md
func (d *daemon) restoreMedia(now time.Time) {
	if d.mediaRoot == "" {
		return
	}
	entries, err := os.ReadDir(d.mediaRoot)
	if err != nil {
		return
	}
	d.mu.Lock()
	live := map[string]*ptySession{}
	for _, s := range d.sessions {
		live[imageDirName(s)] = s
	}
	d.mu.Unlock()
	for _, entry := range entries {
		dir := filepath.Join(d.mediaRoot, entry.Name())
		raw, err := os.ReadFile(filepath.Join(dir, mediaIndexFile))
		var index mediaIndex
		if err == nil {
			err = json.Unmarshal(raw, &index)
		}
		if err != nil || !entry.IsDir() || index.Session == "" {
			_ = os.RemoveAll(dir)
			continue
		}
		items := keptItems(dir, index.Items)
		if s := live[entry.Name()]; s != nil && s.started.Equal(index.Started) {
			s.mediaMu.Lock()
			s.media, s.mediaBytes = items, 0
			for _, item := range items {
				s.mediaBytes += item.Size
			}
			s.writeIndexLocked(d.mediaRoot)
			s.mediaMu.Unlock()
			continue
		}
		if len(items) == 0 {
			_ = os.RemoveAll(dir)
			continue
		}
		ended := index.Ended
		if ended.IsZero() {
			// The seat ended while no daemon watched, so its keep starts now.
			ended = now
		}
		writeMediaIndex(dir, mediaIndex{Session: index.Session, Started: index.Started, Ended: ended.UTC(), Items: viewsOf(items)})
		d.mediaKeepMu.Lock()
		if d.endedMedia == nil {
			d.endedMedia = map[string]*endedRing{}
		}
		d.endedMedia[entry.Name()] = &endedRing{session: index.Session, started: index.Started, ended: ended, items: items}
		d.mediaKeepMu.Unlock()
	}
	d.trimEndedMedia(now)
}

// keptItems is the index's items whose copies are still regular files of the right
// size, and it removes every other file in dir.
func keptItems(dir string, views []mediaView) []mediaItem {
	named := map[string]bool{mediaIndexFile: true}
	var items []mediaItem
	for _, view := range views {
		path := filepath.Join(dir, view.ID)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != view.Size || filepath.Base(view.ID) != view.ID {
			continue
		}
		named[view.ID] = true
		items = append(items, mediaItem{mediaView: view, path: path})
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if !named[entry.Name()] {
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	return items
}

// watchEndedMedia expires ended rings on a timer, so a quiet host still clears them.
func (d *daemon) watchEndedMedia(done <-chan struct{}, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			d.trimEndedMedia(now)
		}
	}
}
