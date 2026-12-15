package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// sendNote is the one path the MCP tool uses. A refusal returns as an error, with the
// daemon's reason in front, so the seat reads why it was refused.
func sendNote(text string) (noteResult, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return noteResult{}, withExit(exitUsage, fmt.Errorf("a note speaks for a session treehouse launched, "+
			"and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return noteResult{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, notesFeature) {
		return noteResult{}, errors.New("the running treehouse daemon predates notes. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "send_note", Token: token, Text: text})
	if err != nil {
		if reply.Reason != "" {
			return noteResult{}, withExit(reply.Code, fmt.Errorf("%s: %w", reply.Reason, err))
		}
		return noteResult{}, err
	}
	return noteResult{ID: reply.NoteID, Session: reply.Session, Delivered: reply.Delivered, Cap: maxNoteUnits}, nil
}
