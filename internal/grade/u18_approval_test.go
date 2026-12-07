package grade

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestU18ApprovalRefusalPlan(t *testing.T) {
	for _, name := range []string{"missing", "empty", "parts", "digest", "nonce", "invalid_text", "calls", "cost"} {
		t.Run(name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			doc, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
				return nil, failure(70, "QL22", "real_home_unreadable")
			}
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			o.Approve = ""
			parts := strings.Split(approval, ":")
			cause := "approval_mismatch"
			switch name {
			case "missing":
				cause = "approval_missing"
			case "empty":
				o.ApproveSet = true
			case "parts":
				o.Approve = "malformed"
			case "digest":
				parts[0] = strings.Repeat("A", 64)
			case "invalid_text":
				parts[3] = string([]byte{0xff})
			case "nonce":
				parts[3] = strings.Repeat("A", 32)
				doc["nonce"] = parts[3]
				digest, err := plan.PlanDigest(doc)
				if err != nil {
					t.Fatal(err)
				}
				parts[0] = digest
			case "calls":
				parts[1] = "0" + parts[1]
			case "cost":
				parts[2] = "0.0"
			}
			if name != "missing" && name != "empty" && name != "parts" {
				o.Approve = strings.Join(parts, ":")
			}
			code, err = Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QL27", cause)
			if r.Live == nil || subjectObject(subjectObject(r.Live["summary"])["plan"])["digest"] == nil {
				t.Fatalf("approval refusal lost stated plan: %v", r.Report())
			}
			planSummary := subjectObject(subjectObject(r.Live["summary"])["plan"])
			digest, ok := planSummary["digest"].(string)
			if !ok || len(digest) != 64 {
				t.Fatal("invalid plan digest", planSummary)
			}
			delete(planSummary, "digest")
			want := strictjson.Object{"grade_id": nil, "summary": strictjson.Object{
				"plan":             strictjson.Object{"calls": strictjson.Number("0"), "cost": "0", "unit": "synthetic"},
				"recording_digest": nil, "complete": false,
				"families": strictjson.Array{}, "behaviours": strictjson.Array{}, "exchanges": strictjson.Array{}, "refusals": strictjson.Array{},
				"authored":          strictjson.Object{"judged": strictjson.Number("0"), "not_measured": strictjson.Number("0")},
				"refusals_not_kept": strictjson.Number("0"), "cost_report": nil,
			}}
			if !reflect.DeepEqual(r.Live, want) {
				t.Fatalf("refusal live fields: %v; want %v", r.Live, want)
			}
		})
	}
}

func TestU18PendingPlanBinding(t *testing.T) {
	o, d, r := frontFixture(t)
	docA, approvalA := frontPlan(t, o, d)
	if r.Refusal != nil {
		t.Fatal("plan only reported a refusal", r.Report())
	}
	o.PlanOnly, o.Approve = false, approvalA
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
		return nil, failure(70, "QL22", "real_home_unreadable")
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(docA["nonce"]))+".pending")
	before, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal("home refusal consumed approval", err)
	}
	o.PlanOnly, o.Approve = true, ""
	o.Scope = []string{"conformance", "destructive"}
	docB, _ := frontPlan(t, o, d)
	docB["nonce"] = docA["nonce"]
	digest, err := plan.PlanDigest(docB)
	if err != nil {
		t.Fatal(err)
	}
	totals := subjectObject(docB["totals"])
	o.PlanOnly = false
	// Calls are JSON numbers, not strings.
	if calls, ok := totals["calls"].(strictjson.Number); ok {
		o.Approve = digest + ":" + string(calls) + ":" + stringValue(totals["cost"]) + ":" + stringValue(docA["nonce"])
	} else {
		t.Fatal("plan calls missing")
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
	after, err := os.ReadFile(pending)
	if err != nil || string(before) != string(after) {
		t.Fatal("mismatch changed pending approval", err)
	}
}

func TestU18NamedExpiredNonce(t *testing.T) {
	o, d, r := frontFixture(t)
	issued := time.Now().UTC()
	d.Now = func() time.Time { return issued }
	doc, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
		return nil, failure(70, "QL22", "real_home_unreadable")
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
	d.Now = func() time.Time { return issued.Add(24 * time.Hour) }
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "nonce_expired")
	if r.Refusal["cause"] != "nonce_expired" || r.Live == nil {
		t.Fatal(r.Report())
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Fatalf("expired pending file survived sweep: %v", err)
	}
}

func TestU19StartupApprovalSweep(t *testing.T) {
	for _, row := range []string{"named", "earlier_refusal", "unnamed", "injected_clock"} {
		t.Run(row, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			issued := time.Now().UTC().Add(-48 * time.Hour)
			d.Now = func() time.Time { return issued }
			doc, approval := frontPlan(t, o, d)
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
			o.PlanOnly, o.Approve = false, approval
			d.Now = func() time.Time { return issued.Add(48 * time.Hour) }
			if row == "earlier_refusal" {
				d.Write = nil
				d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
					return "", nil, failure(70, "QL28", "relay_unusable")
				}
			}
			if row == "unnamed" {
				o.Approve = ""
			}
			if row == "injected_clock" {
				d.Now = func() time.Time { return issued.Add(time.Hour) }
				o.Approve, o.PlanOnly = "", true
			}
			code, err := Run(o, d, io.Discard)
			switch row {
			case "named":
				assertFailure(t, code, err, 2, "QL27", "nonce_expired")
			case "earlier_refusal":
				assertFailure(t, code, err, 70, "QL28", "relay_unusable")
			case "unnamed":
				assertFailure(t, code, err, 2, "QL27", "approval_missing")
			case "injected_clock":
				if code != 6 || err != nil {
					t.Fatal(code, err)
				}
			}
			_, statErr := os.Stat(pending)
			if row == "earlier_refusal" || row == "injected_clock" {
				if statErr != nil {
					t.Fatal("startup removed pending approval", statErr)
				}
			} else if !os.IsNotExist(statErr) {
				t.Fatalf("pending survived sweep: %v", statErr)
			}
		})
	}
}

func TestU19PersistApprovalSweep(t *testing.T) {
	for _, row := range []string{"named", "clock"} {
		t.Run(row, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			issued := time.Now().UTC().Add(-48 * time.Hour)
			d.Now = func() time.Time { return issued }
			doc, _ := frontPlan(t, o, d)
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			nonce := stringValue(doc["nonce"])
			d.Write = nil
			if row == "named" {
				d.approvalNonce = nonce
				d.Now = func() time.Time { return issued.Add(48 * time.Hour) }
			}
			if err := persist(d, store.Record{SubjectFilePath: o.SubjectFile}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "approvals", store.NonceDigest(nonce)+".pending")); err != nil {
				t.Fatal("persistence swept pending approval", err)
			}
		})
	}
}

func TestU18ChangedInputApprovalMismatch(t *testing.T) {
	o, d, r := frontFixture(t)
	doc, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
		return nil, failure(70, "QL22", "real_home_unreadable")
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
	if err := os.WriteFile(filepath.Join(filepath.Dir(o.SubjectFile), "bin", "subject"), []byte("changed before rebuild"), 0700); err != nil {
		t.Fatal(err)
	}
	o.PlanOnly, o.Approve = false, approval
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
	if r.Live == nil {
		t.Fatal("changed input refusal lost plan")
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")); err != nil {
		t.Fatal("changed input consumed approval", err)
	}
}

func TestU18DeclinedNonceReuse(t *testing.T) {
	o, d, _ := frontFixture(t)
	o.PlanOnly = false
	var diagnostic bytes.Buffer
	d.Stderr = &diagnostic
	d.LiveConfirm = func() (bool, error) { return false, nil }
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_declined")
	lines := strings.Split(strings.TrimSpace(diagnostic.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "Plan digest: ") || !strings.HasPrefix(lines[2], "Nonce: ") {
		t.Fatal("interactive plan missing", diagnostic.String())
	}
	o.Approve = strings.TrimPrefix(lines[1], "Plan digest: ") + ":0:0:" + strings.TrimPrefix(lines[2], "Nonce: ")
	d.LiveConfirm = func() (bool, error) { t.Fatal("digest approval prompted"); return false, nil }
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "nonce_consumed")
}

func TestU18StartupRefusalCleanup(t *testing.T) {
	o, d, r := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	ended, closed := false, false
	d.EndGroups = func(w *throwaway.Workspace, out io.Writer) error {
		ended = true
		return w.EndGroups(out)
	}
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return nil, func() error {
			closed = true
			if ended {
				return errors.New("relay killed before graceful stop")
			}
			return nil
		}, &identityRecordingRefusal{failure(2, "QL10", "identity_check")}
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL10", "identity_check")
	if !ended || !closed || !reflect.DeepEqual(r.Refusal, strictjson.Object{"rule": "QL10", "cause": "identity_check"}) {
		t.Fatalf("cleanup ended=%v closed=%v report=%v", ended, closed, r.Report())
	}
}

func TestU18ReportLiveFields(t *testing.T) {
	r := Result{Mode: "live", Live: strictjson.Object{
		"grade_id": nil, "summary": strictjson.Object{"plan": nil},
		"approval": strictjson.Object{"kind": "digest"}, "causes": strictjson.Array{}, "statements": strictjson.Array{"statement"},
	}}
	want := strictjson.Object{"grade_id": nil, "summary": strictjson.Object{"plan": nil}}
	if got := r.Report()["live"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("report live=%v; want %v", got, want)
	}
	if len(r.Live) != 5 {
		t.Fatal("report changed stored live metadata", r.Live)
	}
}

func TestU18PlanWithShortSuppliedValue(t *testing.T) {
	o, d, _ := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	s, refusal := subject.Parse(raw)
	if refusal != nil {
		t.Fatal(refusal)
	}
	live := subjectObject(s["live"])
	live["origin"] = "https://api.example"
	live["credentials"] = strictjson.Array{strictjson.Object{
		"env": "U18_SUPPLIED", "location": strictjson.Object{"header": "X-Supplied", "scheme": nil},
		"secret": true, "part_of": nil,
		"form": strictjson.Object{"prefix": "", "length": strictjson.Number("1"), "alphabet": "digits"},
	}}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("U18_SUPPLIED", "0")
	doc, _ := frontPlan(t, o, d)
	if subjectObject(doc["totals"])["calls"] != strictjson.Number("0") {
		t.Fatal("plan totals were masked", doc)
	}
	o.JSON = false
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 6 || err != nil {
		t.Fatal(code, err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatal(out.String())
	}
	v, ok := strictjson.Read([]byte(lines[0]), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	textPlan, isObject := v.(strictjson.Object)
	if !ok || !isObject {
		t.Fatal("invalid text plan", out.String())
	}
	digest, err := plan.PlanDigest(textPlan)
	if err != nil {
		t.Fatal(err)
	}
	nonce := stringValue(textPlan["nonce"])
	if lines[1] != "Plan digest: "+digest || lines[2] != "Nonce: "+nonce || lines[3] != "--approve "+digest+":0:0:"+nonce {
		t.Fatal("approval text differs from stated plan", out.String())
	}
}
