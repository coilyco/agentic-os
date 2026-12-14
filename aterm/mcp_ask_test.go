package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakeAsker answers one call with answer, keeping what it was asked.
func fakeAsker(answer choiceAnswer, err error) (func([]choiceAsk) (choiceAnswer, error), *[]choiceAsk) {
	var asked []choiceAsk
	return func(asks []choiceAsk) (choiceAnswer, error) {
		asked = append(asked, asks...)
		return answer, err
	}, &asked
}

const twoOptions = `"options":[{"label":"yes","description":"ship"},{"label":"no","description":"hold"}]`

const oneQuestion = `{"question":"Ship it?",` + twoOptions + `}`

const twoQuestions = `{"questions":[
	{"question":"First?","header":"One",` + twoOptions + `},
	{"question":"Second?","multiSelect":true,"allow_other":false,` + twoOptions + `}]}`

func answeredAs(label string) askedAnswer {
	return askedAnswer{Question: label + "?", Picks: []int{0}, Labels: []string{label}}
}

func TestAskChoiceSingleQuestionKeepsItsOldShape(t *testing.T) {
	ask, asked := fakeAsker(choiceAnswer{State: "answered", Picks: []int{0}, Labels: []string{"yes"}}, nil)
	out, failed := askFromArguments(json.RawMessage(oneQuestion), ask)
	if failed || out != `{"labels":["yes"],"picks":[0],"text":""}` || len(*asked) != 1 {
		t.Fatalf("got %q failed=%v asked=%v", out, failed, *asked)
	}
}

func TestAskChoiceTakesTypedAnswersUnlessTurnedOff(t *testing.T) {
	ask, asked := fakeAsker(choiceAnswer{State: "answered"}, nil)
	if out, failed := askFromArguments(json.RawMessage(twoQuestions), ask); failed {
		t.Fatal(out)
	}
	if got := *asked; !got[0].AllowOther || got[0].Multi || got[1].AllowOther || !got[1].Multi {
		t.Fatalf("typed answers default on, and multiSelect reaches the daemon: %+v", got)
	}
}

func TestAskChoiceShowsTheRecommendedOptionFirstAndAnswersInTheSeatsOrder(t *testing.T) {
	// The daemon picked the first shown option, which the seat wrote second.
	ask, asked := fakeAsker(choiceAnswer{State: "answered", Picks: []int{0}, Labels: []string{"b"}}, nil)
	out, failed := askFromArguments(json.RawMessage(`{"question":"Which?","options":[
		{"label":"a","description":"one","preview":"A | B"},
		{"label":"b","description":"two","recommended":true}]}`), ask)
	shown := (*asked)[0].Options
	if failed || shown[0].Label != "b" || !shown[0].Recommended || shown[1].Preview != "A | B" {
		t.Fatalf("the recommended option should show first: %+v %q", shown, out)
	}
	if !strings.Contains(out, `"picks":[1]`) {
		t.Fatalf("picks should index the options as the seat wrote them: %q", out)
	}
}

func TestAskChoiceRefusesBeforeShowingAnyCard(t *testing.T) {
	question := `{"question":"q",` + twoOptions + `}`
	cases := map[string]string{
		"both shapes":     `{"question":"x",` + twoOptions + `,"questions":[` + question + `]}`,
		"five questions":  `{"questions":[` + strings.Repeat(question+",", 4) + question + `]}`,
		"a later invalid": `{"questions":[` + question + `,{"question":"bad"}]}`,
		"one option":      `{"question":"q","options":[{"label":"a","description":"x"}]}`,
		"five options":    `{"question":"q","options":[` + strings.Repeat(`{"label":"a","description":"x"},`, 4) + `{"label":"a","description":"x"}]}`,
		"no description":  `{"question":"q","options":[{"label":"a","description":"x"},{"label":"b"}]}`,
	}
	for name, arguments := range cases {
		ask, asked := fakeAsker(choiceAnswer{State: "answered"}, nil)
		if out, failed := askFromArguments(json.RawMessage(arguments), ask); !failed || len(*asked) != 0 {
			t.Errorf("%s: failed=%v asked=%v out=%q", name, failed, *asked, out)
		}
	}
}

func TestAskChoiceReportsAQuestionStillWaitingWithoutFailing(t *testing.T) {
	ask, _ := fakeAsker(choiceAnswer{State: "waiting", AskID: "abc", Reason: waitingNote("abc"),
		Answers: []askedAnswer{answeredAs("yes")}}, nil)
	out, failed := askFromArguments(json.RawMessage(twoQuestions), ask)
	if failed || !strings.Contains(out, `"state":"waiting"`) || !strings.Contains(out, `"ask_id":"abc"`) ||
		!strings.Contains(out, "answer-abc") || !strings.Contains(out, `"labels":["yes"]`) {
		t.Fatalf("got %q failed=%v", out, failed)
	}
}

func TestAskChoiceKeepsEarlierAnswersWhenALaterOneIsDismissed(t *testing.T) {
	ask, _ := fakeAsker(choiceAnswer{State: "cancelled", Reason: dismissedReason,
		Answers: []askedAnswer{answeredAs("yes")}}, nil)
	out, failed := askFromArguments(json.RawMessage(twoQuestions), ask)
	if !failed || !strings.Contains(out, "question 2 of 2: the ask was cancelled: a client dismissed it") ||
		!strings.Contains(out, `"labels":["yes"]`) {
		t.Fatalf("got %q failed=%v", out, failed)
	}
}

func TestAskChoiceReportsATransportErrorWithProgress(t *testing.T) {
	ask, _ := fakeAsker(choiceAnswer{Answers: []askedAnswer{answeredAs("yes")}}, errors.New("the daemon went away"))
	out, failed := askFromArguments(json.RawMessage(twoQuestions), ask)
	if !failed || !strings.HasPrefix(out, "the daemon went away. Answered before that:") {
		t.Fatalf("got %q failed=%v", out, failed)
	}
}
