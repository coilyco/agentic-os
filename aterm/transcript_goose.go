package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// goosePartRow is one content part, with its message's own fields beside it.
type goosePartRow struct {
	Row     int64  `json:"rid"`
	Created int64  `json:"at"`
	Message string `json:"mid"`
	Role    string `json:"role"`
	Visible int    `json:"visible"`
	Summary int    `json:"summary"`
	Model   string `json:"model"`
	Type    string `json:"ptype"`
	Text    string `json:"text"`
	Call    string `json:"call"`
	Tool    string `json:"tool"`
	CallErr string `json:"callerr"`
	Command string `json:"command"`
	Path    string `json:"path"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Content string `json:"content"`
}

// gooseResultRow is a tool's answer, which goose keeps in a later user message.
type gooseResultRow struct {
	Call      string `json:"call"`
	Status    string `json:"status"`
	Failed    int    `json:"failed"`
	Exit      *int   `json:"exit"`
	Output    string `json:"out"`
	OutputLen int    `json:"outlen"`
}

// goose flags a message hidden from the person, such as a compaction's own copies.
const (
	gooseVisible = `coalesce(json_extract(m.metadata_json,'$.userVisible'),1) = 1`
	gooseSummary = `coalesce(json_extract(m.metadata_json,'$.compactionSummary'),0) = 1`
	// gooseShown keeps messages that make an item, so a page's limit counts only those.
	gooseShown = `((` + gooseVisible + ` AND EXISTS (SELECT 1 FROM json_each(m.content_json)
  WHERE json_extract(value,'$.type') IN ('text','toolRequest'))) OR ` + gooseSummary + `)`
)

const goosePartColumns = `m.id AS rid, m.created_timestamp AS at, coalesce(m.message_id,'') AS mid, m.role AS role,
  ` + gooseVisible + ` AS visible, ` + gooseSummary + ` AS summary,
  json_extract(m.metadata_json,'$.inference.requestedModel') AS model, json_extract(p.value,'$.type') AS ptype,
  substr(json_extract(p.value,'$.text'),1,70000) AS text, json_extract(p.value,'$.id') AS call,
  json_extract(p.value,'$.toolCall.value.name') AS tool, CAST(json_extract(p.value,'$.toolCall.error') AS TEXT) AS callerr,
  CAST(json_extract(p.value,'$.toolCall.value.arguments.command') AS TEXT) AS command,
  CAST(json_extract(p.value,'$.toolCall.value.arguments.path') AS TEXT) AS path,
  substr(CAST(json_extract(p.value,'$.toolCall.value.arguments.before') AS TEXT),1,400000) AS before,
  substr(CAST(json_extract(p.value,'$.toolCall.value.arguments.after') AS TEXT),1,400000) AS after,
  substr(CAST(json_extract(p.value,'$.toolCall.value.arguments.content') AS TEXT),1,400000) AS content`

// gooseStore is a seat's database and its own session, quoted for a query.
func gooseStore(entry ledgerEntry, all []ledgerEntry) (db, quoted string, err error) {
	db = gooseDB(entry)
	session, err := gooseSession(db, entry, all)
	if err != nil {
		return "", "", err
	}
	quoted, err = sqlQuote(session)
	return db, quoted, err
}

func gooseCursor(row goosePartRow) string {
	return fmt.Sprintf("%s%d:%d", transcriptCursorOpenSQL, row.Created, row.Row)
}

func parseGooseCursor(cursor string) (at, row int64, err error) {
	parts := strings.Split(strings.TrimPrefix(cursor, transcriptCursorOpenSQL), ":")
	if strings.HasPrefix(cursor, transcriptCursorOpenSQL) && len(parts) == 2 {
		first, firstErr := strconv.ParseInt(parts[0], 10, 64)
		second, secondErr := strconv.ParseInt(parts[1], 10, 64)
		if firstErr == nil && secondErr == nil && first >= 0 && second >= 0 {
			return first, second, nil
		}
	}
	return 0, 0, withReason(reasonBadCursor, fmt.Errorf("%q is not a cursor this daemon issued: %w", cursor, errBadCursor))
}

// goosePick selects up to limit of the session's shown messages that match where.
func goosePick(session, where, order string, limit int) string {
	return fmt.Sprintf("SELECT * FROM messages m WHERE m.session_id = %s AND %s%s ORDER BY m.created_timestamp %s, m.id %s LIMIT %d",
		session, gooseShown, where, order, order, limit)
}

// gooseRows reads the picked messages' parts, oldest first.
func gooseRows(db, picked string) ([]goosePartRow, error) {
	var rows []goosePartRow
	err := sqliteJSON(db, fmt.Sprintf("SELECT %s FROM (%s) m, json_each(m.content_json) p ORDER BY m.created_timestamp, m.id, p.key",
		goosePartColumns, picked), &rows)
	return rows, err
}

// gooseResults reads the answers to the picked messages' calls. The calls are named by
// subquery, since a long session's ids would pass the size limit of one argument.
func gooseResults(db, session, picked string) ([]gooseResultRow, error) {
	var results []gooseResultRow
	err := sqliteJSON(db, fmt.Sprintf(`WITH picked AS (%s), calls AS (
SELECT json_extract(p.value,'$.id') AS call FROM picked, json_each(picked.content_json) p WHERE json_extract(p.value,'$.type') = 'toolRequest')
SELECT call, status, failed, exit, substr(out,1,70000) AS out, length(out) AS outlen FROM (
SELECT json_extract(p.value,'$.id') AS call, json_extract(p.value,'$.toolResult.status') AS status,
  coalesce(json_extract(p.value,'$.toolResult.value.isError'),0) AS failed,
  json_extract(p.value,'$.toolResult.value.structuredContent.exit_code') AS exit,
  coalesce((SELECT group_concat(json_extract(c.value,'$.text'), char(10)) FROM json_each(p.value,'$.toolResult.value.content') c),
    json_extract(p.value,'$.toolResult.error')) AS out
FROM messages m, json_each(m.content_json) p WHERE m.session_id = %s AND m.id > (SELECT min(id) FROM picked)
  AND json_extract(p.value,'$.type') = 'toolResponse' AND json_extract(p.value,'$.id') IN (SELECT call FROM calls)
ORDER BY m.created_timestamp, m.id, p.key)`, picked, session), &results)
	return results, err
}

// goosePrompt is the last prompt before row, which a page starting mid-turn answers.
func goosePrompt(db, session string, row goosePartRow) (transcriptItem, error) {
	var found []goosePartRow
	err := sqliteJSON(db, fmt.Sprintf(`SELECT m.created_timestamp AS at, coalesce(m.message_id,'') AS mid,
  substr(json_extract(p.value,'$.text'),1,400) AS text FROM messages m, json_each(m.content_json) p
WHERE m.session_id = %s AND m.role = 'user' AND %s AND json_extract(p.value,'$.type') = 'text'
  AND (m.created_timestamp, m.id) < (%d, %d) ORDER BY m.created_timestamp DESC, m.id DESC LIMIT 1`,
		session, gooseVisible, row.Created, row.Row), &found)
	if err != nil || len(found) == 0 {
		return transcriptItem{}, err
	}
	item := transcriptItem{ID: found[0].Message, Kind: transcriptKindPrompt, At: gooseStamp(found[0].Created)}
	item.takeStamp(strings.TrimSpace(found[0].Text))
	return item, nil
}

func gooseStamp(seconds int64) string {
	return time.Unix(seconds, 0).UTC().Format(time.RFC3339Nano)
}

// gooseTranscript reads a goose seat's session. A page is whole messages, and a cursor
// names one by when it was created and its row.
func gooseTranscript(entry ledgerEntry, all []ledgerEntry, req transcriptRequest) (transcriptReply, error) {
	db, session, err := gooseStore(entry, all)
	if err != nil {
		return transcriptReply{}, err
	}
	limit := req.limit()
	where, order, rowLimit := "", "DESC", limit+1
	if cursor := firstNonEmpty(req.Since, req.Before); cursor != "" {
		at, row, err := parseGooseCursor(cursor)
		if err != nil {
			return transcriptReply{}, err
		}
		compare := "<"
		if req.Since != "" {
			compare, order, rowLimit = ">", "ASC", transcriptMaxLimit
		}
		where = fmt.Sprintf(" AND (m.created_timestamp, m.id) %s (%d, %d)", compare, at, row)
	}
	picked := goosePick(session, where, order, rowLimit)
	rows, err := gooseRows(db, picked)
	if err != nil {
		return transcriptReply{}, err
	}
	reply := transcriptReply{Reader: "goose", UpdatedAt: time.Now()}
	if len(rows) == 0 {
		reply.Cursor = req.Since
		return reply, nil
	}
	results, err := gooseResults(db, session, picked)
	if err != nil {
		return transcriptReply{}, err
	}
	prompt, err := goosePrompt(db, session, rows[0])
	if err != nil {
		return transcriptReply{}, err
	}
	items, keys, openKey := gooseItems(rows, results, prompt)
	full := gooseMessages(rows) == rowLimit
	reply.UpdatedAt = time.Unix(rows[len(rows)-1].Created, 0)
	if req.Since != "" {
		reply.Items, reply.More = boundItems(items), full
		reply.Cursor = firstNonEmpty(opencodeHeldCursor(keys, openKey), req.Since)
		return reply, nil
	}
	start := 0
	if len(items) > limit {
		start = messageStart(keys, len(items)-limit)
	}
	if bounded := boundItems(items[start:]); len(bounded) < len(items)-start {
		start = messageStart(keys, len(items)-len(bounded))
	}
	reply.Items, reply.More = items[start:], full || start > 0
	if reply.More && start < len(keys) {
		reply.Older = keys[start]
	}
	reply.Cursor = opencodeHeldCursor(keys, openKey)
	return reply, nil
}

// messageStart moves a cut forward to where a message begins, since a cursor cannot name
// part of one. A message with more items than a page is kept whole.
func messageStart(keys []string, cut int) int {
	at := cut
	for at < len(keys) && at > 0 && keys[at] == keys[at-1] {
		at++
	}
	if at < len(keys) {
		return at
	}
	for at = len(keys) - 1; at > 0 && keys[at-1] == keys[at]; at-- {
	}
	return max(at, 0)
}

// gooseMessages counts the messages rows came from.
func gooseMessages(rows []goosePartRow) int {
	seen := map[int64]bool{}
	for _, row := range rows {
		seen[row.Row] = true
	}
	return len(seen)
}

// gooseItems turns parts into items, with each item's cursor and the cursor of the
// earliest tool still running. prompt is the one rows began under.
func gooseItems(rows []goosePartRow, results []gooseResultRow, prompt transcriptItem) ([]transcriptItem, []string, string) {
	answers := map[string][]gooseResultRow{}
	for _, result := range results {
		answers[result.Call] = append(answers[result.Call], result)
	}
	calling := map[int64]bool{}
	for _, row := range rows {
		calling[row.Row] = calling[row.Row] || row.Type == "toolRequest"
	}
	var items []transcriptItem
	var keys []string
	said := map[int64]int{} // a message's row to the item holding its text
	openKey := ""
	add := func(item transcriptItem, row goosePartRow) {
		if item.Kind != transcriptKindPrompt && item.Kind != transcriptKindPeer && prompt.Kind == transcriptKindPeer {
			item.For = prompt.ID
		}
		items, keys = append(items, item), append(keys, gooseCursor(row))
	}
	for _, row := range rows {
		id := firstNonEmpty(row.Message, "goose-"+strconv.FormatInt(row.Row, 10))
		at := gooseStamp(row.Created)
		text := strings.TrimSpace(row.Text)
		switch {
		case row.Summary == 1:
			if _, noted := said[row.Row]; noted {
				continue
			}
			item := transcriptItem{ID: id, Kind: transcriptKindNote, At: at}
			item.setText("Context compacted")
			said[row.Row] = len(items)
			add(item, row)
		case row.Visible != 1:
		case row.Type == "text" && text != "":
			if index, ok := said[row.Row]; ok {
				items[index].setText(items[index].Text + "\n\n" + text)
				continue
			}
			item := transcriptItem{ID: id, At: at}
			if row.Role == "user" {
				item.Kind = transcriptKindPrompt
				if body, ok := item.takeStamp(text); ok {
					text = body
				}
				// A new prompt means a tool left unanswered never will be.
				prompt, openKey = item, ""
			} else {
				item.Kind, item.Model = transcriptKindReply, row.Model
				if !calling[row.Row] {
					item.Complete = boolPtr(true)
				}
			}
			item.setText(text)
			said[row.Row] = len(items)
			add(item, row)
		case row.Type == "toolRequest":
			var result *gooseResultRow
			if queue := answers[row.Call]; len(queue) > 0 {
				result, answers[row.Call] = &queue[0], queue[1:]
			}
			item := transcriptItem{ID: id + ":" + row.Call, Kind: transcriptKindTool, At: at, Model: row.Model, Tool: gooseTool(row, result)}
			if item.Tool.OK == nil && openKey == "" {
				openKey = gooseCursor(row)
			}
			add(item, row)
		}
	}
	return items, keys, openKey
}

// gooseTool names a step. goose's own tools are bare, an extension's is `server__tool`.
func gooseTool(row goosePartRow, result *gooseResultRow) *transcriptTool {
	name := firstNonEmpty(strings.TrimPrefix(row.Tool, "developer__"), "tool")
	tool := &transcriptTool{Name: name, Class: transcriptClassOther, Summary: name}
	tool.setArg("path", row.Path)
	edited := func(verb string, removed, added int) {
		diff := transcriptDiff{Files: 1, Added: added, Removed: removed}
		tool.Class, tool.Diff, tool.Summary = transcriptClassEdit, &diff, diffSummary(verb, []string{row.Path}, diff)
	}
	switch {
	case name == "shell":
		tool.setShell(row.Command)
	case name == "write":
		edited("Wrote", 0, lineCount(row.Content))
	case name == "edit":
		edited("Edited", lineCount(row.Before), lineCount(row.After))
	case name == "tree" || name == "read_image":
		tool.Class, tool.Summary = transcriptClassRead, "Read "+baseName(row.Path)
	case strings.Contains(name, "__"):
		tool.Class, tool.Summary = transcriptClassMCP, "Called "+strings.Replace(name, "__", ".", 1)
	}
	if row.CallErr != "" {
		tool.OK = boolPtr(false)
		tool.setOutput(row.CallErr)
	}
	if result == nil {
		return tool
	}
	tool.OK = boolPtr(result.Status == "success" && result.Failed == 0 && (result.Exit == nil || *result.Exit == 0))
	if tool.Class != transcriptClassEdit {
		tool.setOutput(result.Output)
		if result.OutputLen > len([]rune(result.Output)) {
			tool.Truncated, tool.OutputBytes = true, result.OutputLen
		}
	}
	return tool
}

func lineCount(text string) int {
	count := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		count++
	}
	return count
}

// gooseAllItems is every item of a goose seat's session, for a search.
func gooseAllItems(entry ledgerEntry, all []ledgerEntry) (keyedItems, error) {
	db, session, err := gooseStore(entry, all)
	if err != nil {
		return keyedItems{}, err
	}
	picked := goosePick(session, "", "ASC", -1)
	rows, err := gooseRows(db, picked)
	if err != nil {
		return keyedItems{}, err
	}
	results, err := gooseResults(db, session, picked)
	if err != nil {
		return keyedItems{}, err
	}
	items, keys, _ := gooseItems(rows, results, transcriptItem{})
	return keyedItems{reader: "goose", items: items, keys: keys}, nil
}

// gooseContext is the session's own token count, which goose keeps as its latest
// request's total. The window is set only where goose recorded a limit.
func gooseContext(db, session string) (*contextView, error) {
	quoted, err := sqlQuote(session)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Tokens  int    `json:"tokens"`
		Window  int    `json:"size"`
		Model   string `json:"model"`
		Updated int64  `json:"updated"`
	}
	query := `SELECT coalesce(total_tokens,0) AS tokens, coalesce(json_extract(model_config_json,'$.context_limit'),0) AS size,
  coalesce(json_extract(model_config_json,'$.model_name'),'') AS model, CAST(strftime('%s', updated_at) AS INTEGER) AS updated
FROM sessions WHERE id = ` + quoted
	if err := sqliteJSON(db, query, &rows); err != nil || len(rows) != 1 || rows[0].Tokens == 0 {
		return nil, err
	}
	row := rows[0]
	return &contextView{Tokens: row.Tokens, Window: row.Window, Source: "goose", Model: row.Model, Updated: time.Unix(row.Updated, 0).UTC()}, nil
}
