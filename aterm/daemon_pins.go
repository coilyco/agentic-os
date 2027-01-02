package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
)

// pinName is a seat name as the daemon issues them.
var pinName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func validSessionName(name string) bool { return pinName.MatchString(name) }

// pinsFeature is how a client knows the daemon holds the seats a person pinned, shared
// by every client attached to it (COI-3917). See references/pins.md.
const (
	pinsFeature = "pins"
	pinsFile    = "pins.json"
	pinsFormat  = "aterm.pins.v1"
	// maxPinNames bounds each list. Names are seat names, retired for a day after a seat
	// ends, so a long-gone name is inert and the oldest goes first.
	maxPinNames = 512
)

// pinSet is what a person decided: seats pinned, and seats unpinned against their role's
// default. The client's own aterm.pins.v1 shape, so a device's pins move over as is.
type pinSet struct {
	Pinned   []string `json:"pinned"`
	Unpinned []string `json:"unpinned"`
}

// pinStore holds the set and the file it persists in. An empty path keeps it in memory.
type pinStore struct {
	mu   sync.Mutex
	path string
	set  pinSet
}

type pinsRecord struct {
	Format string `json:"format"`
	pinSet
}

func (p *pinStore) load(path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.path, p.set = path, pinSet{}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var record pinsRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != pinsFormat {
		return fmt.Errorf("%s is not an %s record", path, pinsFormat)
	}
	p.set = pinSet{Pinned: validNames(record.Pinned), Unpinned: validNames(record.Unpinned)}
	return nil
}

func validNames(names []string) []string {
	out := []string{}
	for _, name := range names {
		if validSessionName(name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func (p *pinStore) snapshot() pinSet {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pinSet{Pinned: slices.Clone(p.set.Pinned), Unpinned: slices.Clone(p.set.Unpinned)}
}

// apply runs change on the set, keeps it, and returns the new set.
func (p *pinStore) apply(change func(*pinSet)) (pinSet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := pinSet{Pinned: slices.Clone(p.set.Pinned), Unpinned: slices.Clone(p.set.Unpinned)}
	change(&next)
	next.Pinned = lastN(next.Pinned, maxPinNames)
	next.Unpinned = lastN(next.Unpinned, maxPinNames)
	if p.path != "" {
		encoded, err := json.Marshal(pinsRecord{Format: pinsFormat, pinSet: next})
		if err == nil {
			err = os.MkdirAll(filepath.Dir(p.path), 0o700)
		}
		if err == nil {
			err = writeFileAtomic(p.path, encoded, 0o600)
		}
		if err != nil {
			return p.set, fmt.Errorf("could not keep the pins: %w", err)
		}
	}
	p.set = next
	return pinSet{Pinned: slices.Clone(next.Pinned), Unpinned: slices.Clone(next.Unpinned)}, nil
}

func lastN(names []string, n int) []string {
	if len(names) <= n {
		return names
	}
	return names[len(names)-n:]
}

func without(names []string, name string) []string {
	return slices.DeleteFunc(names, func(each string) bool { return each == name })
}

// pinChange flips one seat: pinned is a pin, else an unpin against its role's default.
func pinChange(name string, pinned bool) func(*pinSet) {
	return func(set *pinSet) {
		set.Pinned, set.Unpinned = without(set.Pinned, name), without(set.Unpinned, name)
		if pinned {
			set.Pinned = append(set.Pinned, name)
		} else {
			set.Unpinned = append(set.Unpinned, name)
		}
	}
}

// pinFrame is `pin`, a person flipping one seat, and `pins_merge`, a device's local pins
// moving over once with the daemon's choices winning. See references/pins.md.
func (d *daemon) pinFrame(cl *client, message frame) error {
	if err := d.typingRefusal(cl, "a process inside a treehouse session cannot pin a seat for the person"); err != nil {
		return err
	}
	var change func(*pinSet)
	switch message.Type {
	case "pin":
		if !validSessionName(message.Session) || message.Pinned == nil {
			return withExit(exitUsage, errors.New("pin needs a seat name in session and pinned true or false"))
		}
		change = pinChange(message.Session, *message.Pinned)
	case "pins_merge":
		if message.Pins == nil {
			return withExit(exitUsage, errors.New("pins_merge needs pins"))
		}
		incoming := pinSet{Pinned: validNames(message.Pins.Pinned), Unpinned: validNames(message.Pins.Unpinned)}
		change = func(set *pinSet) {
			decided := func(name string) bool {
				return slices.Contains(set.Pinned, name) || slices.Contains(set.Unpinned, name)
			}
			for _, name := range incoming.Pinned {
				if !decided(name) {
					set.Pinned = append(set.Pinned, name)
				}
			}
			for _, name := range incoming.Unpinned {
				if !decided(name) {
					set.Unpinned = append(set.Unpinned, name)
				}
			}
		}
	}
	set, err := d.pins.apply(change)
	if err != nil {
		return err
	}
	d.broadcast(frame{Type: "pins", Pins: &set})
	d.reconcileCanonicalPins()
	// A new value: the broadcast above still holds a pointer to set.
	settled := d.pins.snapshot()
	return cl.c.write(frame{Type: "pins", ID: message.ID, Pins: &settled})
}
