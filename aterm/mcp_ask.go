package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The bounds Claude Code's own AskUserQuestion takes, which these tools replace.
const (
	maxQuestionsPerCall = 4
	minToolOptions      = 2
	maxToolOptions      = 4
)

type askOptionInput struct {
	Label       string `json:"label" jsonschema:"the choice, short"`
	Description string `json:"description" jsonschema:"what picking it means or leads to"`
	Preview     string `json:"preview,omitempty" jsonschema:"plain text the card can show in monospace to compare choices, such as a layout or a snippet"`
	Recommended bool   `json:"recommended,omitempty" jsonschema:"the option you recommend. It is shown first with a badge, so leave that out of the label"`
}

type askQuestionInput struct {
	Question   string           `json:"question,omitempty"`
	Header     string           `json:"header,omitempty" jsonschema:"a short label above the question"`
	AllowOther *bool            `json:"allow_other,omitempty" jsonschema:"typing an answer is on unless this is false"`
	Multi      bool             `json:"multiSelect,omitempty" jsonschema:"allow more than one pick"`
	Options    []askOptionInput `json:"options,omitempty" jsonschema:"2 to 4 choices"`
}

type askChoiceInput struct {
	askQuestionInput
	Questions []askQuestionInput `json:"questions,omitempty" jsonschema:"up to four questions, each shaped like the single-question fields here, instead of them"`
}

// ask is the question as the daemon takes it, recommended options first. order maps
// each shown position back to the one the seat wrote.
func (in askQuestionInput) ask() (choiceAsk, []int, error) {
	if len(in.Options) < minToolOptions || len(in.Options) > maxToolOptions {
		return choiceAsk{}, nil, fmt.Errorf("an ask takes %d to %d options", minToolOptions, maxToolOptions)
	}
	order := make([]int, len(in.Options))
	for index, option := range in.Options {
		if strings.TrimSpace(option.Description) == "" {
			return choiceAsk{}, nil, fmt.Errorf("option %d has no description", index)
		}
		order[index] = index
	}
	rank := func(index int) int {
		if in.Options[index].Recommended {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(order, func(a, b int) int { return rank(a) - rank(b) })
	out := choiceAsk{Question: in.Question, Header: in.Header, Multi: in.Multi,
		AllowOther: in.AllowOther == nil || *in.AllowOther}
	for _, index := range order {
		out.Options = append(out.Options, choiceOption(in.Options[index]))
	}
	return out, order, validateAsk(out)
}

// seatPicks turns shown positions back into the seat's own.
func seatPicks(order, picks []int) []int {
	if picks == nil {
		return nil
	}
	out := make([]int, 0, len(picks))
	for _, pick := range picks {
		if pick >= 0 && pick < len(order) {
			out = append(out, order[pick])
		}
	}
	return out
}

// askFromArguments runs ask_choice: one question in the top-level fields, or up to
// four in `questions`, shown one card at a time. docs/aterm-daemon.md
func askFromArguments(arguments json.RawMessage, ask func([]choiceAsk) (choiceAnswer, error)) (string, bool) {
	var params askChoiceInput
	if err := json.Unmarshal(arguments, &params); err != nil {
		return err.Error(), true
	}
	inputs := params.Questions
	switch {
	case len(inputs) > 0 && params.Question != "":
		return "give either question or questions, not both", true
	case len(inputs) == 0:
		inputs = []askQuestionInput{params.askQuestionInput}
	case len(inputs) > maxQuestionsPerCall:
		return fmt.Sprintf("an ask takes at most %d questions", maxQuestionsPerCall), true
	}
	asks, orders := make([]choiceAsk, len(inputs)), make([][]int, len(inputs))
	for index, one := range inputs {
		var err error
		if asks[index], orders[index], err = one.ask(); err != nil {
			return fmt.Sprintf("question %d: %v", index+1, err), true
		}
	}
	answer, err := ask(asks)
	// Answers come back in the order asked, the answered ones first.
	answered := slices.Clone(answer.Answers)
	for index := range min(len(answered), len(orders)) {
		answered[index].Picks = seatPicks(orders[index], answered[index].Picks)
	}
	switch {
	case err != nil:
		return withProgress(err.Error(), answered), true
	case answer.State == "waiting":
		waiting := map[string]any{"state": answer.State, "ask_id": answer.AskID, "note": answer.Reason}
		if len(answered) > 0 {
			waiting["answers"] = answered
		}
		encoded, _ := json.Marshal(waiting)
		return string(encoded), false
	case answer.State != "answered":
		reason := fmt.Sprintf("the ask was %s: %s", strings.ReplaceAll(answer.State, "_", " "), answer.Reason)
		if len(asks) > 1 {
			reason = fmt.Sprintf("question %d of %d: %s", len(answered)+1, len(asks), reason)
		}
		return withProgress(reason, answered), true
	case len(asks) > 1:
		encoded, _ := json.Marshal(map[string]any{"answers": answered})
		return string(encoded), false
	}
	single := map[string]any{"picks": seatPicks(orders[0], answer.Picks), "labels": answer.Labels, "text": answer.Text}
	if answer.CardSeat != "" {
		single["shown_on"] = answer.CardSeat
	}
	encoded, _ := json.Marshal(single)
	return string(encoded), false
}

// withProgress appends what was already answered to a failure, so a seat that
// asked four questions keeps the answers given before one was dismissed.
func withProgress(message string, answers []askedAnswer) string {
	if len(answers) == 0 {
		return message
	}
	encoded, _ := json.Marshal(map[string]any{"answers": answers})
	return message + ". Answered before that: " + string(encoded)
}
