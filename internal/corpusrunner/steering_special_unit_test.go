//go:build scripted

package corpusrunner

import (
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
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

// A marked request that reaches the wrapper after a call has been logged fails the case.
func TestHeldReplyRequestAfterCall(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "steering-calls.jsonl")
	if err := os.WriteFile(calls, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	held := startHeldReplyAPI(t, heldReplyUpstream(t), calls, 20*time.Second)
	heldReplyRequest(t, held.URL, true)
	err := held.err()
	if err == nil || !strings.Contains(err.Error(), "request began after the call") {
		t.Fatalf("a request after the call was not named: %v", err)
	}
}

// A fake Claude Code that went past its gate without waiting for the marked request fails the case.
func TestHeldReplyGateNotWaited(t *testing.T) {
	dir := t.TempDir()
	held := startHeldReplyAPI(t, heldReplyUpstream(t), filepath.Join(dir, "steering-calls.jsonl"), 20*time.Second)
	held.passed = filepath.Join(dir, "log.passed")
	err := held.err()
	if err == nil || !strings.Contains(err.Error(), "did not record passing its gate") {
		t.Fatalf("a gate passed without waiting was not named: %v", err)
	}
	if err := os.WriteFile(held.passed, []byte("begun"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := held.err(); err == nil || strings.Contains(err.Error(), "gate") {
		t.Fatalf("a gate that waited was named as not waiting: %v", err)
	}
}

// steeringComparisonFailure reports whether err is the case comparison's finding
// of a differing or absent output, and not one of the runner's own: the held
// reply's or the sequencer's.
func steeringComparisonFailure(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	for _, runner := range []string{"held reply", "marked request", "subject's request did not begin"} {
		if strings.Contains(text, runner) {
			return false
		}
	}
	return strings.HasPrefix(text, "step ") && (strings.Contains(text, " differs") || strings.Contains(text, " absent"))
}

// The comparison failure is told apart from the runner's own failures.
func TestSteeringComparisonFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"differs", errors.New("step 2 differs from the expected result"), true},
		{"absent", errors.New("step 3 output absent"), true},
		{"held_reply", errors.New("step 1 differs: held reply reached its time limit"), false},
		{"sequencer", errors.New("step 1 absent: the subject's request did not begin within 5s"), false},
		{"marked_request", errors.New("the marked request began after the call"), false},
		{"gate_not_recorded", errors.New("the fake Claude Code did not record passing its gate"), false},
		{"limit_hit", errors.New("held reply reached its time limit of 5s before the call started"), false},
		{"begin_timeout", fmt.Errorf("the subject's request did not begin within %s of the prompt", steeringBeginLimit), false},
		{"never_released", errors.New("held reply was never released by a started call"), false},
		// Each runner message, as a comparison step might carry it, must still not count.
		{"step_marked_request", errors.New("step 1 differs: the marked request began after the call"), false},
		{"step_begin_timeout", fmt.Errorf("step 1 absent: the subject's request did not begin within %s of the prompt", steeringBeginLimit), false},
		{"nil", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := steeringComparisonFailure(tc.err); got != tc.want {
				t.Fatalf("steeringComparisonFailure(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// Each case's expected result needs behaviour the sealed subject lacks. Without
// the extra behaviour the case must fail by the comparison, not by the runner's
// own timeout, so a pass on the overlay build is the overlay's doing. The two
// session cases run on the overlay build with the issued credential off, which
// keeps the lifetime request; case 244 also runs with only its result edit off.
func TestSteeringSpecialCasesNeedTheirBehaviour(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("full corpus runs in check.sh")
	}
	engine := steeringBinary(t)
	sealed := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	overlay := formtest.BuildLiveFromManifestWithFile(t, kitpath.Steering+"/subjects/steer-forms.json", "steering", steeringOverlayFile)
	runs := []struct {
		name   string
		id     string
		binary string
		off    steeringOff
	}{
		{"case238_without_issued_credential", "case-238", overlay, steeringOff{issued: true}},
		{"case239_sealed", "case-239", sealed, steeringOff{}},
		{"case241_sealed", "case-241", sealed, steeringOff{}},
		{"case243_sealed", "case-243", sealed, steeringOff{}},
		{"case244_without_issued_credential", "case-244", overlay, steeringOff{issued: true}},
		{"case244_without_empty_result", "case-244", overlay, steeringOff{emptyResult: true}},
	}
	for _, run := range runs {
		t.Run(run.name, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", run.id)
			if !steeringSpecialCase(u19Read(t, filepath.Join(source, "case.json"))) {
				t.Fatal("not a special case")
			}
			err := steeringWalkCaseOff(t, engine, run.binary, source, run.off)
			if !steeringComparisonFailure(err) {
				t.Fatalf("the case did not fail by the comparison without its extra behaviour: %v", err)
			}
			t.Log(err)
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
