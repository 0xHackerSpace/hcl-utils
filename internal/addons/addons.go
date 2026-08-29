// Package addons runs project-local addon programs and validates what they
// return.
//
// An addon is an executable file under .hcl-utils/addons/. It reads one JSON
// request on stdin and writes the transformed request back on stdout, so an
// addon may be written in any language.
package addons

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// Directory is the project-relative directory holding every addon.
var Directory = filepath.Join(".hcl-utils", "addons")

// ProtocolVersion is the version field every request and response carries.
const ProtocolVersion = 1

var namePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// Error reports an addon that cannot be found, loaded, or executed safely.
type Error struct {
	Message string
	Path    string
}

func (e *Error) Error() string { return e.Message }

func addonErrorf(path string, format string, arguments ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, arguments...), Path: path}
}

// Context is the immutable description of one addon execution.
type Context struct {
	ProjectRoot  string `json:"project_root"`
	ContractName string `json:"contract_name"`
	InputFormat  string `json:"input_format"`
	OutputFormat string `json:"output_format"`
	AddonsMode   string `json:"addons_mode"`
}

// Document is one input document together with the paths that identify it.
type Document struct {
	Data         *canonical.Object `json:"data"`
	Source       string            `json:"source"`
	RelativePath string            `json:"relative_path"`
}

// Data is the payload exchanged with an addon. In "each" mode Document is set
// and Documents is null; in "batch" mode Documents is set and Document is null.
type Data struct {
	Version   int         `json:"version"`
	Context   Context     `json:"context"`
	Document  *Document   `json:"document"`
	Documents []*Document `json:"documents"`
}

// ValidateName enforces the addon naming rule shared with contracts.
func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return addonErrorf("", "addon name must match [a-z0-9-]+")
	}
	return nil
}

// Path returns the file backing one addon name.
func Path(projectRoot string, name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	return filepath.Join(projectRoot, Directory, name), nil
}

// Create writes a documented addon skeleton without implicit replacement.
func Create(projectRoot string, name string, overwrite bool) (string, error) {
	path, err := Path(projectRoot, name)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Lstat(path); statErr == nil && !overwrite {
		return "", addonErrorf(path, "addon already exists: %s (use --overwrite to replace it)", name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", addonErrorf(path, "could not create addon: %s", err)
	}
	if err := os.WriteFile(path, []byte(skeleton), 0o755); err != nil {
		return "", addonErrorf(path, "could not create addon: %s", err)
	}
	// WriteFile keeps the mode of an existing file, so --overwrite must still
	// leave the addon executable.
	if err := os.Chmod(path, 0o755); err != nil {
		return "", addonErrorf(path, "could not create addon: %s", err)
	}
	return path, nil
}

// List returns every runnable addon and one diagnostic per unusable file.
func List(projectRoot string) ([]string, [][2]string, error) {
	directory := filepath.Join(projectRoot, Directory)
	entries, err := os.ReadDir(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, addonErrorf(directory, "could not read addons: %s", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	addons := []string{}
	problems := [][2]string{}
	for _, name := range names {
		path := filepath.Join(directory, name)
		if err := check(path); err != nil {
			problems = append(problems, [2]string{path, err.Error()})
			continue
		}
		addons = append(addons, name)
	}
	return addons, problems, nil
}

// check verifies that one path can be executed as an addon.
func check(path string) error {
	name := filepath.Base(path)
	if !namePattern.MatchString(name) {
		return addonErrorf(path, "addon name must match [a-z0-9-]+")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return addonErrorf(path, "addon not found: %s", name)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return addonErrorf(path, "addon must not be a symbolic link")
	}
	if !info.Mode().IsRegular() {
		return addonErrorf(path, "addon must be a regular file")
	}
	if info.Mode().Perm()&0o111 == 0 {
		return addonErrorf(path, "addon must be an executable file (run: chmod +x %s)", path)
	}
	return nil
}

// Apply executes addons in declared order while preserving the output mapping.
// Documents are transformed in place; their identity never changes.
func Apply(projectRoot string, context Context, names []string, documents []*Document) error {
	type loaded struct {
		name string
		path string
	}
	programs := make([]loaded, 0, len(names))
	for _, name := range names {
		path, err := Path(projectRoot, name)
		if err != nil {
			return err
		}
		if err := check(path); err != nil {
			return err
		}
		programs = append(programs, loaded{name: name, path: path})
	}

	switch context.AddonsMode {
	case "batch":
		for _, program := range programs {
			result, err := run(program.name, program.path, projectRoot, Data{
				Version:   ProtocolVersion,
				Context:   context,
				Documents: documents,
			})
			if err != nil {
				return err
			}
			if err := applyBatchResult(result, context, documents, program.name, program.path); err != nil {
				return err
			}
		}
		return nil
	case "each":
		for _, document := range documents {
			for _, program := range programs {
				result, err := run(program.name, program.path, projectRoot, Data{
					Version:  ProtocolVersion,
					Context:  context,
					Document: document,
				})
				if err != nil {
					return err
				}
				if err := applyEachResult(result, context, document, program.name, program.path); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return addonErrorf("", "unsupported addons mode: %s", context.AddonsMode)
	}
}

func run(name string, path string, projectRoot string, request Data) (*Data, error) {
	payload, err := canonical.EncodeJSON(encodeData(request))
	if err != nil {
		return nil, addonErrorf(path, "addon %s failed: %s", name, err)
	}

	command := exec.Command(path)
	command.Dir = projectRoot
	command.Stdin = bytes.NewReader(payload)
	command.Env = append(os.Environ(),
		"HCL_UTILS_PROJECT_ROOT="+request.Context.ProjectRoot,
		"HCL_UTILS_CONTRACT_NAME="+request.Context.ContractName,
		"HCL_UTILS_INPUT_FORMAT="+request.Context.InputFormat,
		"HCL_UTILS_OUTPUT_FORMAT="+request.Context.OutputFormat,
		"HCL_UTILS_ADDONS_MODE="+request.Context.AddonsMode,
	)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	command.Stdout = stdout
	command.Stderr = stderr

	if err := command.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, addonErrorf(path, "addon %s failed: %s: %s", name, err, detail)
		}
		return nil, addonErrorf(path, "addon %s failed: %s", name, err)
	}

	result, err := decodeData(stdout.Bytes())
	if err != nil {
		return nil, addonErrorf(path, "addon %s must return one addon payload on stdout: %s", name, err)
	}
	return result, nil
}

func applyBatchResult(result *Data, context Context, originals []*Document, name string, path string) error {
	if result.Context != context || result.Document != nil || result.Documents == nil {
		return addonErrorf(path, "addon %s returned incompatible data for batch mode", name)
	}
	if len(result.Documents) != len(originals) {
		return addonErrorf(path, "addon %s must preserve document count", name)
	}
	for index, changed := range result.Documents {
		if err := applyDocument(changed, originals[index], name, path); err != nil {
			return err
		}
	}
	return nil
}

func applyEachResult(result *Data, context Context, original *Document, name string, path string) error {
	if result.Context != context || result.Documents != nil || result.Document == nil {
		return addonErrorf(path, "addon %s returned incompatible data for each mode", name)
	}
	return applyDocument(result.Document, original, name, path)
}

func applyDocument(changed *Document, original *Document, name string, path string) error {
	if changed == nil {
		return addonErrorf(path, "addon %s must preserve every document", name)
	}
	if changed.Source != original.Source || changed.RelativePath != original.RelativePath {
		return addonErrorf(path, "addon %s must preserve source and relative_path", name)
	}
	if changed.Data == nil {
		return addonErrorf(path, "addon %s must preserve document.data as an object", name)
	}
	// The pipeline keeps the original wrapper so the file-to-output mapping
	// stays stable; only the document body may change.
	original.Data = changed.Data
	return nil
}
