package main

import (
	"strings"
	"testing"
	"time"
)

func TestParsePlacementTakesAWeightFromZeroToAHundred(t *testing.T) {
	if weight, err := parsePlacement(" "); err != nil || weight != nil {
		t.Fatalf("empty leaves it to the kind: %v, %v", weight, err)
	}
	for _, value := range []string{"0", "1", "100"} {
		if weight, err := parsePlacement(value); err != nil || weight == nil {
			t.Fatalf("%s should parse: %v", value, err)
		}
	}
	for _, value := range []string{"-1", "101", "high", "1.5"} {
		if _, err := parsePlacement(value); err == nil || !strings.Contains(err.Error(), "0 to 100") {
			t.Fatalf("%s should be refused: %v", value, err)
		}
	}
}

// With no weight configured an ephemeral host never takes a hostless seat, and every
// other kind takes one at 1. A configured weight wins over the kind, 0 included.
func TestPlacementWeightFollowsTheKindUnlessConfigured(t *testing.T) {
	d := newDaemon(func(string, ...any) {})
	for kind, want := range map[hostKind]int{hostPersonal: 1, hostDurable: 1, hostEphemeral: 0} {
		if err := d.setHostKind(kind); err != nil {
			t.Fatal(err)
		}
		if got := d.placementWeight(); got != want {
			t.Errorf("%s: weight %d, want %d", kind, got, want)
		}
	}
	for _, configured := range []int{0, 7} {
		d.placement = &configured
		if err := d.setHostKind(hostDurable); err != nil {
			t.Fatal(err)
		}
		if got := d.placementWeight(); got != configured {
			t.Errorf("configured %d read as %d", configured, got)
		}
	}
}

// The welcome carries the weight with the feature, and carries 0 rather than dropping it,
// since a client reads an absent weight as a daemon that predates placement.
func TestTheWelcomeCarriesThePlacementWeightEvenWhenZero(t *testing.T) {
	r := prepareBrokeredRig(t, time.Hour)
	never := 0
	r.d.placement = &never
	r.start()
	_, welcome := r.openLocked(t, "c1")
	if welcome.Placement == nil || *welcome.Placement != 0 {
		t.Fatalf("the welcome should carry placement 0: %+v", welcome.Placement)
	}
	if !strings.Contains(strings.Join(welcome.Features, ","), placementFeature) {
		t.Fatalf("the welcome should name %s: %v", placementFeature, welcome.Features)
	}
}
