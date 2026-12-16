package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestLiveSubjectLockBeforePlan(t *testing.T) {
	o, d, r := frontFixture(t)
	frontPlan(t, o, d)
	st, err := durableStore(d)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := st.LockSubject(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Error(err)
		}
	}()
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QL65", "subject_locked")
	if r.Live != nil || r.Refusal["cause"] != "subject_locked" {
		t.Fatalf("held lock report: %v", r.Report())
	}
}

func TestLiveRecoveryBeforePrecheck(t *testing.T) {
	o, d, _ := frontFixture(t)
	st, err := durableStore(d)
	if err != nil {
		t.Fatal(err)
	}
	trials, err := st.LiveTrials(nil)
	if err != nil {
		t.Fatal(err)
	}
	path, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	launch := store.LaunchRecord{Launch: 1, SubjectFile: path, Status: "launched", Agent: "scripted", WorstCase: "5.78"}
	if err := trials.WriteLaunch(path, launch); err != nil {
		t.Fatal(err)
	}
	if err := trials.WritePromptSent(path, store.PromptSent{Launch: 1, Index: 7, Sent: "2026-12-14T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	original := d.Judge
	if original == nil {
		original = defaults(d).Judge
	}
	checked := false
	d.Judge = func(input []byte) ([]byte, int) {
		checked = true
		launches, err := trials.Launches(path)
		if err != nil || len(launches) != 1 || launches[0].State != store.Committed {
			t.Fatalf("precheck saw unrecovered launch: %v %v", launches, err)
		}
		return original(input)
	}
	code, err := Run(o, d, io.Discard)
	if code != 6 || err != nil || !checked {
		t.Fatalf("run: %d %v checked=%v", code, err, checked)
	}
}

func TestRecoveryReportOnPrecheckRefusal(t *testing.T) {
	o, d, result := frontFixture(t)
	o.JSON = false
	st, err := durableStore(d)
	if err != nil {
		t.Fatal(err)
	}
	trials, err := st.LiveTrials(nil)
	if err != nil {
		t.Fatal(err)
	}
	path, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []uint64{1, 2} {
		if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: n, SubjectFile: path, Status: "launched", Agent: "scripted", WorstCase: "5.78"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := trials.WritePromptSent(path, store.PromptSent{Launch: 2, Index: 7, Sent: "2026-12-14T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	d.Judge = func([]byte) ([]byte, int) {
		return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
	}
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	assertFailure(t, code, err, 2, "QE6", "X1: user caused pre-check rejection")
	want := `{"complete":false,"errored":1,"launch_failures":1,"spent":"5.78","stop":null,"trials":1}`
	result.SteeringRequested = true
	if got := strings.TrimSpace(string(strictjson.Write(result.Report()["steering"]))); got != want {
		t.Fatalf("recovery report: %s want %s", got, want)
	}
	if out.String() != "1 recovered\n2 recovered\n" {
		t.Fatalf("recovery scorecard: %q", out.String())
	}
}

func TestLiveRecoveryUsesScriptedStore(t *testing.T) {
	for _, relative := range []bool{false, true} {
		name := "absolute"
		if relative {
			name = "relative"
		}
		t.Run(name, func(t *testing.T) {
			o, d, result := frontFixture(t)
			st, err := durableStore(d)
			if err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(t.TempDir(), "trials")
			chosen, err := st.ScriptedTrials(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			live, err := st.LiveTrials(nil)
			if err != nil {
				t.Fatal(err)
			}
			path, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			launch := store.LaunchRecord{Launch: 1, SubjectFile: path, Status: "launched", Agent: "scripted", WorstCase: "5.78"}
			for _, trials := range []*store.TrialStore{chosen, live} {
				if err := trials.WriteLaunch(path, launch); err != nil {
					t.Fatal(err)
				}
			}
			if err := chosen.WritePromptSent(path, store.PromptSent{Launch: 1, Index: 7, Sent: "2026-12-14T12:00:00Z"}); err != nil {
				t.Fatal(err)
			}
			o.TrialStore = root
			if relative {
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatal(err)
				}
				o.TrialStore, err = filepath.Rel(cwd, root)
				if err != nil {
					t.Fatal(err)
				}
			}
			code, err := Run(o, d, io.Discard)
			if code != 6 || err != nil {
				t.Fatalf("scripted store plan: %d %v", code, err)
			}
			selected, err := chosen.Launches(path)
			if err != nil || len(selected) != 1 || selected[0].State != store.Committed || len(result.recovery.Trials) != 1 {
				t.Fatalf("selected store not recovered: %+v %+v %v", selected, result.recovery, err)
			}
			untouched, err := live.Launches(path)
			if err != nil || len(untouched) != 1 || untouched[0].State != store.LaunchOnly || untouched[0].Launch.Status != "launched" {
				t.Fatalf("live store changed: %+v %v", untouched, err)
			}
		})
	}
}
