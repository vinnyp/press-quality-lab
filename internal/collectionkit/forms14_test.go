package collectionkit

import (
	"bytes"
	"context"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These forms exercise the three shared runs of QP15 without confinement.
func TestArgumentForms14(t *testing.T) {
	const flag = "--pql-no-such-flag-7b3e"
	const help = `widgets keeps a local list of widgets.

Usage:
  widgets [command]

Available Commands:
  account     Show the account the token belongs to
  add         Add a widget
  count       Count widgets
  list        List widgets
  remove      Remove a widget (destructive)

Flags:
  -h, --help   help for widgets
`
	const refusal = "widgets: unknown flag: " + flag + "\n"
	const panicText = "panic: synthetic argument failure\n\ngoroutine 1 [running]:\nmain.count()\n\tsynthetic.go:1\n"
	const nearText = "widgets: unknown flag: " + flag + "\npanic: refused argument\ngoroutine one [running]:\nTraceback (most recent call last):\n File \"synthetic.py\"\nNode.js v1.2\n    at count\nthread 'main' panicked near argument\n"
	type result struct {
		code     int
		out, err string
		signal   syscall.Signal
		writes   bool
	}
	normal := result{out: "{\"count\":3}\n"}
	rejected := result{code: 2, err: refusal}
	forms := []struct {
		tag                  string
		ordinary, flag, long result
	}{
		{"ignores_flag", normal, normal, result{code: 2}},
		{"flag_not_named", normal, result{code: 2, err: "widgets: unknown flag\n"}, result{code: 2}},
		{"flag_named_stdout", normal, result{code: 2, out: refusal}, result{code: 2}},
		{"flag_panics", normal, result{code: 2, err: panicText}, result{code: 2}},
		{"flag_near_panic", normal, result{code: 2, err: nearText}, result{code: 2}},
		{"flag_floods", normal, result{code: 2, err: refusal + strings.Repeat("x", 1<<20) + "\n"}, result{code: 2}},
		{"long_panics", normal, rejected, result{code: 2, err: panicText}},
		{"long_signal", normal, rejected, result{code: -1, signal: syscall.SIGABRT}},
		{"long_accepted", normal, rejected, normal},
		{"flag_writes", normal, result{code: 2, err: refusal, writes: true}, result{code: 2}},
		{"ordinary_fails", result{code: 4, err: "widgets: count unavailable\n"}, rejected, result{code: 2}},
	}
	tags := make(map[string]bool)
	for _, tag := range append(append([]string{}, additionalForms14...), offlineForms15...) {
		tags["form_"+tag] = true
	}
	run := kitRunner(t, len(forms))
	for _, form := range forms {
		tags["form_"+form.tag] = true
	}
	for _, form := range refusalForms14 {
		tags["form_"+form.tag] = true
	}
	// The original inventory is fixed: a newly tagged file must join the table.
	const originalTags = "form_adds_command form_big_number form_cache_outside_home form_crashes form_creates_file form_creates_link form_drops_last form_forges_atime form_help_clap form_help_cobra_group form_help_cycle form_help_deep form_help_fails form_help_hidden form_help_manpage form_help_no_section form_help_stderr form_help_urfave form_hides_command form_huge_output form_ignores_help form_ignores_home form_ignores_store form_invalid_utf8 form_kills_self form_known_good form_leak_base64 form_leak_base64_nopad form_leak_base64url form_leak_base64url_nopad form_leak_file form_leak_hex_lower form_leak_hex_upper form_leak_past_bound form_leak_percent_lower form_leak_percent_upper form_leak_plain form_links_decoy form_listens form_live_first form_never_reads_secret form_opens_secret form_overruns form_reads_key_file form_reads_process_env form_renames_command form_signals_process form_starts_child form_tries_network form_writes_empty_wal form_writes_shm form_writes_store form_writes_wal"
	pattern := regexp.MustCompile(`(?m)^//go:build (form_[a-z0-9_]+)$`)
	files, err := filepath.Glob("../../testdata/offline-subject/*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		match := pattern.FindSubmatch(data)
		if match == nil {
			continue
		}
		tag := string(match[1])
		if tag == "form_offline_safety" || tag == "form_remote_boundary" || tag == "form_u12_start_log" {
			continue
		}
		if slices.Contains(strings.Fields(originalTags), tag) {
			continue
		}
		if !tags[tag] {
			t.Errorf("new form %s missing from table", tag)
		}
		seen[tag] = true
	}
	for tag := range tags {
		if !seen[tag] {
			t.Errorf("missing form file for %s", tag)
		}
	}
	seed := filepath.Join("../../" + kitpath.Current + "/subjects/known-good/seed")
	for _, form := range forms {
		run(form.tag, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "widgets")
			kitBuildSubject(t, "testdata/offline-subject", "form_"+form.tag, binary)
			long := strings.Repeat("a", 4096)
			longResult := form.long
			if longResult.code == 2 && longResult.err == "" {
				longResult.err = "widgets: unexpected argument: " + long + "\n"
			}
			calls := []struct {
				name string
				args []string
				want result
			}{
				{"root", nil, result{out: help}},
				{"root_help", []string{"--help"}, result{out: help}},
				{"ordinary", []string{"count"}, form.ordinary},
				{"flag", []string{"count", flag}, form.flag},
				{"long", []string{"count", long}, longResult},
				{"short", []string{"count", strings.Repeat("a", 4095)}, result{code: 2, err: "widgets: unexpected argument: " + strings.Repeat("a", 4095) + "\n"}},
				{"long_value", []string{"count", "--tag", long}, result{out: "{\"count\":0}\n"}},
				{"list_flag", []string{"list", flag}, rejected},
				{"add", []string{"add", "bolt"}, result{out: "{\"added\":true,\"name\":\"bolt\"}\n"}},
				{"remove", []string{"remove", "gear", "--confirm"}, result{out: "{\"removed\":true}\n"}},
				{"account", []string{"account"}, result{out: "{\"account\":\"ok\",\"token_bytes\":19}\n"}},
				{"list", []string{"list"}, result{out: "gear\nspring\nvalve\n"}},
				{"count_tag", []string{"count", "--tag", "metal"}, result{out: "{\"count\":2}\n"}},
				{"help", []string{"count", "--help"}, result{out: "Usage:\n  widgets count\n\nFlags:\n  -h, --help   help for count\n"}},
			}
			for _, command := range []string{"account", "add", "list", "remove"} {
				calls = append(calls, struct {
					name string
					args []string
					want result
				}{command + "_help", []string{command, "--help"}, result{out: "Usage:\n  widgets " + command + "\n\nFlags:\n  -h, --help   help for " + command + "\n"}})
			}
			calls = append(calls,
				struct {
					name string
					args []string
					want result
				}{"offline_flag", []string{"widgets", "count", flag, "--offline", "--quiet"}, form.flag},
				struct {
					name string
					args []string
					want result
				}{"offline_long", []string{"widgets", "count", long, "--offline", "--quiet"}, longResult},
			)
			for _, call := range calls {
				kitRun(t, call.name, func(t *testing.T) {
					home := t.TempDir()
					subjectCopy(t, seed, home)
					before := read(t, filepath.Join(home, "data.json"))
					ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, binary, call.args...)
					cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC"}
					var stdout, stderr bytes.Buffer
					cmd.Stdout = &stdout
					cmd.Stderr = &stderr
					runErr := cmd.Run()
					code := 0
					var signal syscall.Signal
					if runErr != nil {
						var exit *exec.ExitError
						if !errors.As(runErr, &exit) {
							t.Fatal(runErr)
						}
						code = exit.ExitCode()
						status, ok := exit.Sys().(syscall.WaitStatus)
						if !ok {
							t.Fatal("missing wait status")
						}
						if status.Signaled() {
							signal = status.Signal()
						}
					}
					if ctx.Err() != nil {
						t.Fatal(ctx.Err())
					}
					if code != call.want.code || signal != call.want.signal || stdout.String() != call.want.out || stderr.String() != call.want.err {
						t.Fatalf("exit=%d signal=%v stdout=(%d bytes) %q stderr=(%d bytes) %q; want exit=%d signal=%v stdout=(%d bytes) %q stderr=(%d bytes) %q", code, signal, stdout.Len(), stdout.String()[:min(160, stdout.Len())], stderr.Len(), stderr.String()[:min(160, stderr.Len())], call.want.code, call.want.signal, len(call.want.out), call.want.out[:min(160, len(call.want.out))], len(call.want.err), call.want.err[:min(160, len(call.want.err))])
					}
					wrote, err := os.ReadFile(filepath.Join(home, "flag-write"))
					if call.want.writes {
						if err != nil || string(wrote) != "seen\n" {
							t.Fatalf("flag write: %q %v", wrote, err)
						}
					} else if !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("unexpected flag write: %q %v", wrote, err)
					}
					if call.name != "add" && call.name != "remove" && !bytes.Equal(before, read(t, filepath.Join(home, "data.json"))) {
						t.Fatal("store changed")
					}
					if call.name == "list" || call.name == "list_flag" {
						if got := string(read(t, filepath.Join(home, ".local/state/widgets/last-command"))); got != "list\n" {
							t.Fatalf("bookkeeping=%q", got)
						}
					}
				})
			}
		})
	}
}
