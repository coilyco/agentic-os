package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func writeRepositoryPlan(t *testing.T, root string, identities ...string) string {
	t.Helper()
	selections := make([]aosRepositorySelection, 0, len(identities))
	for _, identity := range identities {
		selections = append(selections, aosRepositorySelection{
			Identity: identity,
			Path:     filepath.Join(root, filepath.FromSlash(identity)),
			Source:   "test", Scope: "role-union", Reason: "test selection",
		})
	}
	plan := aosRepositoryPlan{
		Format: agentComposeRepositoryPlanYAMLFormat, ProjectsRoot: root,
		Inputs: []aosRepositoryPlanInput{{
			Identity: "owner/policy", Revision: "0123456789abcdef",
			Policy: aosRepositoryPolicyInput{Path: ".agents/roles.kdl", SHA256: "sha256:test"},
		}},
		Roles:     map[string][]aosRepositorySelection{"platform": selections},
		Residency: selections,
	}
	raw, err := yaml.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "repository-plan.yaml")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeLegacyRepositoryPlan(t *testing.T, root string, identities ...string) string {
	t.Helper()
	path := writeRepositoryPlan(t, root, identities...)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plan aosRepositoryPlan
	if err := yaml.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	plan.Format = agentComposeRepositoryPlanJSONFormat
	raw, err = json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "repository-plan.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAOSRepositoryPlanRejectsUnsortedResidency(t *testing.T) {
	root := t.TempDir()
	path := writeRepositoryPlan(t, root, "owner/two", "owner/one")
	_, err := loadAOSRepositoryPlan(path)
	if err == nil || !strings.Contains(err.Error(), "unsorted") {
		t.Fatalf("unsorted plan error = %v", err)
	}
}

var selectionScope = regexp.MustCompile(`(?m)^( *)scope: role-union$`)

func TestLoadAOSRepositoryPlanToleratesANewerProducersFields(t *testing.T) {
	root := t.TempDir()
	for name, edit := range map[string]func(string) string{
		"top level": func(plan string) string { return "invented: true\n" + plan },
		"inside a selection": func(plan string) string {
			return selectionScope.ReplaceAllString(plan, "${0}\n${1}invented: [a]")
		},
	} {
		path := editRepositoryPlan(t, writeRepositoryPlan(t, root, "owner/one"), edit)
		plan, err := loadAOSRepositoryPlan(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(plan.Residency) != 1 || plan.Residency[0].Identity != "owner/one" {
			t.Fatalf("%s: residency = %+v", name, plan.Residency)
		}
		if !plan.Unverified {
			t.Fatalf("%s: a partly understood plan must not authorize cleanup", name)
		}
		var stderr strings.Builder
		plan.warnAhead(&stderr, path)
		if !strings.Contains(stderr.String(), "invented") {
			t.Fatalf("%s: warning does not name the field: %q", name, stderr.String())
		}
	}
}

func TestLoadAOSRepositoryPlanStillRejectsWhatItCannotTrust(t *testing.T) {
	root := t.TempDir()
	for name, edit := range map[string]func(string) string{
		"a known field of the wrong type": func(plan string) string {
			return "invented: true\n" + strings.Replace(plan, "residency:", "residency: nope\nwas:", 1)
		},
		"a newer format": func(plan string) string {
			return "invented: true\n" + strings.Replace(plan, "repositories.v2", "repositories.v3", 1)
		},
		"a duplicate key": func(plan string) string { return "format: again\n" + plan },
	} {
		path := editRepositoryPlan(t, writeRepositoryPlan(t, root, "owner/one"), edit)
		if plan, err := loadAOSRepositoryPlan(path); err == nil {
			t.Fatalf("%s: loaded %+v", name, plan)
		}
	}
}

func editRepositoryPlan(t *testing.T, path string, edit func(string) string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := edit(string(raw))
	if edited == string(raw) {
		t.Fatalf("edit left the plan unchanged:\n%s", raw)
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAOSRepositoryPlanAcceptsLegacyJSON(t *testing.T) {
	root := t.TempDir()
	path := writeLegacyRepositoryPlan(t, root, "owner/one")
	plan, err := loadAOSRepositoryPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Residency[0].Identity; got != "owner/one" {
		t.Fatalf("legacy residency identity = %q", got)
	}
}

func TestRepositoryPlanPathPrefersYAMLAndFallsBackToJSON(t *testing.T) {
	home := t.TempDir()
	planDir := filepath.Join(home, ".agent-compose")
	if err := os.MkdirAll(planDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(planDir, "repository-plan.yaml")
	jsonPath := filepath.Join(planDir, "repository-plan.json")
	if got := repositoryPlanPath(home); got != yamlPath {
		t.Fatalf("missing plan path = %q, want %q", got, yamlPath)
	}
	if err := os.WriteFile(jsonPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := repositoryPlanPath(home); got != jsonPath {
		t.Fatalf("legacy plan path = %q, want %q", got, jsonPath)
	}
	if err := os.WriteFile(yamlPath, []byte("format: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := repositoryPlanPath(home); got != yamlPath {
		t.Fatalf("current plan path = %q, want %q", got, yamlPath)
	}
}

func TestRepositoriesCommandEmitsCompiledResidency(t *testing.T) {
	root := t.TempDir()
	path := writeRepositoryPlan(t, root, "owner/one", "owner/two")
	command := newCommand()
	var output bytes.Buffer
	command.Writer = &output
	if err := command.Run(
		context.Background(),
		[]string{"aos", "repositories", "--plan", path, "--format", "lines"},
	); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "owner/one\nowner/two\n" {
		t.Fatalf("lines output = %q", got)
	}
}

// Literal YAML in the PRODUCER's shape: marshalling this package's own struct
// would prove only that it round-trips itself, and the struct was wrong.
func TestLoadAOSRepositoryPlanAcceptsBindingSkills(t *testing.T) {
	root := t.TempDir()
	plan := "format: " + agentComposeRepositoryPlanYAMLFormat + "\n" +
		"projects_root: " + root + "\n" +
		"inputs:\n" +
		"  - identity: owner/policy\n" +
		"    revision: 0123456789abcdef\n" +
		"    policy:\n" +
		"      path: .agents/roles.kdl\n" +
		"      sha256: sha256:test\n" +
		"roles:\n" +
		"  prod-manager:\n" +
		"    - identity: owner/lore\n" +
		"      path: " + filepath.Join(root, "owner", "lore") + "\n" +
		"      source: owner/policy\n" +
		"      scope: provider\n" +
		"      reason: role \"prod-manager\" uses skill-provider repository \"lore\"\n" +
		"      required: true\n" +
		"      skills:\n" +
		"        - '*'\n" +
		"      binding_skills:\n" +
		"        - lore-method-*\n" +
		"        - lore-self-compensation\n" +
		"      name: lore\n" +
		"      declared_by: owner/policy\n" +
		"residency:\n" +
		"  - identity: owner/lore\n" +
		"    path: " + filepath.Join(root, "owner", "lore") + "\n" +
		"    source: owner/policy\n" +
		"    scope: provider\n" +
		"    reason: role \"prod-manager\" uses skill-provider repository \"lore\"\n"
	path := filepath.Join(t.TempDir(), "repository-plan.yaml")
	if err := os.WriteFile(path, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadAOSRepositoryPlan(path)
	if err != nil {
		t.Fatalf("binding_skills rejected: %v", err)
	}
	selection := loaded.Roles["prod-manager"][0]
	// Dropped rather than carried would still pass the load above.
	if len(selection.BindingSkills) != 2 || selection.BindingSkills[0] != "lore-method-*" {
		t.Errorf("BindingSkills = %v, want both entries in order", selection.BindingSkills)
	}
	if len(selection.Skills) != 1 || selection.Skills[0] != "*" {
		t.Errorf("Skills = %v, want the wildcard beside it", selection.Skills)
	}
	if selection.Name != "lore" || !selection.Required {
		t.Errorf("selection = %+v, want the provider fields preserved", selection)
	}
}
