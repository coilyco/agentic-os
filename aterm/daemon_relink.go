package main

import "sync/atomic"

// linkState names a connection's page and which of its dials this is. TCP can hand over
// a dead link's buffered input minutes after the page redialed (COI-3994).
type linkState struct {
	name     string
	dial     int64
	replaced atomic.Bool
}

// relink makes cl its page's one link and closes the one before. False means a newer
// dial is already here, so cl is the dead one. A client that names no page is left alone.
func (d *daemon) relink(cl *client, name string, dial int64) bool {
	if !sendIDPattern.MatchString(name) {
		return true
	}
	cl.link.name, cl.link.dial = name, dial
	d.mu.Lock()
	defer d.mu.Unlock()
	older := d.pageLinks[name]
	if older != nil && older.link.dial > dial {
		return false
	}
	if d.pageLinks == nil {
		d.pageLinks = map[string]*client{}
	}
	d.pageLinks[name] = cl
	if older != nil {
		older.link.replaced.Store(true)
		// A dead peer never answers the close handshake, so this does not wait for it.
		go older.c.closeFor("its client redialed")
	}
	return true
}

func (d *daemon) unlink(cl *client) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pageLinks[cl.link.name] == cl {
		delete(d.pageLinks, cl.link.name)
	}
}
