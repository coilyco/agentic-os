package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// What each CLI prints, taken from its own source: aws-cli 2.37.5 PrintOnlyHandler and
// Google Cloud SDK 569.0.0 oauth flow. No real login is ever run here.
const (
	awsDeviceText = "Browser will not be automatically opened.\nPlease visit the following URL:\n\n" +
		"https://d-1234567890.awsapps.com/start/#/device\n\nThen enter the code:\n\nWXYZ-QRST\n\n" +
		"Alternatively, you may visit the following URL which will autofill the code upon loading:\n" +
		"https://d-1234567890.awsapps.com/start/#/device?user_code=WXYZ-QRST\n"
	awsLink    = "https://d-1234567890.awsapps.com/start/#/device?user_code=WXYZ-QRST"
	googleText = "Go to the following link in your browser, and complete the sign-in prompts:\n\n" +
		"    https://accounts.google.com/o/oauth2/auth?client_id=abc&state=xyz\n\n" +
		"Once finished, enter the verification code provided in your browser: "
	googleSignIn = "https://accounts.google.com/o/oauth2/auth?client_id=abc&state=xyz"
	googleCode   = "4/0AbCdEfGh-ijkl_mnop"
	// Claude Code 2.1.358 `auth login` with no tty. Its prompt has no newline.
	claudeText = "Opening browser to sign in\u2026\nIf the browser didn't open, visit:\n" +
		"https://claude.ai/oauth/authorize?code=true&client_id=abc&state=xyz\nPaste code here if prompted > "
	claudeSignIn = "https://claude.ai/oauth/authorize?code=true&client_id=abc&state=xyz"
	claudeCode   = "AbCd_1234-efGh#xyZ_789"
)

// loginFakes puts a stand-in aws and gcloud on PATH and returns where they write.
func loginFakes(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"aws.txt": awsDeviceText, "google.txt": googleText,
		"claude.txt": claudeText, "config": "[sso-session main]\nsso_region = us-east-1\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scripts := map[string]string{
		// gcloud reads one code from stdin, and fails on any but the right one.
		"gcloud": "printf '%s' \"$*\" > \"$D/gcloud.args\"\ncat \"$D/google.txt\" >&2\nread -r code\n" +
			"[ \"$code\" = '" + googleCode + "' ] && exit 0\necho 'ERROR: invalid_grant see https://accounts.google.com/why' >&2\nexit 1\n",
		// claude reads one code from stdin, and notes the config dir it signs in under.
		"claude": "printf '%s' \"$*\" > \"$D/claude.args\"\nprintf '%s' \"$CLAUDE_CONFIG_DIR\" > \"$D/claude.dir\"\n" +
			"printf '%s' \"$(cat \"$D/claude.txt\")\"\nread -r code\n[ \"$code\" = '" + claudeCode + "' ] && exit 0\n" +
			"echo \"Couldn't log in: That code wasn't accepted. Sign in again to get a new code.\" >&2\nexit 1\n",
		// aws waits until the test says the person approved.
		"aws": "printf '%s' \"$*\" > \"$D/aws.args\"\ncat \"$D/aws.txt\"\nwhile [ ! -e \"$D/approved\" ]; do sleep 0.05; done\n",
	}
	for name, body := range scripts {
		script := "#!/bin/sh\nD='" + dir + "'\n" + body
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(dir, "config"))
	return dir
}

type loginRig struct {
	*enrollPushRig
	dir, token   string
	person, seat *conn
}

// newLoginRig is a daemon with one seat, a connection from inside it, and the person's.
func newLoginRig(t *testing.T) *loginRig {
	t.Helper()
	r := &loginRig{dir: loginFakes(t), enrollPushRig: newEnrollPushRig(t, true)}
	person := func() *conn {
		c := pipeClient(t, r.d, peerStanding{pids: []int{os.Getpid()}})
		nextFrame(t, c, "welcome")
		return c
	}
	spawner := &testClient{t: t, c: person()}
	spawner.spawn("scientist-evie", "scientist", "Evie", `echo PID=$$; echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	r.token = spawner.token()
	_, rest, _ := strings.Cut(spawner.output.String(), "PID=")
	line, _, _ := strings.Cut(rest, "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("the seat's pid %q: %v", line, err)
	}
	r.seat = pipeClient(t, r.d, peerStanding{pids: []int{pid}})
	r.seat.features = nextFrame(t, r.seat, "welcome").Features
	r.person = person()
	if _, err := r.person.request(frame{Type: "subscribe", Channel: "sessions"}); err != nil {
		t.Fatal(err)
	}
	return r
}

// pushed waits for one push with that tag, and checks the session it names.
func (r *loginRig) pushed(t *testing.T, tag, session string) {
	t.Helper()
	for range 200 {
		r.mu.Lock()
		at := slices.IndexFunc(r.payloads, func(p pushPayload) bool { return p.Tag == tag })
		found := pushPayload{}
		if at >= 0 {
			found = r.payloads[at]
		}
		r.mu.Unlock()
		if at >= 0 {
			if found.Session != session {
				t.Fatalf("the %s push names %q, want %q", tag, found.Session, session)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no push tagged %s", tag)
}

// say writes a frame and awaits no reply, since a wait drops the pushes ahead of it.
func say(t *testing.T, c *conn, message frame) {
	t.Helper()
	if err := c.write(message); err != nil {
		t.Fatal(err)
	}
}

// awaitLogin reads the person's pushes until the provider's login is in that state.
func awaitLogin(t *testing.T, c *conn, provider, state string) loginView {
	t.Helper()
	for {
		view, ok := loginOf(nextFrame(t, c, "logins").Logins, provider)
		if ok && view.State == state {
			return view
		}
		if ok && view.State == loginFailed {
			t.Fatalf("the %s login failed: %s", provider, view.Error)
		}
	}
}

func TestAGcloudLoginIsFinishedByThePersonWithACodeNoSeatSees(t *testing.T) {
	r := newLoginRig(t)
	reply, err := r.seat.request(frame{Type: "login_start", Provider: "gcloud", Token: r.token})
	if err != nil {
		t.Fatalf("a seat could not ask for a login: %v", err)
	}
	started, _ := loginOf(reply.Logins, "gcloud")
	waiting := awaitLogin(t, r.person, "gcloud", loginWaiting)
	if ping := nextFrame(t, r.person, "notify").Notify; ping == nil || ping.Session != "scientist-evie" || ping.Title != "Google Cloud sign-in needed" {
		t.Fatalf("an attached app was told %+v", ping)
	}
	if waiting.ID != started.ID || waiting.URL != googleSignIn || !waiting.NeedsCode || waiting.Seat != "scientist-evie" {
		t.Fatalf("the person's view = %+v", waiting)
	}
	seen, err := r.seat.request(frame{Type: "logins"})
	if view, _ := loginOf(seen.Logins, "gcloud"); err != nil || view.State != loginWaiting || view.URL != "" || view.UserCode != "" {
		t.Fatalf("a seat read %+v, %v, want no link and no code", view, err)
	}
	// A second ask joins the first, so the person is pinged once.
	again, err := r.seat.request(frame{Type: "login_start", Provider: "gcloud", Token: r.token})
	if view, _ := loginOf(again.Logins, "gcloud"); err != nil || view.ID != started.ID {
		t.Fatalf("a second ask = %+v, %v, want the same login", view, err)
	}
	for _, kind := range []string{"login_code", "login_cancel"} {
		refused, err := r.seat.request(frame{Type: kind, LoginID: waiting.ID, LoginCode: googleCode})
		if err == nil || refused.Reason != reasonSessionDescendant {
			t.Fatalf("a seat's %s = %+v, %v, want refused as inside a session", kind, refused, err)
		}
	}
	if refused, err := r.person.request(frame{Type: "login_code", LoginID: waiting.ID, LoginCode: "two words; rm"}); err == nil || refused.Reason != reasonBadText {
		t.Fatalf("a code with a space = %+v, %v", refused, err)
	}
	say(t, r.person, frame{Type: "login_code", LoginID: waiting.ID, LoginCode: "  " + googleCode + " "})
	done := awaitLogin(t, r.person, "gcloud", loginDone)
	if done.URL != "" {
		t.Fatalf("a finished login still holds its link: %+v", done)
	}
	if args, _ := os.ReadFile(filepath.Join(r.dir, "gcloud.args")); string(args) != "auth login --no-launch-browser --update-adc" {
		t.Fatalf("gcloud ran with %q", args)
	}
	if refused, err := r.seat.request(frame{Type: "login_start", Provider: "gcloud", Token: r.token}); err == nil || refused.Reason != reasonTooSoon {
		t.Fatalf("an ask right after = %+v, %v, want too soon", refused, err)
	}

	time.Sleep(200 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	pings := slices.DeleteFunc(slices.Clone(r.payloads), func(p pushPayload) bool { return p.Tag != "treehouse-login-gcloud" })
	if len(pings) != 1 || pings[0].Kind != "notify" || pings[0].Title != "Google Cloud sign-in needed" || pings[0].Session != "scientist-evie" {
		t.Fatalf("the pings = %+v", pings)
	}
	said := strings.Join(r.logs, "\n")
	for _, private := range []string{googleCode, "accounts.google.com"} {
		if strings.Contains(said, private) || strings.Contains(pings[0].Body, private) {
			t.Fatalf("%q reached the log or the push:\n%s", private, said)
		}
	}
}

func TestAnAWSLoginFinishesWithNothingSentBack(t *testing.T) {
	r := newLoginRig(t)
	if _, err := r.seat.request(frame{Type: "login_start", Provider: "aws", Token: r.token}); err != nil {
		t.Fatal(err)
	}
	waiting := awaitLogin(t, r.person, "aws", loginWaiting)
	if waiting.URL != awsLink || waiting.UserCode != "WXYZ-QRST" || waiting.NeedsCode {
		t.Fatalf("the person's view = %+v", waiting)
	}
	if err := os.WriteFile(filepath.Join(r.dir, "approved"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	awaitLogin(t, r.person, "aws", loginDone)
	if args, _ := os.ReadFile(filepath.Join(r.dir, "aws.args")); string(args) != "sso login --use-device-code --no-browser --sso-session main" {
		t.Fatalf("aws ran with %q", args)
	}
}

func TestAFailedOrCancelledLoginSaysWhyWithNoLink(t *testing.T) {
	r := newLoginRig(t)
	say(t, r.person, frame{Type: "login_start", Provider: "gcloud"})
	waiting := awaitLogin(t, r.person, "gcloud", loginWaiting)
	say(t, r.person, frame{Type: "login_code", LoginID: waiting.ID, LoginCode: "wrong-code-here"})
	failed := awaitLogin(t, r.person, "gcloud", loginFailed)
	if failed.Error != "the sign-in command failed: ERROR: invalid_grant see (link)" {
		t.Fatalf("the failure reads %q", failed.Error)
	}

	say(t, r.person, frame{Type: "login_start", Provider: "aws"})
	waiting = awaitLogin(t, r.person, "aws", loginWaiting)
	// No seat asked, and the broker still needs the push to name a session.
	r.pushed(t, "treehouse-login-aws", "login-aws")
	say(t, r.person, frame{Type: "login_cancel", LoginID: waiting.ID})
	for {
		view, ok := loginOf(nextFrame(t, r.person, "logins").Logins, "aws")
		if ok && view.State == loginFailed {
			if view.Error != "cancelled" {
				t.Fatalf("a cancelled login reads %q", view.Error)
			}
			return
		}
	}
}

func TestTheLoginVerbWaitsForTheSignInAndPrintsNoLinkInASeat(t *testing.T) {
	r := newLoginRig(t)
	said := &bytes.Buffer{}
	ended := make(chan error, 1)
	go func() {
		ended <- runLogin(context.Background(), r.seat, frame{Type: "login_start", Provider: "aws", Token: r.token}, true, 50*time.Millisecond, said)
	}()
	awaitLogin(t, r.person, "aws", loginWaiting)
	select {
	case err := <-ended:
		t.Fatalf("the verb returned before the person approved: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := os.WriteFile(filepath.Join(r.dir, "approved"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("the verb: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the verb never returned")
	}
	if out := said.String(); !strings.Contains(out, "AWS is signed in.") || strings.Contains(out, "https://") || strings.Contains(out, "WXYZ") {
		t.Fatalf("a seat's terminal shows:\n%s", out)
	}
}

func TestALoginLinkIsReadOnlyWholeAndOnlyOnTheProvidersHosts(t *testing.T) {
	aws, google := loginProviders["aws"], loginProviders["gcloud"]
	for _, half := range []string{awsDeviceText[:len(awsDeviceText)-1], awsDeviceText[:120]} {
		if _, _, ready := aws.read(half); ready {
			t.Fatalf("aws read a half-written link from %q", half)
		}
	}
	if link, code, ready := aws.read(awsDeviceText); !ready || link != awsLink || code != "WXYZ-QRST" {
		t.Fatalf("aws read %q %q %v", link, code, ready)
	}
	if _, _, ready := google.read("    https://accounts.google.com/o/oauth2/auth?cli"); ready {
		t.Fatal("gcloud read a half-written link")
	}
	for _, bad := range []string{"https://accounts.google.com.example.net/o", "http://accounts.google.com/o", "https://x@accounts.google.com/o", "https://accounts.google.com:8443/o"} {
		if google.allows(bad) {
			t.Errorf("gcloud allows %q", bad)
		}
	}
	for _, bad := range []string{"https://awsapps.com.example.net/start", "https://evilawsapps.com/start"} {
		if aws.allows(bad) {
			t.Errorf("aws allows %q", bad)
		}
	}
}

func TestTheSSOSessionIsTheOnlyOneOrTheOneNamed(t *testing.T) {
	two := []byte("[profile a]\nsso_session = one\n[sso-session one]\n[sso-session two]\n")
	for _, test := range []struct {
		config       []byte
		wanted, want string
	}{
		{[]byte("[sso-session default]\n"), "", "default"},
		{two, "two", "two"},
		{two, "", ""},
		{two, "three", ""},
		{[]byte("[default]\nregion = us-east-1\n"), "", ""},
	} {
		got, err := pickSSOSession(test.config, test.wanted)
		if got != test.want || (err == nil) != (test.want != "") {
			t.Errorf("pickSSOSession(%q, %q) = %q, %v", test.config, test.wanted, got, err)
		}
	}
}

func TestAClaudeLoginRenewsTheSeatsSharedLoginWithTheCodeFromTheCard(t *testing.T) {
	r := newLoginRig(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	// A daemon started under some other config dir must still renew the seats' login.
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "elsewhere"))
	if _, err := r.seat.request(frame{Type: "login_start", Provider: "claude", Token: r.token}); err != nil {
		t.Fatalf("a seat could not ask for a login: %v", err)
	}
	waiting := awaitLogin(t, r.person, "claude", loginWaiting)
	if waiting.URL != claudeSignIn || !waiting.NeedsCode || waiting.Title != "Claude Code" || waiting.UserCode != "" {
		t.Fatalf("the person's view = %+v", waiting)
	}
	r.pushed(t, "treehouse-login-claude", "scientist-evie")
	seen, err := r.seat.request(frame{Type: "logins"})
	if view, _ := loginOf(seen.Logins, "claude"); err != nil || view.URL != "" {
		t.Fatalf("a seat read %+v, %v, want no link", view, err)
	}
	if refused, err := r.person.request(frame{Type: "login_code", LoginID: waiting.ID, LoginCode: "two words; rm"}); err == nil || refused.Reason != reasonBadText {
		t.Fatalf("a code with a space = %+v, %v", refused, err)
	}
	say(t, r.person, frame{Type: "login_code", LoginID: waiting.ID, LoginCode: " " + claudeCode + " "})
	awaitLogin(t, r.person, "claude", loginDone)
	if args, _ := os.ReadFile(filepath.Join(r.dir, "claude.args")); string(args) != "auth login" {
		t.Fatalf("claude ran with %q", args)
	}
	if dir, _ := os.ReadFile(filepath.Join(r.dir, "claude.dir")); string(dir) != filepath.Join(home, ".claude-seats") {
		t.Fatalf("claude renewed the login in %q, want the seats' shared dir", dir)
	}
	time.Sleep(200 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	if said := strings.Join(r.logs, "\n"); strings.Contains(said, claudeCode) || strings.Contains(said, "claude.ai") {
		t.Fatalf("the code or link reached the log:\n%s", said)
	}
}

func TestAWrongClaudeCodeFailsTheLoginWithNoLink(t *testing.T) {
	r := newLoginRig(t)
	t.Setenv("HOME", t.TempDir())
	say(t, r.person, frame{Type: "login_start", Provider: "claude"})
	waiting := awaitLogin(t, r.person, "claude", loginWaiting)
	say(t, r.person, frame{Type: "login_code", LoginID: waiting.ID, LoginCode: "wrong-code-here#state"})
	if failed := awaitLogin(t, r.person, "claude", loginFailed); failed.Error != "the sign-in command failed: Couldn't log in: That code wasn't accepted. Sign in again to get a new code." || failed.URL != "" {
		t.Fatalf("the failure = %+v", failed)
	}
}

func TestAClaudeLoginLinkIsReadWholeAndOnlyFromClaudeHosts(t *testing.T) {
	claude := loginProviders["claude"]
	for _, half := range []string{claudeText[:80], "If the browser didn't open, visit:\nhttps://claude.ai/oauth/auth"} {
		if _, _, ready := claude.read(half); ready {
			t.Fatalf("claude read a half-written link from %q", half)
		}
	}
	if link, code, ready := claude.read(claudeText); !ready || link != claudeSignIn || code != "" {
		t.Fatalf("claude read %q %q %v", link, code, ready)
	}
	if _, _, ready := claude.read("If the browser didn't open, visit:\nhttps://claude.ai.example.net/x\n"); ready {
		t.Fatal("claude read a link off its hosts")
	}
	for _, bad := range []string{"https://claude.ai.example.net/x", "http://claude.ai/x", "https://x@claude.ai/x", "https://evilclaude.ai/x"} {
		if claude.allows(bad) {
			t.Errorf("claude allows %q", bad)
		}
	}
}

func TestTheClaudeCLIIsFoundUnderTheHomesLocalBinWhenThePathLacksIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	if _, err := loginProviders["claude"].find(); err == nil {
		t.Fatal("found claude with nothing installed")
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := loginProviders["claude"].find(); err != nil || got != filepath.Join(bin, "claude") {
		t.Fatalf("find = %q, %v", got, err)
	}
	if _, err := loginProviders["gcloud"].find(); err == nil {
		t.Fatal("gcloud was looked for under .local/bin")
	}
}
