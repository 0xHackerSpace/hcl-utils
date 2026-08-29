package cli_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// behaviourVariable turns this test binary into a test addon, so the addon
// protocol is exercised without depending on any language runtime.
const behaviourVariable = "HCL_UTILS_TEST_ADDON"

// sentinelVariable names a file an addon touches when it runs.
const sentinelVariable = "HCL_UTILS_TEST_SENTINEL"

func TestMain(m *testing.M) {
	if behaviour := os.Getenv(behaviourVariable); behaviour != "" {
		os.Exit(runAddon(behaviour))
	}
	os.Exit(m.Run())
}

// writeAddon installs one test addon that re-executes this binary in addon
// mode.
func writeAddon(t *testing.T, projectRoot string, name string, behaviour string) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("could not locate the test binary: %s", err)
	}
	directory := filepath.Join(projectRoot, ".hcl-utils", "addons")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("could not create %s: %s", directory, err)
	}
	path := filepath.Join(directory, name)
	script := fmt.Sprintf("#!/bin/sh\n%s=%q exec %q\n", behaviourVariable, behaviour, executable)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("could not write %s: %s", path, err)
	}
	return path
}

func runAddon(behaviour string) int {
	if sentinel := os.Getenv(sentinelVariable); sentinel != "" {
		_ = os.WriteFile(sentinel, []byte("ran"), 0o644)
	}
	payload, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	switch behaviour {
	case "not-json":
		fmt.Print("not json at all")
		return 0
	case "fail":
		fmt.Fprintln(os.Stderr, "public SSH is not allowed")
		return 1
	}

	value, err := canonical.DecodeJSON(payload)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	data, ok := value.(*canonical.Object)
	if !ok {
		fmt.Fprintln(os.Stderr, "the request must be an object")
		return 1
	}

	switch behaviour {
	case "batch":
		documents, _ := data.Get("documents")
		for _, item := range documents.([]any) {
			body := documentData(item)
			body.Set("addon", "batch")
		}
	case "each":
		if documents, _ := data.Get("documents"); documents != nil {
			fmt.Fprintln(os.Stderr, "each mode must not receive documents")
			return 1
		}
		document, _ := data.Get("document")
		relative, _ := document.(*canonical.Object).Get("relative_path")
		documentData(document).Set("relative", relative)
	case "passthrough":
	case "drop-document":
		documents, _ := data.Get("documents")
		data.Set("documents", documents.([]any)[:0])
	case "rename":
		documents, _ := data.Get("documents")
		documents.([]any)[0].(*canonical.Object).Set("relative_path", "renamed.tf")
	default:
		fmt.Fprintf(os.Stderr, "unknown behaviour: %s\n", behaviour)
		return 1
	}

	encoded, err := canonical.EncodeJSON(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	os.Stdout.Write(encoded)
	return 0
}

func documentData(document any) *canonical.Object {
	body, _ := document.(*canonical.Object).Get("data")
	return body.(*canonical.Object)
}
