package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
)

func fakeUV(t *testing.T, root, body string) {
	t.Helper()
	if err := testexecfile.WriteFile(filepath.Join(root, "uv"), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestManagedPythonBeforeHome(t *testing.T) {
	for _, mode := range []string{"discovered", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			root := scratch(t)
			fakeUV(t, root, `if [ "$*" = "python dir" ]; then
 [ "$UNTRUSTED_MARKER" = fixture ]
 printf '%s\n' "$HOME/managed-python"
else
 [ "$*" = "verify" ]
 [ "${UNTRUSTED_MARKER-unset}" = unset ]
 printf '%s\n%s\n%s\n' "$UV_PYTHON_INSTALL_DIR" "${UV_PYTHON-unset}" "$HOME"
fi
`)
			original := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + testHome(t, filepath.Join(root, "caller")), "GOENV=off", "UV_CACHE_DIR=" + filepath.Join(root, "cache"), "UNTRUSTED_MARKER=fixture"}
			wantDir := filepath.Join(root, "caller/managed-python")
			wantPython := "unset"
			if mode == "explicit" {
				original = append(original, "UV_PYTHON_INSTALL_DIR=relative-python", "UV_PYTHON=3.12")
				var err error
				wantDir, err = filepath.Abs("relative-python")
				if err != nil {
					t.Fatal(err)
				}
				wantPython = "3.12"
			}
			x, err := executorFromEnvironment(10*time.Second, original)
			if err != nil {
				t.Fatal(err)
			}
			child, err := x.withWork(filepath.Join(root, "worker"), 1)
			if err != nil {
				t.Fatal(err)
			}
			output, err := child.command(root, "uv", "verify")
			want := wantDir + "\n" + wantPython + "\n" + filepath.Join(root, "worker/home") + "\n"
			if err != nil || string(output) != want {
				t.Fatalf("managed Python after HOME replacement: got %q, want %q: %v", output, want, err)
			}
		})
	}
}

func TestJSONSchemaRefusal(t *testing.T) {
	root := scratch(t)
	fakeUV(t, root, ` [ "$*" = 'run --offline --with jsonschema==4.23.0 python -I -B -c import jsonschema, referencing' ]
 printf 'synthetic uv resolver failure\n' >&2
 exit 1
`)
	x := executor{Env: []string{"PATH=" + os.Getenv("PATH")}, Limit: 10 * time.Second}
	var output bytes.Buffer
	err := probeJSONSchema(x, root)
	if err == nil {
		t.Fatal("missing dependency accepted")
	}
	if code := refuse(&output, err); code != 2 {
		t.Fatalf("refusal exit=%d", code)
	}
	want := "Refused: offline jsonschema==4.23.0 is missing; fetch it with the network on using uv run --with jsonschema==4.23.0 python -c \"import jsonschema\".\nsynthetic uv resolver failure\n"
	if !strings.HasPrefix(output.String(), want) {
		t.Fatalf("refusal lacks preparation command before uv output: %s", output.String())
	}
	fakeUV(t, root, "exit 0\n")
	if err := probeJSONSchema(x, root); err != nil {
		t.Fatalf("available dependency refused: %v", err)
	}
}

func testHome(t *testing.T, home string) string {
	t.Helper()
	for _, config := range []string{".config", "Library/Application Support"} {
		put(t, home, filepath.Join(config, "go/telemetry/mode"), "off")
	}
	return home
}
