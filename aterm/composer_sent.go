package main

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A composer send is typed unstamped, so its send time is kept here and matched back
// to the harness's prompt row (COI-4922, references/message-text.md).

const (
	// typedKept is how many composer sends a session remembers.
	typedKept = 200
	// typedSlack and typedWindow bound a row's own time around the typing of it.
	typedSlack  = 5 * time.Second
	typedWindow = 30 * time.Minute
	// typedHead is how much of the words is hashed, well inside an item's text cap.
	typedHead = 1000
)

// typedSend is one composer send as typed. Row is the item it was first matched to,
// which keeps a later line with the same words from claiming it.
type typedSend struct {
	ID    string    `json:"id"`
	Sent  time.Time `json:"sent"`
	Typed time.Time `json:"typed"`
	Head  string    `json:"head"`
	Words int       `json:"words"`
	Paths []string  `json:"paths,omitempty"`
	Row   string    `json:"row,omitempty"`
}

var (
	// attachedImage, imageMarker and uploadedImage are what parseSent strips in
	// aterm-client/src/lib/sent-images.ts.
	attachedImage = regexp.MustCompile(`\[Attached image(?: \d+ of \d+)?: [^\]\n]+\][ \t]*`)
	imageMarker   = regexp.MustCompile(`\[Image #?\d+\][ \t]*`)
	uploadedImage = regexp.MustCompile(`^/\S*/images/[^/\s]+/[0-9a-f]+\.(?:png|jpg|gif|webp)(?:\s+|$)`)
	// bashRecord is how claude records a "!" line.
	bashRecord = regexp.MustCompile(`(?s)^<bash-input>(.*?)</bash-input>$`)
)

// sentWords is the words of a sent message as one line, without its image markers.
func sentWords(text string) string {
	text = strings.TrimSpace(unwrapPasted(text))
	if bash := bashRecord.FindStringSubmatch(text); bash != nil {
		text = "!" + bash[1]
	}
	if command, ok := strings.CutPrefix(text, "!"); ok {
		text = "!" + strings.TrimSpace(command)
	}
	text = strings.TrimSpace(imageMarker.ReplaceAllString(attachedImage.ReplaceAllString(text, ""), ""))
	for uploadedImage.MatchString(text) {
		text = strings.TrimSpace(uploadedImage.ReplaceAllString(text, ""))
	}
	return strings.Join(strings.Fields(text), " ")
}

func wordsHead(words string) string {
	if utf8.RuneCountInString(words) > typedHead {
		words = string([]rune(words)[:typedHead])
	}
	sum := sha256.Sum256([]byte(words))
	return hex.EncodeToString(sum[:16])
}

// noteTyped records a composer send as it is typed. A retried one moves its time.
func (s *ptySession) noteTyped(p *pendingSend, now time.Time) {
	message := p.snapshot()
	words := sentWords(p.text)
	one := typedSend{ID: message.ID, Sent: message.Accepted, Typed: now.UTC(), Head: wordsHead(words), Words: len(words), Paths: p.paths}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.composerSends = slices.DeleteFunc(s.composerSends, func(old typedSend) bool { return old.ID == one.ID })
	s.composerSends = append(s.composerSends, one)
	if over := len(s.composerSends) - typedKept; over > 0 {
		s.composerSends = s.composerSends[over:]
	}
}

// matches says whether item records this send.
func (t typedSend) matches(item transcriptItem, words string) bool {
	if t.Words > 0 {
		return wordsHead(words) == t.Head && (item.Truncated || len(words) == t.Words)
	}
	// Only pictures: the row names one, or holds nothing but their markers.
	named := slices.ContainsFunc(t.Paths, func(path string) bool { return strings.Contains(item.Text, path) })
	return words == "" && (named || imageMarker.MatchString(item.Text))
}

// markSent dates the prompt rows that record composer sends, and says whether a send
// was newly tied to its row. A row no send matches is left bare.
func (s *ptySession) markSent(items []transcriptItem) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	bound := false
	for index := range items {
		item := &items[index]
		if item.Kind != transcriptKindPrompt || item.From != nil {
			continue
		}
		found := slices.IndexFunc(s.composerSends, func(t typedSend) bool { return t.Row == item.ID })
		if found < 0 {
			at, err := time.Parse(time.RFC3339Nano, item.At)
			if err != nil {
				continue
			}
			words := sentWords(item.Text)
			// The newest one typed before the row, so two of the same words keep their order.
			for i, t := range slices.Backward(s.composerSends) {
				if t.Row == "" && !at.Before(t.Typed.Add(-typedSlack)) && at.Sub(t.Typed) <= typedWindow && t.matches(*item, words) {
					found, bound = i, true
					s.composerSends[i].Row = item.ID
					break
				}
			}
		}
		if found < 0 {
			continue
		}
		t := s.composerSends[found]
		item.SentAt = t.Sent.UTC().Truncate(time.Minute).Format(time.RFC3339)
		item.Late = t.Typed.Sub(t.Sent) > lateAfter
	}
	return bound
}
