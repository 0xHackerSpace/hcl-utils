package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/cli"
)

type result struct {
	status int
	stdout string
	stderr string
}

func run(t *testing.T, arguments ...string) result {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	status := cli.Run(arguments, stdout, stderr)
	return result{status: status, stdout: stdout.String(), stderr: stderr.String()}
}

// workspace creates a temporary project and makes it the working directory.
func workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	chdir(t, root)
	return root
}

func chdir(t *testing.T, directory string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatalf("could not read the working directory: %s", err)
	}
	if err := os.Chdir(directory); err != nil {
		t.Fatalf("could not enter %s: %s", directory, err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
}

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

func readDocument(t *testing.T, path string) *canonical.Object {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("could not read %s: %s", path, err)
	}
	value, err := canonical.DecodeJSON(data)
	if err != nil {
		t.Fatalf("could not decode %s: %s", path, err)
	}
	object, ok := value.(*canonical.Object)
	if !ok {
		t.Fatalf("%s is not an object", path)
	}
	return object
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestCLIReportsEveryInvalidDocumentAsJSON(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "one.json"), "{")
	write(t, filepath.Join(root, "two.json"), "[")

	outcome := run(t, "validate", "--input", root, "--input-format", "json", "--diagnostic-format", "json")

	if outcome.status != 1 {
		t.Fatalf("expected exit code 1, got %d", outcome.status)
	}
	value, err := canonical.DecodeJSON([]byte(outcome.stderr))
	if err != nil {
		t.Fatalf("expected JSON diagnostics, got %q", outcome.stderr)
	}
	if items, ok := value.([]any); !ok || len(items) != 2 {
		t.Fatalf("expected two diagnostics, got %q", outcome.stderr)
	}
}

func TestCLIValidateAcceptsAValidTree(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "main.tf"), "name = \"value\"\n")

	outcome := run(t, "validate", "--input", root)

	if outcome.status != 0 || outcome.stderr != "" {
		t.Fatalf("expected a clean validation, got %d %q", outcome.status, outcome.stderr)
	}
}

func TestCLISynthesizesCanonicalYAMLToHCL(t *testing.T) {
	root := t.TempDir()
	source := write(t, filepath.Join(root, "source.yaml"),
		"resource:\n  - __is_block__: true\n    __labels__: [aws_s3_bucket, logs]\n    bucket: logs\n")
	destination := filepath.Join(root, "output.hcl")

	outcome := run(t, "synth", "--input", source, "--input-format", "yaml", "--output", destination)

	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	content, err := os.ReadFile(destination)
	if err != nil {
		t.Fatalf("could not read the output: %s", err)
	}
	if !strings.Contains(string(content), `resource "aws_s3_bucket" "logs"`) {
		t.Fatalf("expected a labelled block, got:\n%s", content)
	}
}

func TestCLISynthRefusesToReplaceOutputWithoutOverwrite(t *testing.T) {
	root := t.TempDir()
	source := write(t, filepath.Join(root, "main.tf"), "name = \"value\"\n")
	destination := write(t, filepath.Join(root, "main.json"), "{}\n")

	outcome := run(t, "synth", "--input", source, "--output", destination, "--output-format", "json")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "already exists") {
		t.Fatalf("expected an overwrite error, got %d %q", outcome.status, outcome.stderr)
	}

	outcome = run(t, "synth", "--input", source, "--output", destination, "--output-format", "json", "--overwrite")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	if value, _ := readDocument(t, destination).Get("name"); value != "value" {
		t.Fatalf("expected the replaced document, got %v", value)
	}
}

func TestContractCreateListAndRunFromSubdirectory(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "hcl", "main.tf"), "name = \"value\"\n")

	outcome := run(t, "contract", "create", "gerar-json",
		"--input", "assets/hcl", "--output", "assets/output", "--output-format", "json")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	if !exists(filepath.Join(root, ".hcl-utils", "contracts", "gerar-json.yaml")) {
		t.Fatal("expected the contract file to be created")
	}

	outcome = run(t, "contract", "list")
	if outcome.status != 0 || !strings.Contains(outcome.stdout, "gerar-json") {
		t.Fatalf("expected the contract in the table, got %d %q", outcome.status, outcome.stdout)
	}

	chdir(t, filepath.Join(root, "assets", "hcl"))
	outcome = run(t, "contract", "run", "gerar-json")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	if !exists(filepath.Join(root, "assets", "output", "main.json")) {
		t.Fatal("expected the contract output to be published")
	}
}

func TestContractCreateRejectsAbsoluteAndDuplicatePaths(t *testing.T) {
	root := workspace(t)

	if outcome := run(t, "contract", "create", "valid-contract",
		"--input", "input", "--output", "output"); outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	outcome := run(t, "contract", "create", "valid-contract", "--input", "input", "--output", "output")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "already exists") {
		t.Fatalf("expected a duplicate error, got %d %q", outcome.status, outcome.stderr)
	}

	outcome = run(t, "contract", "create", "absolute-path",
		"--input", filepath.Join(root, "input"), "--output", "output")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "relative") {
		t.Fatalf("expected a relative path error, got %d %q", outcome.status, outcome.stderr)
	}

	outcome = run(t, "contract", "create", "escaping", "--input", "../outside", "--output", "output")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "relative") {
		t.Fatalf("expected an escaping path error, got %d %q", outcome.status, outcome.stderr)
	}
}

func TestContractListReportsInvalidRecipesAndRunReportsMissingContract(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, ".hcl-utils", "contracts", "bad.yaml"),
		"version: 99\ninput: a\noutput: b\n")

	outcome := run(t, "contract", "list")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "version must be 1") {
		t.Fatalf("expected a version error, got %d %q", outcome.status, outcome.stderr)
	}

	outcome = run(t, "contract", "run", "missing", "--diagnostic-format", "json")
	if outcome.status != 1 {
		t.Fatalf("expected exit code 1, got %d", outcome.status)
	}
	value, err := canonical.DecodeJSON([]byte(outcome.stderr))
	if err != nil {
		t.Fatalf("expected JSON diagnostics, got %q", outcome.stderr)
	}
	first := value.([]any)[0].(*canonical.Object)
	if message, _ := first.Get("message"); message != "contract not found: missing" {
		t.Fatalf("expected a missing contract message, got %v", message)
	}
}

func TestContractListWithoutRecipesReportsAnEmptyProject(t *testing.T) {
	root := workspace(t)
	if err := os.MkdirAll(filepath.Join(root, ".hcl-utils"), 0o755); err != nil {
		t.Fatalf("could not create the project marker: %s", err)
	}

	outcome := run(t, "contract", "list")

	if outcome.status != 0 || !strings.Contains(outcome.stdout, "Nenhum contrato encontrado.") {
		t.Fatalf("expected an empty listing, got %d %q", outcome.status, outcome.stdout)
	}
}

func TestContractCommandsRequireAProject(t *testing.T) {
	workspace(t)

	outcome := run(t, "contract", "list")

	if outcome.status != 1 || !strings.Contains(outcome.stderr, "no contract project found") {
		t.Fatalf("expected a missing project error, got %d %q", outcome.status, outcome.stderr)
	}
}

func TestBatchAddonTransformsAllContractDocuments(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "input", "one.tf"), "name = \"one\"\n")
	write(t, filepath.Join(root, "assets", "input", "two.tf"), "name = \"two\"\n")
	writeAddon(t, root, "add-batch", "batch")

	outcome := run(t, "contract", "create", "batch-contract",
		"--input", "assets/input", "--output", "assets/output",
		"--output-format", "json", "--addons", "add-batch")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}

	if outcome := run(t, "contract", "run", "batch-contract"); outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	for _, name := range []string{"one.json", "two.json"} {
		document := readDocument(t, filepath.Join(root, "assets", "output", name))
		if value, _ := document.Get("addon"); value != "batch" {
			t.Fatalf("expected the addon attribute in %s, got %v", name, value)
		}
	}
}

func TestEachAddonReceivesOneDocumentAndPreservesOutputMapping(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "input", "main.tf"), "name = \"value\"\n")
	writeAddon(t, root, "add-each", "each")

	outcome := run(t, "contract", "create", "each-contract",
		"--input", "assets/input", "--output", "assets/output",
		"--output-format", "json", "--addons", "add-each", "--addons-mode", "each")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}

	if outcome := run(t, "contract", "run", "each-contract"); outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	document := readDocument(t, filepath.Join(root, "assets", "output", "main.json"))
	if value, _ := document.Get("relative"); value != "main.tf" {
		t.Fatalf("expected the relative path, got %v", value)
	}
}

func TestBadAddonAbortsContractBeforePublication(t *testing.T) {
	cases := []struct {
		name      string
		behaviour string
		message   string
	}{
		{"not-json", "not-json", "must return one addon payload on stdout"},
		{"failing", "fail", "public SSH is not allowed"},
		{"dropping", "drop-document", "must preserve document count"},
		{"renaming", "rename", "must preserve source and relative_path"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := workspace(t)
			write(t, filepath.Join(root, "assets", "input", "main.tf"), "name = \"value\"\n")
			writeAddon(t, root, "bad-addon", testCase.behaviour)

			outcome := run(t, "contract", "create", "bad-contract",
				"--input", "assets/input", "--output", "assets/output",
				"--output-format", "json", "--addons", "bad-addon")
			if outcome.status != 0 {
				t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
			}

			outcome = run(t, "contract", "run", "bad-contract")
			if outcome.status != 1 || !strings.Contains(outcome.stderr, testCase.message) {
				t.Fatalf("expected %q, got %d %q", testCase.message, outcome.status, outcome.stderr)
			}
			if exists(filepath.Join(root, "assets", "output", "main.json")) {
				t.Fatal("a failing addon must not publish output")
			}
		})
	}
}

func TestAddonsCreateProducesARunnableSkeleton(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "input", "main.tf"), "name = \"value\"\n")

	if outcome := run(t, "addons", "create", "passthrough"); outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	info, err := os.Stat(filepath.Join(root, ".hcl-utils", "addons", "passthrough"))
	if err != nil {
		t.Fatalf("could not stat the addon: %s", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected an executable addon, got mode %s", info.Mode())
	}

	if outcome := run(t, "addons", "create", "passthrough"); outcome.status != 1 {
		t.Fatalf("expected a duplicate addon error, got %d", outcome.status)
	}
	if outcome := run(t, "addons", "create", "passthrough", "--overwrite"); outcome.status != 0 {
		t.Fatalf("expected --overwrite to succeed, got %d: %s", outcome.status, outcome.stderr)
	}

	outcome := run(t, "contract", "create", "skeleton-contract",
		"--input", "assets/input", "--output", "assets/output",
		"--output-format", "json", "--addons", "passthrough")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}
	if outcome := run(t, "contract", "run", "skeleton-contract"); outcome.status != 0 {
		t.Fatalf("the generated skeleton must run unchanged, got %d: %s", outcome.status, outcome.stderr)
	}
	document := readDocument(t, filepath.Join(root, "assets", "output", "main.json"))
	if value, _ := document.Get("name"); value != "value" {
		t.Fatalf("expected an unchanged document, got %v", value)
	}
}

func TestAddonsListReportsInvalidAddons(t *testing.T) {
	root := workspace(t)
	writeAddon(t, root, "usable", "passthrough")
	write(t, filepath.Join(root, ".hcl-utils", "addons", "not-executable"), "#!/bin/sh\nexec cat\n")

	outcome := run(t, "addons", "list")

	if outcome.status != 1 {
		t.Fatalf("expected exit code 1, got %d", outcome.status)
	}
	if !strings.Contains(outcome.stdout, "usable") {
		t.Fatalf("expected the usable addon in the table, got %q", outcome.stdout)
	}
	if !strings.Contains(outcome.stderr, "must be an executable file") {
		t.Fatalf("expected an executable diagnostic, got %q", outcome.stderr)
	}
}

func TestAddonsListWithoutAddonsReportsAnEmptyProject(t *testing.T) {
	root := workspace(t)
	if err := os.MkdirAll(filepath.Join(root, ".hcl-utils"), 0o755); err != nil {
		t.Fatalf("could not create the project marker: %s", err)
	}

	outcome := run(t, "addons", "list")

	if outcome.status != 0 || !strings.Contains(outcome.stdout, "Nenhum addon encontrado.") {
		t.Fatalf("expected an empty listing, got %d %q", outcome.status, outcome.stdout)
	}
}

func TestContractSchemaBlocksAddonsAndOutputOnViolations(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "input", "main.tf"), "wrong = \"value\"\n")
	write(t, filepath.Join(root, ".hcl-utils", "schemas", "required-name.yaml"),
		"type: object\nrequired: [name]\n")
	writeAddon(t, root, "must-not-run", "passthrough")
	sentinel := filepath.Join(root, "addon-ran")
	t.Setenv(sentinelVariable, sentinel)

	outcome := run(t, "contract", "create", "schema-contract",
		"--input", "assets/input", "--output", "assets/output", "--output-format", "json",
		"--schema", ".hcl-utils/schemas/required-name.yaml", "--addons", "must-not-run")
	if outcome.status != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", outcome.status, outcome.stderr)
	}

	outcome = run(t, "contract", "run", "schema-contract")
	if outcome.status != 1 || !strings.Contains(outcome.stderr, "missing property 'name'") {
		t.Fatalf("expected a schema violation, got %d %q", outcome.status, outcome.stderr)
	}
	if exists(sentinel) {
		t.Fatal("a schema violation must run no addon")
	}
	if exists(filepath.Join(root, "assets", "output", "main.json")) {
		t.Fatal("a schema violation must publish no output")
	}
}

func TestUnknownFlagsAndCommandsReportUsage(t *testing.T) {
	if outcome := run(t, "synth", "--input", ".", "--output-format", "toml", "--output", "out"); outcome.status != 2 {
		t.Fatalf("expected exit code 2 for an invalid choice, got %d", outcome.status)
	}
	if outcome := run(t, "explode"); outcome.status != 2 {
		t.Fatalf("expected exit code 2 for an unknown command, got %d", outcome.status)
	}
	if outcome := run(t, "validate"); outcome.status != 2 {
		t.Fatalf("expected exit code 2 for a missing required flag, got %d", outcome.status)
	}
}
