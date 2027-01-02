package main

import (
	"errors"
	"strings"
	"time"
)

// userManagement is the one seam to everything that says who a person is.
// The typing gate stays in the core and judges only Unlocked, so a swap cannot widen it.
type userManagement interface {
	// ProxiedPolicy admits a request a Serve front proxied to the loopback
	// listener. The zero accessPolicy refuses every one.
	ProxiedPolicy() accessPolicy
	// TailnetPolicy admits a peer of the direct tailnet listener on node.
	TailnetPolicy(node tailnetNode) accessPolicy
	// MeshTrust is the peers this daemon dials a mesh link to: the admissible and the named.
	MeshTrust(self func() (tailnetNode, error), named []string) func(tailnetPeerNode) error
	// Admits names who TailnetPolicy lets in, for the listener's startup log line.
	Admits(node tailnetNode) string

	// Unlocked is true when cl has proved it is the owner on this connection.
	Unlocked(cl *client) bool
	// ProofAge is how old cl's user-verified passkey assertion is, and whether that is
	// inside the window a remote shell may open in (COI-6224).
	ProofAge(cl *client) (time.Duration, bool)
	// Standing is whether a passkey and a device key are enrolled, for the
	// welcome and the typing frame.
	Standing(cl *client) (passkey, deviceKey string)
	// DeviceKeyDomain names the store a device key lands in, for the welcome.
	DeviceKeyDomain() string
	// Challenge is the unlock offer a brokered channel's welcome carries, nil for any
	// other connection.
	Challenge(cl *client) *unlockOffer
	// Handles is true for the frames this seam answers, and Frame answers one.
	Handles(frameType string) bool
	Frame(cl *client, message frame) error
	// Disconnected is told when cl's connection ends.
	Disconnected(cl *client)
	// EndUnlock revokes what would restore cl's unlock on a redial.
	EndUnlock(cl *client)
	// PendingApprovals is what waits for an enrolled key, replayed to a new subscriber.
	PendingApprovals() []approvalView
	// HandOff leaves what a graceful stop should pass to the next daemon.
	HandOff()

	// ResumeEnabled and PushEnabled are the welcome's optional features.
	ResumeEnabled() bool
	PushEnabled() bool
	// NotifyAsk wakes subscribed devices for a seat's ask. WatchWaiting does the
	// same for a seat that starts waiting, until done closes.
	NotifyAsk(ask choiceAsk)
	// NotifyPush wakes subscribed devices with a coordinator's notify.
	NotifyPush(payload pushPayload) pushOutcome
	// PushStatus is what the push legs hold now, without sending anything.
	PushStatus() pushStatus
	WatchWaiting(done <-chan struct{}, every time.Duration)
}

// userHost is what user management needs back from the daemon, as functions
// because tests replace the daemon's logf after it is built.
type userHost struct {
	logf           func(string, ...any)
	guard          func(where string)
	views          func() []sessionView
	typingRefusal  func(cl *client, message string) error
	typingStanding func(cl *client) *typingStanding
	// mayPing says whether a role is a coordinator, the only kind that reaches Kai by push.
	mayPing func(role string) bool
	// kind is the host kind, and callers names the processes behind a connection, for the
	// Touch ID gate on a personal host.
	kind    func() hostKind
	callers func(pids []int) string
	// toClients offers a frame to subscribed browsers and the app, for the approval list.
	toClients func(message frame)
}

func (d *daemon) userHost() userHost {
	return userHost{
		logf:           func(format string, args ...any) { d.logf(format, args...) },
		guard:          d.guard,
		views:          d.views,
		typingRefusal:  d.typingRefusal,
		typingStanding: d.typingStanding,
		mayPing:        d.mayPing,
		kind:           d.hostKind,
		callers:        d.callerNames,
		toClients:      d.broadcastWeb,
	}
}

// admissionConfig is who the tailnet listener and a Serve front let in.
type admissionConfig struct {
	tags, owners, origins []string
	siblings              siblingPages
	whois                 func(string) (tailnetPeer, error)
}

// localUsers is user management as the daemon does it today: stores on this
// host's disk, admission by tailscale whois.
type localUsers struct {
	host      userHost
	passkeys  *passkeyStore
	resume    *resumeStore
	push      pushState
	admission admissionConfig
	proxied   accessPolicy
	// brokered judges unlock tokens on channels the Treehouse broker opens, nil when off.
	brokered *brokeredGate
	// brokerEvent tells the broker a seat is waiting, nil when the brokered path is off.
	brokerEvent func(waitEvent)
	// brokerState says what brokerEvent will do with an event of this kind.
	brokerState func(kind string) string
	// brokerEnroll tells the broker of a passkey store change, nil when brokering is off.
	brokerEnroll func(event string, at time.Time)
	// name labels this host in an enrollment push: the Treehouse name, else the host name.
	name string
	// presence raises Touch ID on a personal host. A test swaps it.
	presence func(reason string) error
	// approvals hold actions an enrolled key must sign for, and approveEnrollments sends a
	// personal host's mint there once it holds a key.
	approvals          *approvalStore
	approveEnrollments bool
}

// newLocalUsers is the unconfigured state a daemon starts in: no stored
// passkeys, no resume window, no push, and a Serve front refused.
func newLocalUsers(host userHost) *localUsers {
	return &localUsers{host: host, passkeys: defaultPasskeys(), resume: newResumeStore(),
		presence: func(reason string) error { return touchIDGate(reason) }, approvals: newApprovalStore()}
}

// openLocalUsers reads the stored passkeys and push subscriptions, and applies
// the options. A store that will not load leaves its feature off, as before.
func openLocalUsers(host userHost, options daemonOptions) *localUsers {
	u := newLocalUsers(host)
	u.name = options.Treehouse.Name
	origins := passkeyOrigins(options.AllowOrigins)
	appOrigins, refused := passkeyAppOrigins(options.PasskeyAppOrigins)
	for _, origin := range refused {
		host.logf("passkey app origin %q is not an android:apk-key-hash: origin, so it is ignored", origin)
	}
	var err error
	if options.PasskeysFrom != "" {
		from := options.PasskeysFrom
		if name, ok := strings.CutPrefix(from, ssmFollowPrefix); ok {
			from = followedSSMPath()
			go followSSM(name, from, refreshFollowed(name, from), host.logf)
		}
		if u.passkeys, err = newFollowingStore(from, passkeyRPID, origins, appOrigins...); err != nil {
			host.logf("cannot follow passkeys from %s, so no remote device can type: %v", options.PasskeysFrom, err)
			u.passkeys = defaultPasskeys()
		} else {
			host.logf("following the passkeys published in %s, read-only", options.PasskeysFrom)
		}
	} else if u.passkeys, err = newPasskeyStore(passkeyStatePath(), passkeyRPID, origins, appOrigins...); err != nil {
		host.logf("no stored passkeys, so no remote device can type: %v", err)
		u.passkeys = defaultPasskeys()
	}
	u.approveEnrollments = options.ApproveEnrollments
	u.resume.window, u.resume.untilClose = options.ResumeWindow, options.ResumeUntilClose
	switch {
	case u.resume.untilClose:
		host.logf("a remote device's unlock survives a reconnect until its app closes")
	case u.resume.enabled():
		host.logf("a remote device's unlock survives a reconnect for %s", u.resume.window)
	}
	u.resume.handoffPath = resumeHandoffPath()
	if n, err := u.resume.adoptHandoff(); err != nil {
		host.logf("%v, so each phone unlocks again", err)
	} else if n > 0 {
		host.logf("took %d resume grant(s) from the daemon before this one, so its phones need no new unlock", n)
	}
	if store, err := loadPushStore(pushStatePath()); err != nil {
		host.logf("no stored push subscriptions, so no browser is notified while closed: %v", err)
	} else if err := u.setupPush(options.VAPIDKey, store); err != nil {
		host.logf("no Web Push: %v", err)
	}
	book := &addressBook{read: readTailnetAddresses}
	siblings := siblingPages{addresses: book.get, ports: daemonPagePorts(options)}
	u.admission = admissionConfig{tags: options.AllowTags, owners: options.AllowOwners, origins: options.AllowOrigins, siblings: siblings, whois: tailscaleWhois}
	u.proxied = forwardedPolicy(&nodeReader{read: readTailnetNode}, u.admission.tags, u.admission.owners, u.admission.origins, siblings, u.admission.whois)
	return u
}

func (u *localUsers) ProxiedPolicy() accessPolicy { return u.proxied }

func (u *localUsers) TailnetPolicy(node tailnetNode) accessPolicy {
	a := u.admission
	return tailnetPolicy(node, a.tags, a.owners, a.origins, a.siblings, a.whois)
}

func (u *localUsers) MeshTrust(self func() (tailnetNode, error), named []string) func(tailnetPeerNode) error {
	admission := &whoisAdmission{whois: u.admission.whois, allowTags: u.admission.tags}
	return meshTrust(named, u.admission.siblings.addresses, func(ip string) error {
		node, err := self()
		if err != nil {
			return err
		}
		_, err = admission.judge(ip, admittedOwners(node, u.admission.owners))
		return err
	})
}

func (u *localUsers) Admits(node tailnetNode) string {
	return admitsSummary(node, u.admission.tags, u.admission.owners)
}

func (u *localUsers) Unlocked(cl *client) bool { return cl.asserted }

func (u *localUsers) ProofAge(cl *client) (time.Duration, bool) {
	return remoteProofAge(cl, u.passkeys.now())
}

func (u *localUsers) Standing(cl *client) (passkey, deviceKey string) {
	if cl.brokered {
		return "", ""
	}
	passkey, deviceKey = "unenrolled", "unenrolled"
	if u.passkeys.enrolled() {
		passkey = "enrolled"
	}
	if u.passkeys.deviceKeyEnrolled() {
		deviceKey = "enrolled"
	}
	return passkey, deviceKey
}

func (u *localUsers) DeviceKeyDomain() string { return u.passkeys.deviceKeyDomain() }

func (u *localUsers) Challenge(cl *client) *unlockOffer {
	if !cl.brokered || u.brokered == nil {
		return nil
	}
	return u.brokered.challenge(cl)
}

func (u *localUsers) Handles(frameType string) bool {
	if frameType == "unlock" {
		return true
	}
	switch frameType {
	case "passkey_mint", "passkey_revoke", "passkey_list", "passkey_check", "passkey_enroll_begin", "passkey_enroll_finish", "passkey_assert_begin", "passkey_assert_finish",
		"approvals", "approval_begin", "approval_answer", "approval_request",
		"device_enroll_begin", "device_enroll_finish", "device_assert_begin", "device_assert_finish",
		"resume", "push_key", "push_subscribe", "push_unsubscribe":
		return true
	}
	return false
}

// brokeredAssert are the only passkey frames an unlocked brokered channel runs. The
// assertion is the proof a remote shell asks for beyond the accounts token (COI-6224).
var brokeredAssert = map[string]bool{"passkey_assert_begin": true, "passkey_assert_finish": true}

func (u *localUsers) Frame(cl *client, message frame) error {
	if message.Type == "unlock" {
		return u.brokered.unlockFrame(cl, message)
	}
	if cl.brokered && !(cl.asserted && brokeredAssert[message.Type]) {
		return withExit(exitUsage, errors.New("a brokered channel unlocks with an accounts token, not "+message.Type))
	}
	switch message.Type {
	case "approvals", "approval_begin", "approval_answer", "approval_request":
		return u.approvalFrame(cl, message)
	case "device_enroll_begin", "device_enroll_finish", "device_assert_begin", "device_assert_finish":
		return u.deviceKeyFrames(cl, message)
	case "resume":
		return u.resumeFrame(cl, message)
	case "push_key", "push_subscribe", "push_unsubscribe":
		return u.pushFrame(cl, message)
	}
	return u.passkey(cl, message)
}

func (u *localUsers) Disconnected(cl *client) { u.resume.drop(cl) }

func (u *localUsers) EndUnlock(cl *client) { u.resume.revoke(cl) }

func (u *localUsers) ResumeEnabled() bool { return u.resume.enabled() }

func (u *localUsers) PushEnabled() bool { return u.push.enabled() }

func (u *localUsers) NotifyAsk(ask choiceAsk) {
	if !u.mayPing(askerRole(ask)) {
		return
	}
	if u.brokerEvent != nil {
		u.brokerEvent(waitEvent{Kind: "ask", Session: ask.Session, Identity: askerName(ask), Question: ask.Question})
	}
	u.pushAsk(ask)
}

func (u *localUsers) NotifyPush(payload pushPayload) pushOutcome {
	out := pushOutcome{Broker: brokerOff}
	// A phone behind the broker has no subscription here.
	if u.brokerEvent != nil {
		out.Broker = brokerSent
		if u.brokerState != nil {
			out.Broker = u.brokerState(payload.Kind)
		}
		u.brokerEvent(waitEvent{Kind: payload.Kind, Session: payload.Session, Role: payload.Role, Identity: payload.Identity,
			Title: payload.Title, Body: payload.Body, Page: payload.Page, Note: payload.Note})
	}
	out.Push = u.pushWaiting(payload)
	return out
}

func (u *localUsers) WatchWaiting(done <-chan struct{}, every time.Duration) {
	u.watchWaiting(done, every)
}
