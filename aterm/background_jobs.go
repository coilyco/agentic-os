package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

// backgroundJob is work a claude seat launched and has no ending for. The description
// is the one the call gave, never its command, which may carry a credential.
type backgroundJob struct {
	ID          string
	Tool        string
	Description string
	expires     time.Time
}

type claudeLaunched struct {
	BackgroundTaskID string `json:"backgroundTaskId"`
	TaskID           string `json:"taskId"`
	AgentID          string `json:"agentId"`
	Status           string `json:"status"`
	Persistent       bool   `json:"persistent"`
	TimeoutMs        int    `json:"timeoutMs"`
}

type claudeCallInput struct {
	Description string `json:"description"`
	TaskID      string `json:"task_id"`
	ShellID     string `json:"shell_id"`
}

var taskIDTag = regexp.MustCompile(`<task-id>([^<\s]+)</task-id>`)

const taskNotificationOpen = "<task-notification>"

// claudeOpenJobs reads jobs launched from from that nothing ended by until. From
// shutdown on only a completion ends one, as a host going down records them killed.
func claudeOpenJobs(path string, from, until, shutdown time.Time) ([]backgroundJob, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	calls := map[string]backgroundJob{}
	var launched []backgroundJob
	ended := map[string]bool{}
	reader := bufio.NewReader(file)
	for {
		raw, err := reader.ReadBytes('\n')
		if bytes.Contains(raw, []byte("tool_use")) || bytes.Contains(raw, []byte(taskNotificationOpen)) {
			var line claudeLine
			var queued struct {
				Content json.RawMessage `json:"content"`
			}
			if json.Unmarshal(raw, &line) == nil && json.Unmarshal(raw, &queued) == nil {
				if at, parsed := time.Parse(time.RFC3339, line.Timestamp); parsed == nil && !at.Before(from) && !at.After(until) {
					dying := !shutdown.IsZero() && !at.Before(shutdown)
					for _, text := range []json.RawMessage{queued.Content, line.Message.Content, line.Attachment.Prompt} {
						noteEnded(ended, text, dying)
					}
					launched = append(launched, jobsOn(line, at, calls, ended)...)
				}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	var open []backgroundJob
	for _, job := range launched {
		if !ended[job.ID] && (job.expires.IsZero() || job.expires.After(until)) {
			open = append(open, job)
		}
	}
	return open, nil
}

// noteEnded marks the tasks a notification reports a status for. A monitor's event
// carries none, so it ends nothing.
func noteEnded(ended map[string]bool, content json.RawMessage, dying bool) {
	var text string
	if json.Unmarshal(content, &text) != nil || !strings.HasPrefix(strings.TrimSpace(text), taskNotificationOpen) {
		return
	}
	for _, block := range strings.Split(text, "</task-notification>") {
		if !strings.Contains(block, "<status>") || (dying && !strings.Contains(block, "<status>completed</status>")) {
			continue
		}
		for _, match := range taskIDTag.FindAllStringSubmatch(block, -1) {
			ended[match[1]] = true
		}
	}
}

// jobsOn reads one line: a call is remembered by its id, and its result names the job.
func jobsOn(line claudeLine, at time.Time, calls map[string]backgroundJob, ended map[string]bool) []backgroundJob {
	var found []backgroundJob
	for _, block := range blocksOf(line.Message.Content) {
		switch block.Type {
		case "tool_use":
			var input claudeCallInput
			_ = json.Unmarshal(block.Input, &input)
			calls[block.ID] = backgroundJob{Tool: block.Name, Description: firstLine(input.Description)}
			if block.Name == "TaskStop" {
				ended[firstNonEmpty(input.TaskID, input.ShellID)] = true
			}
		case "tool_result":
			var result claudeLaunched
			if json.Unmarshal(line.ToolUseResult, &result) != nil {
				continue
			}
			job := calls[block.ToolUseID]
			switch {
			case result.BackgroundTaskID != "":
				job.ID = result.BackgroundTaskID
			case job.Tool == "Monitor" && result.TaskID != "":
				job.ID = result.TaskID
				if !result.Persistent && result.TimeoutMs > 0 {
					job.expires = at.Add(time.Duration(result.TimeoutMs) * time.Millisecond)
				}
			case result.Status == "async_launched" && result.AgentID != "":
				job.ID = result.AgentID
			default:
				continue
			}
			if job.Description == "" {
				job.Description = "no description given"
			}
			found = append(found, job)
		}
	}
	return found
}
