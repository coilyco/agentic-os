package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// resumeHandoffFresh is the oldest handoff a starting daemon honors. A graceful stop
// writes it seconds before the next daemon starts. references/resume.md, COI-3991
const resumeHandoffFresh = 2 * time.Minute

// resumeHandoff is what a gracefully stopping daemon leaves its successor: hashes only,
// as the store keeps them, so the file holds no usable token.
type resumeHandoff struct {
	Written time.Time      `json:"written"`
	Grants  []handoffGrant `json:"grants"`
}

type handoffGrant struct {
	Hash    string    `json:"hash"`
	Dropped time.Time `json:"dropped"`
}

func resumeHandoffPath() string {
	return filepath.Join(filepath.Dir(ledgerDir()), "resume-handoff.json")
}

// handOff writes every grant for the next daemon, an open one as dropped now, since its
// connection ends with this daemon. It always writes, so a planted file is overwritten.
func (r *resumeStore) handOff() (int, error) {
	if r.handoffPath == "" || !r.enabled() {
		return 0, nil
	}
	r.mu.Lock()
	r.pruneLocked()
	now := r.now().UTC()
	handoff := resumeHandoff{Written: now, Grants: []handoffGrant{}}
	for key, grant := range r.grants {
		dropped := grant.dropped
		if grant.open {
			dropped = now
		}
		handoff.Grants = append(handoff.Grants, handoffGrant{Hash: hex.EncodeToString(key[:]), Dropped: dropped.UTC()})
	}
	r.mu.Unlock()
	raw, err := json.Marshal(handoff)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(r.handoffPath), 0o700); err != nil {
		return 0, err
	}
	temp := r.handoffPath + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return 0, err
	}
	return len(handoff.Grants), os.Rename(temp, r.handoffPath)
}

// adoptHandoff takes what the daemon before this one left, once: the file is removed
// before it is honored, and a stale one, or one this daemon cannot remove, is not.
func (r *resumeStore) adoptHandoff() (int, error) {
	if r.handoffPath == "" {
		return 0, nil
	}
	raw, err := os.ReadFile(r.handoffPath)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if removeErr := os.Remove(r.handoffPath); removeErr != nil {
		return 0, fmt.Errorf("cannot remove the resume handoff, so it is not honored: %w", removeErr)
	}
	if err != nil {
		return 0, err
	}
	var handoff resumeHandoff
	if err := json.Unmarshal(raw, &handoff); err != nil {
		return 0, fmt.Errorf("the resume handoff does not parse: %w", err)
	}
	if !r.enabled() {
		return 0, nil
	}
	if age := r.now().Sub(handoff.Written); age < 0 || age > resumeHandoffFresh {
		return 0, fmt.Errorf("the resume handoff is %s old, so it is not honored", age.Round(time.Second))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, grant := range handoff.Grants {
		hash, err := hex.DecodeString(grant.Hash)
		if err != nil || len(hash) != sha256.Size {
			continue
		}
		r.grants[[sha256.Size]byte(hash)] = &resumeGrant{dropped: grant.Dropped}
	}
	r.pruneLocked()
	return len(r.grants), nil
}

func (u *localUsers) HandOff() {
	n, err := u.resume.handOff()
	switch {
	case err != nil:
		u.host.logf("could not hand the resume grants to the next daemon, so each phone unlocks again: %v", err)
	case n > 0:
		u.host.logf("handed %d resume grant(s) to the next daemon", n)
	}
}
