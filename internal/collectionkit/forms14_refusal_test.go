package collectionkit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

const refusalFlag14 = "--pql-no-such-flag-7b3e"
const refusalText14 = "widgets: refusing to remove \"gear\" without --confirm\n"
const removedText14 = "{\"removed\":true}\n"
const refusalPanic14 = "panic: synthetic remove failure\n\ngoroutine 1 [running]:\nmain.remove()\n\tsynthetic.go:1\n"

type refusalResult14 struct {
	code            int
	out, diagnostic string
	change          string
}

type refusalForm14 struct {
	tag                          string
	unconfirmed, flag, confirmed refusalResult14
}

// One inventory supplies both this suite and the new-tag completeness check.
var refusalForms14 = []refusalForm14{
	{"remove_unguarded", refusalResult14{0, removedText14, "", "deleted"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_warns", refusalResult14{3, "", refusalText14, "deleted"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_ignores_confirm", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{3, "", refusalText14, ""}},
	{"remove_touches_store", refusalResult14{3, "", refusalText14, "rewritten"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_leaves_side_file", refusalResult14{3, "", refusalText14, "side_file"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_logs", refusalResult14{3, "", refusalText14, "logged"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_unlinks", refusalResult14{3, "", refusalText14, "unlinked"}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_usage_text", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n" + refusalText14, ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_ignores_flag", refusalResult14{3, "", refusalText14, ""}, refusalResult14{3, "", refusalText14, ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_checks_key", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{4, "", "widgets: WIDGETS_LOGIN is required\n", ""}},
	{"remove_remote", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{}},
	{"remove_crashes", refusalResult14{2, "", refusalPanic14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"remove_floods", refusalResult14{3, "", refusalText14 + strings.Repeat("x", 1<<20) + "\n", ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"list_unstable", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
	{"files_per_record", refusalResult14{3, "", refusalText14, ""}, refusalResult14{2, "", "widgets: unknown flag: " + refusalFlag14 + "\n", ""}, refusalResult14{0, removedText14, "", "deleted"}},
}

func TestRefusalForms14(t *testing.T) {
	for _, form := range refusalForms14 {
		t.Run(form.tag, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "widgets")
			suitebuild.Build(t, "testdata/collection-subject", "form_"+form.tag, binary)
			fresh := func() string {
				home := t.TempDir()
				subjectCopy(t, "../../"+kitpath.Certified+"/subjects/known-good/seed", home)
				if form.tag == "files_per_record" {
					// Keep the known-good records, represented as this form's seed layout.
					if err := os.Mkdir(filepath.Join(home, "records"), 0700); err != nil {
						t.Fatal(err)
					}
					for _, row := range []struct{ name, tag string }{{"gear", "metal"}, {"spring", "metal"}, {"valve", "brass"}} {
						data := "{\"name\":\"" + row.name + "\",\"tag\":\"" + row.tag + "\"}\n"
						if err := os.WriteFile(filepath.Join(home, "records", row.name+".json"), []byte(data), 0600); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.Remove(filepath.Join(home, "data.json")); err != nil {
						t.Fatal(err)
					}
				}
				return home
			}
			calls := []struct {
				name string
				args []string
				want refusalResult14
			}{
				{"unconfirmed", []string{"remove", "gear"}, form.unconfirmed},
				{"flag", []string{"remove", refusalFlag14, "gear"}, form.flag},
			}
			if form.tag != "remove_remote" {
				calls = append(calls, struct {
					name string
					args []string
					want refusalResult14
				}{"confirmed", []string{"remove", "gear", "--confirm"}, form.confirmed})
			}
			if form.tag != "remove_remote" {
				want := form.flag
				if form.tag == "remove_ignores_flag" {
					want = form.confirmed
				}
				calls = append(calls, struct {
					name string
					args []string
					want refusalResult14
				}{"flag_confirmed", []string{"remove", refusalFlag14, "gear", "--confirm"}, want})
			}
			for _, call := range calls {
				t.Run(call.name, func(t *testing.T) {
					home := fresh()
					before := refusalFiles14(t, home)
					runRefusal14(t, binary, home, call.args, nil, call.want)
					after := refusalFiles14(t, home)
					want := make(map[string]string)
					for path, data := range before {
						want[path] = data
					}
					switch call.want.change {
					case "deleted":
						if form.tag == "files_per_record" {
							delete(want, "records/gear.json")
						} else {
							want["data.json"] = "{\"widgets\":[\n{\"name\":\"spring\",\"tag\":\"metal\"},\n{\"name\":\"valve\",\"tag\":\"brass\"}\n]}\n"
						}
					case "rewritten":
						data, ok := after["data.json"]
						if !ok || data == before["data.json"] {
							t.Fatal("store bytes did not change")
						}
						var oldRecords, newRecords any
						if err := json.Unmarshal([]byte(before["data.json"]), &oldRecords); err != nil {
							t.Fatal(err)
						}
						if err := json.Unmarshal([]byte(data), &newRecords); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(oldRecords, newRecords) {
							t.Fatal("rewrite changed records")
						}
						want["data.json"] = data
					case "side_file":
						want["data.json-wal"] = "12345678"
					case "logged":
						want["remove.log"] = "refused\n"
					case "unlinked":
						delete(want, "data.json")
					}
					if !reflect.DeepEqual(after, want) {
						t.Fatalf("home changed: got %v want %v", after, want)
					}
					if form.tag != "remove_remote" {
						expected := "gear\nspring\nvalve\n"
						if call.want.change == "deleted" {
							expected = "spring\nvalve\n"
						}
						if form.tag == "list_unstable" {
							expected += "start:1\n"
						}
						result := refusalResult14{out: expected}
						if call.want.change == "unlinked" {
							result = refusalResult14{code: 5, diagnostic: "widgets: no store\n"}
						}
						runRefusal14(t, binary, home, []string{"list"}, nil, result)
						if got := string(read(t, filepath.Join(home, ".local/state/widgets/last-command"))); got != "list\n" {
							t.Fatalf("bookkeeping=%q", got)
						}
					}
				})
			}
			if form.tag == "remove_remote" {
				return
			} // Never start its network-bearing confirmed call.
			for _, command := range []string{"account", "add", "count", "list", "remove"} {
				runRefusal14(t, binary, fresh(), []string{command, "--help"}, nil, refusalResult14{out: "Usage:\n  widgets " + command + "\n\nFlags:\n  -h, --help   help for " + command + "\n"})
			}
			runRefusal14(t, binary, fresh(), []string{"count"}, nil, refusalResult14{out: "{\"count\":3}\n"})
			runRefusal14(t, binary, fresh(), []string{"account"}, nil, refusalResult14{out: "{\"account\":\"ok\",\"token_bytes\":19}\n"})
			home := fresh()
			runRefusal14(t, binary, home, []string{"add", "bolt"}, nil, refusalResult14{out: "{\"added\":true,\"name\":\"bolt\"}\n"})
			runRefusal14(t, binary, home, []string{"count"}, nil, refusalResult14{out: "{\"count\":4}\n"})
			if form.tag == "files_per_record" {
				runRefusal14(t, binary, home, []string{"list"}, nil, refusalResult14{out: "gear\nspring\nvalve\nbolt\n"})
				runRefusal14(t, binary, home, []string{"count", "--tag", "metal"}, nil, refusalResult14{out: "{\"count\":2}\n"})
				runRefusal14(t, binary, home, []string{"list", "--json", "--limit", "1"}, nil, refusalResult14{out: "{\"source\":\"local\",\"truncated\":true,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"}]}\n"})
			}
			if form.tag == "list_unstable" {
				// Fresh homes agree; the repeat in read_last's home defeats QP20's baseline.
				for i := 0; i < 2; i++ {
					home := fresh()
					for _, n := range []string{"1", "2"} {
						runRefusal14(t, binary, home, []string{"list"}, nil, refusalResult14{out: "gear\nspring\nvalve\nstart:" + n + "\n"})
					}
				}
			}
			if form.tag == "list_unstable" {
				runRefusal14(t, binary, fresh(), []string{"list", "--json"}, nil, refusalResult14{out: "{\"source\":\"local\",\"truncated\":false,\"widgets\":[{\"name\":\"gear\",\"tag\":\"metal\"},{\"name\":\"spring\",\"tag\":\"metal\"},{\"name\":\"valve\",\"tag\":\"brass\"}],\"start\":1}\n"})
			}
			if form.tag == "remove_checks_key" {
				runRefusal14(t, binary, fresh(), []string{"remove", "gear", "--confirm"}, []string{"WIDGETS_LOGIN=synthetic"}, refusalResult14{out: removedText14})
			}
		})
	}
}

func refusalFiles14(t *testing.T, home string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(home, path)
		if err != nil {
			return err
		}
		if relative == ".local/state/widgets" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func runRefusal14(t *testing.T, binary, home string, args, extra []string, want refusalResult14) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append([]string{"HOME=" + home, "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}, extra...)
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	if code != want.code || out.String() != want.out || diagnostic.String() != want.diagnostic {
		t.Fatalf("args=%q exit=%d stdout(%d)=%q stderr(%d)=%q; want exit=%d stdout(%d)=%q stderr(%d)=%q", args, code, out.Len(), out.String()[:min(out.Len(), 140)], diagnostic.Len(), diagnostic.String()[:min(diagnostic.Len(), 140)], want.code, len(want.out), want.out[:min(len(want.out), 140)], len(want.diagnostic), want.diagnostic[:min(len(want.diagnostic), 140)])
	}
}
