package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestRecordingPreflightBeforeConsumption(t *testing.T) {
	o, d, _ := frontFixture(t)
	o.RecordTo = "recording-set"
	doc, approval := frontPlan(t, o, d)
	cwd, err := os.Getwd()
	if err == nil {
		cwd, err = filepath.EvalSymlinks(cwd)
	}
	if err != nil {
		t.Fatal(err)
	}
	if doc["record_to"] != filepath.Join(cwd, "recording-set") {
		t.Fatal(doc)
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
	before, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	d.LiveRecordingLocation = func(string, subject.File, map[string]string) error {
		calls++
		return failure(2, "QL24", "recording_location")
	}
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
	after, err := os.ReadFile(pending)
	if err != nil || !bytes.Equal(before, after) || calls != 1 {
		t.Fatalf("nonce changed or preflight omitted: %v calls=%d", err, calls)
	}
	d.LiveRecordingLocation = func(string, subject.File, map[string]string) error { return nil }
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "live source hook required")
	if _, err = os.Stat(pending); !os.IsNotExist(err) {
		t.Fatal("nonce not consumed", err)
	}
}

func TestLiveRecordingStartupRefusal(t *testing.T) {
	o, d, result := frontFixture(t)
	doc, approval := frontPlan(t, o, d)
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return nil, nil, &identityRecordingRefusal{failure(2, "QL24", "recording_location")}
	}
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
	noncePath := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"])))
	if _, err = os.Stat(noncePath + ".pending"); !os.IsNotExist(err) {
		t.Fatal("nonce remained pending", err)
	}
	if _, err = os.Stat(noncePath + ".consumed"); err != nil {
		t.Fatal("consumed nonce missing", err)
	}
	report := result.Report()
	summary := subjectObject(subjectObject(report["live"])["summary"])
	want := `{"bypass_counted":false,"calls":[{"calls":1,"cost":"0","target":{"engine":"identity_check"}}],"overruns":[],"total_calls":1,"total_cost":"0"}
`
	if got := string(strictjson.Write(summary["cost_report"])); got != want {
		t.Fatalf("cost report: %s", got)
	}
	if result.Live["grade_id"] != nil {
		t.Fatal("refusal published a grade id")
	}
}

func TestRecordingApprovalPhysicalPath(t *testing.T) {
	o, d, _ := frontFixture(t)
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, dir := range []string{first, second} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(first, link); err != nil {
		t.Fatal(err)
	}
	o.RecordTo = filepath.Join(link, "set")
	doc, approval := frontPlan(t, o, d)
	physical, err := filepath.EvalSymlinks(first)
	if err != nil {
		t.Fatal(err)
	}
	if doc["record_to"] != filepath.Join(physical, "set") {
		t.Fatalf("unresolved plan: %v", doc["record_to"])
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(second, link); err != nil {
		t.Fatal(err)
	}
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
}

type identityRecordingRefusal struct{ err *Error }

func (*identityRecordingRefusal) IdentityCallSent() bool { return true }

func (e *identityRecordingRefusal) Error() string { return e.err.Error() }
func (e *identityRecordingRefusal) Unwrap() error { return e.err }

func TestRecordingApprovalWorkingDirectory(t *testing.T) {
	o, d, _ := frontFixture(t)
	first, second := t.TempDir(), t.TempDir()
	t.Chdir(first)
	o.RecordTo = "set"
	doc, approval := frontPlan(t, o, d)
	physical, err := filepath.EvalSymlinks(first)
	if err != nil {
		t.Fatal(err)
	}
	if doc["record_to"] != filepath.Join(physical, "set") {
		t.Fatal(doc["record_to"])
	}
	t.Chdir(second)
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
}

func TestRecordingMissingParentPlanOrder(t *testing.T) {
	o, d, _ := frontFixture(t)
	root := t.TempDir()
	o.RecordTo = filepath.Join(root, "missing", "set")
	doc, approval := frontPlan(t, o, d)
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if doc["record_to"] != filepath.Join(physical, "missing", "set") {
		t.Fatal(doc["record_to"])
	}
	d.LiveRecordingLocation = func(string, subject.File, map[string]string) error { return failure(2, "QL24", "recording_location") }
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
}

func TestRecordingPlanTrailingSeparator(t *testing.T) {
	o, d, _ := frontFixture(t)
	root := t.TempDir()
	o.RecordTo = root + "/set/"
	doc, _ := frontPlan(t, o, d)
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if doc["record_to"] != filepath.Join(physical, "set") {
		t.Fatalf("trailing target: %v", doc["record_to"])
	}
}

type unsentRecordingRefusal struct{ error }

func (e unsentRecordingRefusal) Unwrap() error        { return e.error }
func (unsentRecordingRefusal) IdentityCallSent() bool { return false }

func TestRecordingRefusalWithoutIdentity(t *testing.T) {
	o, d, result := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
		return nil, nil, unsentRecordingRefusal{failure(2, "QL24", "recording_location")}
	}
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
	summary := subjectObject(subjectObject(result.Report()["live"])["summary"])
	cost, exists := summary["cost_report"]
	if !exists || cost != nil {
		t.Fatalf("unsent identity cost: %v exists %v", cost, exists)
	}
}
