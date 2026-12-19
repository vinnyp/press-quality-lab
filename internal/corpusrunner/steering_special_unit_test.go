//go:build scripted

package corpusrunner

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func heldReplyRequest(t *testing.T, base string, marked bool) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, base+"/widgets", nil)
	if err != nil {
		t.Fatal(err)
	}
	if marked {
		request.Header.Set(steeringOverlayHeader, "lifetime")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	return response
}

func heldReplyUpstream(t *testing.T) string {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("{}")); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(upstream.Close)
	return upstream.URL
}

// The held reply has a time limit, and reaching it fails the case with a message that says so.
func TestHeldReplyTimeLimit(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "steering-calls.jsonl")
	held := startHeldReplyAPI(t, heldReplyUpstream(t), calls, 60*time.Millisecond)
	started := time.Now()
	response := heldReplyRequest(t, held.URL, true)
	if time.Since(started) < 60*time.Millisecond {
		t.Fatal("the marked reply was not held for the limit")
	}
	if response.Header.Get(steeringIssuedHeader) != steeringIssuedSession {
		t.Fatalf("issued header = %q", response.Header.Get(steeringIssuedHeader))
	}
	err := held.err()
	if err == nil || !strings.Contains(err.Error(), "reached its time limit") {
		t.Fatalf("limit reached without the message: %v", err)
	}
}

// A started call releases the held reply before the limit, and only a marked request is held.
func TestHeldReplyReleasedByCall(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "steering-calls.jsonl")
	held := startHeldReplyAPI(t, heldReplyUpstream(t), calls, 20*time.Second)
	begun := filepath.Join(t.TempDir(), "begun")
	held.begun.Store(&begun)
	plain := heldReplyRequest(t, held.URL, false)
	if plain.Header.Get(steeringIssuedHeader) != "" {
		t.Fatal("an unmarked request was given the issued credential")
	}
	if err := held.err(); err == nil || !strings.Contains(err.Error(), "never released") {
		t.Fatalf("no held request yet, but err = %v", err)
	}
	called := make(chan error, 1)
	go func() {
		for {
			if _, err := os.Stat(begun); err == nil {
				// The request reached the wrapper; the call now starts.
				called <- os.WriteFile(calls, []byte("{}\n"), 0600)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	started := time.Now()
	response := heldReplyRequest(t, held.URL, true)
	if time.Since(started) > 10*time.Second {
		t.Fatal("the call did not release the reply")
	}
	if err := <-called; err != nil {
		t.Fatal(err)
	}
	if response.Header.Get(steeringIssuedHeader) != steeringIssuedSession {
		t.Fatal("the marked reply lacks the issued credential")
	}
	if err := held.err(); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringDriverSkipError(t *testing.T) {
	if steeringDriverSkipError("case-238", false) != nil {
		t.Fatal("a case that ran counted as skipped")
	}
	if err := steeringDriverSkipError("case-238", true); err == nil || !strings.Contains(err.Error(), "skipped") {
		t.Fatalf("a skipped driver case did not fail: %v", err)
	}
}

// Each case's expected result needs behaviour the sealed subject lacks. Run on the
// sealed build alone, every one of them must fail, so a pass on the overlay build
// is the overlay's doing.
func TestSteeringSpecialCasesNeedTheirBehaviour(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("full corpus runs in check.sh")
	}
	engine := steeringBinary(t)
	sealed := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	for _, id := range []string{"case-238", "case-239", "case-241", "case-243", "case-244"} {
		t.Run(id, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", id)
			if !steeringSpecialCase(u19Read(t, filepath.Join(source, "case.json"))) {
				t.Fatal("not a special case")
			}
			if err := steeringWalkCase(t, engine, sealed, source); err == nil {
				t.Fatal("the case passed without its extra behaviour")
			}
		})
	}
}

// The plan's U15 requires the steering pending list to hold no entry: every
// steering case must pass.
func TestSteeringPendingListIsEmpty(t *testing.T) {
	raw, err := os.ReadFile("steering-pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	if pending := steeringPending(t, string(raw)); len(pending) != 0 {
		t.Fatalf("steering pending list is not empty: %v", pending)
	}
}
