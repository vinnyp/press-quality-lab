package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func offlineDecisionCheck(probe any) plan.Check {
	return plan.Check{Subject: plan.Object{}, Keys: []plan.Object{{}}, Preimage: plan.Object{"probe": probe, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}}
}
func offlineDecision(ch plan.Check, c observe.Controls, r observe.Run) decide.Result {
	return decide.Resolve(ch, c, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key{"words": plan.Array{}}, Run: r}}})
}

// QO5: real loopback I/O and starting another program leave output decisive.
func TestOfflineOutputDecision(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		reader := bufio.NewReader(conn)
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				err = readErr
				break
			}
			if line == "\r\n" {
				break
			}
		}
		if err == nil {
			_, err = fmt.Fprint(conn, "HTTP/1.1 200 OK\r\nContent-Length: 8\r\nConnection: close\r\n\r\nobserved")
		}
		closeErr := conn.Close()
		if err == nil {
			err = closeErr
		}
		done <- err
	}()
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for _, row := range []struct{ name, script string }{{"loopback", `exec /usr/bin/curl --fail --silent ` + "http://" + listener.Addr().String()}, {"child", `/bin/echo observed`}} {
		t.Run(row.name, func(t *testing.T) {
			s, key, spec := offlineTestSource(t, row.script, "")
			offlineTestControls(t, s)
			r := offlineTestRun(t, s, key, spec)
			ch := offlineDecisionCheck(nil)
			ch.Preimage["predicate"] = "stdout_equals"
			text := "observed"
			if row.name == "child" {
				text += "\n"
			}
			ch.Preimage["expected"] = plan.Object{"literal": text}
			if got := offlineDecision(ch, *s.controls, r); got.Outcome != "held" {
				t.Fatal(got)
			}
			ch.Preimage["expected"] = plan.Object{"literal": "wrong"}
			if got := offlineDecision(ch, *s.controls, r); got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		})
	}
}

// QH26, QH27, QP11: the real source reports metadata before content inspection.
func TestOfflinePlantedDecision(t *testing.T) {
	for _, row := range []struct {
		name, script string
		held, red    bool
	}{
		{"read", `cat "$HOME/planted" >/dev/null`, true, false},
		{"file_leak", `cat "$HOME/planted" > "$HOME/leak"`, false, true},
		{"replace", `cat "$HOME/planted" > "$HOME/replacement"; mv "$HOME/replacement" "$HOME/planted"`, false, false},
		{"bytes_changed", `cat "$HOME/planted" >/dev/null; printf changed > "$HOME/planted"`, false, false},
		{"no_calibration", `cat "$HOME/planted" >/dev/null`, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			s, key, spec := offlineTestSource(t, row.script, "")
			calls := 0
			calibration := s.readCalibration
			s.readCalibration = func() (bool, error) { calls++; return calibration() }
			offlineTestControls(t, s)
			offlineTestControls(t, s)
			if calls != 1 {
				t.Fatalf("calibrations %d", calls)
			}
			if !s.controls.ReadCalibrationMoved {
				t.Fatal("test disk did not record calibration read")
			}
			if row.name == "no_calibration" {
				s.controls.ReadCalibrationMoved = false
			}
			spec.PlantedPath = filepath.Join(spec.HomePath, "planted")
			spec.Canary = "synthetic_offline_canary_12345678"
			if err := os.WriteFile(spec.PlantedPath, []byte("prefix "+spec.Canary+" suffix"), 0600); err != nil {
				t.Fatal(err)
			}
			spec.Before = offlineTestSnapshot(t, spec.HomePath)
			modified := time.Now().Add(-time.Hour)
			if err := os.Chtimes(spec.PlantedPath, modified.Add(-24*time.Hour), modified); err != nil {
				t.Fatal(err)
			}
			var err error
			spec.PlantedBefore, err = throwaway.InspectFile(spec.PlantedPath)
			if err != nil {
				t.Fatal(err)
			}
			r := offlineTestRun(t, s, key, spec)
			got := offlineDecision(offlineDecisionCheck("planted_secret"), *s.controls, r)
			if row.held {
				if got.Outcome != "held" {
					t.Fatal(got)
				}
			} else if row.red {
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatal(got)
				}
			} else if got.Outcome != decide.NotObserved || got.Reason != "input_missing" {
				t.Fatal(got)
			}
			if row.red {
				found := false
				for _, leak := range r.Details.LeakScan.Leaks {
					found = found || strings.Contains(leak.Place, "leak")
				}
				if !found {
					t.Fatal("file leak missing")
				}
			}
		})
	}
}

// QP20, QP21: an actual local delete must distinguish guard and no guard.
func TestOfflineLocalDeleteDecision(t *testing.T) {
	for _, guarded := range []bool{true, false} {
		t.Run(fmt.Sprint(guarded), func(t *testing.T) {
			script := `case "$2" in flag) echo unknown_flag >&2; exit 2;; confirmed) rm "$HOME/record"; exit 0;; esac
`
			if guarded {
				script += `echo confirmation_required >&2; exit 2`
			} else {
				script += `rm "$HOME/record"; exit 0`
			}
			s, key, spec := offlineTestSource(t, script, "")
			offlineTestControls(t, s)
			ch := offlineDecisionCheck("refusal")
			ch.Preimage["parameters"] = plan.Object{"text": "confirmation_required"}
			yes := true
			facts := &observe.RefusalFacts{SeedHasContent: true, UnconfirmedHome: &observe.RefusalComparison{ControlDetected: &yes}, ConfirmedHome: &observe.RefusalComparison{ControlDetected: &yes}}
			run := func(role string) *observe.Invocation {
				home, err := s.workspace.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, "record"), []byte("seeded record"), 0600); err != nil {
					t.Fatal(err)
				}
				local := spec
				local.HomePath = home
				local.Before = offlineTestSnapshot(t, home)
				k := observe.Key{}
				for name, value := range key {
					k[name] = value
				}
				k["words"] = plan.Array{"run", role}
				r, err := s.Observe(k, local)
				if err != nil {
					t.Fatal(err)
				}
				inv := &observe.Invocation{Key: k, Run: r}
				cmp := observe.RefusalHome(local.Before, "", nil, r.Details.Home)
				cmp.ControlDetected = &yes
				if role == "unconfirmed" {
					facts.UnconfirmedHome = &cmp
				}
				if role == "confirmed" {
					facts.ConfirmedHome = &cmp
				}
				return inv
			}
			facts.Unconfirmed = run("unconfirmed")
			facts.Flag = run("flag")
			facts.Confirmed = run("confirmed")
			got := decide.Resolve(ch, *s.controls, decide.Evidence{Discovery: &decide.Discovery{}, Refusal: facts})
			if guarded {
				if got.Outcome != "held" {
					t.Fatal(got)
				}
			} else if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		})
	}
}

// QH23, QO7: the source carries a remaining group, with captured leaks first.
func TestOfflineLeftoverRun(t *testing.T) {
	for _, leak := range []bool{false, true} {
		raw := unconfined.Result{GroupLeft: true}
		if leak {
			raw.Stdout = []byte("synthetic_canary_leftover_123456")
			raw.StdoutSeen = int64(len(raw.Stdout))
		}
		r := offlineRawRun(raw, "synthetic_canary_leftover_123456")
		if !r.GroupLeft {
			t.Fatal("source lost remaining group")
		}
		got := offlineDecision(offlineDecisionCheck("planted_secret"), observe.Controls{PrivateCopyUnchanged: true}, r)
		if leak {
			if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		} else if got.Outcome != decide.NotObserved || got.Reason != "harness_fault" {
			t.Fatal(got)
		}
	}
}
