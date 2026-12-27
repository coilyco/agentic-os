package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

// transcriptView is what `treehouse transcript --json` prints: the daemon's reply with
// the same field names the frame carries, so a script reads one shape for every harness.
type transcriptView struct {
	Session   string           `json:"session"`
	Reader    string           `json:"reader"`
	Items     []transcriptItem `json:"items"`
	Cursor    string           `json:"cursor,omitempty"`
	Older     string           `json:"older,omitempty"`
	More      bool             `json:"more,omitempty"`
	UpdatedAt string           `json:"updated_at,omitempty"`
}

func newTranscriptCommand() *cli.Command {
	return &cli.Command{
		Name:          "transcript",
		ShellComplete: completeSessionName,
		Usage:         "read a seat's prompts, replies and tool steps from its harness's own files",
		ArgsUsage:     "<role|identity|seat|session>",
		Description: "The same read the web client's Focus view makes, for a script. It serves claude, codex,\n" +
			"opencode and goose seats and prints the same items for each, oldest first. With neither\n" +
			"--since nor --before it returns the newest page, --before takes the cursor the last reply\n" +
			"named `older`, and --since takes the one it named `cursor`. It never types into the seat.\n" +
			"Reasoning, attachments and subagent lines are not in it, and text and tool output are cut\n" +
			"at 64 KiB, so it is no substitute for scanning the raw store. --stores names that store for\n" +
			"every recorded seat, read from the ledger, and reads no seat.",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Usage: "items per page, 50 by default and 200 at most"},
			&cli.StringFlag{Name: "since", Usage: "return what was written after this cursor"},
			&cli.StringFlag{Name: "before", Usage: "return the page before this cursor"},
			&cli.BoolFlag{Name: "json", Usage: "machine-readable, the daemon's transcript object"},
			&cli.BoolFlag{Name: "stores", Usage: "list every recorded seat's raw store, a file or a sqlite session, and read no seat"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Bool("stores") {
				return writeTranscriptStores(cmd.Root().Writer, transcriptStores(readLedger(ledgerDir())))
			}
			if cmd.Args().Len() != 1 {
				return withExit(exitUsage, errors.New("treehouse transcript needs one target. `treehouse agents` lists them"))
			}
			if cmd.String("since") != "" && cmd.String("before") != "" {
				return withExit(exitUsage, errors.New("--since and --before name opposite directions, so give one"))
			}
			view, err := transcriptViaDaemon(cmd.Args().First(), transcriptRequest{
				Limit: cmd.Int("limit"), Before: cmd.String("before"), Since: cmd.String("since"),
			})
			if err != nil {
				return err
			}
			writer := cmd.Root().Writer
			if cmd.Bool("json") {
				encoded, _ := json.MarshalIndent(view, "", "  ")
				_, err := fmt.Fprintf(writer, "%s\n", encoded)
				return err
			}
			return writeTranscript(writer, view)
		},
	}
}

// transcriptViaDaemon asks the daemon for one page, naming the refusal reason when it
// declines so a script can tell a missing transcript from a locked device.
func transcriptViaDaemon(target string, req transcriptRequest) (transcriptView, error) {
	c, err := dialDaemon(false)
	if err != nil {
		return transcriptView{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, transcriptFeature) {
		return transcriptView{}, errors.New("the running treehouse daemon predates the transcript read. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(frame{Type: "transcript", Target: target, Limit: req.Limit, Before: req.Before, Since: req.Since})
	if err != nil {
		if reply.Reason != "" {
			err = fmt.Errorf("%s (%s)", err, reply.Reason)
		}
		if reply.Code != 0 {
			return transcriptView{}, withExit(reply.Code, err)
		}
		return transcriptView{}, err
	}
	return transcriptView{
		Session: reply.Session, Reader: reply.Reader, Items: reply.Items,
		Cursor: reply.Cursor, Older: reply.Older, More: reply.More, UpdatedAt: reply.UpdatedAt,
	}, nil
}

// writeTranscript prints one line per item with its text indented under it, and the
// cursors last so a person can page by hand.
func writeTranscript(w io.Writer, view transcriptView) error {
	if _, err := fmt.Fprintf(w, "%s  %s  %d items\n", view.Session, view.Reader, len(view.Items)); err != nil {
		return err
	}
	for _, item := range view.Items {
		head := item.Kind
		if item.Tool != nil {
			head = "tool " + item.Tool.Summary
		}
		if _, err := fmt.Fprintf(w, "-- %s  %s\n", head, item.At); err != nil {
			return err
		}
		text := item.Text
		if item.Tool != nil {
			text = item.Tool.Output
		}
		if text != "" {
			if _, err := fmt.Fprintf(w, "%s\n", strings.TrimRight(text, "\n")); err != nil {
				return err
			}
		}
	}
	if view.Older != "" {
		fmt.Fprintf(w, "older: %s\n", view.Older)
	}
	_, err := fmt.Fprintf(w, "cursor: %s\n", view.Cursor)
	return err
}

// writeTranscriptStores prints the stores as one JSON array for a scanner.
func writeTranscriptStores(w io.Writer, stores []transcriptStore) error {
	encoded, err := json.MarshalIndent(stores, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", encoded)
	return err
}
