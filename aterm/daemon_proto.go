package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// daemonFormat names the wire contract. A client and daemon that disagree on
// it refuse each other rather than half-talk. See docs/aterm-daemon.md.
const daemonFormat = "aterm.daemon.v1"

const (
	daemonSocketEnv = "ATERM_DAEMON_SOCKET"
	sessionTokenEnv = "ATERM_SESSION_TOKEN"
	sessionNameEnv  = "ATERM_SESSION"
	// Tells a launch that no person is at its terminal. Absent for a windowed one.
	sessionOriginEnv = "ATERM_SESSION_ORIGIN"
	// Terminal output is bursty, and a JSON line carries it base64, so the
	// scanner's ceiling sits well above one read of the PTY.
	maxFrame = 4 << 20
)

// frame is every message on the wire, one JSON object per line. Fields a type
// does not use stay empty. The same objects ride a websocket later.
type frame struct {
	Type    string `json:"type"`
	ID      string `json:"id,omitempty"`
	Format  string `json:"format,omitempty"`
	Version string `json:"version,omitempty"`
	// Features lists what the daemon answers beyond the format, in welcome.
	Features []string `json:"features,omitempty"`
	Session  string   `json:"session,omitempty"`

	// Due is when a timer_add fires, and Timers what the timer frames answer.
	Due    *time.Time  `json:"due,omitempty"`
	Timers []timerView `json:"timers,omitempty"`
	// Event is the kind a watch_add names, and Watches what the watch frames answer.
	Event   string      `json:"event,omitempty"`
	Watches []watchView `json:"watches,omitempty"`
	// WatchToken is the registering seat's own GitHub token, which the daemon reads an
	// event with and holds in memory only (COI-6180).
	WatchToken string `json:"watch_token,omitempty"`

	// link_resolve, and in welcome the patterns a client finds refs with.
	Refs         []string      `json:"refs,omitempty"`
	Links        []linkResult  `json:"links,omitempty"`
	LinkPatterns []linkPattern `json:"link_patterns,omitempty"`
	// linear_list, linear_record, linear_comment and linear_status ask with List (a view
	// name), Key (the record), Body (a comment) and To (a status), and answer in Linear.
	List   string       `json:"list,omitempty"`
	Linear *linearReply `json:"linear,omitempty"`
	// discord_channels answers. It points, so an empty list is still sent.
	Channels *[]discordChannel `json:"channels,omitempty"`
	// seat_hints answers with the slash commands the composer completes.
	Hints *seatHints `json:"hints,omitempty"`
	// link_preview answers. The request names one address in url.
	Preview *linkPreview `json:"preview,omitempty"`

	// spawn
	Role     string   `json:"role,omitempty"`
	Identity string   `json:"identity,omitempty"`
	Seat     string   `json:"seat,omitempty"`
	Argv     []string `json:"argv,omitempty"`
	Env      []string `json:"env,omitempty"`
	Cwd      string   `json:"cwd,omitempty"`
	Rows     int      `json:"rows,omitempty"`
	Cols     int      `json:"cols,omitempty"`

	// MCPApps is on a spawn the launch opted in to the MCP Apps gateway with, which
	// the holder keeps since it drops the environment that said so.
	MCPApps bool `json:"mcp_apps,omitempty"`

	// Origin is on a seat spawn: the launcher says whether it holds a window ("window") or
	// not ("headless"). Anything else is dropped. See references/seat-state.md.
	Origin string `json:"origin,omitempty"`

	// Kind is "terminal" on a spawn for a login shell, absent for a seat, and the
	// input type (mouse, wheel, key, text) on a browser_input. See docs/aterm-daemon.md.
	Kind string `json:"kind,omitempty"`
	// SeatUser is "uid:gid" on a seat spawn when the daemon runs seats as another user.
	SeatUser string `json:"seat_user,omitempty"`

	// Label is opaque client data on a terminal spawn, echoed unchanged in spawned
	// and on each terminals entry. The daemon attaches no meaning to it.
	Label string `json:"label,omitempty"`

	// Stashed drafts (draft_stash.go): DraftID names one, Drafts answers a `drafts`.
	DraftID string          `json:"draft_id,omitempty"`
	Drafts  *[]stashedDraft `json:"drafts,omitempty"`

	// attach. Scales says this client renders a PTY larger than its box by panning.
	Replay bool `json:"replay,omitempty"`
	Scales bool `json:"scales,omitempty"`

	// input and output, and the bytes of an image_upload or a file_upload piece
	Data   []byte `json:"data,omitempty"`
	Offset int64  `json:"offset,omitempty"`
	// Path is the absolute file an image_uploaded or file_uploaded names, and an
	// image_thumb reads back.
	Path string `json:"path,omitempty"`
	// file_upload: UploadID names one arriving file after its first piece, Name and
	// Size (below) are read from that piece, Abort drops it. The byte counts are welcome's.
	UploadID     string `json:"upload_id,omitempty"`
	Name         string `json:"name,omitempty"`
	Abort        bool   `json:"abort,omitempty"`
	FileMaxBytes int64  `json:"file_max_bytes,omitempty"`
	// FileBudgetBytes is what one seat keeps, so what one message can hold.
	FileBudgetBytes int64 `json:"file_budget_bytes,omitempty"`
	// HTML is a page_publish sent inline, for a seat that cannot write the file (COI-4677).
	HTML string `json:"html,omitempty"`
	// PublicAsk rides a page_publish that also asks for a public link (COI-5733).
	PublicAsk *publicAsk `json:"public,omitempty"`
	// Full asks an image_thumb for the bytes as uploaded rather than a thumbnail.
	Full bool `json:"full,omitempty"`
	// feedback: Image and Images are screenshot tokens, Screen the client's display text
	// (not "context", which a seat's meter owns), Record the report's id.
	Image  string          `json:"image,omitempty"`
	Images []string        `json:"images,omitempty"`
	Screen *feedbackScreen `json:"screen,omitempty"`
	Record string          `json:"record,omitempty"`
	// Delivered is how many clients an opened reply says took the address.
	Delivered int `json:"delivered,omitempty"`

	// Media: Media is one kept file, MediaID names one, and Length, Size and EOF answer a
	// media_read. EOF is a pointer so a false still rides every chunk. See daemon_media.go.
	Media   *mediaView `json:"media,omitempty"`
	MediaID string     `json:"media_id,omitempty"`
	Length  int        `json:"length,omitempty"`
	Size    int64      `json:"size,omitempty"`
	EOF     *bool      `json:"eof,omitempty"`
	// Focus asks a client to bring the item forward. It rides a media_show or artifact_add,
	// and media's live push, never a replay, so a reconnect never moves the view.
	Focus bool `json:"focus,omitempty"`

	// Artifacts: Artifact is a whole page pushed to the views channel, ArtifactID names
	// one, and Waiting and SeatEnded are set only when they changed. See daemon_artifact.go.
	Artifact   *artifactView `json:"artifact,omitempty"`
	ArtifactID string        `json:"artifact_id,omitempty"`
	// Treehouse pages (treehouse_pages.go): PageID names a page, Page is one published,
	// Pages answers a page_list.
	PageID string `json:"page_id,omitempty"`
	// Held answers a page_find: this daemon keeps the page.
	Held bool `json:"held,omitempty"`
	// Gone answers a page_find: this daemon hosted the page and it was removed.
	Gone bool `json:"gone,omitempty"`
	// PublishedAt answers a mesh_page_owner beside held.
	PublishedAt *time.Time `json:"published_at,omitempty"`
	Page        *pageItem  `json:"page,omitempty"`
	Pages       []pageItem `json:"pages,omitempty"`
	// Views answers a page_view with the new count, LastViewed its time, and Counted whether
	// this open was one. PageViews answers a page_views_get. See daemon_page_views.go.
	Views      *int                    `json:"views,omitempty"`
	LastViewed string                  `json:"last_viewed,omitempty"`
	Counted    *bool                   `json:"counted,omitempty"`
	PageViews  map[string]pageViewInfo `json:"page_views,omitempty"`
	Waiting    *bool                   `json:"waiting,omitempty"`
	// Form is a page_ask's questions (question_page.go) or a page_typed's spec
	// (typed_page.go). PageKind names the latter, and a typed page's store read.
	Form     json.RawMessage `json:"form,omitempty"`
	PageKind string          `json:"page_kind,omitempty"`
	// Pins (daemon_pins.go): Pinned is one pin frame's choice, Pins the whole set.
	Pinned *bool `json:"pinned,omitempty"`
	// AutoResume is an auto_resume frame's choice, see auto_resume.go.
	AutoResume *bool   `json:"auto_resume,omitempty"`
	Pins       *pinSet `json:"pins,omitempty"`
	// page_dismiss restores on Dismissed false. Dismissals points, so none is still sent.
	Dismissed  *bool            `json:"dismissed,omitempty"`
	Dismissals *[]pageDismissal `json:"dismissals,omitempty"`
	// Replica sets (replica_mesh.go): the set a mesh frame names, the stamps its sender
	// holds, the entries it carries, the keys it wants back, and whether more follow.
	ReplicaSet     string            `json:"replica_set,omitempty"`
	ReplicaHave    map[string]string `json:"replica_have,omitempty"`
	ReplicaEntries []replicaEntry    `json:"replica_entries,omitempty"`
	ReplicaWant    []string          `json:"replica_want,omitempty"`
	ReplicaMore    bool              `json:"replica_more,omitempty"`
	// EndedAt is when a page's seat ended, on an artifact_update that says it has.
	EndedAt   string `json:"ended_at,omitempty"`
	SeatEnded *bool  `json:"seat_ended,omitempty"`
	// Page answer stores (daemon_page_store.go): Rev and Entries answer a read, with Full
	// set when they are the whole store, and a write carries Key, Value and IfRev.
	Rev        int64           `json:"rev,omitempty"`
	Entries    []storeEntry    `json:"entries,omitempty"`
	Value      json.RawMessage `json:"value,omitempty"`
	IfRev      *int64          `json:"if_rev,omitempty"`
	SinceRev   *int64          `json:"since_rev,omitempty"`
	RetryAfter int             `json:"retry_after,omitempty"`
	Standing   bool            `json:"standing,omitempty"`

	// send
	Token  string `json:"token,omitempty"`
	Target string `json:"target,omitempty"`
	Body   string `json:"body,omitempty"`
	Launch bool   `json:"launch,omitempty"`
	// New opens a fresh instance of the role even when one is live.
	New bool `json:"new,omitempty"`
	// Effort is the level a launching send opens its seat at, or the level an effort
	// frame sets on a live one. Empty on a send is the role's own. See effort.go.
	Effort string `json:"effort,omitempty"`
	// compose: SendID is the client's id for one send, repeated by a retry. Paths are
	// uploaded images, Duplicate says the send was already held. See references/compose.md.
	SendID string `json:"send_id,omitempty"`
	// InputID is the client's id for one raw input frame, repeated by a resend. COI-5474
	InputID   string   `json:"input_id,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Duplicate bool     `json:"duplicate,omitempty"`
	// Wait is seconds a send holds its reply for the final state, 3 when absent.
	Wait int `json:"wait,omitempty"`
	// NotifyIdle asks for one notice typed into the sender when the target next goes idle.
	NotifyIdle bool `json:"notify_idle,omitempty"`
	// Operator is a mesh close or drop asked by the operator's client, not by a seat.
	Operator bool `json:"operator,omitempty"`
	// Moved is a queued message a mesh_redirect carries to a seat on a linked host.
	Moved *movedMessage `json:"moved,omitempty"`
	// To is the seat a redirect moves Target's undelivered messages to, and Queued
	// what a queue read answers (COI-5354).
	To     string        `json:"to,omitempty"`
	Queued []heldMessage `json:"queued,omitempty"`
	// Urgent and Deadline mark a send that must not wait unseen.
	Urgent   bool       `json:"urgent,omitempty"`
	Deadline *time.Time `json:"deadline,omitempty"`
	// Ack is seconds the sender gives the target to answer before the sender is told.
	Ack int `json:"ack,omitempty"`
	// Interrupt stops the target's turn with Esc before the message is queued.
	Interrupt bool `json:"interrupt,omitempty"`
	// Force closes a session holding unpushed work, or clears a busy one. Kai's draft,
	// her recent typing and undelivered messages still hold a close (COI-3856).
	Force bool `json:"force,omitempty"`
	// Self closes the caller's own session, named by Token alone and never by Target.
	Self bool `json:"self,omitempty"`
	// EndedBy rides exit and exited: close, reload, or lost. See the dead-seats reference.
	EndedBy string `json:"ended_by,omitempty"`
	// Peek asks a claim which name it would grant, without holding it.
	Peek bool `json:"peek,omitempty"`
	// All asks an inbox for the messages already read as well as the unread.
	All bool `json:"all,omitempty"`

	// seat_files answers Repos, and seat_file takes Repo and Path and answers Text,
	// with Redacted set when a token in it was blanked (seat_files.go).
	Repos    []seatRepo `json:"repos,omitempty"`
	Branch   string     `json:"branch,omitempty"`
	Redacted bool       `json:"redacted,omitempty"`

	// replies and events
	Message *peerMessage   `json:"message,omitempty"`
	Inbox   []inboxMessage `json:"inbox,omitempty"`

	// github_token: Repo names the OWNER/REPO asked for, GithubToken and Expires
	// answer it. The token is a credential, so it rides only the reply frame.
	Repo        string        `json:"repo,omitempty"`
	Workflows   bool          `json:"workflows,omitempty"`
	GithubToken string        `json:"github_token,omitempty"`
	Expires     string        `json:"expires,omitempty"`
	Sessions    []sessionView `json:"sessions,omitempty"`

	// stage: Body is the command and Text the note. The reply carries State,
	// Opened and Viewers. See docs/aterm-pane.md.
	Opened  bool `json:"opened,omitempty"`
	Viewers int  `json:"viewers,omitempty"`

	// Terminals rides beside Sessions and never inside it, so a consumer that
	// counts or targets seats cannot meet a shell.
	Terminals []terminalView `json:"terminals,omitempty"`
	// Dead rides beside Sessions too: seats whose holder died, each reopenable (COI-3799).
	Dead []deadSeat `json:"dead,omitempty"`
	// Delta asks a sessions subscribe for sessions_delta frames: the changed
	// seats in Sessions, Removed by name, and Now. See daemon_sessions_delta.go.
	Delta   bool       `json:"delta,omitempty"`
	Removed []string   `json:"removed,omitempty"`
	Now     *time.Time `json:"now,omitempty"`

	// Lines is how many screen rows a status asks for, and Status is its answer.
	Lines  int            `json:"lines,omitempty"`
	Status *sessionStatus `json:"status,omitempty"`
	// Reply answers a last_reply request, which carries a target.
	Reply *lastReplyView `json:"reply,omitempty"`
	// transcript asks with Limit, Before and Since, and answers with the rest.
	Limit     int              `json:"limit,omitempty"`
	Before    string           `json:"before,omitempty"`
	Since     string           `json:"since,omitempty"`
	Reader    string           `json:"reader,omitempty"`
	Items     []transcriptItem `json:"items,omitempty"`
	Cursor    string           `json:"cursor,omitempty"`
	Older     string           `json:"older,omitempty"`
	More      bool             `json:"more,omitempty"`
	UpdatedAt string           `json:"updated_at,omitempty"`
	// transcript_search asks with Query, and answers with Matches and Total.
	Query   string            `json:"query,omitempty"`
	Matches []transcriptMatch `json:"matches,omitempty"`
	Total   int               `json:"total,omitempty"`
	// A transcript_search with All answers with Seats, one per live seat.
	Seats []transcriptSeatResult `json:"seats,omitempty"`
	// login_start names Provider and SSOSession, login_code and login_cancel name LoginID,
	// and every reply and push is logins. See daemon_login.go.
	Provider   string      `json:"provider,omitempty"`
	SSOSession string      `json:"sso_session,omitempty"`
	LoginID    string      `json:"login_id,omitempty"`
	LoginCode  string      `json:"login_code,omitempty"`
	Logins     []loginView `json:"logins,omitempty"`
	// ask_choice
	Ask *choiceAsk `json:"ask,omitempty"`
	// Asks is a multi-question call, shown one at a time.
	Asks  []choiceAsk `json:"asks,omitempty"`
	AskID string      `json:"ask_id,omitempty"`
	Picks []int       `json:"picks,omitempty"`
	// Menu is a seat's select menu on the menus channel, MenuID its id for one session,
	// and Note the note that goes with a previewed pick (COI-5892).
	Menu   *menu  `json:"menu,omitempty"`
	MenuID string `json:"menu_id,omitempty"`
	Note   string `json:"note,omitempty"`
	// Chart is what chart_show asks a view of, and chart_shown answers with its ViewID.
	Chart  *chartSpec    `json:"chart,omitempty"`
	Text   string        `json:"text,omitempty"`
	State  string        `json:"state,omitempty"`
	Answer *choiceAnswer `json:"answer,omitempty"`
	// grant_request carries Grant, grant_check carries Check, and the reply is
	// grant_verdict. See grant.go.
	Grant   *grantSpec    `json:"grant,omitempty"`
	Check   *grantCheck   `json:"check,omitempty"`
	Verdict *grantVerdict `json:"verdict,omitempty"`
	Roster  *listedRoster `json:"roster,omitempty"`
	Code    int           `json:"code,omitempty"`
	Error   string        `json:"error,omitempty"`
	// Passkey ceremonies: EnrollCode is the one-time code, Options and Credential
	// are WebAuthn JSON. See docs/aterm-daemon.md.
	EnrollCode string `json:"enroll_code,omitempty"`
	// Resume is the bearer proof an unlock reply issues and a resume frame presents,
	// ExpiresIn the seconds it outlives a dropped connection. See daemon_resume.go.
	Resume    string `json:"resume,omitempty"`
	ExpiresIn int    `json:"expires_in,omitempty"`
	// passkey_check names the parameter a publish would write, and passkey_checked answers
	// with each gate. See passkey_check.go.
	PasskeysSSM   string         `json:"passkeys_ssm,omitempty"`
	PasskeyChecks []passkeyCheck `json:"passkey_checks,omitempty"`
	// Unlock rides the welcome of a brokered channel only, and UnlockToken is the accounts
	// token an unlock frame presents. Token stays a seat's session token.
	Unlock      *unlockOffer `json:"unlock,omitempty"`
	UnlockToken string       `json:"unlock_token,omitempty"`
	// ClientKind says what unlocked: the Android app, another app or a browser. It rides the
	// unlock frame and only the log reads it.
	ClientKind string          `json:"client_kind,omitempty"`
	Options    json.RawMessage `json:"options,omitempty"`
	Credential json.RawMessage `json:"credential,omitempty"`
	// Device key ceremonies. The binary fields are base64url, no padding, and
	// Attestation is an array of DER certificates, leaf first.
	Challenge string `json:"challenge,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
	KeyID     string `json:"key_id,omitempty"`
	// SecretPath is where a secret form's value is stored. Secret is the typed value, set on
	// one secret_answer from a client and on no frame the daemon sends (COI-5710).
	SecretPath string     `json:"secret_path,omitempty"`
	Secret     string     `json:"secret,omitempty"`
	SecretAsk  *secretAsk `json:"secret_ask,omitempty"`
	// Passkeys is the reply to passkey_list.
	Passkeys    []passkeyEntry  `json:"passkeys,omitempty"`
	Signature   string          `json:"signature,omitempty"`
	Attestation json.RawMessage `json:"attestation,omitempty"`
	// AttestationKind names a key the Mac holds in software. Absent is the Android chain.
	AttestationKind string `json:"attestation_kind,omitempty"`
	// Reason is the stable name of a typing refusal on an error, and of a
	// refusal standing on a welcome. See docs/aterm-daemon.md.
	Reason string `json:"reason,omitempty"`
	// Typing is on a welcome to a websocket: whether the peer may type.
	Typing  *typingStanding `json:"typing,omitempty"`
	Channel string          `json:"channel,omitempty"`
	// Socket is a web client's name for the socket its hello opens, and ConnLog
	// what it saw while away. See daemon_closelog.go.
	Socket  string         `json:"socket,omitempty"`
	ConnLog []connLogEntry `json:"conn_log,omitempty"`
	PID     int            `json:"pid,omitempty"`
	// Hold is what a session holder reports on attach, and is not part of the
	// client wire.
	Hold *holdInfo `json:"hold,omitempty"`

	// browser_*. State, Reason, Force and Data carry the shared fields above.
	// Params, shared with the MCP Apps frames, is declared below.
	Driver string `json:"driver,omitempty"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	// Notify is a `notify` event for clients, and NotifyID the id a `notified` reply names.
	Notify   *notifyEvent `json:"notify,omitempty"`
	NotifyID string       `json:"notify_id,omitempty"`
	// Unseen is every notice a person has not opened, answering a notice_seen.
	Unseen []notifyEvent `json:"unseen,omitempty"`
	// NeedsYou and Link ride a notify, and Deadline (above) with them. Pings and SeenIDs
	// answer a notify_log. See daemon_notify_log.go.
	NeedsYou bool           `json:"needs_you,omitempty"`
	Quiet    bool           `json:"quiet,omitempty"`
	Asked    bool           `json:"asked,omitempty"`
	Stated   bool           `json:"stated,omitempty"` // the sender states needs_you and asked itself (COI-6517)
	Link     string         `json:"link,omitempty"`
	Pings    *[]notifyEvent `json:"pings,omitempty"`
	SeenIDs  *[]string      `json:"seen,omitempty"`
	// Broker and PushLeg are the other two legs of a `notified` reply. See pushReport.
	Broker  string      `json:"broker,omitempty"`
	PushLeg *pushReport `json:"push_leg,omitempty"`
	// PushStatus answers push_status (daemon_push_status.go). A push_tested reply carries
	// Broker and PushLeg like a notified one.
	PushStatus *pushStatus `json:"push_status,omitempty"`
	// Notes is the whole set of notes a `notes` frame carries, newest first, and NoteID the
	// note a `noted` reply or a `note_dismiss` names. See daemon_notes.go.
	Notes  *[]noteRecord `json:"notes,omitempty"`
	NoteID string        `json:"note_id,omitempty"`
	Holder string        `json:"holder,omitempty"`
	Tab    int           `json:"tab,omitempty"`
	Tabs   int           `json:"tabs,omitempty"`
	// CloudflareCheck: the followed page shows a Cloudflare check (COI-3803).
	CloudflareCheck bool `json:"cloudflare_check,omitempty"`
	// Stalled: the followed page left the daemon's probe unanswered (COI-3825).
	Stalled  bool            `json:"stalled,omitempty"`
	Client   string          `json:"client,omitempty"`
	Width    int             `json:"width,omitempty"`
	Height   int             `json:"height,omitempty"`
	Seq      int64           `json:"seq,omitempty"`
	Take     bool            `json:"take,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`

	// MCP Apps: the gateway and the views channel. See docs/aterm-daemon.md.
	View       *viewFrame      `json:"view,omitempty"`
	ViewID     string          `json:"view_id,omitempty"`
	Server     string          `json:"server,omitempty"`
	Gateway    *gatewaySpec    `json:"gateway,omitempty"`
	Method     string          `json:"method,omitempty"`
	Params     json.RawMessage `json:"params,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	ToolResult json.RawMessage `json:"tool_result,omitempty"`
	Cancelled  string          `json:"cancelled,omitempty"`
	// HeldViews, on an attach, asks the holder to replay the views it kept (COI-2565).
	HeldViews bool `json:"held_views,omitempty"`

	// Mesh asks a list for the linked hosts' seats too, answered in Remote. See mesh.go.
	Mesh   bool       `json:"mesh,omitempty"`
	Remote []meshSeat `json:"remote,omitempty"`

	// Hosts answers a hosts request: the tailnet daemons that answered this one.
	Hosts []hostView `json:"hosts,omitempty"`
	// HostKind is this host's kind, on a welcome and a host_kind frame. Kind is taken.
	HostKind string `json:"host_kind,omitempty"`
	// DaemonID is this daemon's Treehouse identity, on a welcome. See daemonID.
	DaemonID string `json:"daemon_id,omitempty"`
	// Node is the daemon's machine, and Contained says it runs in a container on it.
	Node      string `json:"node,omitempty"`
	Contained bool   `json:"contained,omitempty"`
	// Placement is this host's weight for a seat started with no host, on a welcome.
	// A pointer, since 0 means never and absent means a daemon that predates it.
	Placement *int `json:"placement,omitempty"`
	// Told rides a session_size both ways: the seat has heard, and it is over the mark.
	Told bool `json:"told,omitempty"`
	// SeatLimit caps live seats, on a welcome and a list reply, 0 for none (COI-4110).
	SeatLimit int `json:"seat_limit,omitempty"`
	// SeatRoles names the only roles this host runs, on a welcome and a list (COI-4764).
	SeatRoles []string `json:"seat_roles,omitempty"`
	// Kept answers host_keep, one entry per role this host keeps (COI-5052).
	Kept []keptSeat `json:"kept,omitempty"`
	// DeviceKeyDomain is the store a device key lands in, on a web welcome. COI-4006
	DeviceKeyDomain string `json:"device_key_domain,omitempty"`
	// Approval frames carry ApprovalID and Approve, and approvals lists the pending ones.
	// See approval.go.
	ApprovalID string         `json:"approval_id,omitempty"`
	Approve    *bool          `json:"approve,omitempty"`
	Approvals  []approvalView `json:"approvals,omitempty"`
	// A sudo approval is asked with Request and answered with Proof, and ApproveChallenge
	// is what a phone signs to approve it. See approval_sudo.go.
	Request          *approvalRequest `json:"approval_request,omitempty"`
	Proof            *approvalProof   `json:"proof,omitempty"`
	ApproveChallenge string           `json:"approve_challenge,omitempty"`
	// HostName is this host's Treehouse display name, on a host_name frame.
	HostName string `json:"host_name,omitempty"`
	// HostRoute answers a host_resolve with where the target goes.
	HostRoute *hostRoute `json:"host_route,omitempty"`
	// Tailnet is this device's tailnet, up, down or unknown, on a loopback welcome.
	Tailnet string `json:"tailnet,omitempty"`

	// Web Push: Key is the VAPID public key on a push_key reply, and Push is a
	// browser's PushSubscription.toJSON(). See docs/aterm-daemon.md.
	Key  string            `json:"key,omitempty"`
	Push *pushSubscription `json:"push,omitempty"`
	// Widgets (daemon_widgets.go): WidgetID names one, Definition and WidgetData are a
	// seat's, and Widgets is the whole list, sent even when empty.
	WidgetID   string          `json:"widget_id,omitempty"`
	Definition json.RawMessage `json:"definition,omitempty"`
	WidgetData json.RawMessage `json:"widget_data,omitempty"`
	Widgets    *[]widgetView   `json:"widgets,omitempty"`
}

// sessionView is one live session as a client sees it. It is the roster the
// daemon pushes on the sessions channel.
type sessionView struct {
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	Identity string    `json:"identity"`
	Seat     string    `json:"seat"`
	PID      int       `json:"pid"`
	Started  time.Time `json:"started"`
	Clients  int       `json:"clients"`
	// Paste is whether the program asked for bracketed paste, which decides
	// how a message is typed into it.
	Paste   bool `json:"bracketed_paste"`
	Ready   bool `json:"ready"`
	Drafted bool `json:"operator_drafting"`
	Pending int  `json:"pending"`
	// PendingFrom names who sent the queued messages, once each, oldest first.
	PendingFrom []string `json:"pending_from,omitempty"`
	// State is what the screen shows: starting, busy, idle, or prompt. Both fields
	// are absent from a daemon that predates them. See docs/aterm-daemon.md.
	State string `json:"state,omitempty"`
	// TUI is the screen detector's finer reading: idle, busy, starting, choice, permission,
	// mcp_menu, resume_picker, login, update_prompt, or unknown. Absent from an old daemon.
	TUI          string `json:"tui,omitempty"`
	QuietSeconds int    `json:"quiet_seconds"`
	// StateSeconds is how long State has lasted since the daemon first saw it, so a restart
	// counts from the restart. A pointer, so 0 is a reading and absence is an old daemon.
	StateSeconds *int `json:"state_seconds,omitempty"`
	// Degraded names the startup steps agent-compose launched without.
	Degraded []string `json:"degraded,omitempty"`
	// Context is how full the seat's context is. Absent until a source has read
	// one, and from a daemon that predates the field.
	Context *contextView `json:"context,omitempty"`
	// Limit is set while a codex seat's last turn stopped on its plan's usage limit.
	Limit *limitView `json:"limit,omitempty"`
	// AutoResume is the seat's opt-in to resuming itself once its limit is over (COI-4042).
	AutoResume bool `json:"auto_resume,omitempty"`
	// LastReply is the first line of the seat's last finished reply. Absent until a
	// transcript has shown one, and from a daemon that predates the field.
	LastReply string `json:"last_reply,omitempty"`
	// LastReplyAt is when that reply finished. The whole text is fetched with last_reply.
	LastReplyAt *time.Time `json:"last_reply_at,omitempty"`
	// Ref names this session and not its name, which is reused. close and clear take
	// `name@ref`. See daemon_names.go.
	Ref string `json:"ref,omitempty"`
	// Activity is the seat's own "what I'm doing" line, at most 57 characters, and
	// ActivityAt when it was set. Absent until set. See references/seat-state.md.
	Activity   string     `json:"activity,omitempty"`
	ActivityAt *time.Time `json:"activity_at,omitempty"`
	// Background counts the seat's background tasks. A pointer, so 0 is a reading and
	// absence is unknown, never zero. See references/seat-state.md.
	Background *int `json:"background,omitempty"`
	// StateSince and QuietSince are when State began and output last arrived, so a delta
	// client counts the seconds itself. A delta is not sent for them alone (COI-3992).
	StateSince *time.Time `json:"state_since,omitempty"`
	QuietSince *time.Time `json:"quiet_since,omitempty"`
	// Origin is how the seat was launched, a fact of the launch that attaching never moves.
	// Absent when the launcher or an older daemon did not say. See references/seat-state.md.
	Origin string `json:"origin,omitempty"`
	// Notices are the harness's open warnings and Harness its mode, model and effort,
	// both absent when unread. See references/seat-state.md.
	Notices []noticeView `json:"notices,omitempty"`
	Harness *harnessView `json:"harness,omitempty"`
	// Reported is what the seat's program said it is doing over OSC 7501, absent until it
	// does. State above already reads it. See references/seat-state.md.
	Reported *reportedView `json:"reported,omitempty"`
	// Timers are the seat's pending daemon timers, soonest first (COI-4886).
	Timers []timerView `json:"timers,omitempty"`
	// Pinned is whether this daemon's pins show the seat pinned, set on a `list` reply
	// alone so a client of another machine reads the pin this host holds (COI-6559).
	Pinned *bool `json:"pinned,omitempty"`
}

// terminalView is one plain terminal as a client sees it. Cwd is where the shell
// started, not where it is now.
type terminalView struct {
	Name    string    `json:"name"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	Clients int       `json:"clients"`
	Cwd     string    `json:"cwd,omitempty"`
	Label   string    `json:"label,omitempty"`
}

// peerMessage is one send and where it stands: queued, held, launching,
// delivered, or failed. See docs/aterm-daemon.md.
type peerMessage struct {
	ID       string    `json:"id"`
	From     string    `json:"from"`
	Target   string    `json:"target"`
	Session  string    `json:"session,omitempty"`
	State    string    `json:"state"`
	Reason   string    `json:"reason,omitempty"`
	Accepted time.Time `json:"accepted"`
	// Urgent and Deadline alert the operator while the target waits at a card.
	Urgent   bool       `json:"urgent,omitempty"`
	Deadline *time.Time `json:"deadline,omitempty"`
	// SentAt is when the sender sent it, or for a timer when it was due.
	SentAt time.Time `json:"sent_at,omitzero"`
	// Text is set by broadcastMessage alone, never on a `sent` reply or receipt.
	Text    string `json:"text,omitempty"`
	TextCut bool   `json:"text_cut,omitempty"`
}

// conn is one side of a framed connection, over the unix socket or a
// websocket. Writes are serialized because events come from several goroutines.
type conn struct {
	raw       net.Conn
	readLine  func() ([]byte, error)
	writeLine func([]byte) error
	closer    func() error
	mu        sync.Mutex
	features  []string
	// peerVersion is the build the daemon reported in its welcome.
	peerVersion string
	// peerKind is the host kind the daemon reported in its welcome, empty from an older one.
	peerKind string
	// outbox, gone and outMu serve the daemon's broadcasts. See daemon_outbox.go.
	outMu  sync.Mutex
	outbox chan frame
	gone   chan struct{}
	// cause is the daemon's reason when it ended the connection. See daemon_closelog.go.
	causeMu sync.Mutex
	cause   string
}

// sendNewFeature is how a client knows the daemon reads `new` on a send. A
// daemon predating it ignores the field and delivers to the live session.
const sendNewFeature = "send-new"

// sendWaitFeature is how a client knows the daemon reads `wait` on a send.
const sendWaitFeature = "send-wait"

// sendOutcomeFeature is how a client knows the daemon reports a remote launch's outcome.
const sendOutcomeFeature = "send-outcome"

// sendIdleFeature is how a client knows the daemon reads `notify_idle` on a send.
const sendIdleFeature = "send-idle"

// askRelayFeature is how a client knows the daemon reads `relay` on an ask and stamps
// `card_seat`. A daemon predating it would show the card on the asker, unrelayed.
const askRelayFeature = "ask-relay"

// stateAgeFeature is how a client knows a view carries `state_seconds` and a `sessions`
// frame is pushed when a state flips. See references/seat-state.md.
const stateAgeFeature = "state-age"

// lastReplyFeature is how a client knows the daemon answers last_reply and stamps
// `last_reply_at` on a session view.
const lastReplyFeature = "last-reply"

// closeFeature is how a client knows the daemon answers a close frame.
const closeFeature = "close"

// closeSelfFeature is how a client knows a close frame may carry Self.
const closeSelfFeature = "close-self"

// backgroundFeature is how a client knows a view may carry `background`.
const backgroundFeature = "background"

// closeUnpushedFeature is how a client knows a close refuses a seat holding unpushed
// work with reason `unpushed_work`, and takes `force` to close it anyway.
const closeUnpushedFeature = "close-unpushed"

// Launch origins, the closed set a spawn and a session view carry.
const (
	originWindow   = "window"
	originHeadless = "headless"
)

// launchGateFeature is how a client knows the daemon answers a launch_check frame, the
// cross-role launch decision (COI-6487).
const launchGateFeature = "launch-gate"

// originFeature is how a client knows a view may carry `origin`.
const originFeature = "origin"

// notifyFeature is how a client knows the daemon sends `notify` events and answers a
// `notify` frame from a coordinator seat.
const notifyFeature = "notify"

// reopenFeature is how a client knows the daemon answers a reopen frame.
const reopenFeature = "reopen"

// dismissFeature is how a client knows the daemon answers a dismiss frame. COI-4018
const dismissFeature = "dismiss"

// tailnetStateFeature is how a client knows a loopback welcome carries
// `tailnet`, so a connection check can name Tailscale being off. COI-4099
const tailnetStateFeature = "tailnet-state"

// statusFeature is how a client knows the daemon answers a status frame.
const statusFeature = "status"

// clearFeature is how a client knows the daemon answers a clear frame.
const clearFeature = "clear"

// effortFeature is how a client knows the daemon answers an effort frame and reads
// Effort on a send. A daemon without it would open the seat at the role's own level.
const effortFeature = "effort"

// claimFeature is how a client knows the daemon grants pool names atomically. A
// client facing one without it picks from a list, which two launches at once can race.
const claimFeature = "claim"

// typingGuardFeature is how a client knows a refusal carries a `reason` and a
// welcome to a websocket carries `typing`. A daemon without it let any browser type.
const typingGuardFeature = "typing-guard"

// holdFeature is how a client knows sessions live in holders, so stopping the
// daemon leaves them running. A daemon without it ends every session when it stops.
const holdFeature = "holders"

// terminalsFeature is how a client knows the daemon spawns a `kind: "terminal"`
// and lists it under `terminals`. A daemon without it would start the spawn as a seat.
const terminalsFeature = "terminals"

// terminalLabelFeature is how a client knows the daemon keeps a `label` on a
// terminal spawn. A daemon without it drops the field, so the entry comes back bare.
const terminalLabelFeature = "terminal-label"

// maxTerminalLabel bounds a label in bytes. It is a name a client chose, not a payload.
const maxTerminalLabel = 256

// kindTerminal is the one spawn kind besides a seat.
const kindTerminal = "terminal"

// newConn frames a stream as one JSON object per line.
func newConn(raw net.Conn) *conn {
	scanner := bufio.NewScanner(raw)
	scanner.Buffer(make([]byte, 64<<10), maxFrame)
	return &conn{
		raw: raw,
		readLine: func() ([]byte, error) {
			if !scanner.Scan() {
				if err := scanner.Err(); err != nil {
					return nil, err
				}
				return nil, errors.New("connection closed")
			}
			return scanner.Bytes(), nil
		},
		writeLine: func(line []byte) error {
			_ = raw.SetWriteDeadline(time.Now().Add(clientWriteTimeout))
			_, err := raw.Write(append(line, '\n'))
			return err
		},
		closer: raw.Close,
	}
}

// encodeJSON leaves <, > and & as they are, since an escaped page could pass the
// broker's 4 MiB read at 2 MiB of HTML (COI-3759).
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (c *conn) write(message frame) error {
	encoded, err := encodeJSON(message)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLine(encoded)
}

func (c *conn) read() (frame, error) {
	line, err := c.readLine()
	if err != nil {
		return frame{}, err
	}
	var message frame
	if err := json.Unmarshal(line, &message); err != nil {
		return frame{}, fmt.Errorf("malformed frame: %w", err)
	}
	return message, nil
}

func (c *conn) Close() error {
	c.outMu.Lock()
	if c.gone != nil {
		select {
		case <-c.gone:
		default:
			close(c.gone)
		}
	}
	c.outMu.Unlock()
	return c.closer()
}

// daemonSocket is keyed by uid rather than HOME, because a session shadow
// moves HOME and every seat on the host must reach the same daemon.
func daemonSocket() string {
	if override := os.Getenv(daemonSocketEnv); override != "" {
		return override
	}
	return defaultDaemonSocket()
}

// defaultDaemonSocket is where the launchd agent's daemon listens, so only a
// caller on it asks launchd to start one.
func defaultDaemonSocket() string {
	return filepath.Join("/tmp", "aterm-"+strconv.Itoa(os.Getuid()), "daemon.sock")
}

// ensureSocketDir refuses a directory another user owns or others can enter,
// since the socket's permission is the whole of local client auth.
func ensureSocketDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || (ok && int(stat.Uid) != os.Getuid()) {
		return fmt.Errorf("%s is not a directory this user owns", dir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is open to other users (%v)", dir, info.Mode().Perm())
	}
	return nil
}

// dialDaemon connects and exchanges hellos. With start set, a daemon that is
// not answering is started and waited for.
func dialDaemon(start bool) (*conn, error) {
	if prefix := daemonExecPrefix(); len(prefix) > 0 {
		return nil, execThroughDaemon(prefix)
	}
	socket := daemonSocket()
	raw, err := net.Dial("unix", socket)
	if err != nil && start {
		if startErr := startDaemon(socket); startErr != nil {
			return nil, startErr
		}
		for waited := time.Duration(0); waited < 5*time.Second; waited += 50 * time.Millisecond {
			if raw, err = net.Dial("unix", socket); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if err != nil {
		return nil, dialFailure(socket, err)
	}
	c := newConn(raw)
	if err := c.greet(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// greet exchanges hellos and keeps what the welcome says the daemon is.
func (c *conn) greet() error {
	if err := c.write(frame{Type: "hello", Format: daemonFormat, Version: version}); err != nil {
		return err
	}
	reply, err := c.read()
	if err != nil {
		return fmt.Errorf("the treehouse daemon did not answer its hello: %w", err)
	}
	if reply.Type != "welcome" || reply.Format != daemonFormat {
		return fmt.Errorf("the treehouse daemon speaks %q, this treehouse speaks %s: %s",
			reply.Format, daemonFormat, reply.Error)
	}
	c.features = reply.Features
	c.peerVersion = reply.Version
	c.peerKind = reply.HostKind
	return nil
}

// daemonStartArgs are extra flags for a daemon a client starts, which a test
// uses to keep it off the host's listeners.
var daemonStartArgs []string

// startDaemon runs this binary's daemon verb detached, logging beside the
// socket. A second start loses the lock race and exits on its own.
func startDaemon(socket string) error {
	if handled, err := startViaLaunchd(socket); handled {
		return err
	}
	dir := filepath.Dir(socket)
	if err := ensureSocketDir(dir); err != nil {
		return fmt.Errorf("prepare the daemon directory: %w", err)
	}
	self, err := runnableSelf()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(dir, "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	command := exec.Command(self, append([]string{"daemon", "--socket", socket}, daemonStartArgs...)...)
	command.Stdout = log
	command.Stderr = log
	command.Dir = "/"
	command.SysProcAttr = detachAttr()
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the treehouse daemon: %w", err)
	}
	go func() { _ = command.Wait() }()
	return nil
}

// request sends one frame and returns the first reply carrying its id.
func (c *conn) request(message frame) (frame, error) {
	if message.ID == "" {
		message.ID = randomID(6)
	}
	if err := c.write(message); err != nil {
		return frame{}, err
	}
	for {
		reply, err := c.read()
		if err != nil {
			return frame{}, err
		}
		if reply.ID != message.ID {
			continue
		}
		if reply.Type == "error" {
			return reply, errors.New(reply.Error)
		}
		return reply, nil
	}
}
