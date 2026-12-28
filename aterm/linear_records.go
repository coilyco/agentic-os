package main

// Lists, reads, comments on and moves the user's Linear records through their own
// connector (COI-5988). The frames: tooling-aterm-client/references/linear-records.md.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	linearRecordsFeature = "linear-records"
	linearWriteFeature   = "linear-write"
	linearConfigEnv      = "ATERM_LINEAR_CONFIG"
	linearWaiting        = "waiting"

	linearListMax        = 50
	linearChildrenMax    = 50
	linearCommentsMax    = 30
	linearDescriptionMax = 20000
	linearCommentMax     = 8000
	linearPostMax        = 16384
	linearHeldMax        = 200

	reasonReadOnly      = "read_only"
	reasonUnknownStatus = "unknown_status"
)

// Variables so a test need not wait them out.
var (
	linearWait  = 20 * time.Second
	linearFresh = 15 * time.Second
)

var (
	// An <issue/> tag in a connector's text names its ref in label.
	linearIssueTag = regexp.MustCompile(`<issue\b[^>]*?\blabel="([^"]*)"[^>]*/>`)
	// The order a record's next statuses are offered in.
	linearStateOrder = []string{"triage", "backlog", "unstarted", "started", "completed", "canceled"}
)

// linearConfig is the user's file: the connector, whether its sign-in may write, and
// which records count as waiting.
type linearConfig struct {
	gatewaySpec
	// AuthorizationCommand prints the Authorization header, so no file holds it.
	AuthorizationCommand []string `json:"authorization_command,omitempty"`
	// Write is the user saying the sign-in may comment and change status.
	Write bool `json:"write,omitempty"`
	// WaitingFilter is the connector's own issue filter, else assigned to the sign-in's
	// user. A finished record is never waiting, whatever it says.
	WaitingFilter map[string]any `json:"waiting_filter,omitempty"`
	// CommentSuffix ends every comment this daemon posts, so a person's can be told
	// from a seat's when both post as one user.
	CommentSuffix string `json:"comment_suffix,omitempty"`
}

type linearRow struct {
	Key      string      `json:"key"`
	Title    string      `json:"title"`
	URL      string      `json:"url,omitempty"`
	Status   *linkStatus `json:"status,omitempty"`
	Assignee string      `json:"assignee,omitempty"`
	Updated  string      `json:"updated,omitempty"`
}

type linearRef struct {
	Key    string      `json:"key"`
	Title  string      `json:"title"`
	Status *linkStatus `json:"status,omitempty"`
}

type linearComment struct {
	ID      string `json:"id"`
	Author  string `json:"author,omitempty"`
	Created string `json:"created,omitempty"`
	Body    string `json:"body"`
}

type linearRecord struct {
	linearRow
	Description  string          `json:"description"`
	Parent       *linearRef      `json:"parent,omitempty"`
	Children     []linearRef     `json:"children"`
	Comments     []linearComment `json:"comments"`
	NextStatuses []linkStatus    `json:"next_statuses"`
}

// linearReply is the one object every linear reply nests under, as link_preview nests
// under preview. Fields a frame does not use stay empty.
type linearReply struct {
	State        string         `json:"state"`
	Records      *[]linearRow   `json:"records,omitempty"`
	Record       *linearRecord  `json:"record,omitempty"`
	Comment      *linearComment `json:"comment,omitempty"`
	Status       *linkStatus    `json:"status,omitempty"`
	More         bool           `json:"more,omitempty"`
	MoreComments bool           `json:"more_comments,omitempty"`
}

type linearHeld struct {
	at    time.Time
	reply linearReply
}

type linearRecords struct {
	config linearConfig
	logf   func(string, ...any)
	// pace holds the one source's pause, so a rate limit here is handled as link_resolve
	// handles it. links is that resolver, whose held answer a write drops.
	pace   *linkResolver
	source *linkSource
	links  *linkResolver

	mu   sync.Mutex
	held map[string]linearHeld
}

// linearFile is the flag, else linear.json beside links.json. The word off gives none.
func linearFile(flag string) string { return connectorFile(flag, "linear.json") }

// loadLinear reads the user's connector. A missing file is nil, so the feature is off.
func loadLinear(path string, logf func(string, ...any)) (*linearRecords, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config linearConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := config.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	source := &linkSource{config: linkSourceConfig{Source: linkSourceLinear, gatewaySpec: config.gatewaySpec, AuthorizationCommand: config.AuthorizationCommand}}
	pace := &linkResolver{logf: logf, cache: newLinkCache(), reported: linkNow(), sources: []*linkSource{source}}
	return &linearRecords{config: config, logf: logf, pace: pace, source: source, held: map[string]linearHeld{}}, nil
}

func (c linearConfig) validate() error {
	if len(c.WaitingFilter) > 0 {
		if _, err := json.Marshal(c.WaitingFilter); err != nil {
			return errors.New("waiting_filter is not a JSON object")
		}
	}
	return c.gatewaySpec.validate()
}

func (l *linearRecords) close() {
	if l != nil {
		l.pace.close()
	}
}

// features are what welcome offers: write only when the user said the sign-in may.
func (l *linearRecords) features() []string {
	if l.config.Write {
		return []string{linearRecordsFeature, linearWriteFeature}
	}
	return []string{linearRecordsFeature}
}

// forget drops what a write made untrue: the held reads, and link_resolve's answer.
func (l *linearRecords) forget(key string) {
	l.mu.Lock()
	clear(l.held)
	l.mu.Unlock()
	if r := l.links; r != nil {
		r.mu.Lock()
		at := linkSourceLinear + " " + key
		if found := r.cache.held[at]; found != nil && found.Value.(*linkEntry).flight == nil {
			r.cache.order.Remove(found)
			delete(r.cache.held, at)
			r.dirty()
		}
		r.mu.Unlock()
	}
}

func (l *linearRecords) fresh(at string) (linearReply, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	held, ok := l.held[at]
	return held.reply, ok && time.Since(held.at) < linearFresh
}

func (l *linearRecords) keep(at string, reply linearReply) {
	if reply.State != linkOK {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.held) >= linearHeldMax {
		clear(l.held)
	}
	l.held[at] = linearHeld{at: time.Now(), reply: reply}
}

// call runs one connector tool and returns its text, or the state a failure reads as.
// A rate limit or a connector that will not open pauses every call, as link_resolve does.
func (l *linearRecords) call(ctx context.Context, tool string, args map[string]any) (string, string) {
	l.pace.mu.Lock()
	paused, says := linkNow().Before(l.source.pausedUntil), l.source.pausedSays
	l.pace.mu.Unlock()
	if paused {
		return "", says
	}
	l.source.throttled.Store(0)
	refuse := func(said string, down bool, state string) (string, string) {
		asked, limited := rateLimit(said)
		if seen := l.source.throttled.Swap(0); seen > 0 {
			asked, limited = max(asked, time.Duration(seen-1)*time.Second), true
		}
		l.pace.mu.Lock()
		defer l.pace.mu.Unlock()
		switch {
		case limited:
			l.pace.pause(l.source, asked, linkUnavailable)
			return "", linkUnavailable
		case down:
			l.pace.pause(l.source, 0, state)
		}
		return "", state
	}
	for range 2 {
		up, held, err := l.source.session(ctx, l.logf)
		if err != nil {
			// The detail may name the connector's address, so it stays in the log.
			l.logf("linear: did not connect: %v", err)
			return refuse(err.Error(), true, failedState(err.Error()))
		}
		reply, err := up.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			if _, limited := rateLimit(err.Error()); !limited && l.source.throttled.Load() == 0 {
				l.source.drop(up)
				if held && ctx.Err() == nil {
					continue
				}
			}
			l.logf("linear: %s did not answer: %v", tool, err)
			return refuse(err.Error(), false, failedState(err.Error()))
		}
		text := replyText(reply)
		if reply.IsError {
			if state := failedState(text); state != linkNotFound {
				l.logf("linear: %s refused: %s", tool, linkText(text, 200))
			}
			return refuse(text, false, failedState(text))
		}
		l.pace.mu.Lock()
		l.source.answeredAgain()
		l.pace.mu.Unlock()
		return replyData(reply), ""
	}
	return "", linkUnavailable
}

// waitingFilter is the user's own, else assigned to the sign-in's user, and never a
// record that is finished.
func (l *linearRecords) waitingFilter() map[string]any {
	mine := map[string]any(l.config.WaitingFilter)
	if len(mine) == 0 {
		mine = map[string]any{"assignee": map[string]any{"$is": "current"}}
	}
	open := map[string]any{"statusType": map[string]any{"$not": []any{"completed", "canceled", "duplicate"}}}
	return map[string]any{"$and": []any{mine, open}}
}

// linearItems reads a list sent bare, or windowed as {items, page}.
type linearItems[T any] struct {
	Items []T
	More  bool
}

func (i *linearItems[T]) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '[' {
		return json.Unmarshal(raw, &i.Items)
	}
	var windowed struct {
		Items []T `json:"items"`
		Page  struct {
			HasMore bool `json:"hasMore"`
		} `json:"page"`
	}
	if err := json.Unmarshal(raw, &windowed); err != nil {
		return err
	}
	i.Items, i.More = windowed.Items, windowed.Page.HasMore
	return nil
}

type linearFound struct {
	ID         string
	Identifier string
	Title      string
	URL        string
	Status     string
	StatusType string
	UpdatedAt  string
	Assignee   *struct{ Name string }
}

func (i linearFound) row() linearRow {
	row := linearRow{Key: strings.ToUpper(linkText(i.Identifier, 40)), Title: linkText(i.Title, 300), URL: httpsURL(i.URL), Updated: linkText(i.UpdatedAt, 40)}
	if i.Assignee != nil {
		row.Assignee = linkText(i.Assignee.Name, 100)
	}
	if name := linkText(i.Status, 60); name != "" {
		row.Status = &linkStatus{Name: name, Type: linkText(i.StatusType, 60)}
	}
	return row
}

// unreadable logs an answer in a shape this daemon does not read, and says unavailable.
func (l *linearRecords) unreadable(tool string) linearReply {
	l.logf("linear: %s answered in a shape this daemon does not read", tool)
	return linearReply{State: linkUnavailable}
}

func (l *linearRecords) list(ctx context.Context, name string) linearReply {
	at := "list " + name
	if reply, ok := l.fresh(at); ok {
		return reply
	}
	text, state := l.call(ctx, "ListIssues", map[string]any{
		"view": map[string]any{"type": "All"}, "filter": l.waitingFilter(),
		"orderBy": "updatedAt", "orderDirection": "DESC", "limit": linearListMax,
		"select": map[string]any{"identifier": true, "title": true, "url": true, "status": true, "statusType": true, "assignee": true, "updatedAt": true},
	})
	if state != "" {
		return linearReply{State: state}
	}
	var answer struct {
		Issues *[]linearFound
		Page   struct{ HasMore bool }
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Issues == nil {
		return l.unreadable("ListIssues")
	}
	rows := []linearRow{}
	for _, issue := range *answer.Issues {
		if row := issue.row(); linearBareKey.MatchString(row.Key) && row.Title != "" {
			rows = append(rows, row)
		}
	}
	if len(rows) > linearListMax {
		rows = rows[:linearListMax]
	}
	reply := linearReply{State: linkOK, Records: &rows, More: answer.Page.HasMore}
	l.keep(at, reply)
	return reply
}

func (l *linearRecords) retrieve(ctx context.Context, key string, selection map[string]any) (string, string) {
	return l.call(ctx, "RetrieveEntities", map[string]any{
		"entities":     []any{map[string]any{"type": "Issue", "id": key}},
		"selectByType": map[string]any{"Issue": selection},
	})
}

type linearState struct {
	ID        string
	Name      string
	StateType string
	Position  float64
}

type linearTeam struct {
	IssueStates []linearState
}

func (l *linearRecords) record(ctx context.Context, key string) linearReply {
	at := "record " + key
	if reply, ok := l.fresh(at); ok {
		return reply
	}
	text, state := l.retrieve(ctx, key, map[string]any{
		"identifier": true, "title": true, "url": true, "status": true, "statusType": true,
		"assignee": true, "updatedAt": true, "description": true, "parentIssue": true,
		"subIssues": map[string]any{"limit": linearChildrenMax, "select": map[string]any{"identifier": true, "title": true, "status": true, "statusType": true}},
		"comments":  map[string]any{"limit": linearCommentsMax, "select": map[string]any{"author": true, "createdAt": true, "body": true}},
		"team":      map[string]any{"select": map[string]any{"issueStates": true}},
	})
	if state != "" {
		return linearReply{State: state}
	}
	var answer struct {
		Entities *[]struct {
			linearFound
			Description string
			ParentIssue *struct{ Identifier, Title string }
			SubIssues   linearItems[struct{ Identifier, Title, Status, StatusType string }]
			Comments    linearItems[struct {
				ID, Body, CreatedAt string
				Author              *struct{ Name string }
			}]
			Team *linearTeam
		}
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Entities == nil {
		return l.unreadable("RetrieveEntities")
	}
	// An issue the sign-in cannot find is left out of the list rather than refused.
	if len(*answer.Entities) == 0 {
		return linearReply{State: linkNotFound}
	}
	issue := (*answer.Entities)[0]
	if issue.Title == "" {
		return l.unreadable("RetrieveEntities")
	}
	out := linearRecord{linearRow: issue.row(), Children: []linearRef{}, Comments: []linearComment{}, NextStatuses: []linkStatus{}}
	out.Key = key
	var cut bool
	out.Description, cut = linearBody(issue.Description, linearDescriptionMax)
	if issue.ParentIssue != nil {
		out.Parent = &linearRef{Key: strings.ToUpper(linkText(issue.ParentIssue.Identifier, 40)), Title: linkText(issue.ParentIssue.Title, 300)}
	}
	for _, child := range issue.SubIssues.Items {
		ref := linearRef{Key: strings.ToUpper(linkText(child.Identifier, 40)), Title: linkText(child.Title, 300)}
		if name := linkText(child.Status, 60); name != "" {
			ref.Status = &linkStatus{Name: name, Type: linkText(child.StatusType, 60)}
		}
		out.Children = append(out.Children, ref)
	}
	for _, comment := range issue.Comments.Items {
		view := linearComment{ID: linkText(comment.ID, 80), Created: linkText(comment.CreatedAt, 40)}
		view.Body, _ = linearBody(comment.Body, linearCommentMax)
		if comment.Author != nil {
			view.Author = linkText(comment.Author.Name, 100)
		}
		out.Comments = append(out.Comments, view)
	}
	if issue.Team != nil {
		out.NextStatuses = nextStatuses(issue.Team.IssueStates, out.Status)
	}
	reply := linearReply{State: linkOK, Record: &out, More: cut || issue.SubIssues.More, MoreComments: issue.Comments.More}
	l.keep(at, reply)
	return reply
}

// nextStatuses are the statuses the record's own team offers, in workflow order, less
// the one it is in and the duplicate type, which needs a record to point at.
func nextStatuses(states []linearState, current *linkStatus) []linkStatus {
	rank := func(kind string) int {
		if at := slices.Index(linearStateOrder, kind); at >= 0 {
			return at
		}
		return len(linearStateOrder)
	}
	ordered := slices.Clone(states)
	slices.SortStableFunc(ordered, func(a, b linearState) int {
		return cmp.Or(rank(a.StateType)-rank(b.StateType), cmp.Compare(a.Position, b.Position))
	})
	out := []linkStatus{}
	for _, state := range ordered {
		name := linkText(state.Name, 60)
		if name == "" || state.StateType == "duplicate" || (current != nil && current.Name == name) {
			continue
		}
		out = append(out, linkStatus{Name: name, Type: linkText(state.StateType, 60)})
	}
	return out
}

// target is a record's connector id and its team's statuses, read for a write.
func (l *linearRecords) target(ctx context.Context, key string) (string, []linearState, string) {
	text, state := l.retrieve(ctx, key, map[string]any{"identifier": true, "team": map[string]any{"select": map[string]any{"issueStates": true}}})
	if state != "" {
		return "", nil, state
	}
	var answer struct {
		Entities *[]struct {
			ID   string
			Team *linearTeam
		}
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Entities == nil {
		l.unreadable("RetrieveEntities")
		return "", nil, linkUnavailable
	}
	if len(*answer.Entities) == 0 {
		return "", nil, linkNotFound
	}
	found := (*answer.Entities)[0]
	if found.ID == "" {
		l.unreadable("RetrieveEntities")
		return "", nil, linkUnavailable
	}
	var states []linearState
	if found.Team != nil {
		states = found.Team.IssueStates
	}
	return found.ID, states, ""
}

func (l *linearRecords) comment(ctx context.Context, key, body string) linearReply {
	id, _, state := l.target(ctx, key)
	if state != "" {
		return linearReply{State: state}
	}
	posted := body
	if suffix := strings.TrimSpace(l.config.CommentSuffix); suffix != "" {
		posted += "\n\n" + suffix
	}
	text, state := l.call(ctx, "PostComment", map[string]any{"target": map[string]any{"type": "Issue", "id": id}, "body": posted})
	if state != "" {
		return linearReply{State: state}
	}
	var answer struct{ Comment struct{ ID string } }
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Comment.ID == "" {
		return l.unreadable("PostComment")
	}
	l.forget(key)
	view := linearComment{ID: linkText(answer.Comment.ID, 80), Created: linkNow().UTC().Format(time.RFC3339)}
	view.Body, _ = linearBody(posted, linearCommentMax)
	return linearReply{State: linkOK, Comment: &view}
}

// status moves a record to a status its own team has, matched by name, and says which.
func (l *linearRecords) status(ctx context.Context, key, to string) (linearReply, error) {
	id, states, state := l.target(ctx, key)
	if state != "" {
		return linearReply{State: state}, nil
	}
	at := slices.IndexFunc(states, func(s linearState) bool { return strings.EqualFold(s.Name, strings.TrimSpace(to)) })
	if at < 0 {
		return linearReply{}, withReason(reasonUnknownStatus, withExit(exitUsage, fmt.Errorf("%s has no status named %q", key, linkText(to, 60))))
	}
	chosen := states[at]
	if _, state := l.call(ctx, "UpdateIssue", map[string]any{"issue": map[string]any{"id": id}, "state": map[string]any{"id": chosen.ID}}); state != "" {
		return linearReply{State: state}, nil
	}
	l.forget(key)
	return linearReply{State: linkOK, Status: &linkStatus{Name: linkText(chosen.Name, 60), Type: linkText(chosen.StateType, 60)}}, nil
}

// linearBody is a connector's prose cut to size. It keeps line breaks and drops the other
// control characters, and an <issue/> tag becomes the ref it names. cut says it was cut.
func linearBody(value string, most int) (string, bool) {
	value = linearIssueTag.ReplaceAllString(value, "$1")
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r == '\r' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	runes := []rune(strings.TrimSpace(clean))
	if len(runes) > most {
		return string(runes[:most-1]) + "…", true
	}
	return string(runes), false
}

// linearFrame answers the four linear frames off the read loop, so replies may pass each
// other. A write is a person's gesture, so it takes the guard typing takes.
func (d *daemon) linearFrame(cl *client, message frame) error {
	if d.linear == nil {
		return withReason(reasonNotConfigured, withExit(exitUsage, errors.New("this host has no Linear connector configured")))
	}
	key := strings.ToUpper(strings.TrimSpace(message.Key))
	switch message.Type {
	case "linear_list":
		if message.List != linearWaiting {
			return withExit(exitUsage, fmt.Errorf("linear_list reads the %q list", linearWaiting))
		}
	case "linear_record", "linear_comment", "linear_status":
		if !linearBareKey.MatchString(key) {
			return withExit(exitUsage, fmt.Errorf("%s names no record by key", message.Type))
		}
	}
	switch message.Type {
	case "linear_comment", "linear_status":
		if !d.linear.config.Write {
			return withReason(reasonReadOnly, withExit(exitUsage, errors.New("this host's Linear sign-in is not set to write")))
		}
		if err := d.typingRefusal(cl, "a process inside a treehouse session cannot write to Linear, a seat has its own connector"); err != nil {
			return err
		}
	}
	switch {
	case message.Type == "linear_comment" && strings.TrimSpace(message.Body) == "":
		return withExit(exitUsage, errors.New("linear_comment has no body"))
	case message.Type == "linear_comment" && len(message.Body) > linearPostMax:
		return withExit(exitUsage, fmt.Errorf("linear_comment takes %d bytes at most", linearPostMax))
	case message.Type == "linear_status" && strings.TrimSpace(message.To) == "":
		return withExit(exitUsage, errors.New("linear_status names no status in to"))
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), linearWait)
		defer cancel()
		var reply linearReply
		switch message.Type {
		case "linear_list":
			reply = d.linear.list(ctx, message.List)
		case "linear_record":
			reply = d.linear.record(ctx, key)
		case "linear_comment":
			reply = d.linear.comment(ctx, key, message.Body)
		case "linear_status":
			var err error
			if reply, err = d.linear.status(ctx, key, message.To); err != nil {
				_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: err.Error(), Code: exitCodeFor(err), Reason: reasonFor(err)})
				return
			}
		}
		_ = cl.c.write(frame{Type: message.Type, ID: message.ID, Linear: &reply})
	}()
	return nil
}
