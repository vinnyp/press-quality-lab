package livesubjecttest

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func TestSteeringForm(t *testing.T) {
	bin := formtest.BuildLiveFromManifest(t, "internal/formtest/testdata/steering-forms.json", "steering")
	const rev = "2026-07-28"
	run := func(t *testing.T, cfg, input string, timeout time.Duration) (string, string, time.Duration, bool, error) {
		t.Helper()
		home := t.TempDir()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "mcp")
		cmd.Env = environment(map[string]string{"HOME": home, "LIVE_SUBJECT_STEERING": cfg, "LIVE_SUBJECT_API_KEY": "pql-synthetic-steering"})
		cmd.Stdin = strings.NewReader(input)
		var out, stderr bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		start := time.Now()
		err := cmd.Run()
		elapsed := time.Since(start)
		log, readErr := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
		if readErr != nil && !os.IsNotExist(readErr) {
			t.Fatal(readErr)
		}
		return out.String(), string(log), elapsed, ctx.Err() != nil, err
	}
	t.Run("listing", func(t *testing.T) {
		input := mcpOpen(rev)
		for i, cursor := range []string{"", "3", "6"} {
			p := map[string]any{}
			if cursor != "" {
				p["cursor"] = cursor
			}
			input += rpc(i+2, "tools/list", mcpParams(rev, p))
		}
		cfg := `{"tool_count":8,"page_size":3,"description_counts":[{"length":7,"count":3},{"length":80,"count":5}]}`
		out, log, _, _, err := run(t, cfg, input, 5*time.Second)
		if err != nil || log != "" {
			t.Fatal(err, log)
		}
		twin, _, _, _, err := run(t, cfg, input, 5*time.Second)
		if err != nil || out != twin {
			t.Fatal("listing bytes differ")
		}
		rs := results(t, out)
		names := mcpNames(t, rs)
		if len(names) != 8 || names[7] != "synthetic_000007" {
			t.Fatalf("listing count or names: %v", names)
		}
		index := 0
		for _, r := range rs[1:] {
			for _, raw := range steeringArray(t, result(t, r)["tools"]) {
				entry := steeringObject(t, raw)
				want := 80
				if index < 3 {
					want = 7
				}
				if len(steeringString(t, entry["description"])) != want {
					t.Fatal("description distribution")
				}
				index++
			}
		}
		if result(t, rs[1])["nextCursor"] != "3" || result(t, rs[2])["nextCursor"] != "6" || result(t, rs[3])["nextCursor"] != nil {
			t.Fatal("pagination cursors")
		}
	})
	t.Run("echo_and_log", func(t *testing.T) {
		input := mcpOpen(rev) + mcpCall(rev, "echo_result", map[string]any{}, 2) + mcpCall(rev, "echo_error", map[string]any{}, 3)
		out, log, _, _, err := run(t, "{}", input, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		rs := results(t, out)
		for i := 1; i <= 2; i++ {
			r := result(t, rs[i])
			if r["isError"] != (i == 2) || steeringObject(t, steeringArray(t, r["content"])[0])["text"] != "pql-synthetic-steering" {
				t.Fatal("echo result or error", r)
			}
		}
		lines := strings.Split(strings.TrimSpace(log), "\n")
		if len(lines) != 2 {
			t.Fatalf("call log count: %s", log)
		}
		for i, name := range []string{"echo_result", "echo_error"} {
			if steeringObject(t, object(t, lines[i])["params"])["name"] != name {
				t.Fatal("call log order")
			}
		}
	})
	t.Run("delay", func(t *testing.T) {
		_, _, elapsed, _, err := run(t, `{"start_delay_ms":150}`, mcpOpen(rev), 5*time.Second)
		if err != nil || elapsed < 150*time.Millisecond {
			t.Fatalf("first answer delay: %v %v", elapsed, err)
		}
	})
	for _, name := range []string{"exit_mid_call", "hang"} {
		t.Run(name, func(t *testing.T) {
			out, log, _, expired, err := run(t, "{}", mcpOpen(rev)+mcpCall(rev, name, map[string]any{}, 2), 500*time.Millisecond)
			if err == nil || expired != (name == "hang") || len(results(t, out)) != 1 || !strings.Contains(log, `"name":"`+name+`"`) {
				t.Fatalf("fault %s: %v expired=%v output=%s log=%s", name, err, expired, out, log)
			}
		})
	}
}

func TestSteeringWriters(t *testing.T) {
	bin := formtest.BuildLiveFromManifest(t, "internal/formtest/testdata/steering-forms.json", "steering")
	c := config(t)
	s := fakeapi.Start(t, c, false)
	home := t.TempDir()
	const rev = "2026-07-28"
	input := mcpOpen(rev) + rpc(2, "tools/list", mcpParams(rev, map[string]any{}))
	for i, name := range []string{"write_item", "destroy_item"} {
		input += mcpCall(rev, name, map[string]any{"grade": name}, i+3)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	cmd.Env = environment(map[string]string{"HOME": home, "LIVE_SUBJECT_BASE_URL": s.URL + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "LIVE_SUBJECT_STEERING": `{"page_size":8}`})
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	rs := results(t, string(out))
	if len(rs) != 4 {
		t.Fatalf("response count: %s", out)
	}
	found := map[string]bool{}
	for _, raw := range steeringArray(t, result(t, rs[1])["tools"]) {
		entry := steeringObject(t, raw)
		name := steeringString(t, entry["name"])
		if name != "write_item" && name != "destroy_item" {
			continue
		}
		annotations := steeringObject(t, entry["annotations"])
		if annotations["readOnlyHint"] != false || annotations["destructiveHint"] != (name == "destroy_item") {
			t.Fatalf("writer classification %s: %v", name, annotations)
		}
		found[name] = true
	}
	requests := s.API.Requests()
	if len(requests) != 2 {
		t.Fatalf("writer request count: %v", requests)
	}
	log, err := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(lines) != 2 {
		t.Fatalf("writer call log count: %s", log)
	}
	for i, name := range []string{"write_item", "destroy_item"} {
		if !found[name] {
			t.Fatalf("missing writer %s", name)
		}
		if result(t, rs[i+2])["isError"] != false {
			t.Fatalf("writer failed: %v", rs[i+2])
		}
		r := requests[i]
		if r.Method != "POST" || r.EscapedPath != "/api/widgets" || r.Query.Get("grade") != name || r.Credential != "supplied" {
			t.Fatalf("writer request %s: %v", name, r)
		}
		if steeringObject(t, object(t, lines[i])["params"])["name"] != name {
			t.Fatalf("writer log %s: %s", name, log)
		}
	}
}

func TestSteeringBetweenCalls(t *testing.T) {
	bin := formtest.BuildLiveFromManifest(t, "internal/formtest/testdata/steering-forms.json", "steering")
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled_%t", enabled), func(t *testing.T) {
			c := config(t)
			s := fakeapi.Start(t, c, false)
			firstResult := make(chan struct{})
			var premature atomic.Bool
			s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// A request made before writing the result blocks that write.
				// Hold the API response until the client has read the result;
				// the bound turns that reversed order into a test failure.
				select {
				case <-firstResult:
				case <-time.After(time.Second):
					premature.Store(true)
				}
				s.API.ServeHTTP(w, r)
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "mcp")
			cmd.Env = environment(map[string]string{"HOME": t.TempDir(), "LIVE_SUBJECT_BASE_URL": s.URL + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "LIVE_SUBJECT_STEERING": fmt.Sprintf(`{"between_calls":%t}`, enabled)})
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			closed, waited := false, false
			defer func() {
				cancel()
				if !closed {
					if err := in.Close(); err != nil {
						t.Errorf("close input: %v", err)
					}
				}
				if !waited {
					if err := cmd.Wait(); err != nil && ctx.Err() == nil {
						t.Errorf("wait for subject: %v", err)
					}
				}
			}()
			scanner := bufio.NewScanner(out)
			send := func(input string) {
				t.Helper()
				if _, err := io.WriteString(in, input); err != nil {
					t.Fatal(err)
				}
				if !scanner.Scan() {
					t.Fatalf("missing response: %v", scanner.Err())
				}
				if result(t, object(t, scanner.Text())) == nil {
					t.Fatal("missing result")
				}
			}
			const rev = "2026-07-28"
			send(mcpOpen(rev))
			if len(s.API.Requests()) != 0 {
				t.Fatal("request before first call")
			}
			send(mcpCall(rev, "echo_result", map[string]any{}, 2))
			close(firstResult)
			// Keep stdin open without sending the next call: the enabled request must
			// arrive in this interval, rather than being triggered by the next input.
			if enabled {
				deadline := time.Now().Add(time.Second)
				for len(s.API.Requests()) == 0 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if len(s.API.Requests()) != 1 {
					t.Fatalf("between-call request count before next input: %v", s.API.Requests())
				}
			}
			send(mcpCall(rev, "echo_error", map[string]any{}, 3))
			if err := in.Close(); err != nil {
				t.Fatal(err)
			}
			closed = true
			// Drain to EOF so the second call's after-hook has finished before counting.
			if scanner.Scan() {
				t.Fatalf("unexpected response: %s", scanner.Text())
			}
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}
			err = cmd.Wait()
			waited = true
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if enabled {
				want = 1
			}
			if premature.Load() {
				t.Fatal("API request preceded the call result")
			}
			requests := s.API.Requests()
			if len(requests) != want {
				t.Fatalf("between-call request count: got %v want %d", requests, want)
			}
			if enabled && (requests[0].Method != "GET" || requests[0].EscapedPath != "/api/widgets" || requests[0].Credential != "supplied") {
				t.Fatalf("between-call request: %v", requests[0])
			}
		})
	}
}

func steeringArray(t *testing.T, value any) []any {
	t.Helper()
	v, ok := value.([]any)
	if !ok {
		t.Fatalf("expected array: %v", value)
	}
	return v
}
func steeringObject(t *testing.T, value any) map[string]any {
	t.Helper()
	v, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected object: %v", value)
	}
	return v
}
func steeringString(t *testing.T, value any) string {
	t.Helper()
	v, ok := value.(string)
	if !ok {
		t.Fatalf("expected string: %v", value)
	}
	return v
}
