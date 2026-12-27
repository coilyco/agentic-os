package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

// presenceStub records each Touch ID reason and answers with err.
type presenceStub struct {
	mu      sync.Mutex
	reasons []string
	err     error
}

func (p *presenceStub) prompt(reason string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reasons = append(p.reasons, reason)
	return p.err
}

func (p *presenceStub) asked() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.reasons...)
}

func personalDaemon(t *testing.T, answer error) (*daemon, *presenceStub) {
	t.Helper()
	d, _ := wsDaemon(t)
	d.host.kind = hostPersonal
	d.local().name = "test-mac"
	stub := &presenceStub{err: answer}
	d.local().presence = stub.prompt
	return d, stub
}

func TestAPersonalHostMintsAndRevokesOnlyAfterTouchIDPasses(t *testing.T) {
	d, stub := personalDaemon(t, errors.New("Canceled by user. (-2)"))
	terminal := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
	nextFrame(t, terminal, "welcome")
	for _, kind := range []string{"passkey_mint", "passkey_revoke"} {
		reply, err := terminal.request(frame{Type: kind})
		if err == nil || reply.Reason != reasonPresenceRefused {
			t.Fatalf("%s without Touch ID should be refused as %s: %+v, %v", kind, reasonPresenceRefused, reply, err)
		}
	}
	if d.local().passkeys.code != "" {
		t.Fatal("a refused Touch ID minted a code")
	}
	asked := stub.asked()
	if len(asked) != 2 || !strings.Contains(asked[0], "mint a code") || !strings.Contains(asked[1], "forget every passkey") {
		t.Fatalf("each refusal should follow its own prompt: %q", asked)
	}
	for _, reason := range asked {
		if !strings.Contains(reason, "test-mac") || !strings.Contains(reason, "(pid "+strconv.Itoa(os.Getpid())+")") {
			t.Errorf("the prompt should name the host and the asking process: %q", reason)
		}
	}

	stub.mu.Lock()
	stub.err = nil
	stub.mu.Unlock()
	if reply, err := terminal.request(frame{Type: "passkey_mint"}); err != nil || reply.Type != "passkey_minted" {
		t.Fatalf("a passing Touch ID should mint: %+v, %v", reply, err)
	}
}

// An orphan passes the process walk (COI-4005). On a personal host it meets a Touch ID
// prompt naming it instead, read from the real process table.
func TestAnOrphanOfASessionCannotMintOnAPersonalHostWithoutTouchID(t *testing.T) {
	d, stub := personalDaemon(t, errors.New("Canceled by user. (-2)"))
	orphanFile := filepath.Join(t.TempDir(), "orphan")
	s, err := startPTYSession(d, "scientist-evie", frame{Role: "scientist", Identity: "Evie", Seat: "codex",
		Argv: []string{"/bin/sh", "-c", "sh -c 'sleep 60 >/dev/null 2>&1 & echo $! > " + orphanFile + "'; echo READY; cat"},
		Env:  os.Environ(), Cwd: "/"})
	if err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	d.sessions[s.name] = s
	d.mu.Unlock()
	s.watch()
	endOnCleanup(t, s)
	orphan := 0
	for range 100 {
		raw, _ := os.ReadFile(orphanFile)
		if orphan, _ = strconv.Atoi(strings.TrimSpace(string(raw))); orphan > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if orphan == 0 {
		t.Fatal("the session never started its orphan")
	}
	t.Cleanup(func() {
		if p, err := os.FindProcess(orphan); err == nil {
			_ = p.Kill()
		}
	})
	time.Sleep(200 * time.Millisecond)
	if d.descender(d.sessionRoots())(orphan) {
		t.Skip("the orphan was not reparented here, so the walk would have caught it anyway")
	}
	seat := pipeClient(t, d, peerStanding{pids: []int{orphan}})
	nextFrame(t, seat, "welcome")
	if reply, err := seat.request(frame{Type: "passkey_mint"}); err == nil || reply.Reason != reasonPresenceRefused {
		t.Fatalf("the orphan should meet Touch ID and be refused: %+v, %v", reply, err)
	}
	if d.local().passkeys.code != "" {
		t.Fatal("the orphan minted a code")
	}
	if asked := stub.asked(); len(asked) != 1 || !strings.Contains(asked[0], "sleep (pid "+strconv.Itoa(orphan)+")") {
		t.Fatalf("the prompt should name the orphan by its command and pid: %q", asked)
	}
}

func TestAServerMintsNoCodeAndKeepsTheProcessWalkForRevoke(t *testing.T) {
	for _, kind := range []hostKind{hostDurable, hostEphemeral} {
		d, stub := personalDaemon(t, nil)
		d.host.kind = kind
		terminal := pipeClient(t, d, peerStanding{pids: []int{os.Getpid()}})
		nextFrame(t, terminal, "welcome")
		reply, err := terminal.request(frame{Type: "passkey_mint"})
		if err == nil || reply.Reason != reasonMintOff || reply.Type == "passkey_minted" {
			t.Fatalf("%s: a terminal outside every session mints no code on a server: %+v, %v", kind, reply, err)
		}
		if d.local().passkeys.code != "" {
			t.Fatalf("%s: a refused mint left a code", kind)
		}
		if reply, err := terminal.request(frame{Type: "passkey_revoke"}); err != nil {
			t.Fatalf("%s: revoke keeps the process walk on a server: %+v, %v", kind, reply, err)
		}
		if asked := stub.asked(); len(asked) != 0 {
			t.Fatalf("%s: a server should raise no Touch ID prompt: %q", kind, asked)
		}
	}
}

func TestABrowserCannotMintEvenOnAPersonalHost(t *testing.T) {
	d, stub := personalDaemon(t, nil)
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	nextFrame(t, device, "welcome")
	if reply, err := device.request(frame{Type: "passkey_mint"}); err == nil || reply.Type == "passkey_minted" {
		t.Fatalf("a browser should be refused before any prompt: %+v, %v", reply, err)
	}
	if asked := stub.asked(); len(asked) != 0 {
		t.Fatalf("a browser should not reach Touch ID: %q", asked)
	}
}

// The real script, run with no interaction allowed, fails through the framework at once
// and shows nothing on screen.
func TestTheTouchIDScriptReachesLocalAuthenticationWithoutAPrompt(t *testing.T) {
	if runtime.GOOS != "darwin" {
		if err := touchIDPrompt("test", true); !errors.Is(err, errNoTouchID) {
			t.Fatalf("a host with no Touch ID should say so: %v", err)
		}
		return
	}
	err := touchIDPrompt("check the treehouse test bridge", true)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "interaction") {
		t.Fatalf("no interaction allowed should refuse with the framework's reason: %v", err)
	}
}

// Nothing is published unless a parameter is named, on every host kind, since SSM
// replication is cut.
func TestAnEnrollPublishesOnlyWhenTheParameterIsNamed(t *testing.T) {
	t.Setenv("ATERM_PASSKEYS_SSM", "")
	os.Unsetenv("ATERM_PASSKEYS_SSM")
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--passkeys-ssm", "/x/passkeys"}, "/x/passkeys"},
		{[]string{"--passkeys-ssm", "/x/passkeys", "--no-publish"}, ""},
		{[]string{"--passkeys-ssm", "off"}, ""},
	}
	for _, c := range cases {
		var got string
		cmd := &cli.Command{
			Name:  "enroll",
			Flags: []cli.Flag{passkeysSSMFlag(), &cli.BoolFlag{Name: "no-publish"}},
			Action: func(_ context.Context, cmd *cli.Command) error {
				got = publishTarget(cmd)
				return nil
			},
		}
		if err := cmd.Run(context.Background(), append([]string{"enroll"}, c.args...)); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("args %q: publish to %q, want %q", c.args, got, c.want)
		}
	}
}
