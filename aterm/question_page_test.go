package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func threeQuestionBody() askPageBody {
	no := false
	return askPageBody{
		Sections: []formSection{
			{Heading: "Where this stands", Markdown: "The **release** is cut. See `v1`.\n\n- one\n- two"},
			{Markdown: "Now the hard one.", Before: 3},
		},
		Questions: []askQuestionInput{
			{Question: "Which lane?", Header: "Lane", Options: []askOptionInput{
				{Label: "Fast", Description: "ship today"},
				{Label: "Safe", Description: "ship after soak", Recommended: true},
			}, AllowOther: &no},
			{Question: "Which hosts?", Multi: true, Options: []askOptionInput{
				{Label: "ser8", Description: "the CI box"},
				{Label: "kserv", Description: "the cluster"},
				{Label: "mac", Description: "the laptop"},
			}},
			{Question: "Anything else?"},
		},
	}
}

func TestAskPageBodyBecomesAFormInTheSeatsOwnOptionOrder(t *testing.T) {
	form := threeQuestionBody().form()
	if err := form.validate(); err != nil {
		t.Fatalf("validate = %v", err)
	}
	if got := form.Questions[0]; got.AllowOther || got.Options[0].Label != "Fast" || !got.Options[1].Recommended {
		t.Fatalf("question 1 keeps the seat's order, and allow_other false: %+v", got)
	}
	if !form.Questions[1].AllowOther || !form.Questions[2].AllowOther {
		t.Fatalf("allow_other is on unless the seat turns it off: %+v", form.Questions)
	}
}

func TestAFormRefusesWhatAPageCannotShow(t *testing.T) {
	one := func(q askQuestionInput) questionForm { return askPageBody{Questions: []askQuestionInput{q}}.form() }
	option := func(label, description string) askOptionInput {
		return askOptionInput{Label: label, Description: description}
	}
	var many askPageBody
	for range maxPageQuestions + 1 {
		many.Questions = append(many.Questions, askQuestionInput{Question: "q"})
	}
	cases := map[string]struct {
		form questionForm
		want string
	}{
		"no questions":        {questionForm{}, "at least one question"},
		"too many questions":  {many.form(), "at most 32 questions"},
		"no question text":    {one(askQuestionInput{Question: " "}), "no question text"},
		"one option":          {one(askQuestionInput{Question: "q", Options: []askOptionInput{option("a", "b")}}), "2 to 4 options"},
		"five options":        {one(askQuestionInput{Question: "q", Options: []askOptionInput{option("a", "b"), option("c", "d"), option("e", "f"), option("g", "h"), option("i", "j")}}), "2 to 4 options"},
		"option no desc":      {one(askQuestionInput{Question: "q", Options: []askOptionInput{option("a", ""), option("c", "d")}}), "no description"},
		"option no label":     {one(askQuestionInput{Question: "q", Options: []askOptionInput{option("", "b"), option("c", "d")}}), "no label"},
		"free text multi":     {one(askQuestionInput{Question: "q", Multi: true}), "multiSelect means nothing"},
		"section off the end": {questionForm{Questions: []formQuestion{{Question: "q", AllowOther: true}}, Sections: []formSection{{Markdown: "x", Before: 2}}}, "before question 2"},
		"empty section":       {questionForm{Questions: []formQuestion{{Question: "q", AllowOther: true}}, Sections: []formSection{{Markdown: " "}}}, "no markdown"},
	}
	for name, c := range cases {
		if err := c.form.validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: validate = %v, want it to say %q", name, err, c.want)
		}
	}
	noOther := false
	if err := one(askQuestionInput{Question: "q", AllowOther: &noOther}).validate(); err == nil || !strings.Contains(err.Error(), "allow_other for free text") {
		t.Errorf("a question with no options and no free text = %v", err)
	}
}

func TestTheRenderedPageCarriesOnlyBrandClassesAndTheSeatsEscapedWords(t *testing.T) {
	body := threeQuestionBody()
	body.Questions[0].Question = `Which <img src=x onerror=alert(1)> lane?`
	body.Sections[0].Markdown = "<script>alert(1)</script> and [a link](https://example.com/x)"
	page := body.form().render(`Plan "A" & <b>B</b>`)

	for _, want := range []string{
		questionPageMarker, `class="th-page"`, `COILYCO`, `th-heading th-heading--lg`, `th-card__title`, `th-options`,
		`th-option__label`, `th-badge th-badge--recommended`, `th-button th-button--primary`, `class="th-textarea"`, `class="th-input"`,
		`data-q="3"`, `type="radio"`, `type="checkbox"`, `Plan &#34;A&#34; &amp; &lt;b&gt;B&lt;/b&gt;`,
		`a link (<code>https://example.com/x</code>)`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	for _, bad := range []string{"<img", "<link", "<a ", "alert(1)</script>", "<b>B</b>"} {
		if strings.Contains(page, bad) {
			t.Errorf("seat text reached the page unescaped: %q", bad)
		}
	}
	if n := strings.Count(page, "<script>"); n != 1 {
		t.Errorf("the page runs %d scripts, want only the daemon's own", n)
	}
}

func TestRecommendedShowsFirstAndKeepsTheSeatsIndex(t *testing.T) {
	page := threeQuestionBody().form().render("Plan")
	safe, fast := strings.Index(page, `data-label="Safe"`), strings.Index(page, `data-label="Fast"`)
	if safe < 0 || fast < 0 || safe > fast {
		t.Fatalf("the recommended option is listed first: Safe at %d, Fast at %d", safe, fast)
	}
	if !strings.Contains(page, `data-index="1" data-label="Safe"`) || !strings.Contains(page, `data-index="0" data-label="Fast"`) {
		t.Fatal("a stored pick is the seat's own index, whatever order it shows in")
	}
}

func TestASectionSitsAboveTheQuestionItNames(t *testing.T) {
	page := threeQuestionBody().form().render("Plan")
	top, hard, third := strings.Index(page, "Where this stands"), strings.Index(page, "Now the hard one."), strings.Index(page, `data-q="3"`)
	form := strings.Index(page, `id="th-ask"`)
	if !(top < form && form < hard && hard < third) {
		t.Fatalf("order: top section %d, form %d, section for question 3 %d, question 3 %d", top, form, hard, third)
	}
}

func TestMarkdownKeepsRawHTMLAsText(t *testing.T) {
	got := renderMarkdown("# Head\n\nA **b** `c<d>`\nsecond line\n\n1. x\n2. y\n\n```\n<raw> & more\n```")
	for _, want := range []string{`<h3 class="th-heading th-heading--sm">Head</h3>`, `<strong>b</strong>`, "<code>c&lt;d&gt;</code>",
		"A <strong>b</strong> <code>c&lt;d&gt;</code> second line", `<ol><li>x</li><li>y</li></ol>`, "<pre><code>&lt;raw&gt; &amp; more\n</code></pre>"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown lacks %q in %s", want, got)
		}
	}
}

func askFrame(t *testing.T, body askPageBody, title string) frame {
	t.Helper()
	raw, err := json.Marshal(body.form())
	if err != nil {
		t.Fatal(err)
	}
	waiting := true
	return frame{Type: "page_ask", Title: title, Form: raw, Waiting: &waiting}
}

func TestAskPageHostsARenderedPageMarkedWaiting(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, askFrame(t, threeQuestionBody(), "Plan"))
	if err != nil || !hostedPageID.MatchString(reply.PageID) {
		t.Fatalf("page_ask = %+v, %v, want a pg_ id", reply, err)
	}
	view := nextFrame(t, r.watcher, "artifact").Artifact
	if view.Origin != originTreehouse || !view.Waiting || !strings.Contains(view.HTML, questionPageMarker) || !strings.Contains(view.HTML, "Which lane?") {
		t.Fatalf("clients get the daemon's page, waiting: %+v", view)
	}
	if line := askedLine(reply, 3); !strings.Contains(line, "q1 to q3, then submitted") {
		t.Fatalf("askedLine = %q", line)
	}
}

func TestAskPageRefusesABadFormAndANonDurableHost(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	bad := frame{Type: "page_ask", Title: "Plan", Form: rawJSON(`{"questions":[{"question":"q","options":[{"label":"a","description":"b"}]}]}`)}
	if reply, err := r.call(s, bad); err == nil || !strings.Contains(err.Error(), "2 to 4 options") {
		t.Fatalf("a one-option question = %+v, %v", reply, err)
	}
	if reply, err := r.call(s, frame{Type: "page_ask", Title: "Plan", Form: rawJSON(`not json`)}); err == nil {
		t.Fatalf("a form that is not JSON = %+v", reply)
	}
	if err := r.d.setHostKind(hostPersonal); err != nil {
		t.Fatal(err)
	}
	if reply, err := r.call(s, askFrame(t, threeQuestionBody(), "Plan")); err == nil || reply.Reason != reasonNotDurable {
		t.Fatalf("a personal host = %+v, %v, want %s", reply, err, reasonNotDurable)
	}
}

func TestOnlyTheSubmitKeyClearsWaitingAndEarnsTheNotice(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, askFrame(t, threeQuestionBody(), "Plan"))
	if err != nil {
		t.Fatal(err)
	}
	page := reply.PageID
	nextFrame(t, r.watcher, "artifact")
	for number, value := range []string{`{"question":"Which lane?","picks":[1],"labels":["Safe"],"text":""}`, `{"picks":[0,2],"labels":["ser8","mac"],"text":""}`, `{"picks":[],"labels":[],"text":"no"}`} {
		if _, err := r.d.storeWrite(page, questionKey(number+1), rawJSON(value), nil, byPerson, nil); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * answerNoticeDelay)
	if got := s.inbox.take(false); len(got) != 0 {
		t.Fatalf("answers before the submit earn no notice: %+v", got)
	}
	r.d.apps.mu.Lock()
	waiting := r.d.apps.artifacts[page].Waiting
	r.d.apps.mu.Unlock()
	if !waiting {
		t.Fatal("the page keeps waiting until the person submits")
	}
	if _, err := r.d.storeWrite(page, questionSubmittedKey, rawJSON(`{"answered":3}`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	if update := nextFrame(t, r.watcher, "artifact_update"); update.ArtifactID != page || update.Waiting == nil || *update.Waiting {
		t.Fatalf("a submit tells clients the page stopped waiting: %+v", update)
	}
	var notices []inboxMessage
	waitFor(t, "the submit notice", 5*time.Second, func() bool {
		notices = append(notices, s.inbox.take(false)...)
		return len(notices) > 0
	})
	if !strings.Contains(notices[0].Text, "q1, q2, q3, submitted changed") || strings.Contains(notices[0].Text, "Safe") {
		t.Fatalf("the notice names every question key and no value: %q", notices[0].Text)
	}
	store, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err != nil || len(store.Entries) != 4 {
		t.Fatalf("the seat reads 3 answers and the submit: %+v, %v", store, err)
	}
}

func TestReplacingAQuestionPageClearsItsAnswersButNotTheOwnersReplies(t *testing.T) {
	r := durableRig(t)
	s, _ := r.seat("scientist-evie")
	reply, err := r.call(s, askFrame(t, threeQuestionBody(), "Plan"))
	if err != nil {
		t.Fatal(err)
	}
	page := reply.PageID
	for key, value := range map[string]string{"q1": `{"picks":[0]}`, "submitted": `{"answered":3}`, replyKeyPrefix + "1-a": `"hello"`} {
		r.d.apps.mu.Lock()
		_, err := r.d.storeLocked(page).put(key, rawJSON(value), nil, byPerson, time.Now().Add(-time.Hour))
		r.d.apps.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	again := askFrame(t, threeQuestionBody(), "Plan v2")
	again.PageID = page
	if _, err := r.call(s, again); err != nil {
		t.Fatalf("replace = %v", err)
	}
	store, err := r.call(s, frame{Type: "page_store_read", PageID: page})
	if err != nil || len(store.Entries) != 1 || store.Entries[0].Key != replyKeyPrefix+"1-a" {
		t.Fatalf("only the owner's reply survives a new form: %+v, %v", store, err)
	}
}
