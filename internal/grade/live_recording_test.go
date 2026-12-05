package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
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
	if doc["record_to"] != "recording-set" {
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
	d.LiveRecordingLocation = func(subject.File, map[string]string) error { calls++; return failure(2, "QL24", "recording_location") }
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL24", "recording_location")
	after, err := os.ReadFile(pending)
	if err != nil || !bytes.Equal(before, after) || calls != 1 {
		t.Fatalf("nonce changed or preflight omitted: %v calls=%d", err, calls)
	}
	d.LiveRecordingLocation = func(subject.File, map[string]string) error { return nil }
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
		return nil, nil, failure(2, "QL24", "recording_location")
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
	if result.Live["grade_id"] != nil {
		t.Fatal("refusal published a grade id")
	}
}
