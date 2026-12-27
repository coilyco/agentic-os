package main

import (
	"strings"
	"testing"
	"time"
)

// heard collects what a seat's inbox holds once the notice window has run.
func heard(t *testing.T, s *ptySession) []inboxMessage {
	t.Helper()
	var got []inboxMessage
	waitFor(t, "a notice for "+s.name, 5*time.Second, func() bool {
		got = append(got, s.inbox.take(false)...)
		return len(got) > 0
	})
	return got
}

func quiet(t *testing.T, s *ptySession) {
	t.Helper()
	time.Sleep(3 * answerNoticeDelay)
	if more := s.inbox.take(false); len(more) != 0 {
		t.Fatalf("%s (%s) should hear nothing: %+v", s.name, s.role, more)
	}
}

func TestAnAnswerOnAPageWhoseSeatEndedReachesOneLiveSeatOfItsRole(t *testing.T) {
	r := durableRig(t)
	publisher, cwd := r.seatAs("scientist-evie", "scientist")
	peer, _ := r.seatAs("scientist-ada", "scientist")
	director, _ := r.seatAs("prod-director-gem", directorRole)
	other, _ := r.seatAs("game-dev-pip", "game-dev")
	page := r.host(publisher, cwd, "<p>which?</p>", true)
	exitSeat(t, publisher)

	if _, err := r.d.storeWrite(page, "pick", rawJSON(`"b"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	got := heard(t, peer)
	if len(got) != 1 || !strings.Contains(got[0].Text, `page `+page+` "Pick a date": pick changed, rev 1`) {
		t.Fatalf("the role's seat hears one notice naming the key: %+v", got)
	}
	quiet(t, director)
	quiet(t, other)
}

func TestAnAnswerFallsToTheDirectorWhenNoSeatOfThePagesRoleIsUp(t *testing.T) {
	r := durableRig(t)
	publisher, cwd := r.seatAs("scientist-evie", "scientist")
	director, _ := r.seatAs("prod-director-gem", directorRole)
	other, _ := r.seatAs("game-dev-pip", "game-dev")
	page := r.host(publisher, cwd, "<p>which?</p>", true)
	exitSeat(t, publisher)

	if _, err := r.d.storeWrite(page, "pick", rawJSON(`"b"`), nil, byPerson, nil); err != nil {
		t.Fatal(err)
	}
	if got := heard(t, director); len(got) != 1 || !strings.Contains(got[0].Text, "page "+page) {
		t.Fatalf("the director hears the answer: %+v", got)
	}
	quiet(t, other)
}

func TestAReplyOnAPageWhoseSeatEndedIsTypedIntoAFallbackSeatAndKept(t *testing.T) {
	r := durableRig(t)
	publisher, cwd := r.seatAs("scientist-evie", "scientist")
	director, _ := r.seatAs("prod-director-gem", directorRole)
	page := r.host(publisher, cwd, "<p>no form here</p>", true)
	exitSeat(t, publisher)

	reply, err := r.person().request(frame{Type: "page_reply", ArtifactID: page, Body: "ship it"})
	if err != nil || reply.Type != "page_replied" || reply.Delivered != 1 {
		t.Fatalf("a reply with the director up = %+v, %v, want delivered 1", reply, err)
	}
	got := heard(t, director)
	want := "[from the owner, on page \"Pick a date\" (" + page + "), published by scientist-evie, which has closed] ship it"
	if undated(got[0].Text) != want {
		t.Fatalf("typed %q, want %q", got[0].Text, want)
	}

	exitSeat(t, director)
	reply, err = r.person().request(frame{Type: "page_reply", ArtifactID: page, Body: "anyone?"})
	if err != nil || reply.Delivered != 0 {
		t.Fatalf("a reply with no seat up = %+v, %v, want delivered 0 and the reply kept", reply, err)
	}
}
