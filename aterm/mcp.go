package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"
)

func newMCPCommand() *cli.Command {
	return &cli.Command{
		Name:  "mcp",
		Usage: "serve list_agents, send_message, read_messages, session_status, clear_session, set_effort, close_session, stash_draft, stage_command, ask_secret, ask_choice, send_user_question and withdraw_question over MCP stdio",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return serveMCP(ctx, os.Stdin, cmd.Root().Writer)
		},
	}
}

// mcpBackend is what each tool calls, so a test can stand in for the daemon.
// liveBackend is the real one.
type mcpBackend struct {
	listAgents func() ([]sessionView, error)
	// remoteAgents is the linked hosts' sessions, nil when the backend has no mesh.
	remoteAgents func() []meshSeat
	send         func(target, body string, opts sendOptions) (peerMessage, error)
	status       func(target string, lines int) (sessionStatus, error)
	clear        func(target string, force bool) (string, string, error)
	effort       func(target, level string) (string, string, error)
	stashDraft   func(target string) (string, string, error)
	close        func(target string, force bool) (string, int, string, error)
	closeSelf    func(force bool) (string, string, error)
	stage        func(command, note string) (stageResult, error)
	askSecret    func(ctx context.Context, path, note string) (secretOutcome, error)
	// artifactAdd registers a page, and artifact changes or removes one by request.
	artifactAdd func(address, title, source string, waiting, standing, focus bool) (frame, error)
	artifact    func(frame) (frame, error)
	showMedia   func(path, title string, focus bool) (frame, error)
	// showChart draws a chart under the seat's step, and answers its data as a text table.
	showChart  func(chartSpec) (frame, error)
	focusMedia func(id string) (frame, error)
	// publishPage and page reach the Treehouse pages host through the daemon.
	publishPage func(title, path, html, page string, public *publicAsk, needs pageNeeds) (frame, error)
	page        func(frame) (frame, error)
	// hostPage and pageStore reach a durable daemon's own pages and answer stores.
	hostPage  func(title, source, html, page string, waiting, standing bool) (frame, error)
	askPage   func(title string, body askPageBody, page string, standing bool) (frame, error)
	typedPage func(title, kind string, spec typedSpec, page string, standing bool) (frame, error)
	pageStore func(frame) (frame, error)
	// widget saves, fills, lists and removes this host's widgets as the seat.
	widget func(frame) (frame, error)
	ask    func(context.Context, []choiceAsk) (choiceAnswer, error)
	// withdraw takes back the seat's waiting questions, the named one or all.
	withdraw func(id string) (string, error)
	inbox    func(all bool) ([]inboxMessage, error)
	notify   func(args notifyArgs) (notifyResult, error)
	// seatPins reads Kai's seat pins, or pins or unpins one seat, for a coordinator seat.
	seatPins func(frame) (frame, error)
	// note leaves Kai a sticky note, kept until a person dismisses it.
	note func(text string) (noteResult, error)
}

var liveBackend = mcpBackend{
	listAgents: listAgents,
	remoteAgents: func() []meshSeat {
		_, features, err := listLive()
		if err != nil {
			return nil
		}
		return remoteOf(features)
	},
	send:        sendMessage,
	status:      sessionStatusOf,
	clear:       clearTarget,
	effort:      effortTarget,
	stashDraft:  stashDraftTarget,
	close:       closeSession,
	closeSelf:   closeSelf,
	stage:       stageCommand,
	askSecret:   askSecret,
	artifactAdd: addArtifact,
	artifact:    artifactCall,
	showMedia:   showMedia,
	showChart:   chartRequest,
	focusMedia:  focusMedia,
	publishPage: publishPage,
	page:        pageCall,
	hostPage:    hostPage,
	askPage:     askPage,
	typedPage:   typedPageCall,
	pageStore:   pageStoreCall,
	widget:      widgetRequest,
	ask:         askChoice,
	withdraw:    withdrawAsk,
	inbox:       readInbox,
	notify:      notifyKai,
	seatPins:    seatPinsCall,
	note:        sendNote,
}

type seatPinInput struct {
	Session string `json:"session" jsonschema:"the seat's session name from list_agents, such as prod-director-eager-griffin"`
}

type withdrawQuestionInput struct {
	AskID string `json:"ask_id,omitempty" jsonschema:"the ask_id a waiting question returned, or omit it for every question of yours"`
}

type listAgentsInput struct{}

type sendMessageInput struct {
	To      string `json:"to" jsonschema:"role slug, identity, harness, or session name, with @host for another host"`
	Message string `json:"message"`
	Launch  bool   `json:"launch,omitempty" jsonschema:"open the role when no session answers, and deliver into it"`
	Wait    int    `json:"wait_seconds,omitempty" jsonschema:"hold the answer up to this long, at most 120, for delivered or failed, instead of 3 seconds"`
	Idle    bool   `json:"notify_when_idle,omitempty" jsonschema:"type one line into your session when the recipient next goes idle after the message lands"`
	New     bool   `json:"new,omitempty" jsonschema:"open a new instance of the role even when one is live, deliver into it, and return its session name. to must be a role slug"`
	Seat    string `json:"seat,omitempty" jsonschema:"the harness launch or new opens, such as claude or goose, the role's own when absent"`
	Effort  string `json:"effort,omitempty" jsonschema:"with launch or new, the effort level the seat opens at for its session only: low, medium, high, xhigh or max. claude only, and the role's own when absent"`
	Urgent  bool   `json:"urgent,omitempty" jsonschema:"alert the operator if the recipient is waiting at a permission or question card, instead of only queueing"`
	// A string, since a seat writes 16:31Z or 15m, not only a full time.
	Deadline string `json:"deadline,omitempty" jsonschema:"when the message stops being useful: 15m, 16:31Z, or a full time. It alerts as urgent does"`
	Ack      string `json:"ack,omitempty" jsonschema:"tell you when the recipient has not written back within this long, such as 5m. Any message from it to you answers"`
	Dispatch bool   `json:"dispatch,omitempty" jsonschema:"a dispatch of work, which is ack 5m when ack is absent"`
}

type readMessagesInput struct {
	All bool `json:"all,omitempty" jsonschema:"also return messages you already read, not only the unread"`
}

type sessionStatusInput struct {
	To    string `json:"to" jsonschema:"session name from list_agents, or role, identity, or harness, with @host for another host"`
	Lines int    `json:"lines,omitempty" jsonschema:"screen rows to return, default 30, at most 200"`
}

type clearSessionInput struct {
	To    string `json:"to" jsonschema:"session name from list_agents, or role, identity, or harness"`
	Force bool   `json:"force,omitempty" jsonschema:"clear even a busy session, or one holding undelivered messages. The operator's draft and their typing still hold it"`
}

type setEffortInput struct {
	To    string `json:"to" jsonschema:"self for your own seat, or a session name from list_agents, or a role or identity. Only the director role may name another seat"`
	Level string `json:"level" jsonschema:"low, medium, high, xhigh or max"`
}

type stashDraftInput struct {
	To string `json:"to" jsonschema:"session name from list_agents, or role, identity, or harness. name@host for the director"`
}

type closeSessionInput struct {
	To    string `json:"to,omitempty" jsonschema:"session name from list_agents, or role, identity, or harness. Omit it with self"`
	Self  bool   `json:"self,omitempty" jsonschema:"end your own session, found from your session token and never from a name"`
	Force bool   `json:"force,omitempty" jsonschema:"close even while it holds unpushed work. The operator's draft, their typing and undelivered messages still hold it"`
}

type addArtifactInput struct {
	URL      string `json:"url" jsonschema:"exactly https://claude.ai/artifact/<id>"`
	Title    string `json:"title" jsonschema:"the name shown above the page, one line"`
	Source   string `json:"source" jsonschema:"the artifact's HTML source file, under your working directory or scratchpad, at most 2 MiB"`
	Waiting  bool   `json:"waiting,omitempty" jsonschema:"mark it as waiting on the owner"`
	Standing bool   `json:"standing,omitempty" jsonschema:"keep it after your session ends and across a daemon restart"`
	Focus    bool   `json:"focus,omitempty" jsonschema:"bring it forward in the client, as when you are asking about it"`
}

type sendNoteInput struct {
	Text string `json:"text" jsonschema:"what Kai needs to read, at most 1024 characters, plain text with line breaks"`
}

type notifyKaiInput struct {
	Title    string `json:"title" jsonschema:"what happened, one line, at most 60 characters"`
	Body     string `json:"body" jsonschema:"what Kai needs to decide or know, at most 140 characters"`
	Page     string `json:"page,omitempty" jsonschema:"a published page id, when the tap should open that page instead of your seat"`
	NeedsYou bool   `json:"needs_you,omitempty" jsonschema:"true when this asks something of Kai (a question, a page waiting on her, a gate), which lists it under Needs you and pushes it. False is FYI"`
	Asked    bool   `json:"asked,omitempty" jsonschema:"true for a result Kai requested (an answer to her question, a number she asked for), which pushes it. Set it when she asked for this ping and needs_you does not fit"`
	// A string, since a seat writes the time out and the client parses it.
	Deadline string `json:"deadline,omitempty" jsonschema:"RFC 3339 time the ask must be answered by, such as 2026-12-31T17:00:00Z. Only with needs_you"`
	Link     string `json:"link,omitempty" jsonschema:"an https URL of the record the ping is about, which her Open link follows"`
	Quiet    bool   `json:"quiet,omitempty" jsonschema:"optional, since a ping with neither needs_you nor asked is already quiet. Not with needs_you or asked"`
}

type showMediaInput struct {
	Path  string `json:"path" jsonschema:"an image, a video or any file under your working directory or scratchpad, at most 64 MiB"`
	Title string `json:"title,omitempty" jsonschema:"a name to show with it, the file's own name when unset"`
	Focus bool   `json:"focus,omitempty" jsonschema:"bring it forward in the client, as when you are asking about it"`
}

type focusMediaInput struct {
	ID string `json:"media_id" jsonschema:"the id show_media returned for an item you showed"`
}

type publishPageInput struct {
	Title    string     `json:"title" jsonschema:"the name shown in the page list, one line"`
	HTML     string     `json:"html,omitempty" jsonschema:"the whole page as one self-contained HTML document, at most 2 MiB, needing no file. Give html or path, not both"`
	Path     string     `json:"path,omitempty" jsonschema:"instead of html: an .html file, or a directory holding index.html and its assets, under your working directory or scratchpad, at most 8 MiB and 64 files"`
	Page     string     `json:"page,omitempty" jsonschema:"the id of a page you published before, to replace it and keep its id"`
	Public   *publicAsk `json:"public,omitempty" jsonschema:"also ask the owner for a public link, {expires: 7d, another number of days, or never}. The page stays private and the publish succeeds, and the link exists only if the owner approves on a card"`
	NeedsYou bool       `json:"needs_you,omitempty" jsonschema:"true when the page asks something of Kai, which pushes it to her phone and lists it under Needs you. A new page is otherwise kept quietly on her Notifications page"`
	Deadline string     `json:"deadline,omitempty" jsonschema:"RFC 3339 time the ask must be answered by. Only with needs_you"`
}

type hostPageInput struct {
	Title    string `json:"title" jsonschema:"the name shown above the page, one line"`
	Source   string `json:"source,omitempty" jsonschema:"absolute path to one .html file under your working directory or scratchpad, at most 2 MiB. Give source or html, not both"`
	HTML     string `json:"html,omitempty" jsonschema:"instead of source: the whole page as one self-contained HTML document, at most 2 MiB, needing no file"`
	Page     string `json:"page,omitempty" jsonschema:"the id of a page you hosted before, to replace it and keep its id and its store"`
	Waiting  bool   `json:"waiting,omitempty" jsonschema:"mark it as waiting on the owner, which also pings them"`
	Standing bool   `json:"standing,omitempty" jsonschema:"keep it and its store after this seat ends, and across a daemon restart"`
}

type askPageInput struct {
	Title string `json:"title" jsonschema:"the name shown above the page, one line"`
	askPageBody
	Page     string `json:"page,omitempty" jsonschema:"the id of a question page you asked before, to replace it. Its answers are cleared"`
	Standing bool   `json:"standing,omitempty" jsonschema:"keep it and its answers after this seat ends, and across a daemon restart"`
}

type typedPageInput struct {
	Title    string    `json:"title" jsonschema:"the name shown above the page, one line"`
	Kind     string    `json:"kind" jsonschema:"checklist, decisions or form"`
	Spec     typedSpec `json:"spec"`
	Page     string    `json:"page,omitempty" jsonschema:"the id of a typed page you published before, to replace it. Its answers are cleared"`
	Standing bool      `json:"standing,omitempty" jsonschema:"keep it and its answers after this seat ends, and across a daemon restart"`
}

type readTypedPageInput struct {
	Page string `json:"page" jsonschema:"the typed page id, pg_ and 20 characters, or page@host"`
}

type readPageStoreInput struct {
	Page     string `json:"page" jsonschema:"the hosted page id, pg_ and 20 characters"`
	SinceRev *int64 `json:"since_rev,omitempty" jsonschema:"return only entries changed after this store rev, deletions included as null"`
}

type writePageStoreInput struct {
	Page  string `json:"page" jsonschema:"the hosted page id, pg_ and 20 characters"`
	Key   string `json:"key" jsonschema:"1 to 128 of A-Z a-z 0-9 . _ : -"`
	Value any    `json:"value" jsonschema:"any JSON value up to 64 KiB, and null deletes the key"`
	IfRev *int64 `json:"if_rev,omitempty" jsonschema:"write only if the key is still at this rev, 0 for a key that must not exist"`
}

type pageRefInput struct {
	Page string `json:"page" jsonschema:"the page id, pg_ and 20 characters"`
}

type artifactRefInput struct {
	Artifact string `json:"artifact" jsonschema:"the artifact's address or its id, or a hosted page id"`
}

type artifactWaitingInput struct {
	artifactRefInput
	Waiting bool `json:"waiting" jsonschema:"true while the page waits on the owner, false once it does not"`
}

type askSecretInput struct {
	SSMPath string `json:"ssm_path" jsonschema:"where the secret is stored, under the prefix the daemon allows"`
	Note    string `json:"note,omitempty" jsonschema:"one line shown on the form saying what the secret is for"`
}

type stageCommandInput struct {
	Command string `json:"command" jsonschema:"one shell command line, with no newline, carriage return or other control character"`
	Note    string `json:"note,omitempty" jsonschema:"one line shown beside the terminal for Kai, never typed into the shell"`
}

// textResult is a tool's answer as one text block. failed sets isError, which
// is how a refusal reaches the agent as something to read and act on.
func textResult(text string, failed bool) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: failed}, nil, nil
}

func jsonResult(value any) (*mcp.CallToolResult, any, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return textResult(string(encoded), false)
}

// askHandler runs ask_choice and send_user_question, which differ only in who they ask.
// askFromArguments owns the one-or-many rules and takes the raw arguments as JSON.
func askHandler(ask func(context.Context, []choiceAsk) (choiceAnswer, error)) func(context.Context, *mcp.CallToolRequest, askChoiceInput) (*mcp.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, input askChoiceInput) (*mcp.CallToolResult, any, error) {
		arguments, err := json.Marshal(input)
		if err != nil {
			return nil, nil, err
		}
		return textResult(askFromArguments(arguments, func(asks []choiceAsk) (choiceAnswer, error) {
			return ask(ctx, asks)
		}))
	}
}

// newMCPServer builds the tool server with no transport, for COI-2534 to connect.
// A handler error is an isError result, only a *jsonrpc.Error a protocol error.
func newMCPServer(backend mcpBackend) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "treehouse", Version: version}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "ask_choice",
		Description: "Ask the operator a multiple-choice question on their Treehouse client and wait for the pick. " +
			"The card shows on your own seat, which is where they answer it. Prefer it to your harness's own " +
			"question dialog. A worker seat that wants the director's card to point them to it uses " +
			"send_user_question instead. The daemon stamps your seat on it. Give one question, or `questions` " +
			"for up to four, shown one card at a time. Each takes 2 to 4 options with a description each. Set " +
			"recommended on the option you would pick: it is shown first. They can type their own answer " +
			"unless allow_other is false. Returns the picked labels and any typed text. A question never " +
			"expires: after 15 minutes the call returns state waiting with an ask_id, the card stays up, and " +
			"the answer is typed into your session later as `[from treehouse answer-<ask_id>]`, so do not ask " +
			"again, including when the call is cut off. A dismissed ask returns an error.",
	}, askHandler(backend.ask))

	mcp.AddTool(server, &mcp.Tool{
		Name: "send_user_question",
		Description: "Ask the operator a multiple-choice question from a worker seat and wait for the pick. " +
			"The card shows on your own seat, which is where they answer it, and the director seat's card " +
			"gets a button that takes them there. Use it instead of messaging the director, who does not " +
			"ask your question again. The daemon stamps your seat on it, and the director gets a line with " +
			"the answer. With no director up it is an ask_choice. Shaped like ask_choice and waits like it, " +
			"plus `shown_on`, the director seat that showed the button, absent when none did.",
	}, askHandler(func(ctx context.Context, asks []choiceAsk) (choiceAnswer, error) {
		for index := range asks {
			asks[index].Relay = true
		}
		return backend.ask(ctx, asks)
	}))

	mcp.AddTool(server, &mcp.Tool{
		Name: "withdraw_question",
		Description: "Take back a question of yours that is still waiting, once you no longer need the answer. " +
			"Without ask_id, every one of your pending questions. Its card closes.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input withdrawQuestionInput) (*mcp.CallToolResult, any, error) {
		done, err := backend.withdraw(input.AskID)
		if err != nil {
			return textResult(err.Error(), true)
		}
		return textResult(done, false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "notify_kai",
		Description: "Ping Kai on her Treehouse client: a chime and a desktop notification, and a push on her phone " +
			"when the app is closed. Only a coordinator seat may call it, and any other is refused. Use it " +
			"for a real decision or a result that needs her, or the answer to a question of hers that fits a " +
			"title and body (a URL, a path, a short fact), never for routine status, progress, or a step " +
			"that finished. A ping pushes to her phone and watch only when you set `needs_you` (something only she can do) " +
			"or `asked` (a result she requested), and every other ping is kept quietly on her Notifications page. One per ten seconds per seat. Tapping it opens your seat, or the page `page` names, " +
			"which is how another seat's page reaches the owner. Set `needs_you` when it " +
			"asks something of her, with a `deadline` if one exists, and `link` to the record it is about. Send an overview only when it names each item that needs her. Every ping is kept 7 days " +
			"on her Notifications page. Give a `title` of at " +
			"most 60 characters and a `body` of at most 140, both with content. Returns the notify id and three legs. " +
			"`offered` is the attached clients that were sent it, and says nothing of display. `broker` is sent " +
			"(handed to the broker link, which sends no receipt), no_link, unsupported, or off. `push` is the daemon's " +
			"Web Push: disabled, no_subscriptions, pending, or settled with how many subscriptions it tried and the " +
			"push services accepted. Report only what those say, never that Kai saw it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input notifyKaiInput) (*mcp.CallToolResult, any, error) {
		result, err := backend.notify(notifyArgs{Title: input.Title, Body: input.Body, Page: input.Page,
			Link: input.Link, Deadline: input.Deadline, NeedsYou: input.NeedsYou, Asked: input.Asked, Quiet: input.Quiet})
		if err != nil {
			return textResult(err.Error(), true)
		}
		return jsonResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_seat_pins",
		Description: "Read the seats Kai pinned and the seats she unpinned against their role's default, the one set " +
			"every client of this daemon shows. A role marked pinned_by_default, such as a director, starts pinned " +
			"unless its seat is in `unpinned`. Only a coordinator seat may call it, and any other is refused.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		reply, err := backend.seatPins(frame{Type: "seat_pins"})
		if err != nil {
			return textResult(err.Error(), true)
		}
		return jsonResult(seatPinsViewOf(reply))
	})

	for _, flip := range []struct {
		name, text string
		pinned     bool
	}{
		{"pin_seat", "Pin a seat in Kai's pin set, so it shows in her sidebar on every client at once.", true},
		{"unpin_seat", "Unpin a seat in Kai's pin set, which also hides a director seat that starts pinned.", false},
	} {
		mcp.AddTool(server, &mcp.Tool{Name: flip.name, Description: flip.text + " Use it only when Kai asks you to " +
			"change her pins. Give the seat's session name from list_agents. Only a coordinator seat may call it, " +
			"and any other is refused. Each change is kept as a quiet line on her Notifications page. Returns the new set."},
			func(_ context.Context, _ *mcp.CallToolRequest, input seatPinInput) (*mcp.CallToolResult, any, error) {
				pinned := flip.pinned
				reply, err := backend.seatPins(frame{Type: "seat_pin", Session: strings.TrimSpace(input.Session), Pinned: &pinned})
				if err != nil {
					return textResult(err.Error(), true)
				}
				return jsonResult(seatPinsViewOf(reply))
			})
	}

	mcp.AddTool(server, &mcp.Tool{
		Name: "send_note",
		Description: "Leave Kai a short plain-text note. It stays on the bottom of her Treehouse client, under the " +
			"text entry, on every client she attaches, until she dismisses it, and it is also sent as a phone push. " +
			"Use it when something dangerous is happening or for a short ask, and a page for anything longer. " +
			"At most 1024 characters, which is the most Android shows of a push, and a longer text is refused with " +
			"that cap. One per ten seconds per seat. Any seat may send one. Returns the note id and how many clients " +
			"show it now, and the note is kept when that is 0.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sendNoteInput) (*mcp.CallToolResult, any, error) {
		result, err := backend.note(input.Text)
		if err != nil {
			return textResult(err.Error(), true)
		}
		return jsonResult(result)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_agents",
		Description: "List the live agent sessions that send_message can reach. " +
			"Each carries its session name, role, identity, and harness. `self` is the caller. `sessions` " +
			"are on this host, and `remote` are on linked hosts, each with the `to` that send_message takes. `same_node` marks a linked host that runs on this same machine.",
	}, func(context.Context, *mcp.CallToolRequest, listAgentsInput) (*mcp.CallToolResult, any, error) {
		views, err := backend.listAgents()
		if err != nil {
			return nil, nil, err
		}
		var remote []meshSeat
		if backend.remoteAgents != nil {
			remote = backend.remoteAgents()
		}
		return jsonResult(agentsDocument(views, remote))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "send_message",
		Description: "Type a message into another live agent session. The recipient sees it prefixed " +
			"`[from <your role> <your identity>]`, which the daemon stamps and you cannot change. " +
			"Address it by role slug, identity, harness, or session name from list_agents. `name@host` " +
			"reaches another host, where the stamp reads `<your identity>@<this host>`, so reply to " +
			"a stamped `@host` the same way. A name no local session has is looked for on linked hosts. " +
			"`launch` or `new` with `name@host` starts the seat on that host. Returns " +
			"queued, held (with the reason), delivered, or failed. A message still queued or held when " +
			"this returns earns a receipt in your inbox when it lands or fails, which read_messages " +
			"returns. It is never typed into your session. `notify_when_idle` adds one `[from aterm daemon]` " +
			"line typed into your session when the recipient next goes idle, is held at a permission " +
			"or question card, or ends. A recipient at a card takes no input, so set `urgent` or `deadline` on " +
			"a message a gate or another seat waits on: the daemon then alerts the operator, and repeats while it waits.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sendMessageInput) (*mcp.CallToolResult, any, error) {
		deadline, err := parseDeadline(input.Deadline)
		if err != nil {
			return nil, nil, err
		}
		ack, err := parseAck(input.Ack, input.Dispatch)
		if err != nil {
			return nil, nil, err
		}
		state, err := backend.send(input.To, input.Message, sendOptions{Urgent: input.Urgent, Deadline: deadline, Ack: ack,
			Launch: input.Launch, Fresh: input.New,
			NotifyIdle: input.Idle, Wait: time.Duration(input.Wait) * time.Second, Seat: input.Seat,
			Effort: strings.TrimSpace(input.Effort)})
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeMessage(state), state.State == "failed")
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "read_messages",
		Description: "Read the messages other sessions sent you with send_message or `treectl send`, and the " +
			"delivery receipts from `aterm daemon` for yours. Each carries its id, `from` (`<role> <identity>`, " +
			"stamped by the daemon), `text` (the stamped line, typed into your session too unless it is a receipt), " +
			"and when it was received. Returns the unread ones, oldest first, and " +
			"marks them read, so a second call returns only what arrived since. `all` also returns the ones " +
			"already read. It holds the last 200, kept over a daemon restart.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input readMessagesInput) (*mcp.CallToolResult, any, error) {
		messages, err := backend.inbox(input.All)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"messages": messages})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "session_status",
		Description: "Read another live agent session without typing into it: its state (starting, prompt, " +
			"busy, idle), whether it sits on a permission or choice prompt and the prompt text, seconds since " +
			"it last wrote and since anyone typed, whether the operator has a draft, and the last rows of its screen. " +
			"`to` resolves as in send_message on this host, and `name@host` reads a seat on a linked host, with " +
			"token-shaped values redacted by that host. Use it to tell a seat waiting on Kai from one still working.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input sessionStatusInput) (*mcp.CallToolResult, any, error) {
		status, err := backend.status(input.To, input.Lines)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(status)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "clear_session",
		Description: "Start another live agent session over by typing its harness's clear command, which " +
			"discards its context. Only the director role may call it. `to` resolves as in send_message. " +
			"It refuses your own session, a session on a permission or choice prompt, and unless force is " +
			"set one that is busy, holds the operator's unsent draft, or has undelivered messages. Like close_session it " +
			"refuses a name you did not list or that was reassigned, and takes `name@ref`.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input clearSessionInput) (*mcp.CallToolResult, any, error) {
		name, command, err := backend.clear(input.To, input.Force)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("typed %s into %s", command, name), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "set_effort",
		Description: "Set a live claude seat's effort level for its current session only. `to` is self for your own seat, " +
			"which any seat may do, or another seat that only the director role may name. The daemon drives claude's own " +
			"/effort slider and its session-only key as input, never as a stamped message, so the level stays out of the " +
			"user settings, and every other seat and the role's next launch keep their own. It reads claude's answer back and " +
			"errors when the level did not take. It refuses a seat on a prompt, one holding the operator's draft, and any " +
			"harness but claude. list_agents then shows the level as harness.effort. send_message with launch or new and " +
			"effort opens a seat at a level instead.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input setEffortInput) (*mcp.CallToolResult, any, error) {
		name, level, err := backend.effort(input.To, input.Level)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("set %s to %s for this session only", name, level), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "stash_draft",
		Description: "Move the operator's unsent draft out of a seat's input box into that host's stash, so the seat's " +
			"queued messages deliver. Nothing is deleted: the operator restores or discards it in the treehouse client, " +
			"and you are told its size and age, never its words. Any seat may stash a draft untouched for the daemon's " +
			"threshold (24h unless set); a coordinator or director seat may at any age. `to` resolves as in " +
			"send_message, list_agents first. It refuses a seat on a prompt or typed in during the last 30s. A box that " +
			"only looked drafted is redrawn and released. The director may stash `name@host`.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input stashDraftInput) (*mcp.CallToolResult, any, error) {
		name, text, err := backend.stashDraft(input.To)
		if err != nil {
			return nil, nil, err
		}
		return textResult(name+": "+text, false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "close_session",
		Description: "End a live agent session and drop it from the daemon, which closing its window does not. " +
			"`to` resolves as in send_message, and a target matching several sessions refuses. Set self, with no " +
			"`to`, to end your own session: the reply comes first and the session ends half a second later. Do that " +
			"only when your work is finished and nothing is due to reach you. A seat waiting on a message or " +
			"timer ends its turn idle instead, since a closed seat takes neither. A " +
			"named `to` never reaches your own session. The operator's unsent draft, their typing and undelivered messages " +
			"hold any session open, and force overrides only unpushed work. Names are reused, so list_agents first: " +
			"a name you did not list, or one reassigned since, is refused. `name@ref` with the ref from list_agents is exact. " +
			"The director role may also close `name@host`, a seat on a linked host, after listing it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input closeSessionInput) (*mcp.CallToolResult, any, error) {
		if input.Self {
			if input.To != "" {
				return nil, nil, errors.New("give either self or to, not both")
			}
			name, left, err := backend.closeSelf(input.Force)
			if err != nil {
				return nil, nil, err
			}
			return textResult(fmt.Sprintf("closing %s%s", name, left), false)
		}
		if input.To == "" {
			return nil, nil, errors.New("close_session needs to, or self to end your own session")
		}
		name, code, left, err := backend.close(input.To, input.Force)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("closed %s (exit %d)%s", name, code, left), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "stage_command",
		Description: "Type a command into the plain terminal beside your session, on Kai's host shell, " +
			"without running it. Kai reads the line and presses Enter. The terminal opens when none exists. " +
			"It is never submitted and no argument can submit it: a command with a newline, carriage " +
			"return or any other control character is refused, and the terminal is always your own, " +
			"found from your session. `note` is one line the client shows beside it. Returns staged, " +
			"refused with the reason, or no client attached. Use it to hand Kai a command to run " +
			"instead of pasting it into chat. A seat another seat launched is refused: it reports to its launcher.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input stageCommandInput) (*mcp.CallToolResult, any, error) {
		result, err := backend.stage(input.Command, input.Note)
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeStage(result), result.State != stageStaged)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "ask_secret",
		Description: "Ask Kai for a secret on a form, which the daemon writes to SSM at `ssm_path` without it " +
			"ever entering your session, the terminal or a transcript. The path must sit under the prefix the daemon " +
			"allows and not exist yet. Blocks until it is stored, cancelled or timed out, and returns that state and the " +
			"path, never the value. Read it back from SSM by that path where you need it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input askSecretInput) (*mcp.CallToolResult, any, error) {
		result, err := backend.askSecret(ctx, input.SSMPath, input.Note)
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeSecret(result), result.State != "stored")
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "add_artifact",
		Description: "The secondary path, for a page that lives on claude.ai: host_page is the first. Show a claude.ai " +
			"artifact's source in the owner's Treehouse client, labeled with your session, so they can read it there. claude.ai refuses to be framed, so the client shows your own source file and links out to " +
			"the page. The daemon reads `source` itself, only from your working directory or scratchpad, at most 2 MiB, " +
			"and `url` must be exactly https://claude.ai/artifact/<id>. Adding the same url again replaces the page. " +
			"Set focus to bring it forward, as when you are asking the owner about it. Returns the artifact id and how many clients show it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input addArtifactInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.artifactAdd(input.URL, input.Title, input.Source, input.Waiting, input.Standing, input.Focus)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("added %s, shown to %d clients%s", reply.ArtifactID, reply.Delivered, displacedNote(reply.Text)), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "show_media",
		Description: "Show an image, a video or a file in Kai's Treehouse client, labeled with your session, so she can look " +
			"at it where the conversation is. The daemon copies the file, reads its type from the bytes (image, video, or " +
			"file for anything else), and keeps your last 32 items within 256 MiB. The path must be under your working " +
			"directory or scratchpad, at most 64 MiB. Call it again for each new frame, and a file you overwrite is a new " +
			"item. Set focus to bring it forward, as when you are asking Kai about it. Returns the kind, how many " +
			"clients show it, and its id for focus_media.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input showMediaInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.showMedia(input.Path, input.Title, input.Focus)
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeShown(reply), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "show_chart",
		Description: "Show a chart inline in Kai's Treehouse transcript, under this step, from data you send and never " +
			"markup. Kind bar (columns, grouped for up to 4 series), line (up to 4 series) or stat (1 to 6 headline " +
			"numbers). A bar or line takes series of {name, points: [{x, y}]}, at most 200 points a series and 800 in all, " +
			"with a title, a source line, axis labels and a unit. The client draws one fixed renderer, light and dark, " +
			"with a readout on each mark and a table view. A client that cannot draw it shows the text table this " +
			"returns, so the data is in the step either way. Use it for numbers a person should see at a glance, " +
			"not for a page that needs markup.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input chartSpec) (*mcp.CallToolResult, any, error) {
		reply, err := backend.showChart(input)
		if err != nil {
			return nil, nil, err
		}
		return textResult(reply.Text, false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "focus_media",
		Description: "Bring forward in Kai's Treehouse client an item you already showed with show_media, by the id it " +
			"returned. An id another session showed, or one evicted, is unknown. Returns how many clients took it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input focusMediaInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.focusMedia(input.ID)
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeShown(reply), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "set_artifact_waiting",
		Description: "Mark an artifact or hosted page you added as waiting on the owner, or not. The client shows a waiting page " +
			"the way it shows a waiting seat.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input artifactWaitingInput) (*mcp.CallToolResult, any, error) {
		waiting := input.Waiting
		if _, err := backend.artifact(frame{Type: "artifact_waiting", ArtifactID: input.Artifact, Waiting: &waiting}); err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("waiting %t", waiting), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "focus_artifact",
		Description: "Bring forward in the owner's Treehouse client an artifact or hosted page you added, as when you are " +
			"asking them about it. A page another live session added is refused. Returns how many clients took it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input artifactRefInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.artifact(frame{Type: "artifact_focus", ArtifactID: input.Artifact})
		if err != nil {
			return nil, nil, err
		}
		return textResult(describeArtifactFocused(reply), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "remove_artifact",
		Description: "Close an artifact or hosted page you added in the owner's client, and delete a hosted page's store. A standing " +
			"page whose seat has ended may be removed by any seat.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input artifactRefInput) (*mcp.CallToolResult, any, error) {
		if _, err := backend.artifact(frame{Type: "artifact_remove", ArtifactID: input.Artifact}); err != nil {
			return nil, nil, err
		}
		return textResult("removed", false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "publish_page",
		Description: "Publish a page to the Treehouse pages host, where only the account that owns this host can open it, " +
			"from any of its clients, while this machine is asleep too. Pass the page as `html`, which needs no file, " +
			"or as `path`: one .html file or a directory holding index.html and its assets (html, css, js, json, svg, " +
			"png, jpg, webp, gif, woff2, txt), under your working directory or scratchpad, at most 8 MiB and 64 files. The page runs sandboxed with no network: it may load " +
			"its own files and common CDN hosts, and cannot call any API. Pass `page` to replace a page you published " +
			"and keep its id. A file holding a session token is refused. Returns the page id, and the URL that opens " +
			"it when this host names a client. Cite the page by that full URL, never a bare pg_ id. A coordinator seat's new page lands quietly on the owner's Notifications page, and pushes only with `needs_you`.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input publishPageInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.publishPage(input.Title, input.Path, input.HTML, input.Page, input.Public,
			pageNeeds{NeedsYou: input.NeedsYou, Deadline: input.Deadline})
		if err != nil {
			return nil, nil, err
		}
		return textResult(publishedLine(*reply.Page, reply.Text), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_pages",
		Description: "List the pages on the Treehouse pages host that belong to this host's account, and the pages this host hosts: id, last update and title. A page this host counts also shows views and last_viewed, counted when the owner opens it in the owner's client, with repeat opens inside a minute counted once.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		reply, err := backend.page(frame{Type: "page_list"})
		if err != nil {
			return nil, nil, err
		}
		if len(reply.Pages) == 0 {
			return textResult("no pages", false)
		}
		var b strings.Builder
		for _, p := range reply.Pages {
			fmt.Fprintln(&b, pageListLine(p))
		}
		return textResult(strings.TrimRight(b.String(), "\n"), false)
	})

	for _, keep := range []struct{ name, request, text string }{
		{"pin_page", "page_pin", "Keep a published page past the pages host's retention, which expires a page 30 days after its last publish unless it is pinned. Replacing a pinned page keeps it pinned."},
		{"unpin_page", "page_unpin", "Let a pinned page expire again, a fresh retention window counted from now."},
	} {
		mcp.AddTool(server, &mcp.Tool{Name: keep.name, Description: keep.text},
			func(_ context.Context, _ *mcp.CallToolRequest, input pageRefInput) (*mcp.CallToolResult, any, error) {
				reply, err := backend.page(frame{Type: keep.request, PageID: input.Page})
				if err != nil {
					return nil, nil, err
				}
				return textResult(pageListLine(*reply.Page), false)
			})
	}

	mcp.AddTool(server, &mcp.Tool{
		Name: "unshare_page",
		Description: "End a published page's public links and withdraw any request for one still waiting on the owner. " +
			"The page itself stays, private. Takes the page id publish_page returned.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input pageRefInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.page(frame{Type: "page_unshare", PageID: input.Page})
		if err != nil {
			return nil, nil, err
		}
		return textResult(reply.Text, false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "remove_page",
		Description: "Remove a page. A published one leaves the pages host, and any seat of this host's account may " +
			"remove it. One made with host_page or ask_page on this host goes with its answer store, and while " +
			"its hosting seat is live only that seat may remove it. One a linked host hosts is removed there, by " +
			"id or `page@host`, once its hosting seat has ended.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input pageRefInput) (*mcp.CallToolResult, any, error) {
		if _, err := backend.page(frame{Type: "page_remove", PageID: input.Page}); err != nil {
			return nil, nil, err
		}
		return textResult("removed", false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "host_page",
		Description: "Host a page on this durable host with an answer store, so the owner opens it in their client and " +
			"answers in place. A host that is not durable refuses with not_durable, and publish_page is the path there. " +
			"Send `source`, one .html file under your working directory or scratchpad, or `html`, the page itself " +
			"for a seat that cannot write a file. Not both, and at most 2 MiB. The page runs " +
			"sandboxed with no network beyond common CDN hosts, and reaches its store only through the API the client " +
			"injects: `await treehouse.store.get(key)`, `await treehouse.store.set(key, value)` (null deletes), " +
			"`await treehouse.store.list()` for `{key: value}`, `treehouse.store.onChange(cb)` for changes from another " +
			"device or from you, and `treehouse.page` for `{id, title}`. A refused write rejects with its reason. When the " +
			"owner answers, you get one read_messages line per page naming the changed keys, then call read_page_store. " +
			"The client puts a free-text reply box under every hosted page, so add none of your own. What the owner " +
			"sends there is typed to you as `[from the owner, on page \"title\"] text` and kept in the store under " +
			"`treehouse.reply.` keys. " +
			"Pass `page` to replace a page in place and keep its store. The page and its store stay after you exit, " +
			"so hand its URL to whoever reads the answers. Returns the page id, and the URL that opens it when this host " +
			"names a client and has a Treehouse identity. Cite the page by that full URL, never a bare pg_ id. " +
			"A file holding a session token is refused.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input hostPageInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.hostPage(input.Title, input.Source, input.HTML, input.Page, input.Waiting, input.Standing)
		if err != nil {
			return nil, nil, err
		}
		return textResult(hostedLine(reply), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "ask_page",
		Description: "Ask the operator a set of questions on one branded page, where ask_choice puts one card up. It takes ask_choice's " +
			"question schema (question, header, options with label and description, recommended, multiSelect, allow_other), " +
			"up to 32 questions instead of four, and optional markdown context `sections`. A question with no options and " +
			"allow_other is free text. The daemon renders the page, so you write no HTML or CSS, and it looks the same every time. " +
			"It needs a durable host, as host_page does. It does not wait: it returns the page id and its URL, and marks the " +
			"page waiting. The answers land in the page store, one key a question, q1 to qN, each " +
			"{question, picks (your option order, from 0), labels, text}, then `submitted`. When they submit you get one " +
			"read_messages line naming those keys, and read_page_store returns them. Resubmitting overwrites. `page` replaces a " +
			"question page and clears its answers. Cite the page by its full URL.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input askPageInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.askPage(input.Title, input.askPageBody, input.Page, input.Standing)
		if err != nil {
			return nil, nil, err
		}
		return textResult(askedLine(reply, len(input.Questions)), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "typed_page",
		Description: "Publish a page as data: a checklist the owner ticks through, a decision list, or a form they fill in. The daemon renders it, " +
			"so you write no HTML or CSS. `kind` checklist takes spec.groups of {heading?, items: [{id, text, inferred?}]}, 120 items " +
			"in all, each with a note field. `kind` form takes spec.fields of {id, label, type, hint?, required?, options?}, up to 60, " +
			"type being text, longtext, number, date, bool or choice. `kind` decisions takes spec.items of {id, title, detail?, options?: " +
			"[{id, label, description?}], recommended?, default?, allow_custom?}, up to 100, options omitted meaning approve, reject, " +
			"defer. Each 5 seconds of decisions is typed to you as one line, and at spec.deadline (RFC3339) each undecided item takes " +
			"its default. spec.sections is optional markdown context. It needs a durable host. It does not wait: it returns the page id and URL, and marks " +
			"the page waiting. Every answer is saved as it is given, and on Submit you are typed one `[from the owner, on page ...]` " +
			"line with `id: value` lines, then read_typed_page returns the answers. `page` replaces a typed page and clears its answers. " +
			"Cite the page by its full URL.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input typedPageInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.typedPage(input.Title, input.Kind, input.Spec, input.Page, input.Standing)
		if err != nil {
			return nil, nil, err
		}
		return textResult(hostedLine(reply), false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "read_typed_page",
		Description: "Read a typed page: {kind, state, answers, rev, receipt}. state is open or submitted, and answers are there " +
			"before a submit too. answers is keyed by item or field id, a checklist item as {checked, note}. " +
			"receipt is {at, delivered, to} for the last submit. Who may read it is as for read_page_store.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input readTypedPageInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.pageStore(frame{Type: "page_store_read", PageID: input.Page})
		if err != nil {
			return nil, nil, err
		}
		read, err := typedReadFrom(input.Page, reply)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(read)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "read_page_store",
		Description: "Read a hosted page's answer store: its rev, and entries of {key, value, rev, updated_at, by}, where " +
			"by is person or seat. With since_rev, only entries changed after it, deletions as a null value. `full` is " +
			"true when the entries are the whole store. Keys under `treehouse.reply.` are what the owner typed in the " +
			"reply box. Seats of the role that first hosted the page read it, and prod-director seats, so it stays " +
			"readable after the hosting seat ends. A page on a linked host is found by its id, or name it `page@host`.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input readPageStoreInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.pageStore(frame{Type: "page_store_read", PageID: input.Page, SinceRev: input.SinceRev})
		if err != nil {
			return nil, nil, err
		}
		entries := reply.Entries
		if entries == nil {
			entries = []storeEntry{}
		}
		return jsonResult(map[string]any{"page": input.Page, "rev": reply.Rev, "full": reply.Full, "entries": entries})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "write_page_store",
		Description: "Set or delete one key in a hosted page's answer store, marked by seat, to fill in or reset a value. " +
			"The page sees it through onChange. At most 256 keys, 64 KiB a value and 1 MiB a page. A stale if_rev " +
			"refuses with store_conflict. Returns the store's new rev.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input writePageStoreInput) (*mcp.CallToolResult, any, error) {
		value, err := json.Marshal(input.Value)
		if err != nil {
			return nil, nil, withExit(exitUsage, err)
		}
		reply, err := backend.pageStore(frame{Type: "page_store_write", PageID: input.Page, Key: input.Key, Value: value, IfRev: input.IfRev})
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("stored, rev %d", reply.Rev), false)
	})

	addWidgetTools(server, backend)
	return server
}

// serveMCP answers one stdio client until it closes its input. The token the
// tools use comes from the environment the harness started the process with.
func serveMCP(ctx context.Context, input io.Reader, output io.Writer) error {
	return newMCPServer(liveBackend).Run(ctx, &mcp.IOTransport{
		Reader:        io.NopCloser(input),
		Writer:        nopWriteCloser{output},
		MaxLineLength: maxFrame,
	})
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
