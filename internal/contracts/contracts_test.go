package contracts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/contracts"
)

func write(t *testing.T, path string, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("could not create %s: %s", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("could not write %s: %s", path, err)
	}
	return path
}

func TestCreateStoresEveryFieldAndReloadsIt(t *testing.T) {
	root := t.TempDir()
	contract := contracts.New("gerar-json", filepath.Join("assets", "hcl"), filepath.Join("assets", "output"))
	contract.InputFormat = "hcl"
	contract.OutputFormat = "json"
	contract.Addons = []string{"adicionar-origem"}
	contract.AddonsMode = "each"
	contract.Schema = filepath.Join(".hcl-utils", "schemas", "infra.yaml")

	path, err := contracts.Create(root, contract, false)
	if err != nil {
		t.Fatalf("could not create the contract: %s", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("could not read the contract: %s", err)
	}
	if !strings.HasPrefix(string(content), "version: 1\n") {
		t.Fatalf("expected version first, got:\n%s", content)
	}

	reloaded, err := contracts.Load(root, "gerar-json")
	if err != nil {
		t.Fatalf("could not load the contract: %s", err)
	}
	if reloaded.Name != "gerar-json" || reloaded.OutputFormat != "json" ||
		reloaded.AddonsMode != "each" || len(reloaded.Addons) != 1 ||
		reloaded.Addons[0] != "adicionar-origem" ||
		reloaded.Schema != filepath.Join(".hcl-utils", "schemas", "infra.yaml") {
		t.Fatalf("the reloaded contract lost data: %+v", reloaded)
	}

	if _, err := contracts.Create(root, contract, false); err == nil ||
		!strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected a duplicate error, got %v", err)
	}
	if _, err := contracts.Create(root, contract, true); err != nil {
		t.Fatalf("expected --overwrite to succeed, got %s", err)
	}
}

func TestLoadAppliesDefaultsAndRejectsInvalidRecipes(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, ".hcl-utils", "contracts")
	write(t, filepath.Join(directory, "minimal.yaml"), "version: 1\ninput: a\noutput: b\n")

	minimal, err := contracts.Load(root, "minimal")
	if err != nil {
		t.Fatalf("could not load the minimal contract: %s", err)
	}
	if minimal.InputFormat != "hcl" || minimal.OutputFormat != "hcl" || minimal.AddonsMode != "batch" {
		t.Fatalf("expected the documented defaults, got %+v", minimal)
	}

	cases := map[string]string{
		"version: 99\ninput: a\noutput: b\n":                         "contract version must be 1",
		"version: 1\ninput: a\noutput: b\nextra: 1\n":                "unknown contract fields: extra",
		"version: 1\ninput: 3\noutput: b\n":                          "input and output must be strings",
		"version: 1\ninput: a\noutput: b\noutput_format: toml\n":     "output_format also accepts tf",
		"version: 1\ninput: a\noutput: b\naddons_mode: sometimes\n":  "addons_mode must be batch or each",
		"version: 1\ninput: a\noutput: b\naddons: [Invalid]\n":       "addon name must match",
		"version: 1\ninput: /etc\noutput: b\n":                       "contract input must be relative",
		"version: 1\ninput: a\noutput: b\nschema: ../outside.yaml\n": "contract schema must be relative",
	}
	for content, expected := range cases {
		write(t, filepath.Join(directory, "candidate.yaml"), content)
		_, err := contracts.Load(root, "candidate")
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q for:\n%s\ngot %v", expected, content, err)
		}
	}
}

func TestListSeparatesValidAndInvalidRecipes(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, ".hcl-utils", "contracts")
	write(t, filepath.Join(directory, "good.yaml"), "version: 1\ninput: a\noutput: b\n")
	write(t, filepath.Join(directory, "bad.yaml"), "version: 99\ninput: a\noutput: b\n")
	write(t, filepath.Join(directory, "notes.txt"), "ignored")

	found, problems, err := contracts.List(root)
	if err != nil {
		t.Fatalf("could not list contracts: %s", err)
	}
	if len(found) != 1 || found[0].Name != "good" {
		t.Fatalf("expected one valid contract, got %+v", found)
	}
	if len(problems) != 1 || !strings.Contains(problems[0][1], "version must be 1") {
		t.Fatalf("expected one diagnostic, got %+v", problems)
	}
}

func TestFindProjectRootWalksUpAndCanInitialize(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "assets", "hcl")
	if err := os.MkdirAll(filepath.Join(root, ".hcl-utils"), 0o755); err != nil {
		t.Fatalf("could not create the project marker: %s", err)
	}
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("could not create %s: %s", nested, err)
	}

	found, err := contracts.FindProjectRoot(nested, false)
	if err != nil {
		t.Fatalf("could not find the project root: %s", err)
	}
	if found != contracts.ResolvePath(root, ".") {
		t.Fatalf("expected %s, got %s", root, found)
	}

	elsewhere := t.TempDir()
	if _, err := contracts.FindProjectRoot(elsewhere, false); err == nil ||
		!strings.Contains(err.Error(), "no contract project found") {
		t.Fatalf("expected a missing project error, got %v", err)
	}
	initialized, err := contracts.FindProjectRoot(elsewhere, true)
	if err != nil || initialized != contracts.ResolvePath(elsewhere, ".") {
		t.Fatalf("expected the starting directory, got %s %v", initialized, err)
	}
}
