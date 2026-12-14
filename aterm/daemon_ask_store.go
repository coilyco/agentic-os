package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// A question never expires, so it is kept on disk beside the seat timers, and an
// answer no call waits for goes out on their delivery. docs/aterm-daemon.md
const (
	asksFile   = "asks.json"
	asksFormat = "aterm.asks.v1"
)

type keptAsk struct {
	Ask     choiceAsk     `json:"ask"`
	Batch   string        `json:"batch"`
	Next    []choiceAsk   `json:"next,omitempty"`
	Answers []askedAnswer `json:"answers,omitempty"`
	Owner   seatTimer     `json:"owner"`
}

type asksRecord struct {
	Format string    `json:"format"`
	Asks   []keptAsk `json:"asks"`
}

// saveAsks writes every pending question. A grant ask ends with its call, so it
// is never written.
func (d *daemon) saveAsks() {
	d.asksMu.Lock()
	defer d.asksMu.Unlock()
	if d.asksPath == "" {
		return
	}
	d.mu.Lock()
	record := asksRecord{Format: asksFormat, Asks: []keptAsk{}}
	for _, p := range d.asks {
		if p.grant == nil {
			record.Asks = append(record.Asks, keptAsk{Ask: p.ask, Batch: p.batch, Next: p.next, Answers: p.answers, Owner: p.owner})
		}
	}
	d.mu.Unlock()
	slices.SortFunc(record.Asks, func(a, b keptAsk) int { return a.Ask.Asked.Compare(b.Ask.Asked) })
	raw, err := json.MarshalIndent(record, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(d.asksPath), 0o700)
	}
	if err == nil {
		err = writeFileAtomic(d.asksPath, raw, 0o600)
	}
	if err != nil {
		d.logf("pending questions not saved, so a restart would lose them: %v", err)
	}
}

// readAsks reads path. A file it cannot read is set aside, never written over.
func readAsks(path string) ([]keptAsk, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record asksRecord
	if err := json.Unmarshal(raw, &record); err != nil || record.Format != asksFormat {
		aside := path + ".unreadable"
		if err := os.Rename(path, aside); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s was not an %s record, so it is kept at %s", path, asksFormat, aside)
	}
	return record.Asks, nil
}

// loadAsks restores the questions of the seats adopted before it, under the same
// ids. One whose seat is gone ended with it.
func (d *daemon) loadAsks(path string) {
	kept, err := readAsks(path)
	if err != nil {
		d.logf("pending questions: %v", err)
	}
	d.asksMu.Lock()
	d.asksPath = path
	d.asksMu.Unlock()
	seats := d.liveSeats()
	for _, k := range kept {
		seat := timerSeat(k.Owner, seats)
		// A holder that could not be adopted may still be the asker.
		if seat == nil && d.unadopted.Load() == 0 {
			d.logf("dropped a question from %s, whose seat ended", k.Ask.From)
			continue
		}
		if seat != nil {
			k.Ask.Session = seat.name
			if k.Ask.Relay {
				k.Ask.CardSeat = d.directorFor(seat)
			}
		}
		d.mu.Lock()
		d.asks[k.Ask.ID] = &pendingAsk{ask: k.Ask, batch: k.Batch, next: k.Next, answers: k.Answers, owner: k.Owner}
		d.mu.Unlock()
	}
	d.saveAsks()
}

// answerLater types a settled question's answer into the seat on the seat timers'
// delivery: kept on disk, following the conversation, and typed once.
func (d *daemon) answerLater(owner seatTimer, batch, line string) {
	now := time.Now().UTC().Round(0)
	t := owner
	t.ID, t.Answer, t.Prompt, t.Due, t.Created = timerIDPrefix+randomID(4), batch, line, now, now
	if err := d.timers.add(t); err != nil {
		d.logf("answer %s is not on disk, so a restart would lose it: %v", batch, err)
		if seat := timerSeat(owner, d.liveSeats()); seat != nil {
			tellSender(seat, line)
		}
	}
}
