// Package contracts stores and validates reusable synthesis recipes.
package contracts

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/addons"
	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
	"github.com/0xHackerSpace/hcl-utils/internal/ows"
)

// Directory is the project-relative directory holding every contract.
var Directory = filepath.Join(".hcl-utils", "contracts")

// ProjectMarker is the directory that marks the root of a contract project.
const ProjectMarker = ".hcl-utils"

var namePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

var knownFields = []string{
	"version", "input", "output", "input_format", "output_format",
	"addons", "addons_mode", "schema", "profile",
}

// Error reports a contract that cannot be found, read, or validated.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func contractErrorf(format string, arguments ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, arguments...)}
}

// Contract is one saved synthesis recipe.
type Contract struct {
	Name         string
	Input        string
	Output       string
	InputFormat  string
	OutputFormat string
	Addons       []string
	AddonsMode   string
	Schema       string
	Profile      string
}

// New returns a contract with the default formats and execution mode applied.
func New(name string, input string, output string) Contract {
	return Contract{
		Name:         name,
		Input:        input,
		Output:       output,
		InputFormat:  "hcl",
		OutputFormat: "hcl",
		AddonsMode:   "batch",
	}
}

// FindProjectRoot locates the nearest project containing .hcl-utils,
// optionally initializing one in the starting directory.
func FindProjectRoot(start string, create bool) (string, error) {
	current := core.ResolvePath(start)
	for {
		info, err := os.Stat(filepath.Join(current, ProjectMarker))
		if err == nil && info.IsDir() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	if create {
		return core.ResolvePath(start), nil
	}
	return "", contractErrorf(
		"no contract project found (expected %s in this directory or an ancestor)",
		ProjectMarker,
	)
}

// ValidateName enforces the contract naming rule.
func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return contractErrorf("contract name must match [a-z0-9-]+")
	}
	return nil
}

// PathFor returns the file backing one contract name.
func PathFor(projectRoot string, name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	return filepath.Join(projectRoot, Directory, name+".yaml"), nil
}

// Create persists one validated contract without replacing it implicitly.
func Create(projectRoot string, contract Contract, overwrite bool) (string, error) {
	if err := Validate(contract, projectRoot); err != nil {
		return "", err
	}
	path, err := PathFor(projectRoot, contract.Name)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Lstat(path); statErr == nil && !overwrite {
		return "", contractErrorf(
			"contract already exists: %s (use --overwrite to replace it)",
			contract.Name,
		)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", contractErrorf("%s", err)
	}
	encoded, err := canonical.EncodeYAML(contract.document())
	if err != nil {
		return "", contractErrorf("%s", err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		return "", contractErrorf("%s", err)
	}
	return path, nil
}

// document renders the contract in its stored field order.
func (c Contract) document() *canonical.Object {
	object := canonical.NewObject()
	object.Set("version", int64(1))
	object.Set("input", filepath.ToSlash(c.Input))
	object.Set("output", filepath.ToSlash(c.Output))
	object.Set("input_format", c.InputFormat)
	object.Set("output_format", c.OutputFormat)
	items := make([]any, 0, len(c.Addons))
	for _, addon := range c.Addons {
		items = append(items, addon)
	}
	object.Set("addons", items)
	object.Set("addons_mode", c.AddonsMode)
	if c.Schema != "" {
		object.Set("schema", filepath.ToSlash(c.Schema))
	}
	if c.Profile != "" {
		object.Set("profile", c.Profile)
	}
	return object
}

// Load reads one contract by name.
func Load(projectRoot string, name string) (Contract, error) {
	path, err := PathFor(projectRoot, name)
	if err != nil {
		return Contract{}, err
	}
	info, statErr := os.Stat(path)
	if statErr != nil || !info.Mode().IsRegular() {
		return Contract{}, contractErrorf("contract not found: %s", name)
	}
	return LoadFile(path, projectRoot)
}

// List returns every valid contract and one diagnostic per invalid recipe.
func List(projectRoot string) ([]Contract, [][2]string, error) {
	directory := filepath.Join(projectRoot, Directory)
	entries, err := os.ReadDir(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, contractErrorf("%s", err)
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	contracts := []Contract{}
	problems := [][2]string{}
	for _, name := range names {
		path := filepath.Join(directory, name)
		contract, err := LoadFile(path, projectRoot)
		if err != nil {
			problems = append(problems, [2]string{path, err.Error()})
			continue
		}
		contracts = append(contracts, contract)
	}
	return contracts, problems, nil
}

// LoadFile reads and validates one contract file.
func LoadFile(path string, projectRoot string) (Contract, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Contract{}, contractErrorf("%s", err)
	}
	value, err := canonical.DecodeYAML(data)
	if err != nil {
		return Contract{}, contractErrorf("%s", err)
	}
	object, ok := value.(*canonical.Object)
	if !ok {
		return Contract{}, contractErrorf("contract must be a YAML object")
	}

	unknown := []string{}
	for _, key := range object.Keys() {
		if !isKnownField(key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return Contract{}, contractErrorf("unknown contract fields: %s", strings.Join(unknown, ", "))
	}
	if version, _ := object.Get("version"); version != int64(1) {
		return Contract{}, contractErrorf("contract version must be 1")
	}

	input, inputOK := stringField(object, "input")
	output, outputOK := stringField(object, "output")
	if !inputOK || !outputOK {
		return Contract{}, contractErrorf("contract input and output must be strings")
	}

	contract := Contract{
		Name:         strings.TrimSuffix(filepath.Base(path), ".yaml"),
		Input:        filepath.FromSlash(input),
		Output:       filepath.FromSlash(output),
		InputFormat:  "hcl",
		OutputFormat: "hcl",
		AddonsMode:   "batch",
	}
	if raw, ok := object.Get("input_format"); ok {
		text, isString := raw.(string)
		if !isString {
			return Contract{}, formatError()
		}
		contract.InputFormat = text
	}
	if raw, ok := object.Get("output_format"); ok {
		text, isString := raw.(string)
		if !isString {
			return Contract{}, formatError()
		}
		contract.OutputFormat = text
	}
	if !isInputFormat(contract.InputFormat) || !isOutputFormat(contract.OutputFormat) {
		return Contract{}, formatError()
	}
	if raw, ok := object.Get("addons"); ok && raw != nil {
		items, isList := raw.([]any)
		if !isList {
			return Contract{}, contractErrorf("contract addons must be a list of strings")
		}
		for _, item := range items {
			name, isString := item.(string)
			if !isString {
				return Contract{}, contractErrorf("contract addons must be a list of strings")
			}
			contract.Addons = append(contract.Addons, name)
		}
	}
	if raw, ok := object.Get("addons_mode"); ok {
		text, isString := raw.(string)
		if !isString {
			return Contract{}, contractErrorf("contract addons_mode must be batch or each")
		}
		contract.AddonsMode = text
	}
	if contract.AddonsMode != "batch" && contract.AddonsMode != "each" {
		return Contract{}, contractErrorf("contract addons_mode must be batch or each")
	}
	if raw, ok := object.Get("schema"); ok && raw != nil {
		text, isString := raw.(string)
		if !isString {
			return Contract{}, contractErrorf("contract schema must be a string")
		}
		contract.Schema = filepath.FromSlash(text)
	}
	if raw, ok := object.Get("profile"); ok && raw != nil {
		text, isString := raw.(string)
		if !isString {
			return Contract{}, profileError()
		}
		contract.Profile = text
	}

	if err := Validate(contract, projectRoot); err != nil {
		return Contract{}, err
	}
	return contract, nil
}

func stringField(object *canonical.Object, name string) (string, bool) {
	raw, ok := object.Get(name)
	if !ok {
		return "", false
	}
	text, isString := raw.(string)
	return text, isString
}

func isKnownField(name string) bool {
	for _, known := range knownFields {
		if name == known {
			return true
		}
	}
	return false
}

func profileError() *Error {
	return contractErrorf("contract profile must be %s", strings.Join(ows.Profiles(), " or "))
}

func formatError() *Error {
	return contractErrorf(
		"contract input_format must be hcl, json, or yaml; output_format also accepts tf",
	)
}

func isInputFormat(format string) bool {
	_, ok := core.InputSuffixes[format]
	return ok
}

func isOutputFormat(format string) bool {
	_, ok := core.OutputSuffixes[format]
	return ok
}

func isProfile(name string) bool {
	for _, profile := range ows.Profiles() {
		if name == profile {
			return true
		}
	}
	return false
}

// Validate checks one contract against the project it belongs to.
func Validate(contract Contract, projectRoot string) error {
	if err := ValidateName(contract.Name); err != nil {
		return err
	}
	for _, field := range []struct {
		label string
		value string
	}{{"input", contract.Input}, {"output", contract.Output}} {
		if filepath.IsAbs(field.value) || !isWithin(projectRoot, field.value) {
			return contractErrorf("contract %s must be relative to the project", field.label)
		}
	}
	if contract.Schema != "" &&
		(filepath.IsAbs(contract.Schema) || !isWithin(projectRoot, contract.Schema)) {
		return contractErrorf("contract schema must be relative to the project")
	}
	if !isInputFormat(contract.InputFormat) || !isOutputFormat(contract.OutputFormat) {
		return formatError()
	}
	if contract.AddonsMode != "batch" && contract.AddonsMode != "each" {
		return contractErrorf("contract addons_mode must be batch or each")
	}
	if contract.Profile != "" && !isProfile(contract.Profile) {
		return profileError()
	}
	for _, addon := range contract.Addons {
		if err := addons.ValidateName(addon); err != nil {
			return contractErrorf("%s", err)
		}
	}
	return nil
}

// ResolvePath resolves a prevalidated contract path beneath its project root.
func ResolvePath(projectRoot string, path string) string {
	return core.ResolvePath(filepath.Join(projectRoot, path))
}

func isWithin(root string, relative string) bool {
	resolvedRoot := core.ResolvePath(root)
	candidate := core.ResolvePath(filepath.Join(root, relative))
	if candidate == resolvedRoot {
		return true
	}
	return strings.HasPrefix(candidate, resolvedRoot+string(os.PathSeparator))
}
