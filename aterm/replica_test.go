package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func value(text string) json.RawMessage {
	raw, _ := json.Marshal(text)
	return raw
}

func TestReplicaClockOrdersAfterWhatItSawAndBoundsASkewedPeer(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	var clock replicaClock
	first := clock.next(now, "a")
	if second := clock.next(now, "a"); second <= first {
		t.Fatalf("two stamps in one millisecond must still order: %s then %s", first, second)
	}
	ahead := replicaStamp(now.UnixMilli()+5000, 7, "b")
	clock.observe(ahead, now)
	if after := clock.next(now, "a"); after <= ahead {
		t.Fatalf("a write after seeing %s must order after it, got %s", ahead, after)
	}
	var skewed replicaClock
	skewed.observe(replicaStamp(now.Add(48*time.Hour).UnixMilli(), 0, "b"), now)
	if got := skewed.next(now, "a"); got > replicaStamp(now.Add(replicaClockSkew).UnixMilli(), 1, "a") {
		t.Fatalf("a peer two days ahead pulled the clock to %s", got)
	}
	if _, _, ok := parseReplicaStamp("1.2.x"); ok {
		t.Fatal("a short stamp should not parse")
	}
}

func TestReplicaNewestStampWinsAndATombstoneBlocksAnOlderValue(t *testing.T) {
	var a, b replicaSet
	a.name, b.name = "t", "t"
	a.clock, b.clock = &replicaClock{}, &replicaClock{}
	a.by, b.by = func() string { return "a" }, func() string { return "b" }
	put, err := a.put("k", value("one"))
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := b.merge([]replicaEntry{put}); err != nil || len(changed) != 1 {
		t.Fatalf("merge = %v, %v", changed, err)
	}
	gone, _, err := b.remove("k")
	if err != nil {
		t.Fatal(err)
	}
	if changed, _ := b.merge([]replicaEntry{put}); len(changed) != 0 {
		t.Fatal("an older value must not bring back a removed key")
	}
	if changed, _ := a.merge([]replicaEntry{gone}); len(changed) != 1 {
		t.Fatal("the later removal should win on the other replica")
	}
	if _, ok := a.get("k"); ok {
		t.Fatal("a should hold the removal")
	}
	// A write after the removal, from a replica that saw it, wins again.
	again, err := a.put("k", value("two"))
	if err != nil || again.At <= gone.At {
		t.Fatalf("a write after the removal must stamp later: %v %s %s", err, again.At, gone.At)
	}
}

func TestReplicaSetKeepsItsEntriesAcrossARestartAndCapsTombstones(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set.json")
	set := replicaSet{name: "t", tombstones: 3}
	if err := set.load(path); err != nil {
		t.Fatal(err)
	}
	for index := range 6 {
		key := fmt.Sprintf("k%d", index)
		if _, err := set.put(key, value(key)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := set.remove(key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := set.put("live", value("x")); err != nil {
		t.Fatal(err)
	}
	reopened := replicaSet{name: "t", tombstones: 3}
	if err := reopened.load(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.get("live"); !ok {
		t.Fatal("a live entry should survive a reload")
	}
	if held := len(reopened.have()); held != 4 {
		t.Fatalf("the set holds %d entries, want the live one and the newest three removals", held)
	}
	forever := replicaSet{name: "t"}
	for index := range 50 {
		key := fmt.Sprintf("k%d", index)
		forever.put(key, value(key))
		forever.remove(key)
	}
	if len(forever.have()) != 50 {
		t.Fatal("a set with no cap keeps every removal")
	}
}

func TestReplicaSetSkipsWhatItCannotHold(t *testing.T) {
	var set replicaSet
	set.name = "t"
	good := replicaEntry{Key: "ok", At: replicaStamp(1, 0, "x"), Value: value("v")}
	bad := []replicaEntry{
		{Key: "../x", At: good.At, Value: value("v")},
		{Key: "k", At: "nonsense", Value: value("v")},
		{Key: "k", At: good.At, Value: json.RawMessage(`{`)},
		{Key: "big", At: good.At, Value: value(strings.Repeat("x", maxReplicaValue))},
		{Key: "empty", At: good.At},
	}
	changed, err := set.merge(append(bad, good))
	if err != nil || len(changed) != 1 || changed[0].Key != "ok" {
		t.Fatalf("merge kept %+v, %v, want only the good entry", changed, err)
	}
	if _, err := set.put("big", value(strings.Repeat("x", maxReplicaValue))); err == nil {
		t.Fatal("a value past the cap should be refused")
	}
	if _, err := set.put("k", value(strings.Repeat("x", maxReplicaValue-16))); err != nil {
		t.Fatalf("a value just under the cap should hold: %v", err)
	}
}

func TestReplicaDiffSaysWhatEachSideLacks(t *testing.T) {
	a := replicaSet{name: "t", clock: &replicaClock{}}
	b := replicaSet{name: "t", clock: &replicaClock{}}
	only, _ := a.put("only-a", value("1"))
	shared, _ := a.put("shared", value("2"))
	b.merge([]replicaEntry{shared})
	newer, _ := b.put("shared", value("3"))
	theirs, _ := b.put("only-b", value("4"))
	give, want := a.diff(b.have())
	if len(give) != 1 || give[0].Key != only.Key {
		t.Fatalf("a gives %+v, want only-a", give)
	}
	if strings.Join(want, ",") != "only-b,shared" {
		t.Fatalf("a wants %v, want only-b and shared", want)
	}
	_, _ = newer, theirs
}

func TestReplicaBatchCutsAtTheFrameBudgetAndAlwaysCarriesOne(t *testing.T) {
	big := value(strings.Repeat("x", maxReplicaValue-8))
	entries := []replicaEntry{{Key: "a", Value: big}, {Key: "b", Value: big}, {Key: "c", Value: big}}
	carried, more := batch(entries)
	if !more || len(carried) != 1 && len(carried) != 2 {
		t.Fatalf("carried %d, more %v", len(carried), more)
	}
	if carried, more := batch(entries[:1]); more || len(carried) != 1 {
		t.Fatalf("one entry always fits: %d %v", len(carried), more)
	}
}
