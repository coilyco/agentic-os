package main

import (
	"strings"
	"testing"
	"time"
)

func TestSweepListsOpenRecordsWhoseOwnerSeatIsGone(t *testing.T) {
	ended := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	known := map[string]*time.Time{
		"prod-director-merry-griffin": &ended,
		"eng-platform-breezy-beetle":  nil,
		"game-dev-wise-whale":         &ended,
	}
	live := map[string]bool{"eng-platform-breezy-beetle": true}
	records := []sweepRecord{
		{ID: "COI-1", State: "In Progress", Title: "spoken form", Texts: []string{"Dispatch from prod-director Merry Griffin: take it"}},
		{ID: "COI-2", State: "In Review", Title: "token form", Texts: []string{"send to prod-director-merry-griffin@kais-macbook-pro-2 when done"}},
		{ID: "COI-3", State: "In Progress", Title: "live owner", Texts: []string{"from eng-platform Breezy Beetle: landed"}},
		{ID: "COI-4", State: "In Progress", Title: "newest seat text wins", Texts: []string{
			"game-dev-wise-whale asked for it", "eng-platform-breezy-beetle took it", "thanks, no names here"}},
		{ID: "COI-5", State: "Done", Title: "closed", Texts: []string{"prod-director-merry-griffin"}},
		{ID: "COI-6", State: "In Progress", Title: "unknown names", Texts: []string{"see the plan-for-review notes by someone-else-entirely"}},
		{ID: "COI-7", State: "in progress", Title: "older text carries the owner", Texts: []string{"game-dev-wise-whale owns it", "bumped"}},
	}
	got := orphanedRecords(records, known, live)
	var ids []string
	for _, o := range got {
		ids = append(ids, o.ID+"="+o.Owner)
	}
	want := "COI-1=prod-director-merry-griffin COI-2=prod-director-merry-griffin COI-7=game-dev-wise-whale"
	if strings.Join(ids, " ") != want {
		t.Fatalf("orphans = %v, want %s", ids, want)
	}
	report := describeOrphans(got)
	if !strings.Contains(report, "3 open records whose owner seat is gone") || !strings.Contains(report, "(ended 2026-12-20)") {
		t.Fatalf("report:\n%s", report)
	}
	if describeOrphans(nil) != "no open record has an owner seat that is gone" {
		t.Fatalf("an empty sweep says %q", describeOrphans(nil))
	}
}

func TestSweepSeatsHoldsTheLedgerAndTheLiveSeats(t *testing.T) {
	ended := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	known := sweepSeats([]ledgerEntry{{Name: "scientist-evie", Ended: &ended}}, map[string]bool{"eng-platform-beetle-ox": true})
	if known["scientist-evie"] == nil || !has(known, "eng-platform-beetle-ox") || known["eng-platform-beetle-ox"] != nil {
		t.Fatalf("known = %v", known)
	}
}
