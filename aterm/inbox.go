package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// inboxFeature is how a client knows the daemon answers an inbox frame.
const inboxFeature = "inbox"

// maxInbox bounds one session's inbox. A seat that never reads loses its
// oldest read messages first, then its oldest unread, rather than growing.
const maxInbox = 200

// inboxMessage is one message addressed to a seat, kept beside its delivery
// into the PTY. Text is its stamped line, `[from <role> <identity>] body`, dated on read.
type inboxMessage struct {
	ID       string    `json:"id"`
	From     string    `json:"from"`
	Text     string    `json:"text"`
	Received time.Time `json:"received"`
	SentAt   time.Time `json:"sent_at,omitzero"`
	Read     bool      `json:"read"`
}

// inbox is a session's received messages. changed, when set, keeps them over a
// daemon restart, and runs with the lock released.
type inbox struct {
	mu       sync.Mutex
	messages []inboxMessage
	changed  func()
}

func (b *inbox) notify() {
	if b.changed != nil {
		b.changed()
	}
}

func (b *inbox) all() []inboxMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.messages)
}

// load puts a restart's kept messages ahead of any that arrived since.
func (b *inbox) load(kept []inboxMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.messages = append(slices.Clone(kept), b.messages...)
}

func (b *inbox) add(message inboxMessage) {
	defer b.notify()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.messages = append(b.messages, message)
	if len(b.messages) <= maxInbox {
		return
	}
	drop := slices.IndexFunc(b.messages, func(m inboxMessage) bool { return m.Read })
	b.messages = slices.Delete(b.messages, max(drop, 0), max(drop, 0)+1)
}

// take returns the unread messages, oldest first, and marks them read. With all
// set it also returns the ones already read. Each carries its age as of this read.
func (b *inbox) take(all bool) []inboxMessage {
	defer b.notify()
	b.mu.Lock()
	defer b.mu.Unlock()
	taken, now := []inboxMessage{}, time.Now()
	for index := range b.messages {
		if all || !b.messages[index].Read {
			message := b.messages[index]
			message.SentAt = message.sentAt()
			message.Text = stampAge(message.Text, message.SentAt, now)
			taken = append(taken, message)
		}
		b.messages[index].Read = true
	}
	return taken
}

// readInbox is the one path the MCP tool uses. The token names the caller's own
// session, so a seat can read no inbox but its own.
func readInbox(all bool) ([]inboxMessage, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return nil, withExit(exitUsage, fmt.Errorf(
			"%s is unset: an inbox belongs to a session treehouse launched, so read it from inside one", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return nil, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, inboxFeature) {
		return nil, fmt.Errorf("the running treehouse daemon predates the inbox. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "inbox", Token: token, All: all})
	if err != nil {
		if reply.Code != 0 {
			return nil, withExit(reply.Code, err)
		}
		return nil, err
	}
	return reply.Inbox, nil
}
