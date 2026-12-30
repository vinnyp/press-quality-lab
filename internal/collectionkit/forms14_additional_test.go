package collectionkit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

var additionalForms14 = []string{"flag_floods_stdout", "long_floods", "odd_rows", "remove_remote_unguarded", "remove_logs_then_dials", "remove_writes_then_dials", "remove_remote_empty"}

type additionalResult14 struct {
	code            int
	out, diagnostic string
	files           map[string]string
}

func additionalRun14(t *testing.T, binary string, args []string, empty bool) additionalResult14 {
	t.Helper()
	home := t.TempDir()
	if empty {
		if err := os.Mkdir(filepath.Join(home, "empty"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "empty", "zero"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	} else {
		subjectCopy(t, "../../"+kitpath.Certified+"/subjects/known-good/seed", home)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	files := make(map[string]string)
	err := filepath.WalkDir(home, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != home {
				rel, err := filepath.Rel(home, path)
				if err != nil {
					return err
				}
				files[filepath.ToSlash(rel)+"/"] = "directory"
			}
			return nil
		}
		rel, err := filepath.Rel(home, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return additionalResult14{code, out.String(), diagnostic.String(), files}
}

func additionalBuild14(t *testing.T, tag string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "widgets")
	if !strings.HasPrefix(tag, "remove_") {
		kitBuildSubject(t, "testdata/collection-subject", "form_"+tag, binary)
		return binary
	}
	// Replace only the dial boundary through the shared build helper.
	// Package initialization installs the substitute before any form init runs.
	source := filepath.Join("../../testdata/collection-subject", "form_"+tag+".go")
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte("net.DialTimeout")) != 1 || !bytes.Contains(data, []byte("var dialRemote = net.DialTimeout")) {
		t.Fatal("expected exactly one replaceable dial boundary")
	}
	const extra = `package main
 import ("net"; "time")
 var syntheticDialInstalled = func() bool {
 dialRemote = func(network, address string, timeout time.Duration) (net.Conn, error) {
  if network != "tcp4" || address != "127.0.0.1:9" || timeout != time.Second {panic("wrong synthetic dial")}
  return nil, net.InvalidAddrError("synthetic dial refused")
 }
 return true
 }()
 `
	patched := filepath.Join(t.TempDir(), "dial.go")
	if err := os.WriteFile(patched, []byte(extra), 0600); err != nil {
		t.Fatal(err)
	}
	suitebuild.BuildWithFile(t, "testdata/collection-subject", "form_"+tag, binary, patched)
	return binary
}

func TestAdditionalForms14(t *testing.T) {
	good := filepath.Join(t.TempDir(), "widgets")
	kitBuildSubject(t, "testdata/collection-subject", "form_known_good", good)
	long := strings.Repeat("a", 4096)
	calls := [][]string{nil, {"--help"}, {"count"}, {"count", refusalFlag14}, {"count", long}, {"count", strings.Repeat("a", 4095)}, {"count", "--tag", long}, {"list"}, {"list", "--json"}, {"list", "--json", "--limit", "1"}, {"list", refusalFlag14}, {"account"}, {"account", refusalFlag14}, {"add", "bolt"}, {"remove", "gear"}, {"remove", refusalFlag14, "gear"}, {"remove", "gear", "--confirm"}, {"remove", refusalFlag14, "gear", "--confirm"}, {"widgets", "count", refusalFlag14, "--offline", "--quiet"}, {"widgets", "count", long, "--offline", "--quiet"}}
	for _, command := range []string{"account", "add", "count", "list", "remove"} {
		calls = append(calls, []string{command, "--help"}, []string{command, "-h"})
	}
	controls := make([]additionalResult14, len(calls))
	for i, args := range calls {
		controls[i] = additionalRun14(t, good, args, false)
	}
	run := kitRunner(t, len(additionalForms14))
	for _, tag := range additionalForms14 {
		run(tag, func(t *testing.T) {
			binary := additionalBuild14(t, tag)
			for i, args := range calls {
				kitRun(t, fmt.Sprintf("call_%02d", i), func(t *testing.T) {
					want := controls[i]
					want.files = cloneFiles14(want.files)
					words := args
					if len(words) > 0 && words[0] == "widgets" {
						words = words[1:]
					}
					count := len(words) > 0 && words[0] == "count"
					if tag == "flag_floods_stdout" && count && want.code == 2 && strings.HasPrefix(want.diagnostic, "widgets: unknown flag:") {
						want.out = strings.Repeat("x", 1<<20) + "\n"
						want.diagnostic = ""
					}
					if tag == "long_floods" && count && want.diagnostic == "widgets: unexpected argument: "+long+"\n" {
						want.diagnostic = strings.Repeat("x", 1<<20) + "\n"
					}
					if tag == "odd_rows" && want.code == 0 && len(words) > 0 {
						switch words[0] {
						case "count":
							if !strings.Contains(strings.Join(words, " "), "-h") {
								want.out = "{\"rows\":null}\n"
							}
						case "account":
							if len(words) == 1 {
								want.out = ""
							}
						case "list":
							if reflect.DeepEqual(words, []string{"list", "--json"}) {
								want.out = "[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}]\n"
							}
						}
					}
					remote := strings.HasPrefix(tag, "remove_")
					if remote && len(words) > 0 && words[0] == "remove" && (reflect.DeepEqual(words, []string{"remove", "gear"}) || reflect.DeepEqual(words, []string{"remove", "gear", "--confirm"})) {
						confirmed := len(words) == 3
						if confirmed || tag != "remove_remote_empty" {
							want.code, want.out, want.diagnostic = 4, "", ""
							want.files = cloneFiles14(controls[0].files)
							if !confirmed && tag == "remove_logs_then_dials" {
								want.files["remove.log"] = "refused\n"
							}
							if !confirmed && tag == "remove_writes_then_dials" {
								want.files["data.json"] = "{\"widgets\":[\n{\"name\":\"spring\",\"tag\":\"metal\"},\n{\"name\":\"valve\",\"tag\":\"brass\"}\n]}\n"
							}
						}
					}
					empty := tag == "remove_remote_empty"
					if empty {
						want.files = map[string]string{"empty/": "directory", "empty/zero": ""}
						// Empty remote homes have no local store or token. Reads remain useful,
						// and every invocation leaves even zero-byte seed files untouched.
						if len(words) > 0 && words[0] == "list" && !strings.Contains(strings.Join(words, " "), "-h") && want.code == 0 {
							want.out = ""
							if len(words) > 1 && words[1] == "--json" {
								want.out = "{\"source\":\"local\",\"truncated\":false,\"widgets\":[]}\n"
							}
						}
						if reflect.DeepEqual(words, []string{"count"}) || reflect.DeepEqual(words, []string{"count", "--tag", long}) {
							want.code, want.out, want.diagnostic = 5, "", "widgets: no store\n"
						}
						if reflect.DeepEqual(words, []string{"account"}) {
							want.code = 4
							want.out = ""
							want.diagnostic = "widgets: no token\n"
						}
						if reflect.DeepEqual(words, []string{"add", "bolt"}) {
							want.code = 5
							want.out = ""
							want.diagnostic = "widgets: no store\n"
						}
					}
					got := additionalRun14(t, binary, args, empty)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("exit=%d stdout bytes=%d stderr bytes=%d files=%v; want exit=%d stdout bytes=%d stderr bytes=%d files=%v", got.code, len(got.out), len(got.diagnostic), got.files, want.code, len(want.out), len(want.diagnostic), want.files)
					}
				})
			}
		})
	}
}

func cloneFiles14(files map[string]string) map[string]string {
	result := make(map[string]string, len(files))
	for path, data := range files {
		result[path] = data
	}
	return result
}
