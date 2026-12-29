package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// notifyResult is what a notify answered: the id, and what each leg did. Offered counts
// attached clients, not display, and a daemon that predates the legs is unknown.
type notifyResult struct {
	ID      string     `json:"id"`
	Session string     `json:"session"`
	Offered int        `json:"offered"`
	Broker  string     `json:"broker"`
	Push    pushReport `json:"push"`
}

const legUnknown = "unknown"

// notifyKai is the one path the MCP tool uses. A refusal returns as an error, with the
// daemon's reason in front, so the seat reads why it was refused.
func notifyKai(title, body, page string) (notifyResult, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return notifyResult{}, withExit(exitUsage, fmt.Errorf("notify speaks for a session treehouse launched, "+
			"and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return notifyResult{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, notifyFeature) {
		return notifyResult{}, errors.New("the running treehouse daemon predates notify. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "notify", Token: token, Title: title, Body: body, PageID: page})
	if err != nil {
		if reply.Reason != "" {
			return notifyResult{}, withExit(reply.Code, fmt.Errorf("%s: %w", reply.Reason, err))
		}
		return notifyResult{}, err
	}
	result := notifyResult{ID: reply.NotifyID, Session: reply.Session, Offered: reply.Delivered,
		Broker: legUnknown, Push: pushReport{State: legUnknown}}
	if reply.Broker != "" {
		result.Broker = reply.Broker
	}
	if reply.PushLeg != nil {
		result.Push = *reply.PushLeg
	}
	return result, nil
}
