package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// inputIDFeature tells a client the daemon refuses a repeated `input_id`. A raw input
// frame has no other id, so a resend after a dead link could type twice. COI-5474
const inputIDFeature = "input_id"

const (
	inputKeep = 10 * time.Minute
	inputKept = 4096
)

// seenInput is one raw input frame the daemon has typed, by the client's id for it.
type seenInput struct {
	digest string
	at     time.Time
}

func inputDigest(session string, data []byte) string {
	sum := sha256.Sum256(append([]byte(session+"\x00"), data...))
	return hex.EncodeToString(sum[:])
}

// claimInput records a raw input frame's id before it types. A repeat of the same
// frame answers true and types nothing. The same id on other bytes is refused.
func (d *daemon) claimInput(session, id string, data []byte) (repeat bool, err error) {
	if !sendIDPattern.MatchString(id) {
		return false, withExit(exitUsage, errors.New("input_id is 8 to 64 letters, digits, - or _, chosen by the client for this input"))
	}
	digest := inputDigest(session, data)
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	if kept, found := d.inputSeen[id]; found {
		if kept.digest != digest {
			return false, withExit(exitUsage, fmt.Errorf("input_id %s already names other input, so this was not typed", id))
		}
		return true, nil
	}
	if d.inputSeen == nil {
		d.inputSeen = map[string]seenInput{}
	}
	d.inputSeen[id] = seenInput{digest: digest, at: time.Now()}
	d.inputOrder = append(d.inputOrder, id)
	d.trimInputLocked()
	return false, nil
}

// releaseInput forgets an id whose frame did not type, so a resend can.
func (d *daemon) releaseInput(id string) {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	delete(d.inputSeen, id)
}

func (d *daemon) trimInputLocked() {
	now := time.Now()
	kept := d.inputOrder[:0]
	for index, id := range d.inputOrder {
		entry, found := d.inputSeen[id]
		if !found {
			continue
		}
		if len(d.inputOrder)-index > inputKept || now.Sub(entry.at) > inputKeep {
			delete(d.inputSeen, id)
			continue
		}
		kept = append(kept, id)
	}
	d.inputOrder = kept
}
