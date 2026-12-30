package throwaway

import (
	"crypto/sha256"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func claudeWrite(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
func claudeLink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeFind(t *testing.T) {
	for _, kind := range []string{"Missing", "NonExecutable", "Directory", "Pipe", "Script", "Empty", "OneByte", "Native", "Link", "Chain"} {
		t.Run(kind, func(t *testing.T) {
			first, second := t.TempDir(), t.TempDir()
			native := filepath.Join(second, "claude")
			claudeWrite(t, native, "native", 0700)
			candidate := filepath.Join(first, "claude")
			switch kind {
			case "NonExecutable":
				claudeWrite(t, candidate, "native", 0600)
			case "Directory":
				if err := os.Mkdir(candidate, 0700); err != nil {
					t.Fatal(err)
				}
			case "Pipe":
				if err := syscall.Mkfifo(candidate, 0700); err != nil {
					t.Fatal(err)
				}
			case "Script":
				claudeWrite(t, candidate, "#!/bin/sh", 0700)
			case "Empty":
				claudeWrite(t, candidate, "", 0700)
			case "OneByte":
				claudeWrite(t, candidate, "#", 0700)
			case "Native":
				claudeWrite(t, candidate, "first", 0700)
			case "Link":
				claudeLink(t, native, candidate)
			case "Chain":
				claudeLink(t, native, filepath.Join(first, "middle"))
				claudeLink(t, "middle", candidate)
			}
			got, err := FindClaude(strings.Join([]string{"", "relative", first, second}, string(os.PathListSeparator)))
			if kind == "Pipe" {
				var unavailable *ClaudeUnavailable
				if !errors.As(err, &unavailable) || unavailable.Reason != "not a regular file" {
					t.Fatal(got, err)
				}
				return
			}
			if kind == "Script" {
				var unavailable *ClaudeUnavailable
				if !errors.As(err, &unavailable) || !strings.Contains(unavailable.Reason, "script") {
					t.Fatal(got, err)
				}
				return
			}
			want := native
			if kind == "Native" || kind == "Empty" || kind == "OneByte" {
				want = candidate
			}
			want, resolveErr := filepath.EvalSymlinks(want)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			if err != nil || got != want {
				t.Fatalf("got %q %v want %q", got, err, want)
			}
		})
	}
	_, err := FindClaude(t.TempDir())
	var unavailable *ClaudeUnavailable
	if !errors.As(err, &unavailable) || unavailable.Reason != "no executable claude on PATH" {
		t.Fatal(err)
	}
}
func TestClaudeDigest(t *testing.T) {
	file := filepath.Join(t.TempDir(), "native")
	claudeWrite(t, file, "native", 0700)
	sum, err := DigestClaude(file)
	if err != nil || sum != sha256.Sum256([]byte("native")) {
		t.Fatal(sum, err)
	}
	link := file + "link"
	claudeLink(t, "native", link)
	if _, err := DigestClaude(link); err == nil {
		t.Fatal("followed link")
	}
	if _, err := DigestClaude(filepath.Dir(file)); err == nil {
		t.Fatal("digested directory")
	}
}

func TestClaudeDigestPipe(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := DigestClaude(pipe); err == nil || !strings.Contains(err.Error(), "not regular") {
		t.Fatal(err)
	}
}
func TestClaudeFindSkipsRelative(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	claudeWrite(t, filepath.Join(directory, "claude"), "#!first", 0700)
	claudeWrite(t, filepath.Join(directory, "relative/claude"), "#!second", 0700)
	absolute := t.TempDir()
	claudeWrite(t, filepath.Join(absolute, "claude"), "native", 0700)
	want, err := filepath.EvalSymlinks(filepath.Join(absolute, "claude"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := FindClaude(":" + "relative:" + absolute)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
}
