package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

// identityEnv is the variable agent-compose reads to name a launch or a card.
const identityEnv = "AGENT_COMPOSE_IDENTITY"

// identityPool is a role's one base name and the roster's adjectives. A seat is the base
// name or "<Adjective>-<base name>", and nothing here reads the base name's parts.
type identityPool struct {
	Base       string
	Adjectives []string
}

func identityPoolOf(roster rosterDocument, role string) identityPool {
	item, ok := roster.role(role)
	if !ok {
		return identityPool{}
	}
	return identityPool{Base: item.Identity.Name, Adjectives: roster.IdentityAdjectives}
}

// canonical is the hyphen form of a name this role may answer to, and false for any
// other. The space form predates COI-4001, and a ledger or caller may still carry it.
func (p identityPool) canonical(name string) (string, bool) {
	if p.Base == "" {
		return "", false
	}
	if name == p.Base {
		return name, true
	}
	for _, joiner := range []string{"-", " "} {
		if adjective, found := strings.CutSuffix(name, joiner+p.Base); found && slices.Contains(p.Adjectives, adjective) {
			return adjective + "-" + p.Base, true
		}
	}
	return "", false
}

// shuffleAdjectives orders the draw. A test replaces it to fix the order.
var shuffleAdjectives = func(words []string) {
	rand.Shuffle(len(words), func(i, j int) { words[i], words[j] = words[j], words[i] })
}

// chooseIdentity picks a new seat's name, "" for the base name and slot suffix. A draw
// skips held names, or takes the oldest held once all are.
func chooseIdentity(pool identityPool, role, requested, preferred string, claim func(string, bool) string, held func(string) (time.Time, bool)) (string, error) {
	free := func(name string) bool {
		base := sessionName(name, role, "")
		return claim == nil || claim(base, true) == base
	}
	keep := func(name string) string {
		if name == pool.Base {
			return ""
		}
		return name
	}
	if requested = strings.TrimSpace(requested); requested != "" {
		name, ok := pool.canonical(requested)
		if !ok {
			return "", withExit(exitUsage, fmt.Errorf("%q is not one of %s's names (%q, or an adjective from the roster's list and a hyphen before it)",
				requested, role, pool.Base))
		}
		return keep(name), nil
	}
	if preferred = strings.TrimSpace(preferred); preferred != "" {
		if name, ok := pool.canonical(preferred); ok && free(name) {
			return keep(name), nil
		}
	}
	if len(pool.Adjectives) == 0 || claim == nil {
		return "", nil
	}
	drawn := slices.Clone(pool.Adjectives)
	shuffleAdjectives(drawn)
	oldest, oldestRan := "", time.Time{}
	for _, adjective := range drawn {
		name := adjective + "-" + pool.Base
		if !free(name) {
			continue
		}
		if held == nil {
			return name, nil
		}
		ran, taken := held(sessionName(name, role, ""))
		if !taken {
			return name, nil
		}
		if oldest == "" || ran.Before(oldestRan) {
			oldest, oldestRan = name, ran
		}
	}
	return oldest, nil
}

// resumableHeld reports when a record which can still be resumed last ran under a
// session name, if one does. It reads the ledger once, on the first name asked about.
func resumableHeld(read func() []ledgerEntry) func(string) (time.Time, bool) {
	entries := sync.OnceValue(read)
	return func(session string) (time.Time, bool) {
		all := entries()
		last, taken := time.Time{}, false
		for _, entry := range all {
			if entry.Name != session {
				continue
			}
			if _, err := resumeHarnessArgs(entry, all); err != nil {
				continue
			}
			ran := entry.Started
			if entry.Ended != nil && entry.Ended.After(ran) {
				ran = *entry.Ended
			}
			if !taken || ran.After(last) {
				last, taken = ran, true
			}
		}
		return last, taken
	}
}

// withIdentityEnv runs argv with the identity variable set, so the name reaches
// the card and the harness launch without touching this process's environment.
func withIdentityEnv(name string, argv []string) []string {
	if name == "" {
		return argv
	}
	return append([]string{"/usr/bin/env", identityEnv + "=" + name}, argv...)
}
