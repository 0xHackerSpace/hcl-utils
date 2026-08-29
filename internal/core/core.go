// Package core holds format handling, validation, path planning, and safe
// publication for hcl-utils.
package core

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// InputSuffixes maps every input format to the file extensions it accepts.
var InputSuffixes = map[string][]string{
	"hcl":  {".hcl", ".tf"},
	"json": {".json"},
	"yaml": {".yaml"},
}

// OutputSuffixes maps every output format to the extension it writes.
var OutputSuffixes = map[string]string{
	"hcl":  ".hcl",
	"json": ".json",
	"yaml": ".yaml",
	"tf":   ".tf",
}

// ReservedKeys are the canonical keys that describe HCL-only constructs.
var ReservedKeys = []string{"__is_block__", "__labels__", "__expression__"}

const (
	keyIsBlock    = "__is_block__"
	keyLabels     = "__labels__"
	keyExpression = "__expression__"
)

// InputError reports an invalid input document or input path.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func inputErrorf(format string, arguments ...any) *InputError {
	return &InputError{Message: fmt.Sprintf(format, arguments...)}
}

// PublicationError reports a prepared result that could not be published.
type PublicationError struct{ Message string }

func (e *PublicationError) Error() string { return e.Message }

// Diagnostic is one reported problem, tied to the path that produced it.
type Diagnostic struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// SourceFile is one discovered input file and its path relative to the root.
type SourceFile struct {
	Path         string
	RelativePath string
}

// OutputPlan is one fully prepared output, calculated before any write.
type OutputPlan struct {
	Source      SourceFile
	Destination string
	Content     string
}

// InputFormats lists the supported input formats in sorted order.
func InputFormats() []string { return sortedKeys(InputSuffixes) }

// OutputFormats lists the supported output formats in sorted order.
func OutputFormats() []string {
	formats := make([]string, 0, len(OutputSuffixes))
	for format := range OutputSuffixes {
		formats = append(formats, format)
	}
	sort.Strings(formats)
	return formats
}

func sortedKeys[V any](source map[string]V) []string {
	keys := make([]string, 0, len(source))
	for key := range source {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func checkInputFormat(format string) error {
	if _, ok := InputSuffixes[format]; !ok {
		return fmt.Errorf("unsupported format: %s", format)
	}
	return nil
}

func checkOutputFormat(format string) error {
	if _, ok := OutputSuffixes[format]; !ok {
		return fmt.Errorf("unsupported format: %s", format)
	}
	return nil
}

// DiscoverSources finds eligible files under one file or directory root
// without following symbolic links.
func DiscoverSources(inputPath string, inputFormat string) ([]SourceFile, error) {
	if err := checkInputFormat(inputFormat); err != nil {
		return nil, err
	}
	suffixes := InputSuffixes[inputFormat]
	info, err := os.Lstat(inputPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, inputErrorf("input path does not exist: %s", inputPath)
		}
		return nil, inputErrorf("%s", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		info, err = os.Stat(inputPath)
		if err != nil {
			return nil, inputErrorf("input path does not exist: %s", inputPath)
		}
	}

	if info.Mode().IsRegular() {
		if !hasSuffix(inputPath, suffixes) {
			return nil, inputErrorf("input file must use one of: %s", strings.Join(sortedCopy(suffixes), ", "))
		}
		return []SourceFile{{Path: inputPath, RelativePath: filepath.Base(inputPath)}}, nil
	}
	if !info.IsDir() {
		return nil, inputErrorf("input path is neither a file nor a directory: %s", inputPath)
	}

	var sources []SourceFile
	walkErr := filepath.WalkDir(inputPath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Symbolic links are never traversed nor read, on any platform.
		if entry.Type()&fs.ModeSymlink != 0 {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		if !hasSuffix(path, suffixes) {
			return nil
		}
		relative, relErr := filepath.Rel(inputPath, path)
		if relErr != nil {
			return relErr
		}
		sources = append(sources, SourceFile{Path: path, RelativePath: relative})
		return nil
	})
	if walkErr != nil {
		return nil, inputErrorf("%s", walkErr)
	}

	sort.Slice(sources, func(left, right int) bool {
		return filepath.ToSlash(sources[left].RelativePath) < filepath.ToSlash(sources[right].RelativePath)
	})
	if len(sources) == 0 {
		return nil, inputErrorf("no %s files found under: %s", inputFormat, inputPath)
	}
	return sources, nil
}

func hasSuffix(path string, suffixes []string) bool {
	extension := strings.ToLower(pathSuffix(path))
	for _, suffix := range suffixes {
		if extension == suffix {
			return true
		}
	}
	return false
}

func sortedCopy(values []string) []string {
	copied := append([]string(nil), values...)
	sort.Strings(copied)
	return copied
}

// pathSuffix mirrors pathlib's Path.suffix: a leading dot does not start a
// suffix, so dotfiles without an extension report no suffix.
func pathSuffix(path string) string {
	name := filepath.Base(path)
	trimmed := strings.TrimLeft(name, ".")
	index := strings.LastIndex(trimmed, ".")
	if index < 0 {
		return ""
	}
	return trimmed[index:]
}

func replaceSuffix(path string, suffix string) string {
	existing := pathSuffix(path)
	if existing == "" {
		return path + suffix
	}
	return strings.TrimSuffix(path, existing) + suffix
}

// ParseDocument loads one document and enforces the map-shaped document
// contract.
func ParseDocument(path string, inputFormat string) (*canonical.Object, error) {
	if err := checkInputFormat(inputFormat); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, inputErrorf("%s", err)
	}

	var document any
	switch inputFormat {
	case "hcl":
		document, err = DecodeHCL(data, path)
	case "json":
		document, err = canonical.DecodeJSON(data)
	default:
		document, err = canonical.DecodeYAML(data)
	}
	if err != nil {
		if _, ok := err.(*InputError); ok {
			return nil, err
		}
		return nil, inputErrorf("%s", err)
	}

	object, ok := document.(*canonical.Object)
	if !ok {
		return nil, inputErrorf("document root must be an object/map")
	}
	if inputFormat == "json" || inputFormat == "yaml" {
		if err := ValidateCanonicalDocument(object); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// SerializeDocument renders a validated document in the requested output
// format.
func SerializeDocument(document *canonical.Object, outputFormat string) (string, error) {
	if err := checkOutputFormat(outputFormat); err != nil {
		return "", err
	}
	switch outputFormat {
	case "hcl", "tf":
		content, err := EncodeHCL(document)
		if err != nil {
			return "", inputErrorf("cannot serialize as %s: %s", outputFormat, err)
		}
		return content, nil
	case "json":
		encoded, err := canonical.EncodeJSON(document)
		if err != nil {
			return "", inputErrorf("cannot serialize as %s: %s", outputFormat, err)
		}
		return string(encoded), nil
	default:
		encoded, err := canonical.EncodeYAML(document)
		if err != nil {
			return "", inputErrorf("cannot serialize as %s: %s", outputFormat, err)
		}
		return string(encoded), nil
	}
}

// BuildOutputPlans calculates every destination and content before the
// filesystem changes.
func BuildOutputPlans(
	sources []SourceFile,
	documents []*canonical.Object,
	outputPath string,
	inputIsDirectory bool,
	outputFormat string,
) ([]OutputPlan, error) {
	if err := checkOutputFormat(outputFormat); err != nil {
		return nil, err
	}
	if len(sources) != len(documents) {
		return nil, fmt.Errorf("each source must have one parsed document")
	}

	outputExists, outputIsExistingDirectory := statDirectory(outputPath)
	outputIsDirectory := inputIsDirectory ||
		outputIsExistingDirectory ||
		(!outputExists && pathSuffix(outputPath) == "")
	if inputIsDirectory && !outputIsExistingDirectory && pathSuffix(outputPath) != "" {
		// A suffix on a non-directory destination denotes a file path. Directory
		// input is intentionally never merged into one output file.
		return nil, inputErrorf("directory input requires a directory output")
	}

	plans := make([]OutputPlan, 0, len(sources))
	seen := map[string]bool{}
	for index, source := range sources {
		destination := outputPath
		if outputIsDirectory {
			destination = replaceSuffix(
				filepath.Join(outputPath, source.RelativePath),
				OutputSuffixes[outputFormat],
			)
		}
		destination = ResolvePath(destination)
		if seen[destination] {
			return nil, inputErrorf("output collision: %s", destination)
		}
		seen[destination] = true
		content, err := SerializeDocument(documents[index], outputFormat)
		if err != nil {
			return nil, err
		}
		plans = append(plans, OutputPlan{Source: source, Destination: destination, Content: content})
	}
	return plans, nil
}

func statDirectory(path string) (exists bool, isDirectory bool) {
	info, err := os.Stat(path)
	if err != nil {
		return false, false
	}
	return true, info.IsDir()
}

// ResolvePath makes a path absolute and resolves the symbolic links of the
// part that already exists, without requiring the whole path to exist.
func ResolvePath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	remainder := ""
	current := absolute
	for {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			if remainder == "" {
				return resolved
			}
			return filepath.Join(resolved, remainder)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return absolute
		}
		remainder = filepath.Join(filepath.Base(current), remainder)
		current = parent
	}
}

// Publish stages every output first, then publishes each file with an atomic
// replacement.
func Publish(plans []OutputPlan, overwrite bool) error {
	if !overwrite {
		for _, plan := range plans {
			if _, err := os.Lstat(plan.Destination); err == nil {
				return inputErrorf(
					"output already exists: %s (use --overwrite to replace it)",
					plan.Destination,
				)
			}
		}
	}

	staging, err := os.MkdirTemp("", "hcl-utils-")
	if err != nil {
		return &PublicationError{Message: fmt.Sprintf("could not publish outputs: %s.", err)}
	}
	defer os.RemoveAll(staging)

	staged := make([]string, 0, len(plans))
	for index, plan := range plans {
		stagedPath := filepath.Join(staging, fmt.Sprintf("%d", index))
		if err := os.WriteFile(stagedPath, []byte(plan.Content), 0o644); err != nil {
			return &PublicationError{Message: fmt.Sprintf("could not publish outputs: %s.", err)}
		}
		staged = append(staged, stagedPath)
	}

	published := make([]string, 0, len(plans))
	for index, plan := range plans {
		if err := os.MkdirAll(filepath.Dir(plan.Destination), 0o755); err != nil {
			return publicationFailure(err, published)
		}
		if err := replaceFile(staged[index], plan.Destination, plan.Content); err != nil {
			return publicationFailure(err, published)
		}
		published = append(published, plan.Destination)
	}
	return nil
}

func publicationFailure(cause error, published []string) error {
	suffix := ""
	if len(published) > 0 {
		suffix = fmt.Sprintf(" Published: %s.", strings.Join(published, ", "))
	}
	return &PublicationError{Message: fmt.Sprintf("could not publish outputs: %s.%s", cause, suffix)}
}

// replaceFile publishes one staged file atomically. Staging lives in the
// system temporary directory, which may sit on another filesystem, so a
// cross-device rename falls back to a temporary file beside the destination.
func replaceFile(stagedPath string, destination string, content string) error {
	if err := os.Rename(stagedPath, destination); err == nil {
		return nil
	}
	neighbour, err := os.CreateTemp(filepath.Dir(destination), ".hcl-utils-")
	if err != nil {
		return err
	}
	temporary := neighbour.Name()
	defer os.Remove(temporary)
	if _, err := neighbour.WriteString(content); err != nil {
		neighbour.Close()
		return err
	}
	if err := neighbour.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporary, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, destination)
}
