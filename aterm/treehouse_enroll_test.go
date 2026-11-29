package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// enrollRig is a brokered daemon with a passkey store, so a terminal can mint a code.
func enrollRig(t *testing.T, features ...string) *brokeredRig {
	t.Helper()
	r := prepareBrokeredRig(t, time.Hour)
	r.d.local().passkeys, _ = newPasskeyStore(filepath.Join(t.TempDir(), "passkeys.json"), passkeyRPID, []string{passkeyOrigin})
	r.b.features = features
	r.start()
	r.openLocked(t, "c1") // returns once the daemon is registered
	return r
}

// Acceptance (COI-4012): a minted code reaches a broker that reads reg.enroll as the
// contract's event and time, with no code and no session, and the daemon logs the send.
func TestAMintedCodeTellsTheBrokerWithoutTheCode(t *testing.T) {
	r := enrollRig(t, enrollEventFeature)
	before := time.Now().Unix()
	code := mintCode(t, r.d)
	var raw []byte
	select {
	case raw = <-r.b.enrolls:
	case <-time.After(5 * time.Second):
		t.Fatalf("no reg.enroll reached the broker:\n%s", r.logs.String())
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	at, _ := got["at"].(float64)
	if len(got) != 3 || got["type"] != "treehouse.reg.enroll.v1" || got["event"] != "code_minted" || int64(at) < before || int64(at) > time.Now().Unix() {
		t.Fatalf("reg.enroll is %s", raw)
	}
	if bare := strings.ReplaceAll(code, "-", ""); strings.Contains(string(raw), bare) || strings.Contains(string(raw), code) {
		t.Fatalf("reg.enroll carries the code: %s", raw)
	}
	waitLog(t, r, "sent the Treehouse broker an enrollment event for code_minted")
}

// A broker whose ready does not list enroll-event would end the link on reg.enroll.
func TestAnOlderBrokerIsNeverSentAnEnrollmentEvent(t *testing.T) {
	r := enrollRig(t)
	mintCode(t, r.d)
	select {
	case got := <-r.b.enrolls:
		t.Fatalf("an older broker got %s", got)
	case <-time.After(300 * time.Millisecond):
	}
	waitLog(t, r, "no broker enrollment event for code_minted: the Treehouse broker does not read it")
}

func waitLog(t *testing.T, r *brokeredRig, want string) {
	t.Helper()
	for range 200 {
		if strings.Contains(r.logs.String(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no log line %q in:\n%s", want, r.logs.String())
}
