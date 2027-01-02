package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeSlider answers /effort as claude 2.1.358 does: a slider, arrows that clamp, `s`
// for this session only, and Enter for a save. It is bash for its array. Starts at high.
const fakeSlider = `printf '\033[?2004h'; stty raw -echo; echo TOKEN=$ATERM_SESSION_TOKEN; echo READY
levels=(low medium high xhigh max); pos=2; state=""; open=0; line=""
while IFS= read -rsn1 c; do
  case "$state" in
    esc) if [ "$c" = "[" ]; then state=csi; else state=""; fi; continue;;
    csi) case "$c" in
           D) [ $pos -gt 0 ] && pos=$((pos-1));;
           C) [ $pos -lt 4 ] && pos=$((pos+1));;
         esac; state=""; continue;;
  esac
  if [ "$c" = $'\033' ]; then state=esc; continue; fi
  if [ $open = 1 ]; then
    case "$c" in
      s) open=0; printf 'Set effort level to %s (this session only): x\r\n' "${levels[$pos]}";;
      "") open=0; printf 'Set effort level to %s (saved as default): x\r\n' "${levels[$pos]}";;
    esac
    continue
  fi
  if [ -z "$c" ]; then
    if [ "$line" = "/effort" ]; then open=1; printf 'enter to save, s to use this session only\r\n'; fi
    line=""
  else line="$line$c"; fi
done`

// effortRig is a clear rig whose seats draw a slider.
type effortRig struct{ *clearRig }

func newEffortRig(t *testing.T) *effortRig {
	t.Helper()
	return &effortRig{clearRig: newClearRig(t)}
}

// seat opens a fake claude named name, and returns the token it holds.
func (r *effortRig) seat(name, role string) string {
	r.t.Helper()
	script := filepath.Join(r.t.TempDir(), "slider.sh")
	if err := os.WriteFile(script, []byte(fakeSlider), 0o600); err != nil {
		r.t.Fatal(err)
	}
	client := dialTest(r.t)
	client.spawnSeat(name, role, "Imp", "claude", "exec bash "+script)
	if _, err := client.c.request(frame{Type: "attach", Session: name, Replay: true}); err != nil {
		r.t.Fatalf("attach: %v", err)
	}
	client.until("READY")
	token := client.token()
	r.settle(name)
	return token
}

func (r *effortRig) set(token, target, level string, self bool) (frame, error) {
	r.t.Helper()
	if token != "" && !self {
		if _, err := r.tc.c.request(frame{Type: "list", Token: token}); err != nil {
			r.t.Fatalf("list as the caller: %v", err)
		}
	}
	return r.tc.c.request(frame{Type: "effort", Token: token, Target: target, Effort: level, Self: self})
}

func TestEffortKeysClampToLowThenStepToTheLevel(t *testing.T) {
	for index, level := range effortLevels {
		keys := effortKeys(level)
		if got := slices.Index(keys, keyRight); (got == -1 && index != 0) || strings.Count(strings.Join(keys, ""), keyRight) != index {
			t.Errorf("%s needs %d steps right, keys %q", level, index, keys)
		}
		if strings.Count(strings.Join(keys, ""), keyLeft) < len(effortLevels)-1 {
			t.Errorf("%s must clamp to low first, keys %q", level, keys)
		}
	}
}

func TestCheckEffortNamesWhatItRefuses(t *testing.T) {
	for _, c := range []struct{ seat, level, want string }{
		{"claude", "turbo", "want one of low, medium, high, xhigh, max"},
		{"codex", "high", "codex harness takes no effort level"},
		{"goose", "high", "goose harness takes no effort level"},
		{"opencode", "low", "opencode harness takes no effort level"},
	} {
		if err := checkEffort(c.seat, c.level); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: want %q, got %v", c.seat, c.level, c.want, err)
		}
	}
	for _, seat := range []string{"", "claude"} {
		if err := checkEffort(seat, "xhigh"); err != nil {
			t.Errorf("seat %q takes xhigh: %v", seat, err)
		}
	}
}

func TestLaunchEffortJoinsTheHarnessArguments(t *testing.T) {
	got, err := withLaunchEffort("claude", "xhigh", []string{"--verbose"})
	if err != nil || strings.Join(got, " ") != "--effort xhigh --verbose" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := withLaunchEffort("codex", "xhigh", nil); err == nil || !strings.Contains(err.Error(), "takes no effort level") {
		t.Fatalf("a codex launch must refuse, not drop the flag: %v", err)
	}
	if _, err := withLaunchEffort("claude", "xhigh", []string{"--effort", "low"}); err == nil || !strings.Contains(err.Error(), "named twice") {
		t.Fatalf("two levels must refuse: %v", err)
	}
	if got := strings.Join(launchRoleArgs("scientist", "claude", "--effort", "max"), " "); got != "--headless --effort max scientist claude" {
		t.Fatalf("the level goes before the positionals: %q", got)
	}
}

func TestEffortSetsASeatSessionOnlyForKaiAndTheDirector(t *testing.T) {
	rig := newEffortRig(t)
	for _, c := range []struct{ who, token, level string }{{"the operator's client", "", "xhigh"}, {"the director", rig.director, "max"}, {"the operator's client", "", "low"}} {
		name := "effort-target"
		rig.seat(name, "frontend-eng")
		reply, err := rig.set(c.token, name, c.level, false)
		if err != nil || reply.Type != "effort_set" || reply.Effort != c.level || reply.Session != name {
			t.Fatalf("%s to %s: %+v %v", c.who, c.level, reply, err)
		}
		status, err := sessionStatusOf(name, 30)
		if err != nil || !strings.Contains(strings.Join(status.Screen, "\n"), "Set effort level to "+c.level+" (this session only)") {
			t.Fatalf("%s: the seat's own answer must read session only: %v\n%s", c.level, err, strings.Join(status.Screen, "\n"))
		}
		if strings.Contains(strings.Join(status.Screen, "\n"), "saved as default") {
			t.Fatalf("a save would reach every seat's settings: %v", status.Screen)
		}
		_, _ = rig.tc.c.request(frame{Type: "close", Target: name, Force: true})
	}
}

func TestEffortSelfNeedsOnlyTheSeatsOwnToken(t *testing.T) {
	rig := newEffortRig(t)
	token := rig.seat("effort-self", "frontend-eng")
	reply, err := rig.set(token, "", "xhigh", true)
	if err != nil || reply.Session != "effort-self" || reply.Effort != "xhigh" {
		t.Fatalf("a peer role may set its own: %+v %v", reply, err)
	}
	if _, err := rig.set("", "", "xhigh", true); err == nil || !strings.Contains(err.Error(), "needs a seat") {
		t.Fatalf("self with no token must refuse: %v", err)
	}
}

func TestEffortLeavesEveryOtherSeatAlone(t *testing.T) {
	rig := newEffortRig(t)
	token := rig.seat("effort-first", "frontend-eng")
	rig.seat("effort-second", "frontend-eng")
	if _, err := rig.set(token, "", "max", true); err != nil {
		t.Fatal(err)
	}
	second, err := sessionStatusOf("effort-second", 30)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(second.Screen, "\n"), "Set effort level") {
		t.Fatalf("the second seat was typed into: %v", second.Screen)
	}
}

func TestEffortRefusesWhoMayNotAndWhatItMustNot(t *testing.T) {
	rig := newEffortRig(t)
	rig.seat("effort-target", "frontend-eng")
	rig.target("effort-codex", "codex", rawEcho)
	rig.target("effort-prompt", "claude", `printf '\033[?2004h'; stty raw -echo; echo READY; printf 'Do you want to proceed?\r\n1. Yes\r\nEsc to cancel\r\n'; exec cat -v`)
	waitFor(t, "a prompt state", 8*time.Second, func() bool {
		status, err := sessionStatusOf("effort-prompt", 0)
		return err == nil && status.State == statePrompt
	})
	cases := []struct {
		name, token, target, level string
		want                       string
	}{
		{"a peer of another role setting another seat", rig.peer, "effort-target", "high", "may set only its own"},
		{"a level claude has not got", "", "effort-target", "turbo", "want one of"},
		{"a harness with no effort", "", "effort-codex", "high", "takes no effort level"},
		{"a seat on a prompt", "", "effort-prompt", "high", "sits on a prompt"},
		{"an unknown target", "", "nobody-here", "high", "no live session"},
	}
	for _, c := range cases {
		if _, err := rig.set(c.token, c.target, c.level, false); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal naming %q, got %v", c.name, c.want, err)
		}
	}
}

func TestEffortThatClaudeDoesNotConfirmIsAnErrorNotASuccess(t *testing.T) {
	earlier := effortWait
	t.Cleanup(func() { effortWait = earlier })
	effortWait = 1500 * time.Millisecond
	rig := newEffortRig(t)
	rig.target("effort-mute", "claude", rawEcho)
	rig.settle("effort-mute")
	if _, err := rig.set("", "effort-mute", "high", false); err == nil || !strings.Contains(err.Error(), "drew no /effort slider") {
		t.Fatalf("a seat that draws no slider must fail: %v", err)
	}
}

func TestEffortRespectsKaisDraft(t *testing.T) {
	rig := newEffortRig(t)
	target := rig.target("effort-draft", "claude", rawEcho)
	rig.settle("effort-draft")
	if err := target.c.write(frame{Type: "input", Session: "effort-draft", Data: []byte("half a thought")}); err != nil {
		t.Fatal(err)
	}
	target.until("half a thought")
	waitFor(t, "the draft to register", 5*time.Second, func() bool {
		status, _ := sessionStatusOf("effort-draft", 0)
		return status.Drafted
	})
	if _, err := rig.set("", "effort-draft", "high", false); err == nil || !strings.Contains(err.Error(), "draft") {
		t.Fatalf("a held draft must refuse: %v", err)
	}
}

// A send that names a level opens the seat through the level-carrying launch, and a send
// that names none keeps the role's own.
func TestSendNewCarriesItsEffortToTheLaunch(t *testing.T) {
	testDaemon(t)
	sender := dialTest(t)
	sender.spawn("eng-platform-beetle-ox", "eng-platform", "Beetle-Ox", `echo TOKEN=$ATERM_SESSION_TOKEN; sleep 60`)
	t.Setenv(sessionTokenEnv, sender.token())
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	earlierOpen, earlierAt := openRole, openRoleAt
	t.Cleanup(func() { openRole, openRoleAt = earlierOpen, earlierAt })
	var opened []string
	openRole = func(role, seat string) error { opened = append(opened, "plain "+role+"/"+seat); return nil }
	openRoleAt = func(role, seat, effort string) error {
		opened = append(opened, "effort "+role+"/"+seat+"/"+effort)
		spawnPlainBox(t, dialTest(t), "frontend-eng-imp-cd12", role, 1)
		return nil
	}
	state, err := sendMessage("frontend-eng", "hello", sendOptions{Fresh: true, Seat: "claude", Effort: "xhigh", Wait: 30 * time.Second})
	if err != nil || state.State != "delivered" {
		t.Fatalf("sendMessage = %+v, %v", state, err)
	}
	if strings.Join(opened, ",") != "effort frontend-eng/claude/xhigh" {
		t.Fatalf("launches: %v", opened)
	}
}

func TestSendRefusesAnEffortItCannotApply(t *testing.T) {
	t.Setenv(sessionTokenEnv, "t")
	for name, c := range map[string]struct {
		opts sendOptions
		want string
	}{
		"no launch":    {sendOptions{Effort: "high"}, "takes --launch or --new"},
		"codex seat":   {sendOptions{Fresh: true, Seat: "codex", Effort: "high"}, "takes no effort level"},
		"unknown rung": {sendOptions{Launch: true, Effort: "turbo"}, "want one of"},
	} {
		if _, err := sendMessage("frontend-eng", "hi", c.opts); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got %v", name, c.want, err)
		}
	}
}

func TestSendEffortToALiveSeatRefusesRatherThanDroppingIt(t *testing.T) {
	rig := newEffortRig(t)
	rig.seat("effort-live", "frontend-eng")
	t.Setenv(sessionTokenEnv, rig.director)
	t.Setenv(defaultWorkingEnvVar, t.TempDir())
	if _, err := sendMessage("effort-live", "hi", sendOptions{Launch: true, Effort: "high"}); err == nil || !strings.Contains(err.Error(), "is live, so --effort has no seat to open") {
		t.Fatalf("got %v", err)
	}
}

// A remote launch carries the level to the host that opens the seat, and a host that
// would drop it refuses first.
func TestMeshOpensARemoteSeatAtTheNamedEffort(t *testing.T) {
	mac, pod := linkedPair(t)
	directorToken, _ := mac.seatOn(t, "prod-director-griffin", "prod-director", "Griffin")
	opener := pod.client(t)
	launched := make(chan string, 1)
	pod.d.launch = func(string, string) error {
		t.Error("a send naming an effort must open the seat through launchAt")
		return nil
	}
	pod.d.launchAt = func(role, seat, effort string) error {
		opener.spawn("eng-platform-moth", role, "Moth", `printf 'READY\033[?2004h\n'; cat`)
		launched <- role + "/" + seat + "/" + effort
		return nil
	}
	state, err := mac.send(t, frame{Token: directorToken, Target: "eng-platform@pod", Body: "start", New: true, Seat: "claude", Effort: "xhigh"})
	if err != nil || state.State != "launching" {
		t.Fatalf("a remote launch answers launching: %+v, %v", state, err)
	}
	if got := <-launched; got != "eng-platform/claude/xhigh" {
		t.Fatalf("launched %q", got)
	}
	if _, err := mac.send(t, frame{Token: directorToken, Target: "eng-platform@pod", Body: "start", New: true, Seat: "codex", Effort: "xhigh"}); err == nil ||
		!strings.Contains(err.Error(), "takes no effort level") {
		t.Fatalf("a codex launch must refuse: %v", err)
	}
	link := mac.d.linkTo("pod")
	link.features = slices.DeleteFunc(slices.Clone(link.features), func(f string) bool { return f == effortFeature })
	if _, err := mac.send(t, frame{Token: directorToken, Target: "eng-platform@pod", Body: "start", New: true, Seat: "claude", Effort: "xhigh"}); err == nil ||
		!strings.Contains(err.Error(), "predates --effort") {
		t.Fatalf("a host without the feature must refuse: %v", err)
	}
}
