package ows

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// resolvableCollections are the collections the specification lets a workflow
// keep in a separate resource. The resource holds the same plural key at its
// root, so what comes back is spliced into the document unchanged.
//
// The other properties that accept a URI are left alone: "constants" and
// "timeouts" are settings rather than named definitions, and
// "dataInputSchema" points at a JSON Schema, not at workflow definitions.
var resolvableCollections = []string{
	"functions", "events", "retries", "errors", "auth", "secrets",
}

// Resolution says where a file:// reference is allowed to read from, and
// whether reaching the network is allowed at all.
type Resolution struct {
	// Root bounds every file:// reference. A path that escapes it is refused.
	Root string
	// AllowRemote lets http:// and https:// references be fetched. Validation
	// makes no network request unless it is asked to.
	AllowRemote bool
}

// remoteTimeout bounds a fetch the caller explicitly asked for.
const remoteTimeout = 10 * time.Second

// Resolve replaces every collection given as a URI with the definitions the
// resource declares, so the rest of the profile sees one whole document.
func (s *Schema) Resolve(document *canonical.Object, resolution Resolution) (*canonical.Object, []Problem) {
	resolved := canonical.NewObject()
	problems := []Problem{}
	for _, key := range document.Keys() {
		value, _ := document.Get(key)
		resolved.Set(key, value)
	}

	for _, collection := range resolvableCollections {
		value, ok := resolved.Get(collection)
		if !ok {
			continue
		}
		reference, ok := value.(string)
		if !ok {
			continue
		}
		pointer := "$." + collection
		definitions, problem := s.readCollection(reference, collection, pointer, resolution)
		if problem != nil {
			problems = append(problems, *problem)
			continue
		}
		resolved.Set(collection, definitions)
	}
	return resolved, problems
}

// readCollection loads one external resource and returns the definitions it
// declares under the collection's own name.
func (s *Schema) readCollection(
	reference string,
	collection string,
	pointer string,
	resolution Resolution,
) (any, *Problem) {
	data, err := readResource(reference, pointer, resolution)
	if err != nil {
		return nil, &Problem{Pointer: pointer, Message: err.Error()}
	}

	var document any
	switch {
	case strings.HasSuffix(reference, ".json"):
		document, err = canonical.DecodeJSON(data)
	case strings.HasSuffix(reference, ".yaml"), strings.HasSuffix(reference, ".yml"):
		document, err = canonical.DecodeYAML(data)
	default:
		return nil, &Problem{
			Pointer: pointer,
			Message: fmt.Sprintf("%q precisa apontar para um documento .json, .yaml ou .yml", reference),
		}
	}
	if err != nil {
		return nil, &Problem{Pointer: pointer, Message: fmt.Sprintf("%q não pôde ser lido: %s", reference, err)}
	}

	object, ok := document.(*canonical.Object)
	if !ok {
		return nil, &Problem{
			Pointer: pointer,
			Message: fmt.Sprintf("%q precisa ter um objeto na raiz", reference),
		}
	}
	definitions, ok := object.Get(collection)
	if !ok {
		return nil, &Problem{
			Pointer: pointer,
			Message: fmt.Sprintf("%q precisa declarar %q na raiz", reference, collection),
		}
	}
	if _, ok := definitions.([]any); !ok {
		return nil, &Problem{
			Pointer: pointer,
			Message: fmt.Sprintf("%q precisa declarar %q como lista", reference, collection),
		}
	}
	return definitions, nil
}

// readResource fetches one URI under the rules the profile guarantees: a
// file:// reference stays inside the project, and nothing reaches the network
// unless the run asked for it.
func readResource(reference string, pointer string, resolution Resolution) ([]byte, error) {
	switch {
	case strings.HasPrefix(reference, "file://"):
		path, err := localPath(reference, resolution.Root)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%q não pôde ser lido: %s", reference, err)
		}
		return data, nil
	case strings.HasPrefix(reference, "http://"), strings.HasPrefix(reference, "https://"):
		if !resolution.AllowRemote {
			return nil, fmt.Errorf(
				"%q está fora do projeto; use --resolve-remote para permitir a busca",
				reference,
			)
		}
		return fetch(reference)
	default:
		return nil, fmt.Errorf("%q precisa usar file://, http:// ou https://", reference)
	}
}

// localPath turns a file:// reference into a path inside the project root. A
// reference that climbs out of the project is refused, as it is for contracts
// and addons.
func localPath(reference string, root string) (string, error) {
	relative := strings.TrimPrefix(reference, "file://")
	if relative == "" {
		return "", fmt.Errorf("%q não aponta para um arquivo", reference)
	}
	if root == "" {
		return "", fmt.Errorf("%q precisa de uma raiz de projeto para ser resolvido", reference)
	}
	if filepath.IsAbs(relative) {
		return "", fmt.Errorf("%q precisa ser relativo ao projeto", reference)
	}
	full := filepath.Join(root, filepath.FromSlash(relative))
	inside, err := filepath.Rel(root, full)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%q sai da raiz do projeto", reference)
	}
	return full, nil
}

func fetch(reference string) ([]byte, error) {
	client := &http.Client{Timeout: remoteTimeout}
	response, err := client.Get(reference)
	if err != nil {
		return nil, fmt.Errorf("%q não pôde ser buscado: %s", reference, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%q respondeu %s", reference, response.Status)
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("%q não pôde ser lido: %s", reference, err)
	}
	return data, nil
}
