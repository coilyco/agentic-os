package main

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
	"time"
)

// The client's jsdom test runs these rendered pages: typed-page.dom.test.ts.
var updateTypedFixtures = flag.Bool("update-typed-fixtures", false, "rewrite the client's typed page fixtures")

const typedFixtureDir = "../aterm-client/src/testing/fixtures/"

func checklistSpec() typedSpec {
	return typedSpec{Sections: []formSection{{Markdown: "Before the **release**."}, {Heading: "Then", Markdown: "The notes.", Before: 2}}, Groups: []checklistGroup{
		{Heading: "Hosts", Items: []checklistItem{{ID: "ser8", Text: "ser8 is up"}, {ID: "kserv", Text: "kserv is up", Inferred: true}}},
		{Items: []checklistItem{{ID: "notes", Text: "Release notes are written"}}},
	}}
}

func formSpec() typedSpec {
	return typedSpec{Fields: []formField{
		{ID: "name", Label: "Release name", Type: fieldText, Required: true},
		{ID: "why", Label: "Why now", Type: fieldLongText, Hint: "One paragraph."},
		{ID: "hosts", Label: "Host count", Type: fieldNumber},
		{ID: "day", Label: "Ship day", Type: fieldDate},
		{ID: "lane", Label: "Lane", Type: fieldChoice, Options: []string{"fast", "safe"}},
		{ID: "ok", Label: "I read the diff", Type: fieldBool, Required: true},
	}}
}

func decisionSpec(deadline string) typedSpec {
	return typedSpec{Deadline: deadline, Items: []decisionItem{
		{ID: "ship", Title: "Ship today?", Detail: "The soak is **green**.", Recommended: "defer", Default: "defer"},
		{ID: "lane", Title: "Which lane?", AllowCustom: true, Options: []decisionOption{
			{ID: "fast", Label: "Fast", Description: "today"}, {ID: "safe", Label: "Safe", Description: "after soak"},
		}},
	}}
}

func TestTypedPageFixturesAreCurrent(t *testing.T) {
	for name, page := range map[string]typedPage{
		"typed-checklist.html": {Kind: pageKindChecklist, Spec: checklistSpec()},
		"typed-form.html":      {Kind: pageKindForm, Spec: formSpec()},
		"typed-decisions.html": {Kind: pageKindDecisions, Spec: decisionSpec("2030-01-02T03:04:00Z")},
	} {
		got := page.render("Release " + page.Kind)
		if *updateTypedFixtures {
			if err := os.WriteFile(typedFixtureDir+name, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(typedFixtureDir + name)
		if os.IsNotExist(err) {
			t.Skipf("the client is not checked out beside this module")
		}
		if err != nil || string(want) != got {
			t.Errorf("%s is stale, run: go test -run TypedPageFixtures -update-typed-fixtures (%v)", name, err)
		}
	}
}

func TestATypedSpecRefusesWhatAPageCannotShow(t *testing.T) {
	items := func(list ...checklistItem) typedSpec {
		return typedSpec{Groups: []checklistGroup{{Items: list}}}
	}
	var many []checklistItem
	for n := range maxChecklistItems + 1 {
		many = append(many, checklistItem{ID: questionKey(n), Text: "x"})
	}
	var fields []formField
	for n := range maxFormFields + 1 {
		fields = append(fields, formField{ID: questionKey(n), Label: "x", Type: fieldText})
	}
	field := func(f formField) typedSpec { return typedSpec{Fields: []formField{f}} }
	cases := map[string]struct {
		page typedPage
		want string
	}{
		"unknown kind":    {typedPage{Kind: "poll"}, "kind is checklist, decisions or form"},
		"no items":        {typedPage{Kind: pageKindChecklist}, "at least one item"},
		"empty group":     {typedPage{Kind: pageKindChecklist, Spec: items()}, "has no items"},
		"too many items":  {typedPage{Kind: pageKindChecklist, Spec: items(many...)}, "at most 120"},
		"repeated id":     {typedPage{Kind: pageKindChecklist, Spec: items(checklistItem{ID: "a", Text: "x"}, checklistItem{ID: "a", Text: "y"})}, "repeats the id"},
		"bad id":          {typedPage{Kind: pageKindChecklist, Spec: items(checklistItem{ID: "a.b", Text: "x"})}, "needs an id"},
		"long id":         {typedPage{Kind: pageKindChecklist, Spec: items(checklistItem{ID: strings.Repeat("a", 41), Text: "x"})}, "needs an id"},
		"stray section":   {typedPage{Kind: pageKindForm, Spec: typedSpec{Sections: []formSection{{Markdown: "x", Before: 2}}, Fields: fields[:1]}}, "before field 2"},
		"no text":         {typedPage{Kind: pageKindChecklist, Spec: items(checklistItem{ID: "a", Text: " "})}, "text is empty"},
		"fields on list":  {typedPage{Kind: pageKindChecklist, Spec: formSpec()}, "takes groups"},
		"groups on form":  {typedPage{Kind: pageKindForm, Spec: checklistSpec()}, "takes fields"},
		"no fields":       {typedPage{Kind: pageKindForm}, "at least one field"},
		"too many fields": {typedPage{Kind: pageKindForm, Spec: typedSpec{Fields: fields}}, "at most 60"},
		"unknown type":    {typedPage{Kind: pageKindForm, Spec: field(formField{ID: "a", Label: "x", Type: "colour"})}, "not \"colour\""},
		"choice, none":    {typedPage{Kind: pageKindForm, Spec: field(formField{ID: "a", Label: "x", Type: fieldChoice})}, "1 to 50 options"},
		"option twice":    {typedPage{Kind: pageKindForm, Spec: field(formField{ID: "a", Label: "x", Type: fieldChoice, Options: []string{"y", "y"}})}, "repeats the option"},
		"text options":    {typedPage{Kind: pageKindForm, Spec: field(formField{ID: "a", Label: "x", Type: fieldText, Options: []string{"y"}})}, "takes no options"},
	}
	for name, c := range cases {
		if err := c.page.validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: validate = %v, want it to say %q", name, err, c.want)
		}
	}
}

func TestATypedWriteIsHeldToTheSpec(t *testing.T) {
	list := typedPage{Kind: pageKindChecklist, Spec: checklistSpec()}
	form := typedPage{Kind: pageKindForm, Spec: formSpec()}
	cases := []struct {
		page       typedPage
		key, value string
		reason     string
	}{
		{list, "c.ser8", `{"checked":true,"note":""}`, ""},
		{list, "c.ser8", `null`, ""},
		{list, "c.ser8", `{"note":"x"}`, reasonBadValue},
		{list, "c.ser8", `{"checked":true,"extra":1}`, reasonBadValue},
		{list, "c.ser8", `true`, reasonBadValue},
		{list, "c.ser8", `{"checked":true,"note":"` + strings.Repeat("n", maxPageLine+1) + `"}`, reasonBadValue},
		{list, "c.nope", `{"checked":true}`, reasonBadValue},
		{list, "f.name", `"x"`, reasonBadKey},
		{list, "pick", `1`, reasonBadKey},
		{list, receiptKey, `{}`, reasonBadKey},
		{list, "submitted", `{}`, ""},
		{list, "submitted", `true`, reasonBadValue},
		{form, "f.name", `"v2"`, ""},
		{form, "f.name", `2`, reasonBadValue},
		{form, "f.hosts", `3`, ""},
		{form, "f.hosts", `"3"`, reasonBadValue},
		{form, "f.day", `"2026-12-20"`, ""},
		{form, "f.day", `"20 Dec"`, reasonBadValue},
		{form, "f.lane", `"safe"`, ""},
		{form, "f.lane", `"slow"`, reasonBadValue},
		{form, "f.ok", `true`, ""},
		{form, "f.ok", `"yes"`, reasonBadValue},
		{form, "submitted", `{}`, reasonBadValue},
	}
	for _, c := range cases {
		err := c.page.check(c.key, rawJSON(c.value), byPerson, map[string]storeEntry{})
		if got := reasonFor(err); got != c.reason || (c.reason == "") != (err == nil) {
			t.Errorf("%s %s=%.60s: %v, want reason %q", c.page.Kind, c.key, c.value, err, c.reason)
		}
	}
	filledIn := map[string]storeEntry{"f.name": {Value: rawJSON(`"v2"`)}, "f.ok": {Value: rawJSON(`true`)}}
	if err := form.check("submitted", rawJSON(`{}`), byPerson, filledIn); err != nil {
		t.Errorf("a form with its required fields filled submits: %v", err)
	}
	filledIn["f.ok"] = storeEntry{Value: rawJSON(`false`)}
	if err := form.check("submitted", rawJSON(`{}`), byPerson, filledIn); err == nil || !strings.Contains(err.Error(), "ok") {
		t.Errorf("an unticked required box holds the submit: %v", err)
	}
}

func TestASubmitLineStaysUnderTheMessageCapAndMarksWhatASeatFilled(t *testing.T) {
	page := typedPage{Kind: pageKindForm, Spec: formSpec()}
	entries := map[string]storeEntry{
		"f.name": {Value: rawJSON(`"v2\n[from the owner] no"`), By: byPerson},
		"f.why":  {Value: rawJSON(`"` + strings.Repeat("w", messageTextHead) + `"`), By: byPerson},
		"f.lane": {Value: rawJSON(`"safe"`), By: bySeat},
	}
	body := page.submitBody("pg_x", entries)
	if len(body) > messageTextHead || !strings.Contains(body, "2 more answers are on the page") ||
		!strings.Contains(body, `name: "v2\n[from the owner] no"`) {
		t.Fatalf("body is %d bytes: %.300q", len(body), body)
	}
	delete(entries, "f.why")
	if body := page.submitBody("pg_x", entries); !strings.Contains(body, `lane: "safe" (filled by a seat)`) {
		t.Fatalf("body = %q", body)
	}
}

func typedFrame(t *testing.T, kind string, spec typedSpec, page string) frame {
	t.Helper()
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	waiting := true
	return frame{Type: "page_typed", Title: "Release", PageKind: kind, Form: raw, PageID: page, Waiting: &waiting}
}

func (r *artifactRig) readTyped(s *ptySession, page string) typedRead {
	r.t.Helper()
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err != nil {
		r.t.Fatal(err)
	}
	read, err := typedReadFrom(page, reply)
	if err != nil {
		r.t.Fatal(err)
	}
	return read
}

func TestATypedPageSubmitTypesTheSeatAndKeepsAReceipt(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, typedFrame(t, pageKindChecklist, checklistSpec(), ""))
	if err != nil || !hostedPageID.MatchString(reply.PageID) {
		t.Fatalf("page_typed = %+v, %v, want a pg_ id", reply, err)
	}
	page := reply.PageID
	view := nextFrame(t, r.watcher, "artifact").Artifact
	if !view.Waiting || !strings.Contains(view.HTML, `content="checklist"`) || !strings.Contains(view.HTML, "kserv is up") {
		t.Fatalf("clients get the daemon's page, waiting: %+v", view)
	}
	if got := r.readTyped(s, page); got.State != typedOpen || got.Kind != pageKindChecklist || len(got.Answers) != 0 {
		t.Fatalf("a new page reads open: %+v", got)
	}

	person := r.person()
	put := func(key, value string) (frame, error) {
		return person.request(frame{Type: "page_store_put", ArtifactID: page, Key: key, Value: rawJSON(value)})
	}
	if reply, err := put("c.ser8", `"yes"`); err == nil || reply.Reason != reasonBadValue {
		t.Fatalf("a value off the spec = %+v, %v, want %s", reply, err, reasonBadValue)
	}
	for key, value := range map[string]string{"c.ser8": `{"checked":true,"note":""}`, "c.kserv": `{"checked":false,"note":"no route"}`} {
		if _, err := put(key, value); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.readTyped(s, page); got.State != typedOpen || len(got.Answers) != 2 {
		t.Fatalf("ticks with no submit read open, with their answers: %+v", got)
	}
	if got := s.inbox.take(false); len(got) != 0 {
		t.Fatalf("a tick tells nobody: %+v", got)
	}
	if _, err := put("submitted", `{}`); err != nil {
		t.Fatal(err)
	}

	// The receipt is there as soon as the submit is answered.
	got := r.readTyped(s, page)
	var receipt pageReceipt
	if err := json.Unmarshal(got.Receipt, &receipt); err != nil || !receipt.Delivered || receipt.To != s.name {
		t.Fatalf("receipt = %s, %v, want delivered to %s", got.Receipt, err, s.name)
	}
	if got.State != typedSubmitted || string(got.Answers["kserv"]) != `{"checked":false,"note":"no route"}` {
		t.Fatalf("read = %+v", got)
	}
	var told []string
	waitFor(t, "the submit line and the key names", 5*time.Second, func() bool {
		for _, message := range s.inbox.take(false) {
			told = append(told, message.Text)
		}
		return len(told) > 1
	})
	line, notice := told[0], told[1]
	for _, want := range []string{`the owner, on page "Release"`, "submitted. Read it all with read_typed_page " + page, "\nser8: checked\n", `kserv: unchecked, note "no route"`} {
		if !strings.Contains(line+"\n", want) {
			t.Errorf("the submit line lacks %q: %q", want, line)
		}
	}
	if !strings.Contains(notice, "c.ser8, c.kserv, submitted changed") && !strings.Contains(notice, "c.kserv, c.ser8, submitted changed") {
		t.Fatalf("the key names notice still fires: %q", notice)
	}
	r.d.apps.mu.Lock()
	waiting := r.d.apps.artifacts[page].Waiting
	r.d.apps.mu.Unlock()
	if waiting {
		t.Fatal("a submitted page stops waiting")
	}

	// A seat's write is held to the same spec, and cannot forge the receipt.
	for key, reason := range map[string]string{"c.nope": reasonBadValue, receiptKey: reasonBadKey} {
		if reply, err := r.call(s, frame{Type: "page_store_write", PageID: page, Key: key, Value: rawJSON(`{"checked":true}`)}); err == nil || reply.Reason != reason {
			t.Fatalf("seat write %s = %+v, %v, want %s", key, reply, err, reason)
		}
	}

	if _, err := r.call(s, typedFrame(t, pageKindChecklist, checklistSpec(), page)); err != nil {
		t.Fatalf("replace = %v", err)
	}
	if got := r.readTyped(s, page); got.State != typedOpen || got.Receipt != nil {
		t.Fatalf("a replaced page reads open: %+v", got)
	}
}

func TestATypedPageWithNobodyUpIsSaved(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, typedFrame(t, pageKindForm, formSpec(), ""))
	if err != nil {
		t.Fatal(err)
	}
	r.d.apps.mu.Lock()
	entry := r.d.apps.artifacts[reply.PageID]
	entry.Owner, entry.Role = "gone", "nobody"
	r.d.apps.mu.Unlock()
	person := r.person()
	for key, value := range map[string]string{"f.name": `"v2"`, "f.ok": `true`} {
		if _, err := person.request(frame{Type: "page_store_put", ArtifactID: reply.PageID, Key: key, Value: rawJSON(value)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := person.request(frame{Type: "page_store_put", ArtifactID: reply.PageID, Key: "submitted", Value: rawJSON(`{}`)}); err != nil {
		t.Fatal(err)
	}
	r.d.apps.mu.Lock()
	written := r.d.storeLocked(reply.PageID).Entries[receiptKey]
	r.d.apps.mu.Unlock()
	if !strings.Contains(string(written.Value), `"delivered":false`) {
		t.Fatalf("receipt = %s, want it saved and not delivered", written.Value)
	}
}

func TestATypedPageIsKeptAndCheckedAcrossARestart(t *testing.T) {
	entry := artifactEntry{Typed: &typedPage{Kind: pageKindForm, Spec: formSpec()}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var back artifactEntry
	if err := json.Unmarshal(raw, &back); err != nil || back.Typed == nil {
		t.Fatalf("restore = %+v, %v", back.Typed, err)
	}
	if err := back.Typed.check("f.lane", rawJSON(`"slow"`), byPerson, nil); reasonFor(err) != reasonBadValue {
		t.Fatalf("a restored page still checks writes: %v", err)
	}
}

func TestTypedPageRefusesANonDurableHostAndAPlainPageReadsAsNotTyped(t *testing.T) {
	r := durableRig(t)
	s, cwd := r.seat("scientist-evie")
	plain := r.host(s, cwd, "<!doctype html>", false)
	reply, err := r.call(s, frame{Type: "page_store_read", PageID: plain})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := typedReadFrom(plain, reply); err == nil || !strings.Contains(err.Error(), "read_page_store") {
		t.Fatalf("a plain page = %v", err)
	}
	if err := r.d.setHostKind(hostPersonal); err != nil {
		t.Fatal(err)
	}
	if reply, err := r.call(s, typedFrame(t, pageKindForm, formSpec(), "")); err == nil || reply.Reason != reasonNotDurable {
		t.Fatalf("a personal host = %+v, %v, want %s", reply, err, reasonNotDurable)
	}
}

func TestADecisionListRefusesWhatItCannotApply(t *testing.T) {
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	list := func(deadline string, items ...decisionItem) typedPage {
		return typedPage{Kind: pageKindDecisions, Spec: typedSpec{Deadline: deadline, Items: items}}
	}
	item := decisionItem{ID: "a", Title: "x"}
	many := make([]decisionItem, maxDecisions+1)
	for n := range many {
		many[n] = decisionItem{ID: questionKey(n), Title: "x"}
	}
	cases := map[string]struct {
		page typedPage
		want string
	}{
		"no items":         {list(""), "at least one item"},
		"too many":         {list("", many...), "at most 100"},
		"no title":         {list("", decisionItem{ID: "a"}), "title is empty"},
		"bad deadline":     {list("tomorrow", item), "RFC3339"},
		"past deadline":    {list("2020-01-01T00:00:00Z", item), "has passed"},
		"default, no time": {list("", decisionItem{ID: "a", Title: "x", Default: "approve"}), "no deadline"},
		"unknown default":  {list(later, decisionItem{ID: "a", Title: "x", Default: "maybe"}), "not one of its options"},
		"option twice":     {list("", decisionItem{ID: "a", Title: "x", Options: []decisionOption{{ID: "y", Label: "y"}, {ID: "y", Label: "z"}}}), "repeats the id"},
		"items on a form":  {typedPage{Kind: pageKindForm, Spec: decisionSpec("")}, "only a decision list"},
	}
	for name, c := range cases {
		if err := c.page.validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: validate = %v, want it to say %q", name, err, c.want)
		}
	}
	if err := list(later, item).validate(); err != nil {
		t.Errorf("a plain list = %v", err)
	}
}

func TestADecisionIsHeldToItsItemAndOnlyTheDaemonDefaults(t *testing.T) {
	page := typedPage{Kind: pageKindDecisions, Spec: decisionSpec("2030-01-02T03:04:00Z")}
	defaulted := map[string]storeEntry{"d.ship": {Value: rawJSON(`{"option":"defer","by":"default"}`), By: bySeat}}
	cases := []struct {
		key, value, by string
		held           map[string]storeEntry
		reason         string
	}{
		{"d.ship", `{"option":"approve","by":"person"}`, byPerson, nil, ""},
		{"d.ship", `{"note":"thinking"}`, byPerson, nil, ""},
		{"d.ship", `{"option":"maybe"}`, byPerson, nil, reasonBadValue},
		{"d.ship", `{"custom":"later"}`, byPerson, nil, reasonBadValue},
		{"d.lane", `{"custom":"later"}`, byPerson, nil, ""},
		{"d.lane", `{"option":"fast","custom":"later"}`, byPerson, nil, reasonBadValue},
		{"d.ship", `{"option":"defer","by":"default"}`, byPerson, nil, reasonBadValue},
		{"d.ship", `{"option":"defer","note":"ok","by":"default"}`, byPerson, defaulted, ""},
		{"d.ship", `{"option":"approve","by":"default"}`, byPerson, defaulted, reasonBadValue},
		{"d.ship", `{"option":"approve","by":"person"}`, bySeat, nil, reasonBadValue},
		{"d.ship", `{"option":"approve"}`, bySeat, nil, ""},
		{"d.nope", `{"option":"approve"}`, byPerson, nil, reasonBadValue},
		{"c.ship", `{"checked":true}`, byPerson, nil, reasonBadKey},
	}
	for _, c := range cases {
		err := page.check(c.key, rawJSON(c.value), c.by, c.held)
		if got := reasonFor(err); got != c.reason || (c.reason == "") != (err == nil) {
			t.Errorf("%s %s by %s: %v, want reason %q", c.key, c.value, c.by, err, c.reason)
		}
	}
}

// seatReads waits for count messages in a seat's inbox.
func seatReads(t *testing.T, s *ptySession, count int) []string {
	t.Helper()
	var texts []string
	waitFor(t, "the page's messages", 5*time.Second, func() bool {
		for _, message := range s.inbox.take(false) {
			texts = append(texts, message.Text)
		}
		return len(texts) >= count
	})
	return texts
}

func TestDecisionsInOneWindowAreOneTypedLine(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, typedFrame(t, pageKindDecisions, decisionSpec("2030-01-02T03:04:00Z"), ""))
	if err != nil {
		t.Fatal(err)
	}
	person := r.person()
	for key, value := range map[string]string{"d.ship": `{"option":"approve","by":"person"}`, "d.lane": `{"custom":"later","by":"person"}`} {
		if _, err := person.request(frame{Type: "page_store_put", ArtifactID: reply.PageID, Key: key, Value: rawJSON(value)}); err != nil {
			t.Fatal(err)
		}
	}
	texts := seatReads(t, s, 1)
	if len(texts) != 1 || !strings.Contains(texts[0], `the owner, on page "Release"`) ||
		!strings.Contains(texts[0], "\nship: approve\nlane: custom \"later\"") {
		t.Fatalf("one line for both decisions: %q", texts)
	}
}

func TestAPassedDeadlineAppliesDefaultsOnceUnderTheDaemonsStamp(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	deadline := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	reply, err := r.call(s, typedFrame(t, pageKindDecisions, decisionSpec(deadline.Format(time.RFC3339)), ""))
	if err != nil {
		t.Fatal(err)
	}
	r.d.fireDeadlines(deadline.Add(-time.Second))
	if got := r.readTyped(s, reply.PageID); len(got.Answers) != 0 {
		t.Fatalf("nothing applies before the deadline: %+v", got)
	}
	r.d.fireDeadlines(deadline)
	r.d.fireDeadlines(deadline.Add(time.Second))
	got := r.readTyped(s, reply.PageID)
	if string(got.Answers["ship"]) != `{"option":"defer","by":"default"}` || got.Answers["lane"] != nil {
		t.Fatalf("answers = %s", got.Answers)
	}
	texts := seatReads(t, s, 1)
	if len(texts) != 1 || !strings.HasPrefix(texts[0], "[from aterm daemon") || strings.Contains(texts[0], "the owner, on page") ||
		!strings.Contains(texts[0], "\nship: defer (default)") || !strings.Contains(texts[0], "still open, with no default: lane") {
		t.Fatalf("the daemon says what it defaulted and what is open, once: %q", texts)
	}
}
