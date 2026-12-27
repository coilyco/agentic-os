package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// menu-goldens.json is what the client's own choices.ts read and typed for every
// recorded screen. Regenerate it with aterm-client/scripts/menu-goldens.mjs (COI-5892).
type menuGolden struct {
	Typed   string                      `json:"typed"`
	Note    string                      `json:"note"`
	Screens map[string]menuGoldenScreen `json:"screens"`
}

type menuGoldenScreen struct {
	Choice json.RawMessage `json:"choice"`
	Each   []struct {
		Single  []string `json:"single"`
		Typed   []string `json:"typed"`
		Noted   []string `json:"noted"`
		Preview []string `json:"preview"`
		Chat    bool     `json:"chat"`
	} `json:"each"`
	Picks *struct {
		None  []string   `json:"none"`
		Each  [][]string `json:"each"`
		Every []string   `json:"every"`
	} `json:"picks"`
	Advance int `json:"advance"`
	Echo    int `json:"echo"`
	NextRow int `json:"nextRow"`
}

func loadMenuGolden(t *testing.T) menuGolden {
	t.Helper()
	raw, err := os.ReadFile("testdata/menu-goldens.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden menuGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	return golden
}

// screenLines reads a recorded screen as the generator did.
func screenLines(t *testing.T, path string) []string {
	t.Helper()
	// The generator ran from the repo root, and these tests run from aterm/.
	local := strings.TrimPrefix(path, "aterm/")
	if strings.HasPrefix(path, "aterm-client/") {
		local = filepath.Join("..", path)
	}
	raw, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
}

func asJSONValue(t *testing.T, raw []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestDetectMenuReadsEveryRecordedScreenAsTheClientDoes(t *testing.T) {
	golden := loadMenuGolden(t)
	if len(golden.Screens) < 40 {
		t.Fatalf("only %d goldens, the generator did not cover the recorded screens", len(golden.Screens))
	}
	for path, want := range golden.Screens {
		t.Run(filepath.Base(path), func(t *testing.T) {
			got := detectMenu(screenLines(t, path))
			if string(want.Choice) == "null" {
				if got != nil {
					t.Fatalf("read a menu where the client reads none: %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("read no menu where the client reads one")
			}
			gotJSON, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON := bytes.ReplaceAll(want.Choice, []byte(`"freeText"`), []byte(`"free_text"`))
			if !reflect.DeepEqual(asJSONValue(t, gotJSON), asJSONValue(t, wantJSON)) {
				t.Fatalf("menu differs from the client's\n got  %s\n want %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestMenuKeysMatchTheClientsOnEveryRecordedMenu(t *testing.T) {
	golden := loadMenuGolden(t)
	same := func(t *testing.T, what string, got, want []string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	for path, want := range golden.Screens {
		if string(want.Choice) == "null" {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			m := detectMenu(screenLines(t, path))
			if m == nil {
				t.Fatal("no menu")
			}
			for at, each := range want.Each {
				same(t, "single", m.keysFor(at, "", ""), each.Single)
				same(t, "preview", m.keysToPreview(at), each.Preview)
				if m.isChatRow(at) != each.Chat {
					t.Errorf("option %d chat row %v, client %v", at, !each.Chat, each.Chat)
				}
				if m.Options[at].FreeText {
					same(t, "typed", m.keysFor(at, golden.Typed, ""), each.Typed)
				}
				if m.takesNote(at) != (each.Noted != nil) {
					t.Errorf("option %d takes a note %v, client %v", at, m.takesNote(at), each.Noted != nil)
				}
				if each.Noted != nil {
					same(t, "noted", m.keysFor(at, "", golden.Note), each.Noted)
				}
			}
			if want.Picks != nil {
				same(t, "no picks", m.keysForPicks(nil, golden.Typed), want.Picks.None)
				every := make([]int, len(m.Options))
				for at := range every {
					every[at] = at
					same(t, "one pick", m.keysForPicks([]int{at}, golden.Typed), want.Picks.Each[at])
				}
				same(t, "every pick", m.keysForPicks(every, golden.Typed), want.Picks.Every)
			}
			if m.advanceIndex() != want.Advance || m.echoIndex() != want.Echo || m.nextRowIndex() != want.NextRow {
				t.Errorf("advance %d echo %d next %d, client %d %d %d", m.advanceIndex(), m.echoIndex(), m.nextRowIndex(), want.Advance, want.Echo, want.NextRow)
			}
		})
	}
}
