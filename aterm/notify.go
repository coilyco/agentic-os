package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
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

// notifyArgs is what a seat says in a notify. Deadline is RFC 3339, with NeedsYou.
type notifyArgs struct {
	Title, Body, Page, Link, Deadline string
	NeedsYou, Asked, Quiet            bool
}

// notifyRequest is the frame a notify sends. It states needs_you and asked itself, so a
// daemon can tell a seat that chose neither from an older one that could not.
func notifyRequest(args notifyArgs) (frame, error) {
	message := frame{Type: "notify", Title: args.Title, Body: args.Body, PageID: args.Page, Link: args.Link, NeedsYou: args.NeedsYou, Asked: args.Asked, Quiet: args.Quiet, Stated: true}
	if args.Deadline != "" {
		at, err := time.Parse(time.RFC3339, args.Deadline)
		if err != nil {
			return frame{}, withExit(exitUsage, errors.New("deadline is an RFC 3339 time such as 2026-12-31T17:00:00Z"))
		}
		message.Deadline = &at
	}
	return message, nil
}

// notifyKai is the one path the MCP tool uses. A refusal returns as an error, with the
// daemon's reason in front, so the seat reads why it was refused.
func notifyKai(args notifyArgs) (notifyResult, error) {
	message, err := notifyRequest(args)
	if err != nil {
		return notifyResult{}, err
	}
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
	message.Token = token
	reply, err := c.request(message)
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
