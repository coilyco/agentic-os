package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// composeFeature tells a client the daemon answers a compose frame. Design:
// references/compose.md in tooling-aterm-client.
const composeFeature = "compose"

const (
	// maxComposePaths is the most files one send carries, over the client's own ten.
	maxComposePaths = 16
	// composeStep is the gap between a pasted path and the next paste, as the client had it.
	composeStep = 200 * time.Millisecond
	// composeKeep is how long a settled send's id is remembered, and composeKept how many.
	composeKeep = time.Hour
	composeKept = 1024
)

// sendIDPattern is what a client may name a send, since it rides the mail file.
var sendIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// composedSend is one remembered send. digest is what its id first named, so the same
// id with other words is refused, not taken as a retry.
type composedSend struct {
	p       *pendingSend
	session string
	digest  string
	at      time.Time
}

// keptCompose is a settled send as the mail file carries it across a restart.
type keptCompose struct {
	ID     string    `json:"id"`
	Digest string    `json:"digest"`
	State  string    `json:"state"`
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`
}

func composeDigest(session, body string, paths []string) string {
	sum := sha256.Sum256([]byte(session + "\x00" + body + "\x00" + strings.Join(paths, "\x00")))
	return hex.EncodeToString(sum[:])
}

// compose takes a composer send in one step and answers a receipt. The daemon owns the
// paste, the beat and the Enter from there, and a repeated send_id types nothing again.
func (d *daemon) compose(cl *client, message frame) error {
	if !sendIDPattern.MatchString(message.SendID) {
		return withExit(exitUsage, errors.New("send_id is 8 to 64 letters, digits, - or _, chosen by the client for this send"))
	}
	s := d.session(message.Session)
	if s == nil || s.kind == kindTerminal {
		return withReason(reasonSessionUnknown, fmt.Errorf("no seat is named %q", message.Session))
	}
	if !cl.owned[s.name] {
		if err := d.typingRefusal(cl, "a process inside a treehouse session cannot type into one, use `treectl send`"); err != nil {
			return err
		}
	}
	body := strings.TrimSpace(message.Body)
	if body == "" && len(message.Paths) == 0 {
		return withExit(exitUsage, errors.New("the message is empty"))
	}
	if len(message.Body) > maxSendBody {
		return errSendTooLong()
	}
	if err := d.checkComposePaths(s, message.Paths); err != nil {
		return err
	}
	digest := composeDigest(s.name, body, message.Paths)

	d.composeMu.Lock()
	if kept, found := d.composed[message.SendID]; found {
		d.composeMu.Unlock()
		if kept.digest != digest {
			return withExit(exitUsage, fmt.Errorf("send_id %s already names another message, so this one was not taken", message.SendID))
		}
		return d.reportComposed(cl.c, message, s.name, kept.p, true)
	}
	pending := &pendingSend{
		msg:    peerMessage{ID: message.SendID, From: "composer", Target: s.name, Accepted: time.Now().UTC()},
		text:   body,
		done:   make(chan struct{}),
		d:      d,
		human:  true,
		direct: true,
		paths:  slices.Clone(message.Paths),
	}
	pending.shown, pending.cut = bodyHead(body)
	s.enqueue(pending)
	d.rememberComposedLocked(s.name, pending, digest)
	d.composeMu.Unlock()
	return d.reportComposed(cl.c, message, s.name, pending, false)
}

// reportComposed answers with the send's state now. A send not yet settled owes this
// connection one compose_state frame when it is.
func (d *daemon) reportComposed(c *conn, message frame, session string, p *pendingSend, duplicate bool) error {
	snapshot := p.snapshot()
	err := c.write(frame{Type: "composed", ID: message.ID, Session: session, SendID: message.SendID, Duplicate: duplicate, Message: &snapshot})
	if !finalState(snapshot.State) {
		go func() {
			defer d.guard("compose report")
			select {
			case <-p.done:
			case <-time.After(maxSendWait):
				return
			}
			settled := p.snapshot()
			_ = c.write(frame{Type: "compose_state", Session: session, SendID: message.SendID, Message: &settled})
		}()
	}
	return err
}

// checkComposePaths accepts only files this daemon saved for the seat, since a path
// is typed on the client's word.
func (d *daemon) checkComposePaths(s *ptySession, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if d.imageRoot == "" {
		return errors.New("this daemon takes no files")
	}
	if len(paths) > maxComposePaths {
		return withExit(exitUsage, fmt.Errorf("a message carries %d files at most", maxComposePaths))
	}
	dir := filepath.Join(d.imageRoot, imageDirName(s))
	for _, path := range paths {
		info, err := os.Lstat(path)
		partial := strings.HasPrefix(filepath.Base(path), uploadPartPrefix)
		if filepath.Clean(path) != path || filepath.Dir(path) != dir || err != nil || !info.Mode().IsRegular() || partial {
			return withExit(exitUsage, fmt.Errorf("%q is not a file uploaded to %s", path, s.name))
		}
	}
	return nil
}

// rememberComposed registers a restored pending send, so its retry is recognised.
func (d *daemon) rememberComposed(session string, p *pendingSend) {
	d.composeMu.Lock()
	defer d.composeMu.Unlock()
	d.rememberComposedLocked(session, p, composeDigest(session, p.text, p.paths))
}

func (d *daemon) rememberComposedLocked(session string, p *pendingSend, digest string) {
	id := p.msg.ID
	if _, found := d.composed[id]; !found {
		d.composedOrder = append(d.composedOrder, id)
	}
	d.composed[id] = &composedSend{p: p, session: session, digest: digest, at: time.Now()}
	now := time.Now()
	kept := d.composedOrder[:0]
	for index, old := range d.composedOrder {
		entry := d.composed[old]
		over := len(d.composedOrder)-index > composeKept
		stale := finalState(entry.p.snapshot().State) && now.Sub(entry.at) > composeKeep
		if over || stale {
			delete(d.composed, old)
			continue
		}
		kept = append(kept, old)
	}
	d.composedOrder = kept
}

// composedFor is the session's settled sends worth keeping over a restart. An unsettled
// one is already in the queue the mail file carries.
func (d *daemon) composedFor(session string) []keptCompose {
	d.composeMu.Lock()
	defer d.composeMu.Unlock()
	var kept []keptCompose
	for _, id := range d.composedOrder {
		entry := d.composed[id]
		snapshot := entry.p.snapshot()
		if entry.session == session && finalState(snapshot.State) && time.Since(entry.at) <= composeKeep {
			kept = append(kept, keptCompose{ID: id, Digest: entry.digest, State: snapshot.State, Reason: snapshot.Reason, At: entry.at})
		}
	}
	return kept
}

// restoreComposed gives a restarted daemon back the ids of sends it settled before.
func (d *daemon) restoreComposed(session string, kept []keptCompose) {
	d.composeMu.Lock()
	defer d.composeMu.Unlock()
	for _, one := range kept {
		if _, found := d.composed[one.ID]; found || time.Since(one.At) > composeKeep {
			continue
		}
		p := &pendingSend{
			msg:  peerMessage{ID: one.ID, From: "composer", Target: session, Session: session, State: one.State, Reason: one.Reason, Accepted: one.At},
			done: make(chan struct{}), d: d, human: true,
		}
		close(p.done)
		p.once.Do(func() {})
		d.composedOrder = append(d.composedOrder, one.ID)
		d.composed[one.ID] = &composedSend{p: p, session: session, digest: one.Digest, at: one.At}
	}
}

// typeSend types one queued message. A composer send pastes each image path alone first,
// since that paste is what attaches it, then the words, then Enter.
func (s *ptySession) typeSend(t *delivery, p *pendingSend, paste bool) error {
	if !p.human {
		return s.submit(t, p.text, paste)
	}
	lead, text := composedText(p.text, p.paths, paste)
	for _, step := range lead {
		if err := t.put([]byte(step)); err != nil {
			return err
		}
		time.Sleep(composeStep)
	}
	err := s.submit(t, text, paste)
	// It was Kai's typing, so the next peer message waits the beat it always did.
	s.mu.Lock()
	s.lastInput = time.Now()
	s.mu.Unlock()
	return err
}

// imagePrefixExtensions are the paths the words call an image, the same rule as
// the client's imagePrefix.
var imagePrefixExtensions = []string{".png", ".jpg", ".gif", ".webp"}

// shellSyntax is what typedPath escapes, as a terminal does for a dropped file.
var shellSyntax = regexp.MustCompile(`[ \t'"()\[\]{}&;$!#<>|*?\\]`)

// composedText is the paste steps typed ahead and the text submit types last: the
// client's pasteSteps and withImagePaths, which a composer send used to build.
func composedText(body string, paths []string, paste bool) (lead []string, text string) {
	if !paste {
		typed := make([]string, len(paths))
		for index, path := range paths {
			typed[index] = shellSyntax.ReplaceAllString(path, `\$0`)
		}
		return nil, strings.Join(slices.DeleteFunc(append(typed, body), func(part string) bool { return part == "" }), " ")
	}
	var prefix []string
	for index, path := range paths {
		lead = append(lead, "\x1b[200~"+path+"\x1b[201~")
		of := ""
		if len(paths) > 1 {
			of = fmt.Sprintf(" %d of %d", index+1, len(paths))
		}
		kind := "file"
		if slices.Contains(imagePrefixExtensions, filepath.Ext(path)) {
			kind = "image"
		}
		prefix = append(prefix, fmt.Sprintf("[Attached %s%s: %s]", kind, of, path))
	}
	words := slices.DeleteFunc([]string{strings.Join(prefix, " "), body}, func(part string) bool { return part == "" })
	return lead, strings.Join(words, " ")
}
