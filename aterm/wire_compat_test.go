package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestADaemonSendsTheDraftingFlagUnderBothNames(t *testing.T) {
	for name, value := range map[string]any{"view": sessionView{Drafted: true}, "status": sessionStatus{Drafted: true}} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{`"operator_drafting":true`, `"kai_drafting":true`} {
			if !strings.Contains(string(raw), field) {
				t.Errorf("%s frame lacks %s: %s", name, field, raw)
			}
		}
	}
}

func TestAReaderTakesEitherNameForTheDraftingFlag(t *testing.T) {
	cases := map[string]string{
		"old daemon":  `{"name":"a","kai_drafting":true}`,
		"new daemon":  `{"name":"a","operator_drafting":true}`,
		"both":        `{"name":"a","operator_drafting":true,"kai_drafting":true}`,
		"not drafted": `{"name":"a","operator_drafting":false,"kai_drafting":false}`,
	}
	for name, raw := range cases {
		want := name != "not drafted"
		var view sessionView
		if err := json.Unmarshal([]byte(raw), &view); err != nil {
			t.Fatal(err)
		}
		var status sessionStatus
		if err := json.Unmarshal([]byte(raw), &status); err != nil {
			t.Fatal(err)
		}
		if view.Drafted != want || status.Drafted != want || view.Name != "a" || status.Name != "a" {
			t.Errorf("%s: view %v status %v (want drafted %v), names %q %q", name, view.Drafted, status.Drafted, want, view.Name, status.Name)
		}
	}
}
