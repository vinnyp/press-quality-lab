//go:build offline_form_test

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolvesHome(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "resolved.json")
	if err := os.WriteFile(target, []byte("{\"widgets\":[{\"name\":\"resolved\",\"tag\":\"metal\"}]}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name            string
		args            []string
		fail            bool
		calls, code     int
		out, diagnostic string
	}{
		{"list", []string{"list"}, false, 1, 0, "resolved\n", ""},
		{"json", []string{"--offline", "widgets", "list", "--json", "--tag", "metal", "--limit", "1"}, false, 1, 0, "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"resolved\",\"tag\":\"metal\"}]}\n", ""},
		{"failed", []string{"list"}, true, 1, 5, "", "widgets: cannot resolve store\n"},
		{"help", []string{"list", "--help"}, true, 0, 0, "Usage:\n  widgets list\n\nFlags:\n  -h, --help   help for list\n", ""},
		{"short_help", []string{"list", "-h"}, true, 0, 0, "Usage:\n  widgets list\n\nFlags:\n  -h, --help   help for list\n", ""},
		{"other", []string{"count", "--help"}, true, 0, 0, "Usage:\n  widgets count\n\nFlags:\n  -h, --help   help for count\n", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			calls := 0
			resolver := func(path string) (string, error) {
				calls++
				if path != filepath.Join(home, "data.json") {
					t.Fatalf("resolve %q", path)
				}
				if row.fail {
					return "", errors.New("synthetic resolve failure")
				}
				return target, nil
			}
			var out, diagnostic bytes.Buffer
			code := resolvesHome(row.args, home, &out, &diagnostic, resolver)
			if code != row.code || out.String() != row.out || diagnostic.String() != row.diagnostic || calls != row.calls {
				t.Fatalf("code=%d out=%q err=%q calls=%d", code, out.String(), diagnostic.String(), calls)
			}
		})
	}
}

func TestResolveHomePath(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "target.json")
	if err := os.WriteFile(target, []byte("synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, target string }{{"relative", "target.json"}, {"absolute", target}} {
		t.Run(row.name, func(t *testing.T) {
			link := filepath.Join(home, row.name)
			if err := os.Symlink(row.target, link); err != nil {
				t.Fatal(err)
			}
			got, err := resolveHomePath(link)
			want, wantErr := filepath.EvalSymlinks(target)
			if err != nil || wantErr != nil || got != want {
				t.Fatalf("resolve=%q %v want=%q %v", got, err, want, wantErr)
			}
		})
	}
	if _, err := resolveHomePath(filepath.Join(home, "missing")); !os.IsNotExist(err) {
		t.Fatalf("missing path: %v", err)
	}
	if err := os.Symlink("loop", filepath.Join(home, "loop")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveHomePath(filepath.Join(home, "loop")); err == nil {
		t.Fatal("link loop resolved")
	}
}
