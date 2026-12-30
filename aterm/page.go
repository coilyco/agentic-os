package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

func newPageCommand() *cli.Command {
	return &cli.Command{
		Name:  "page",
		Usage: "publish a page to the Treehouse pages host, where only the owning account opens it",
		Description: "The daemon reads the page, one .html file or a directory holding index.html and its assets,\n" +
			"only from this seat's working directory or scratchpad, at most 8 MiB and 64 files, and sends\n" +
			"it with its own Treehouse identity. The seat never holds a token. The daemon needs --treehouse-pages.",
		Commands: []*cli.Command{
			{
				Name:  "publish",
				Usage: "publish a page, or replace one with --page",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "name shown in the page list"},
					&cli.StringFlag{Name: "path", Required: true, Usage: "an .html file, or a directory holding index.html"},
					&cli.StringFlag{Name: "page", Usage: "the id of a page to replace, kept across republishes"},
					&cli.BoolFlag{Name: "public", Usage: "also ask the owner for a public link. The page stays private until the owner approves"},
					&cli.StringFlag{Name: "expires", Usage: "with --public, how long the link lives: 7d (the default), another number of days, or never"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					ask, err := publicAskFlags(cmd.Bool("public"), cmd.String("expires"))
					if err != nil {
						return err
					}
					reply, err := publishPage(cmd.String("title"), cmd.String("path"), "", cmd.String("page"), ask, pageNeeds{})
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, publishedLine(*reply.Page, reply.Text))
					return err
				},
			},
			{
				Name:  "list",
				Usage: "list the account's pages",
				Action: func(_ context.Context, cmd *cli.Command) error {
					reply, err := pageCall(frame{Type: "page_list"})
					if err != nil {
						return err
					}
					for _, p := range reply.Pages {
						if _, err := fmt.Fprintln(cmd.Root().Writer, pageListLine(p)); err != nil {
							return err
						}
					}
					return nil
				},
			},
			{
				Name:  "host",
				Usage: "host a page on this durable host with an answer store, or replace one with --page",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "name shown above the page"},
					&cli.StringFlag{Name: "source", Required: true, Usage: "one .html file, at most 2 MiB"},
					&cli.StringFlag{Name: "page", Usage: "the id of a hosted page to replace, keeping its store"},
					&cli.BoolFlag{Name: "waiting", Usage: "mark it as waiting on the owner"},
					&cli.BoolFlag{Name: "standing", Usage: "never close it to make room once this seat has ended"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					reply, err := hostPage(cmd.String("title"), cmd.String("source"), "", cmd.String("page"), cmd.Bool("waiting"), cmd.Bool("standing"))
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, hostedLine(reply))
					return err
				},
			},
			{
				Name:  "ask",
				Usage: "host a question page the daemon renders from ask_choice's schema, or replace one with --page",
				Description: "The file is JSON, or - for stdin: {\"questions\": [ask_choice questions], \"sections\": [{\"heading\", \"markdown\", \"before\"}]}.\n" +
					"Answers land in the page store as q1 to qN, then submitted.",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "name shown above the page"},
					&cli.StringFlag{Name: "form", Required: true, Usage: "the questions as a JSON file, or - for stdin"},
					&cli.StringFlag{Name: "page", Usage: "the id of a question page to replace, which clears its answers"},
					&cli.BoolFlag{Name: "standing", Usage: "never close it to make room once this seat has ended"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					var body askPageBody
					if err := readPageJSON(cmd, cmd.String("form"), &body); err != nil {
						return err
					}
					reply, err := askPage(cmd.String("title"), body, cmd.String("page"), cmd.Bool("standing"))
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, askedLine(reply, len(body.Questions)))
					return err
				},
			},
			{
				Name:  "typed",
				Usage: "publish a checklist, decision list or form the daemon renders from data, or replace one with --page",
				Description: "The file is the spec as JSON, or - for stdin: {\"sections\", \"groups\"} for a checklist, {\"sections\", \"items\", \"deadline\"} for decisions,\n" +
					"{\"sections\", \"fields\"} for a form.\n" +
					"`treectl page answers` reads what the owner gave.",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "name shown above the page"},
					&cli.StringFlag{Name: "kind", Required: true, Usage: "checklist, decisions or form"},
					&cli.StringFlag{Name: "file", Required: true, Usage: "the spec as a JSON file, or - for stdin"},
					&cli.StringFlag{Name: "page", Usage: "the id of a typed page to replace, which clears its answers"},
					&cli.BoolFlag{Name: "standing", Usage: "never close it to make room once this seat has ended"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					var spec typedSpec
					if err := readPageJSON(cmd, cmd.String("file"), &spec); err != nil {
						return err
					}
					reply, err := typedPageCall(cmd.String("title"), cmd.String("kind"), spec, cmd.String("page"), cmd.Bool("standing"))
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, hostedLine(reply))
					return err
				},
			},
			{
				Name:      "answers",
				Usage:     "print a typed page's state, answers and receipt as JSON",
				ArgsUsage: "<page id>[@host]",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treectl page answers needs one page id"))
					}
					page := cmd.Args().First()
					reply, err := pageStoreCall(frame{Type: "page_store_read", PageID: page})
					if err != nil {
						return err
					}
					read, err := typedReadFrom(page, reply)
					if err != nil {
						return err
					}
					encoder := json.NewEncoder(cmd.Root().Writer)
					encoder.SetIndent("", "  ")
					return encoder.Encode(read)
				},
			},
			{
				Name:      "store",
				Usage:     "print a hosted page's answer store as JSON, for its role and prod-director",
				ArgsUsage: "<page id>[@host]",
				Flags:     []cli.Flag{&cli.Int64Flag{Name: "since", Usage: "only entries changed after this rev"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treectl page store needs one page id"))
					}
					request := frame{Type: "page_store_read", PageID: cmd.Args().First()}
					if cmd.IsSet("since") {
						since := cmd.Int64("since")
						request.SinceRev = &since
					}
					reply, err := pageStoreCall(request)
					if err != nil {
						return err
					}
					entries := reply.Entries
					if entries == nil {
						entries = []storeEntry{}
					}
					encoder := json.NewEncoder(cmd.Root().Writer)
					encoder.SetIndent("", "  ")
					return encoder.Encode(map[string]any{"rev": reply.Rev, "full": reply.Full, "entries": entries})
				},
			},
			{
				Name:      "set",
				Usage:     "set one key in a hosted page's store, or delete it with null",
				ArgsUsage: "<page id> <key> <json value>",
				Flags:     []cli.Flag{&cli.Int64Flag{Name: "if-rev", Usage: "write only if the key is still at this rev"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 3 {
						return withExit(exitUsage, errors.New("treectl page set needs a page id, a key and a JSON value"))
					}
					value := json.RawMessage(cmd.Args().Get(2))
					if !json.Valid(value) {
						return withExit(exitUsage, errors.New("the value is not JSON. Quote a string, as '\"yes\"'"))
					}
					request := frame{Type: "page_store_write", PageID: cmd.Args().Get(0), Key: cmd.Args().Get(1), Value: value}
					if cmd.IsSet("if-rev") {
						rev := cmd.Int64("if-rev")
						request.IfRev = &rev
					}
					reply, err := pageStoreCall(request)
					if err != nil {
						return err
					}
					_, err = fmt.Fprintf(cmd.Root().Writer, "stored, rev %d\n", reply.Rev)
					return err
				},
			},
			pageKeepVerb("pin", "keep a published page past the host's retention", "page_pin"),
			pageKeepVerb("unpin", "let a pinned page expire again, a fresh retention window from now", "page_unpin"),
			{
				Name:      "unshare",
				Usage:     "end a published page's public links and withdraw its pending requests",
				ArgsUsage: "<page id>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, fmt.Errorf("treectl page unshare needs one page id"))
					}
					reply, err := pageCall(frame{Type: "page_unshare", PageID: cmd.Args().First()})
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, reply.Text)
					return err
				},
			},
			{
				Name:      "remove",
				Usage:     "remove a published page, or one this host or a linked one hosts",
				ArgsUsage: "<page id>[@host]",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, fmt.Errorf("treectl page remove needs one page id"))
					}
					if _, err := pageCall(frame{Type: "page_remove", PageID: cmd.Args().First()}); err != nil {
						return err
					}
					_, err := fmt.Fprintln(cmd.Root().Writer, "removed")
					return err
				},
			},
		},
	}
}

// pageKeepVerb is `treehouse page pin` or `unpin`, one request for one published page.
func pageKeepVerb(name, usage, request string) *cli.Command {
	return &cli.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "<page id>",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return withExit(exitUsage, fmt.Errorf("treectl page %s needs one page id", name))
			}
			reply, err := pageCall(frame{Type: request, PageID: cmd.Args().First()})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, pageListLine(*reply.Page))
			return err
		},
	}
}

// readPageJSON reads what a page verb takes from a file, or stdin for -.
func readPageJSON(cmd *cli.Command, path string, into any) error {
	var raw []byte
	var err error
	if path == "-" {
		raw, err = io.ReadAll(cmd.Root().Reader)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return withExit(exitUsage, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return withExit(exitUsage, fmt.Errorf("%s does not parse: %w", path, err))
	}
	return nil
}

// pageNeeds is whether a new page asks something of Kai, and by when (RFC 3339).
type pageNeeds struct {
	NeedsYou bool
	Deadline string
}

// publishPage is the one path the CLI and the MCP tool share. A page on disk travels as
// an absolute path the daemon reads. Only the MCP tool sends html inline.
func publishPage(title, path, html, page string, public *publicAsk, needs pageNeeds) (frame, error) {
	if err := public.validate(); err != nil {
		return frame{}, err
	}
	message := frame{Type: "page_publish", Title: title, HTML: html, PageID: page, PublicAsk: public, NeedsYou: needs.NeedsYou}
	if needs.Deadline != "" {
		at, err := time.Parse(time.RFC3339, needs.Deadline)
		if err != nil {
			return frame{}, withExit(exitUsage, errors.New("deadline is an RFC 3339 time such as 2026-12-31T17:00:00Z"))
		}
		message.Deadline = &at
	}
	if path != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return frame{}, withExit(exitUsage, err)
		}
		path = abs
	}
	message.Path = path
	return pageCall(message)
}

// hostPage is the path the CLI and host_page share. The daemon reads a named file.
// Only the MCP tool sends html inline.
func hostPage(title, source, html, page string, waiting, standing bool) (frame, error) {
	if source != "" {
		abs, err := filepath.Abs(source)
		if err != nil {
			return frame{}, withExit(exitUsage, err)
		}
		source = abs
	}
	return pageStoreCall(frame{Type: "page_host", Title: title, Path: source, HTML: html, PageID: page, Waiting: &waiting, Standing: standing})
}

// askPage is the path the CLI and ask_page share. The daemon validates and renders the
// form, and the page is marked waiting so the owner is pinged.
func askPage(title string, body askPageBody, page string, standing bool) (frame, error) {
	form := body.form()
	if err := form.validate(); err != nil {
		return frame{}, withExit(exitUsage, err)
	}
	raw, err := json.Marshal(form)
	if err != nil {
		return frame{}, withExit(exitUsage, err)
	}
	waiting := true
	return pageStoreCall(frame{Type: "page_ask", Title: title, Form: raw, PageID: page, Waiting: &waiting, Standing: standing})
}

// typedPageCall is typed_page's path. The spec is checked here first, so a bad one is
// refused from the seat's own call.
func typedPageCall(title, kind string, spec typedSpec, page string, standing bool) (frame, error) {
	if err := (typedPage{Kind: kind, Spec: spec}).validate(); err != nil {
		return frame{}, withExit(exitUsage, err)
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return frame{}, withExit(exitUsage, err)
	}
	waiting := true
	return pageStoreCall(frame{Type: "page_typed", Title: title, PageKind: kind, Form: raw, PageID: page, Waiting: &waiting, Standing: standing})
}

// pageStoreCall sends one hosted-page request, to a daemon that advertises page-store.
func pageStoreCall(request frame) (frame, error) {
	features := []string{pageStoreFeature}
	if request.Type == "page_typed" {
		features = []string{typedPageFeature}
	}
	// A read may belong to a linked host, so a daemon that keeps no page takes it too.
	if request.Type == "page_store_read" {
		features = append(features, pageReadFeature)
	}
	return seatCall(request, withReason(reasonNotDurable, errors.New("the running treehouse daemon hosts no pages: "+
		"only a durable host does (treectl host kind durable), and publish_page sends a page to the shared pages host instead")), features...)
}

// pageCall sends one page request as the seat the token names.
func publishedLine(page pageItem, note string) string {
	line := fmt.Sprintf("published %s, %d files, %d bytes", page.Page, page.Files, page.Bytes)
	if page.URL != "" {
		line += "\n" + page.URL
	}
	if note != "" {
		line += "\n" + note
	}
	return line
}

// hostedLine is what host reports on the CLI and MCP: the id, then its address.
func hostedLine(reply frame) string {
	line := fmt.Sprintf("hosted %s, shown to %d clients%s", reply.PageID, reply.Delivered, displacedNote(reply.Text))
	if reply.URL != "" {
		line += "\n" + reply.URL
	}
	return line
}

func pageCall(request frame) (frame, error) {
	features := []string{pagesFeature}
	// A hosted page, here or on a linked host, is removed with no pages host.
	if request.Type == "page_remove" {
		features = append(features, pageStoreFeature, pageReadFeature)
	}
	return seatCall(request, withReason(reasonNoPages, fmt.Errorf("the running treehouse daemon publishes no pages. "+
		"It needs --treehouse-pages, and a daemon older than pages restarts on the upgraded binary after five idle minutes")), features...)
}

// seatCall sends one request as the token's seat, to a daemon with one of features.
func seatCall(request frame, missing error, features ...string) (frame, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return frame{}, withExit(exitUsage, fmt.Errorf("treectl page speaks for a session treehouse launched, "+
			"and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.ContainsFunc(features, func(f string) bool { return slices.Contains(c.features, f) }) {
		return frame{}, missing
	}
	request.Token = token
	reply, err := c.request(request)
	if err != nil {
		if reply.Code != 0 {
			return frame{}, withExit(reply.Code, withReason(reply.Reason, err))
		}
		return frame{}, withReason(reply.Reason, err)
	}
	return reply, nil
}
