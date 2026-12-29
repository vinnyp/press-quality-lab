package grade

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestMeasuredEntryStanding(t *testing.T) {
	// QR5: offline baselines omit standings for measured and unmeasured entries.
	for _, status := range []string{"held_crediting", "held_non_crediting", "failed", "failed_expected", "out_of_scope"} {
		t.Run(status, func(t *testing.T) {
			old := baselineFixture(t)
			entries := subjectArray(subjectObject(old["baseline"])["entries"])
			id := stringValue(subjectObject(entries[0])["check_id"])
			old["baseline"] = strictjson.Object{"entries": strictjson.Array{entries[0]}}
			output := strictjson.Object{"rulebook_version": "1.0", "anchor": strictjson.Object{"baseline": old["baseline"]}, "checks": strictjson.Array{strictjson.Object{"id": id, "result": status}}}
			result := baseline20Result(t)
			doc, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", strings.Repeat("0", 64), time.Now(), result)
			if err != nil {
				t.Fatal(err)
			}
			if _, present := doc["standings"]; present {
				t.Fatal("offline standings", doc)
			}
			if doc["rules"] == nil {
				t.Fatal("missing rules")
			}

		})
	}
}

func TestFlaggedRollupPrecedence(t *testing.T) {
	// QR5: flagged wins over an unrecorded legacy standing, in either entry order.
	for _, reverse := range []bool{false, true} {
		a, b := "legacy", "flagged"
		if reverse {
			a, b = b, a
		}
		doc := strictjson.Object{"baseline": strictjson.Object{"entries": strictjson.Array{strictjson.Object{"check_id": a}, strictjson.Object{"check_id": b}}}, "standings": strictjson.Object{"legacy": "made_under_1_0", "flagged": strictjson.Object{"standing": "flagged"}}}
		if got := baselineStanding(doc); got != "flagged" {
			t.Fatal(got)
		}
	}
}

func TestNoComparisonStanding(t *testing.T) {
	// QE23: even a nonempty baseline has no displayed standing when B1 decides none.
	o, d, _ := fixture(t)
	doc := baseline20Fixture(t)
	root := filepath.Join(t.TempDir(), "store")
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	storeFixture(t, root, canonical, doc)
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	o.Scope = []string{"steering"}
	var result Result
	d.Result = &result
	d.WithdrawalNote = func(strictjson.Object) []string { t.Fatal("withdrawal queried without comparison"); return nil }
	var out bytes.Buffer
	if code, err := Run(o, d, &out); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	if result.Report()["baseline_standing"] != nil || len(result.WithdrawalNote) != 0 || strings.Contains(out.String(), "Baseline:") || strings.Contains(out.String(), "promotions since withdrawn") {
		t.Fatal(result, out.String())
	}
}

func TestGateFactsSurviveCollectionError(t *testing.T) {
	// QR3/QE23: a collector fault or interrupt preserves a completed gate.
	for _, name := range []string{"Error", "Interrupt"} {
		t.Run(name, func(t *testing.T) {
			o, d, _ := fixture(t)
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				return passingSource{}, nil, nil
			}
			signals := make(chan os.Signal, 1)
			release := make(chan struct{})
			if name == "Interrupt" {
				d.Signals = signals
				d.EndGroups = func(*throwaway.Workspace, io.Writer) error { close(release); return nil }
			}
			d.Collect = func(_ plan.Plan, s observe.Source) ([]collect.Check, error) {
				if _, err := s.Controls(); err != nil {
					return nil, err
				}
				if name == "Interrupt" {
					signals <- syscall.SIGINT
					<-release
				}
				return nil, errors.New("injected collection fault")
			}
			d.Standing = func() (func(Host, observe.Controls) Standing, error) {
				return func(_ Host, c observe.Controls) Standing {
					s := Standing{Standing: "flagged"}
					if !c.GatePassed() {
						v := "self_test_failed"
						s.Cause = &v
					}
					return s
				}, nil
			}
			var result Result
			d.Result = &result
			if code, err := Run(o, d, io.Discard); code != 70 || err == nil {
				t.Fatal(code, err)
			}
			if result.Standing.Cause != nil {
				t.Fatal(*result.Standing.Cause)
			}
		})
	}
}

func TestInvocationCauseRelevantRuns(t *testing.T) {
	// QE12: 65 precedes 71; only the invocations examined by QO1 contribute.
	inv := func(code int, marker bool) observe.Invocation {
		return observe.Invocation{Run: observe.Run{End: observe.End{Code: code}, Markers: observe.Markers{Confinement: marker}}}
	}
	killed := inv(0, true)
	killed.Run.End.Signal = int(syscall.SIGKILL)
	killed.Run.End.SignalName = "SIGKILL"
	for _, row := range []struct {
		name           string
		level          int
		runs, captures []observe.Invocation
		want           string
	}{
		{"RejectedWins", 1, []observe.Invocation{inv(71, false), inv(65, false)}, nil, "invocation_rejected"},
		{"MissingMarkerWins", 1, []observe.Invocation{killed, inv(1, false)}, nil, "not_applied"},
		{"ComputationIgnored", 1, []observe.Invocation{{Key: observe.Key{"computation": []string{"tool"}}, Run: inv(65, false).Run}, inv(71, false)}, nil, "nested_sandbox"},
		{"Capture", 1, []observe.Invocation{inv(0, true)}, []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "earlier"}, Run: inv(65, false).Run}}, "invocation_rejected"},
		{"UnrelatedCapture", 1, []observe.Invocation{inv(71, false)}, []observe.Invocation{{Key: observe.Key{"runbook": "other", "step": "earlier"}, Run: inv(65, false).Run}}, "nested_sandbox"},
		{"QO3", 7, []observe.Invocation{killed}, nil, "confined_kill"},
	} {
		t.Run(row.name, func(t *testing.T) {
			pre := plan.Object{"runbook": "book", "expected": plan.Object{"computation": plan.Object{"captures": plan.Array{"earlier"}}}}
			check := collect.Check{Plan: plan.Check{ID: "id", Preimage: pre}, Result: decide.Result{Reason: "network_unverifiable", Level: row.level}, Invocations: row.runs, Captures: row.captures}
			context := actionContext(Result{}, []collect.Check{check}, observe.Controls{})
			if string(context.InvocationCauses["id"]) != row.want {
				t.Fatal(context)
			}
		})
	}
}

func TestStandingUnreadAndBuildMismatch(t *testing.T) {
	// QE22: the build and architecture must match the same promotion, and nil is unread.
	for _, name := range []string{"Build", "Arch", "Nil"} {
		t.Run(name, func(t *testing.T) {
			h := HostFromSystem(mapObject("release", "BUILD", "arm64"))
			switch name {
			case "Build":
				h.OSBuild = nullableString("OTHER")
			case "Arch":
				h.Arch = nullableString("other")
			case "Nil":
				h.OSBuild = nil
			}
			r := Result{Host: h, Standing: Standing{Standing: "named", Promotions: []PromotionRef{{Build: "BUILD", Arch: "arm64"}}}}
			if !strings.HasSuffix(r.standingNotes()[0], "This machine's build and architecture were not among those tested.") {
				t.Fatal(r.standingNotes())
			}
			r.Standing.Standing = "flagged"
			if name == "Nil" && !strings.Contains(r.standingNotes()[0], "release, unread, arm64") {
				t.Fatal(r.standingNotes())
			}
		})
	}
}

func TestOfflineRejectedHasNoStanding(t *testing.T) {
	// QE18/QE23: offline rejection has no standing; reported host data stays masked.
	o, d, _ := fixture(t)
	var result Result
	d.Result = &result
	d.Masker = record.NewMasker(nil, []string{"synthetic_value"})
	d.Host = func() (Host, error) { return HostFromSystem(mapObject("synthetic_value\x1b", "TEST", "arm64")), nil }
	d.Judge = func([]byte) ([]byte, int) {
		return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
	}
	var stderr bytes.Buffer
	d.Stderr = &stderr
	if code, err := Run(o, d, io.Discard); code != 2 || err == nil {
		t.Fatal(code, err)
	}
	if stderr.Len() != 0 {
		t.Fatal("offline standing printed", stderr.String())
	}
	report := string(strictjson.Write(record.MaskReport(result.Report(), d.Masker)))
	if !strings.Contains(report, `***************\u001b`) || strings.Contains(report, "synthetic_value") || strings.Contains(report, "\x1b") {
		t.Fatal("unsafe reported host", report)
	}
}

func TestJudgeReceivesOnlyBaseline(t *testing.T) {
	// QR5: assert the actual bytes reaching both judge calls, rather than a helper's value.
	o, d, _ := fixture(t)
	doc := baseline20Fixture(t)
	root := filepath.Join(t.TempDir(), "store")
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	storeFixture(t, root, canonical, doc)
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	calls := 0
	d.Judge = func(raw []byte) ([]byte, int) {
		calls++
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
		if !ok {
			t.Fatal("invalid input")
		}
		if !strictjson.EqualJSON(subjectObject(v)["baseline"], doc["baseline"]) || bytes.Contains(raw, []byte(`"standings"`)) {
			t.Fatal("baseline metadata reached judge")
		}
		return judge.Judge(raw)
	}
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestConfinementInvocationSelection(t *testing.T) {
	// QO1/QH8: a changed copy has no launch facts and contributes no invocation cause.
	ch := plan.Check{Preimage: plan.Object{}}
	made := observe.Invocation{Key: observe.Key{"step": "made"}, Run: observe.Run{Markers: observe.Markers{Confinement: true}}}
	got := decide.ConfinementInvocations(ch, decide.Evidence{Invocations: []observe.Invocation{{Run: observe.Run{CopyChanged: true}}, made}})
	if !reflect.DeepEqual(got, []observe.Invocation{made}) {
		t.Fatal(got)
	}
}

type guardedHomeSource struct {
	passingSource
	called *bool
}

func (s guardedHomeSource) Controls() (observe.Controls, error) {
	c, err := s.passingSource.Controls()
	c.PrivateCopyUnchanged = true
	return c, err
}

func (s guardedHomeSource) BeforeHome() error {
	*s.called = true
	return errors.New("injected home guard")
}
func TestGateSourcePreservesHomeGuard(t *testing.T) {
	// QH8: preserving gate facts must also preserve the source's pre-home guard.
	o, d, _ := fixture(t)
	called := false
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return guardedHomeSource{called: &called}, nil, nil
	}
	code, err := Run(o, d, io.Discard)
	if code != 70 || err == nil || !called || !strings.Contains(err.Error(), "injected home guard") {
		t.Fatal(code, err, called)
	}
}
