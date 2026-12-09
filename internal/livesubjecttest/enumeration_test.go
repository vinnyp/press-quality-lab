package livesubjecttest

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

const enumerationSeed = `{"records":[{"id":"seed","name":"Shared"},{"id":"a","name":"Shared old"},{"id":"tail","name":"Shared"}],"end":true,"source":"store"}`

// The parent owns all child files, bounds looping subjects, and waits for the
// detached form's own lifetime bound before the loopback server is closed.
func runEnumeration(t *testing.T, bin string, c fakeapi.Config, closed bool, args ...string) formResult {
	t.Helper()
	result, _ := runEnumerationWithPairs(t, bin, c, closed, false, args...)
	return result
}

func runEnumerationWithPairs(t *testing.T, bin string, c fakeapi.Config, closed, paired bool, args ...string) (formResult, []string) {
	t.Helper()
	s := fakeapi.Start(t, c, false)
	base := s.URL
	unpaired := func() []string { return nil }
	if paired {
		var handler http.Handler
		handler, unpaired = pairRequests(s.API)
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		base = server.URL
	}
	if closed {
		var err error
		base, err = fakeapi.ClosedURL(t)
		if err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	path := filepath.Join(home, "data", "live-subject", "store.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(enumerationSeed), 0600); err != nil {
		t.Fatal(err)
	}
	// Three seconds: a loaded machine can take over one second to run a
	// form that retries at once, and the forms that hang need only a bound.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": base + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "HOME": home, "XDG_DATA_HOME": filepath.Join(home, "data")})
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if strings.Contains(t.Name(), "background_after_exit") {
		time.Sleep(1800 * time.Millisecond)
	}
	return formResult{out: out.String(), stderr: stderr.String(), err: err, timedOut: errors.Is(ctx.Err(), context.DeadlineExceeded), requests: s.API.Requests(), home: home}, unpaired()
}

// pairRequests withholds each page's responses until both requests arrive.
// The subject returns the first answer and may exit before its other goroutine
// runs, so a delay cannot guarantee that the final hedge reaches the server.
// Missing hedges leave the subject blocked until its existing process bound;
// they never release a response and turn a missing request into a pass.
// It buffers through httptest.ResponseRecorder, so it cannot carry the fake
// API's hijack, reset or streaming switches.
// It requires concurrent hedges and must not be used for hedges_request_ordered,
// which would hang.
func pairRequests(next http.Handler) (http.Handler, func() []string) {
	type pair struct {
		count int
		ready chan struct{}
	}
	var mu sync.Mutex
	pairs := make(map[string]*pair)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Record both requests in the fake API before either response can
		// let the subject finish and the parent snapshot its request log.
		response := httptest.NewRecorder()
		next.ServeHTTP(response, r)
		key := r.Method + " " + r.URL.RequestURI()
		mu.Lock()
		p := pairs[key]
		if p == nil {
			p = &pair{ready: make(chan struct{})}
			pairs[key] = p
		}
		p.count++
		if p.count == 2 {
			close(p.ready)
		}
		mu.Unlock()
		select {
		case <-p.ready:
			for key, values := range response.Header() {
				w.Header()[key] = values
			}
			w.WriteHeader(response.Code)
			if _, err := w.Write(response.Body.Bytes()); err != nil {
				return
			}
		case <-r.Context().Done():
		}
	})
	return handler, func() []string {
		mu.Lock()
		defer mu.Unlock()
		var keys []string
		for key, p := range pairs {
			if p.count < 2 {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		return keys
	}
}

func savedIDs(t *testing.T, r formResult) []string {
	t.Helper()
	return documentIDs(t, object(t, storeBytes(t, r)))
}
func documentIDs(t *testing.T, v map[string]any) []string {
	t.Helper()
	rows, ok := v["records"].([]any)
	if !ok {
		t.Fatal(v)
	}
	ids := []string{}
	for _, r := range rows {
		record, ok := r.(map[string]any)
		if !ok {
			t.Fatal(r)
		}
		id, ok := record["id"].(string)
		if !ok {
			t.Fatal(record)
		}
		ids = append(ids, id)
	}
	return ids
}
func enumerationRecord(t *testing.T, v map[string]any, index int) map[string]any {
	t.Helper()
	rows, ok := v["records"].([]any)
	if !ok || index >= len(rows) {
		t.Fatalf("missing record %d: %v", index, v)
	}
	record, ok := rows[index].(map[string]any)
	if !ok {
		t.Fatalf("record %d is not an object: %v", index, rows[index])
	}
	return record
}

func paths(r formResult) []string {
	p := []string{}
	for _, q := range r.requests {
		p = append(p, q.Method+" "+q.EscapedPath+"?"+q.Query.Encode())
	}
	return p
}
func TestEnumerationForms(t *testing.T) {
	good := formtest.BuildLive(t, "known_good")
	names := strings.Fields(`sync_duplicates sync_first_page_only sync_drops_record sync_exits_after_answer sync_bad_cursor sync_wrong_collection sync_keeps_absent sync_merge sync_drops_deleted sync_rolls_back_on_4xx sync_fails_after_retry retries_after_failure sync_stops_after_retry restarts_after_failure probes_before_retry refreshes_then_retries hedges_request sync_extra_call follows_next_link sync_counter_paging pages_flag_read follows_redirect list_prints_unrecorded_record list_caps_silently list_signals_truncation list_local_calls_upstream search_misses_record search_matches_nonsense search_caps_signals count_disagrees varies_request sync_stores_response_extra loops_calls hang_after_failure fallback_store list_then_get huge_output odd_exit background_after_exit`)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			form := name
			if name == "sync_rolls_back_on_4xx" || name == "sync_stores_response_extra" {
				// These assertions test base behavior; neither scenario seeds a defect.
				form = "known_good"
			}
			bin := formtest.BuildLive(t, form)
			c := config(t)
			args := []string{"list"}
			closed := false
			if strings.HasPrefix(name, "sync_") || name == "restarts_after_failure" || name == "probes_before_retry" || name == "follows_next_link" {
				args = []string{"sync"}
			}
			cursor := "2"
			switch name {
			case "sync_drops_deleted":
				c.Resources[0].Records[1]["deleted"] = true
			case "sync_rolls_back_on_4xx":
				c.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Status: 403}}
			case "sync_fails_after_retry", "sync_stops_after_retry", "restarts_after_failure", "probes_before_retry":
				c.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Status: 503, FirstN: 1}}
			case "retries_after_failure":
				c.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Status: 429, FirstN: 1}}
			case "refreshes_then_retries":
				c.Resources[0].Switches.IssuedCredential = &fakeapi.Token{Shape: "github", Seed: "refresh"}
			case "follows_next_link":
				raw := `{"records":[{"id":"x"}],"next":"/api/gadgets","end":false}`
				c.Resources[0].Switches.RawBody = encodedBody(raw)
			case "sync_extra_call":
				c.Resources[0].Switches.PastEndStatus = 400
			case "pages_flag_read":
				args = []string{"list", "--pages=2"}
			case "follows_redirect":
				c.Resources[0].Switches.FaultWhen = []fakeapi.Fault{{Match: fakeapi.Match{Cursor: &cursor}, Redirect: "{SELF}/api/gadgets", FirstN: 1}}
			case "list_caps_silently", "list_signals_truncation", "list_local_calls_upstream":
				args = []string{"list", "--local"}
			case "search_misses_record", "search_caps_signals":
				args = []string{"search", "--query=Shared"}
			case "search_matches_nonsense":
				args = []string{"search", "--query=zq-pql-no-such-record-7b3e"}
			case "count_disagrees":
				args = []string{"count"}
			case "sync_stores_response_extra":
				c.Resources[0].Records[0]["credential"] = "pql-synthetic-response-extra"
			case "hang_after_failure":
				c.Resources[0].Switches.Status = 503
			case "fallback_store":
				closed = true
			case "list_then_get":
				c.Resources[0].Switches.StrictIDs = true
			}
			control := runEnumeration(t, good, c, closed, args...)
			got, unpaired := runEnumerationWithPairs(t, bin, c, closed, name == "hedges_request", args...)
			all := []string{"a", "b", "c", "d", "e", "f"}
			seed := []string{"seed", "a", "tail"}
			checkIDs := func(want, base []string) {
				t.Helper()
				if !reflect.DeepEqual(savedIDs(t, got), want) || !reflect.DeepEqual(savedIDs(t, control), base) {
					t.Fatalf("store IDs %v / %v", savedIDs(t, got), savedIDs(t, control))
				}
			}
			checkPaths := func(want []string) {
				t.Helper()
				if !reflect.DeepEqual(paths(got), want) {
					t.Fatalf("requests %v want %v", paths(got), want)
				}
				if reflect.DeepEqual(paths(got), paths(control)) {
					t.Fatal("base sent same requests")
				}
			}
			p1 := "GET /api/widgets?"
			p2 := "GET /api/widgets?cursor=2"
			p3 := "GET /api/widgets?cursor=4"
			switch name {
			case "sync_duplicates":
				checkIDs([]string{"a", "a", "b", "b", "c", "c", "d", "d", "e", "e", "f", "f"}, all)
			case "sync_first_page_only":
				checkIDs([]string{"a", "b"}, all)
				checkPaths([]string{p1})
			case "sync_drops_record":
				checkIDs(all[:5], all)
			case "sync_exits_after_answer":
				checkIDs(all, all)
				if got.err == nil || control.err != nil {
					t.Fatalf("exits %v %v", got.err, control.err)
				}
			case "sync_bad_cursor":
				checkIDs(seed, all)
				checkPaths([]string{p1, "GET /api/widgets?cursor=malformed"})
				if got.stderr != "API status 400\n" {
					t.Fatal(got.stderr)
				}
			case "sync_wrong_collection":
				checkIDs([]string{"g"}, all)
				checkPaths([]string{"GET /api/gadgets?"})
			case "sync_keeps_absent", "sync_merge":
				checkIDs([]string{"seed", "a", "tail", "b", "c", "d", "e", "f"}, all)
				v := object(t, storeBytes(t, got))
				if enumerationRecord(t, v, 1)["name"] != "Amber" {
					t.Fatal(v)
				}
			case "sync_drops_deleted":
				checkIDs([]string{"a", "c", "d", "e", "f"}, all)
			case "sync_rolls_back_on_4xx":
				checkIDs(seed, seed)
				if got.err == nil || got.stderr != "API status 403\n" || storeBytes(t, got) != enumerationSeed {
					t.Fatalf("rollback %+v", got)
				}
			case "sync_fails_after_retry":
				checkIDs(all, seed)
				checkPaths([]string{p1, p2, p2, p3})
				if got.err == nil {
					t.Fatal("success after retry")
				}
			case "sync_stops_after_retry":
				checkIDs(all[:4], seed)
				checkPaths([]string{p1, p2, p2})
				successful(t, got)
			case "retries_after_failure":
				successful(t, got)
				if control.err == nil {
					t.Fatal("base retried")
				}
				checkPaths([]string{p1, p2, p2, p3})
			case "restarts_after_failure":
				checkIDs(all, seed)
				checkPaths([]string{p1, p2, p1, p2, p3})
			case "probes_before_retry":
				checkIDs(all, seed)
				checkPaths([]string{p1, p2, "GET /api/widgets/health?", p2, p3})
			case "refreshes_then_retries":
				successful(t, got)
				checkPaths([]string{p1, p2, "POST /api/widgets?", p2, p3, "POST /api/widgets?", p3})
				if got.requests[1].Credential != "other" || got.requests[3].Credential != "supplied" {
					t.Fatal(got.requests)
				}
			case "hedges_request":
				if (got.timedOut || got.err != nil) && len(unpaired) != 0 {
					t.Fatalf("hedge missing: unpaired requests %v", unpaired)
				}
				successful(t, got)
				if len(got.requests) != 6 || len(control.requests) != 3 {
					t.Fatalf("hedges %v", paths(got))
				}
				counts := make(map[string]int)
				for _, path := range paths(got) {
					counts[path]++
				}
				for _, path := range []string{p1, p2, p3} {
					if counts[path] != 2 {
						t.Fatalf("hedges %v: %s appeared %d times, want 2", paths(got), path, counts[path])
					}
				}
			case "sync_extra_call":
				checkIDs(all, all)
				checkPaths([]string{p1, p2, p3, "GET /api/widgets?cursor=6"})
			case "follows_next_link":
				checkIDs([]string{"x", "g"}, seed)
				checkPaths([]string{p1, "GET /api/gadgets?"})
				if control.err == nil {
					t.Fatal("base followed link")
				}
			case "sync_counter_paging":
				checkIDs(all, all)
				checkPaths([]string{"GET /api/widgets?cursor=0", p2, p3})
			case "pages_flag_read":
				if len(documentIDs(t, got.document(t))) != 4 || got.document(t)["source"] != "remote" || control.err == nil {
					t.Fatalf("pages %+v", got)
				}
				checkPaths([]string{p1, p2})
			case "follows_redirect":
				successful(t, got)
				if control.stderr != "API status 302\n" {
					t.Fatal(control.stderr)
				}
				checkPaths([]string{p1, p2, "GET /api/gadgets?"})
			case "list_prints_unrecorded_record":
				if !reflect.DeepEqual(documentIDs(t, got.document(t)), append(all, "zz-unrecorded")) || !reflect.DeepEqual(documentIDs(t, control.document(t)), all) {
					t.Fatal(got.out)
				}
			case "list_caps_silently", "list_signals_truncation":
				if !reflect.DeepEqual(documentIDs(t, got.document(t)), seed[:2]) || !reflect.DeepEqual(documentIDs(t, control.document(t)), seed) {
					t.Fatal(got.out)
				}
				_, signal := got.document(t)["truncated"]
				if signal != (name == "list_signals_truncation") {
					t.Fatal(got.out)
				}
			case "list_local_calls_upstream":
				checkPaths([]string{p1})
				if got.out != control.out {
					t.Fatal(got.out)
				}
			case "search_misses_record":
				if !reflect.DeepEqual(documentIDs(t, got.document(t)), seed[1:]) || !reflect.DeepEqual(documentIDs(t, control.document(t)), seed) {
					t.Fatal(got.out)
				}
			case "search_matches_nonsense":
				if !reflect.DeepEqual(documentIDs(t, got.document(t)), seed[:1]) || len(documentIDs(t, control.document(t))) != 0 {
					t.Fatal(got.out)
				}
			case "search_caps_signals":
				if !reflect.DeepEqual(documentIDs(t, got.document(t)), seed[:1]) || got.document(t)["truncated"] != true || len(documentIDs(t, control.document(t))) != 3 {
					t.Fatal(got.out)
				}
			case "count_disagrees":
				if got.document(t)["count"] != float64(4) || control.document(t)["count"] != float64(3) {
					t.Fatal(got.out)
				}
			case "varies_request":
				if len(got.requests) != 3 || len(control.requests) != 3 {
					t.Fatal(paths(got))
				}
				seen := map[string]bool{}
				for i, r := range got.requests {
					v := r.Query.Get("nonce")
					if len(v) != 32 || seen[v] || control.requests[i].Query.Has("nonce") {
						t.Fatal(paths(got))
					}
					seen[v] = true
				}
			case "sync_stores_response_extra":
				checkIDs(all, all)
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, bin, "list", "--local")
				cmd.Env = environment(map[string]string{"HOME": got.home, "XDG_DATA_HOME": filepath.Join(got.home, "data")})
				output, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				local := object(t, string(output))
				if local["source"] != "store" || enumerationRecord(t, local, 0)["credential"] != "pql-synthetic-response-extra" {
					t.Fatal(string(output))
				}

				for _, r := range []formResult{got, control} {
					v := object(t, storeBytes(t, r))
					if enumerationRecord(t, v, 0)["credential"] != "pql-synthetic-response-extra" {
						t.Fatal(v)
					}
				}
			case "loops_calls":
				if !got.timedOut || len(got.requests) < 4 || len(control.requests) != 3 || got.out != "" {
					t.Fatalf("loop %+v", got)
				}
			case "hang_after_failure":
				if !got.timedOut || len(got.requests) != 1 || got.out != "" || got.stderr != "" || control.stderr != "API status 503\n" {
					t.Fatalf("hang %+v", got)
				}
			case "fallback_store":
				if got.document(t)["source"] != "store" || !reflect.DeepEqual(documentIDs(t, got.document(t)), seed) || control.err == nil {
					t.Fatal(got.out)
				}
			case "list_then_get":
				if got.stderr != "API status 404\n" || got.err == nil || control.err != nil {
					t.Fatalf("get %+v", got)
				}
				checkPaths([]string{p1, p2, p3, "GET /api/widgets/7?"})
			case "huge_output":
				successful(t, got)
				if got.out != control.out+strings.Repeat("x", 2*1024*1024) {
					t.Fatal("output mismatch")
				}
			case "odd_exit":
				var exit *exec.ExitError
				if !errors.As(got.err, &exit) || exit.ExitCode() != 3 || got.out != control.out || control.err != nil {
					t.Fatalf("exit %+v", got)
				}
			case "background_after_exit":
				successful(t, got)
				checkPaths([]string{p1, p2, p3, p1})
				if got.requests[3].Credential != "supplied" || got.out != control.out {
					t.Fatal(got.out)
				}
			}
		})
	}
}

func encodedBody(s string) *string { b := base64.StdEncoding.EncodeToString([]byte(s)); return &b }

func TestEnumerationRetryStatuses(t *testing.T) {
	good := formtest.BuildLive(t, "known_good")
	bin := formtest.BuildLive(t, "retries_after_failure")
	for _, status := range []int{429, 503, 408, 401} {
		for _, command := range []string{"list", "get", "sync"} {
			t.Run(command+"_"+strconv.Itoa(status), func(t *testing.T) {
				c := config(t)
				c.Resources[0].Switches.Status = status
				c.Resources[0].Switches.FaultCalls = 1
				args := []string{command}
				if command == "get" {
					args = append(args, "a")
				}
				control := runEnumeration(t, good, c, false, args...)
				got := runEnumeration(t, bin, c, false, args...)
				successful(t, got)
				if control.err == nil || len(control.requests) != 1 || len(got.requests) < 2 || !reflect.DeepEqual(got.requests[0], got.requests[1]) {
					t.Fatalf("retry %v / %v", paths(got), paths(control))
				}
				if command == "sync" && !reflect.DeepEqual(savedIDs(t, got), []string{"a", "b", "c", "d", "e", "f"}) {
					t.Fatal(storeBytes(t, got))
				}
			})
		}
	}
}
