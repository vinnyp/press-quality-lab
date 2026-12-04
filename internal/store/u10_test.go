package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func u10Store(t *testing.T) *Store {
	t.Helper()
	s, e := New(filepath.Join(t.TempDir(), "store"))
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func u10Issue(t *testing.T, s *Store, now time.Time, bindings []Binding) string {
	t.Helper()
	nonce, e := s.IssueApproval(now, bindings, func(string) (string, error) { return strings.Repeat("a", 64), nil })
	if e != nil {
		t.Fatal(e)
	}
	if !noncePattern.MatchString(nonce) {
		t.Fatal("nonce format")
	}
	return nonce
}
func u10Cause(t *testing.T, e error, want string) {
	t.Helper()
	var refusal *ApprovalError
	if !errors.As(e, &refusal) || refusal.Cause != want {
		t.Fatalf("got %v want %s", e, want)
	}
}

func TestU10Approval(t *testing.T) {
	// QL27: independent MAC vector, bindings, expiry, consumption and retention.
	salt := make([]byte, 32)
	for i := range salt {
		salt[i] = byte(i)
	}
	if saltMAC(salt, "synthetic-binding") != "61c04d05e21c6c9ea03e475d3771a12cd003a6cff706d28ec4ae910a5e99cb37" {
		t.Fatal("HMAC-SHA256 vector")
	}
	now := time.Now().UTC()
	digest := strings.Repeat("a", 64)
	for _, scenario := range []string{"success", "digest", "plan", "binding", "expiry", "unknown", "link"} {
		t.Run(scenario, func(t *testing.T) {
			s := u10Store(t)
			bindings := []Binding{{"PQL_SYNTHETIC", "synthetic-value"}, {"PQL_UNSET", ""}}
			nonce := u10Issue(t, s, now, bindings)
			dir := filepath.Join(s.root, "approvals")
			pending := filepath.Join(dir, nonceName(nonce)+".pending")
			raw, e := os.ReadFile(pending)
			if e != nil {
				t.Fatal(e)
			}
			if bytes.Contains(raw, []byte("synthetic-value")) {
				t.Fatal("persisted value")
			}
			for path, want := range map[string]os.FileMode{dir: 0700, pending: 0600} {
				info, e := os.Lstat(path)
				if e != nil || info.Mode().Perm() != want {
					t.Fatal(path, info, e)
				}
			}
			approved, planned, stamp := digest, digest, now
			want := ""
			switch scenario {
			case "digest":
				approved = strings.Repeat("b", 64)
				planned = approved
				want = "approval_mismatch"
			case "plan":
				planned = strings.Repeat("b", 64)
				want = "approval_mismatch"
			case "binding":
				bindings[0].Value = "changed"
				want = "approval_mismatch"
			case "expiry":
				stamp = now.Add(24 * time.Hour)
				want = "nonce_expired"
			case "unknown":
				nonce = strings.Repeat("0", 32)
				want = "nonce_unknown"
			case "link":
				moved := pending + ".saved"
				if e = os.Rename(pending, moved); e != nil {
					t.Fatal(e)
				}
				if e = os.Symlink(moved, pending); e != nil {
					t.Fatal(e)
				}
			}
			bindings[1].Value = "now-bound-only-by-grade"
			e = s.ConsumeApproval(nonce, approved, planned, stamp, bindings)
			if scenario == "link" {
				if e == nil {
					t.Fatal("followed pending link")
				}
				if _, e = os.Stat(pending + ".saved"); e != nil {
					t.Fatal(e)
				}
				return
			}
			if want != "" {
				u10Cause(t, e, want)
				if _, e = os.Lstat(pending); e != nil {
					t.Fatal("refusal consumed pending", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			consumed := filepath.Join(dir, nonceName(nonce)+".consumed")
			doc, e := readApproval(consumed)
			if e != nil {
				t.Fatal(e)
			}
			if len(doc) != 3 || doc["digest"] != digest || doc["issued"] == nil || doc["consumed"] == nil {
				t.Fatal(doc)
			}
			if _, e = os.Lstat(pending); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("pending remains", e)
			}
			u10Cause(t, s.ConsumeApproval(nonce, digest, digest, now, bindings), "nonce_consumed")
		})
	}
}
func TestU10ConcurrentConsumption(t *testing.T) {
	// QL27: the pending rename has exactly one winner.
	s := u10Store(t)
	now := time.Now()
	nonce := u10Issue(t, s, now, nil)
	digest := strings.Repeat("a", 64)
	start := make(chan struct{})
	ready, proceed := make(chan struct{}, 2), make(chan struct{})
	s.io = &fileIO{rename: func(from, to string) error {
		if strings.HasSuffix(from, ".pending") {
			ready <- struct{}{}
			<-proceed
		}
		return os.Rename(from, to)
	}}
	results := make(chan error, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() { defer group.Done(); <-start; results <- s.ConsumeApproval(nonce, digest, digest, now, nil) }()
	}
	close(start)
	<-ready
	<-ready
	close(proceed)
	group.Wait()
	close(results)
	wins := 0
	for e := range results {
		if e == nil {
			wins++
		} else {
			u10Cause(t, e, "nonce_consumed")
		}
	}
	if wins != 1 {
		t.Fatal("winners", wins)
	}
}
func TestU10Sweep(t *testing.T) {
	// QL27: pending expires at 24h, consumed retention starts at consumption.
	s := u10Store(t)
	now := time.Now()
	old := u10Issue(t, s, now.Add(-24*time.Hour), nil)
	fresh := u10Issue(t, s, now.Add(-23*time.Hour), nil)
	consumed := u10Issue(t, s, now.Add(-25*time.Hour), nil)
	digest := strings.Repeat("a", 64)
	if e := s.ConsumeApproval(consumed, digest, digest, now.Add(-2*time.Hour), nil); e != nil {
		t.Fatal(e)
	}
	if e := s.SweepApprovals(now); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(s.root, "approvals")
	for name, exists := range map[string]bool{nonceName(old) + ".pending": false, nonceName(fresh) + ".pending": true, nonceName(consumed) + ".consumed": true} {
		_, e := os.Stat(filepath.Join(dir, name))
		if exists && e != nil || !exists && !errors.Is(e, os.ErrNotExist) {
			t.Fatal(name, e)
		}
	}
	if e := s.SweepApprovals(now.Add(23 * time.Hour)); e != nil {
		t.Fatal(e)
	}
	u10Cause(t, s.ConsumeApproval(old, digest, digest, now, nil), "nonce_unknown")
	if _, e := os.Stat(filepath.Join(dir, nonceName(consumed)+".consumed")); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
}
func u10Baseline(t *testing.T, lane string) object {
	t.Helper()
	raw, e := os.ReadFile("../../" + kitpath.Active + "/examples/baseline-01.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, rule := ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	doc["subject_file_path"] = "/synthetic/subject.json"
	doc["lane"] = lane
	if lane != "offline" {
		doc["baseline"] = object{"entries": array{}}
		doc["preimages"], doc["standings"] = object{}, object{}
	}
	return doc
}
func u10Publish(t *testing.T, s *Store, doc object) string {
	t.Helper()
	if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
		t.Fatal("fixture", rule)
	}
	p, e := s.PrepareBaseline(stringField(doc["subject_file_path"]), strictjson.Write(doc))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Publish(); e != nil {
		t.Fatal(e)
	}
	return p.path
}
func TestU10Lanes(t *testing.T) {
	// QL4: automatic selection never crosses mode or recording-set lanes.
	s := u10Store(t)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, lane := range []string{"offline", "live", "replay/" + a, "replay/" + b} {
		doc := u10Baseline(t, lane)
		u10Publish(t, s, doc)
	}
	for _, lane := range []string{"offline", "live", "replay/" + a, "replay/" + b} {
		doc, e := ReadBaselineLane(s.root, "/synthetic/subject.json", lane)
		if e != nil || doc == nil || doc["lane"] != lane {
			t.Fatal(lane, doc, e)
		}
	}
	doc, e := ReadBaselineLane(s.root, "/synthetic/subject.json", "replay/"+strings.Repeat("c", 64))
	if e != nil || doc != nil {
		t.Fatal(doc, e)
	}
}
func TestU10Removal(t *testing.T) {
	// QL25: dry run preserves data; default selects replay only; live data needs opt-in.
	for _, withLive := range []bool{false, true} {
		t.Run(map[bool]string{false: "replay", true: "with-live"}[withLive], func(t *testing.T) {
			s := u10Store(t)
			a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
			baselinePaths := map[string]string{}
			for _, digest := range []string{a, b} {
				baselinePaths[digest] = u10Publish(t, s, u10Baseline(t, "replay/"+digest))
			}
			paths := map[string]string{}
			for _, mode := range []string{"offline", "live", "replay"} {
				for _, digest := range []string{a, b} {
					r := Record{Mode: mode, SubjectFilePath: "/synthetic/subject.json", Live: object{"grade_id": strings.Repeat("d", 32), "summary": object{"recording_digest": digest}}}
					path, e := s.Write(r)
					if e != nil {
						t.Fatal(e)
					}
					paths[mode+digest] = path
				}
			}
			selection := Removal{Digest: a, WithLive: withLive, DryRun: true}
			found, e := s.RemoveRecording(selection)
			want := 2
			if withLive {
				want = 3
			}
			if e != nil || len(found) != want {
				t.Fatal(found, e)
			}
			for _, path := range found {
				if _, e = os.Stat(path); e != nil {
					t.Fatal("dry run removed", path, e)
				}
			}
			selection.DryRun = false
			found, e = s.RemoveRecording(selection)
			if e != nil || len(found) != want {
				t.Fatal(found, e)
			}
			for name, path := range paths {
				removed := name == "replay"+a || withLive && name == "live"+a
				_, e = os.Stat(path)
				if removed && !errors.Is(e, os.ErrNotExist) || !removed && e != nil {
					t.Fatal(name, e)
				}
			}
			if _, e = os.Stat(baselinePaths[a]); !errors.Is(e, os.ErrNotExist) {
				t.Fatal(e)
			}
			if _, e = os.Stat(baselinePaths[b]); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestU10BaselineRules(t *testing.T) {
	// QL4, QR5: live entries have one tier, their own ids and no offline preimages.
	for _, fault := range []string{"held", "tier", "kind", "grade", "digest", "lane", "offline-preimages", "live-preimage", "standing"} {
		t.Run(fault, func(t *testing.T) {
			doc := u10Baseline(t, "live")
			id := strings.Repeat("a", 64)
			entry := object{"check_id": id, "kind": "plain", "dimension": "execution", "result": "held", "rulebook_version": "1.0", "tier": "live", "condition": nil, "k": nil, "n": nil}
			doc["baseline"] = object{"entries": array{entry}}
			standing := object{"standing": "none", "grade_id": strings.Repeat("b", 32), "recording_digest": nil}
			doc["standings"] = object{id: standing}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal("positive control", rule)
			}
			switch fault {
			case "held":
				return
			case "tier":
				entry["tier"] = "replay"
			case "kind":
				entry["kind"] = "prompt"
			case "grade":
				standing["grade_id"] = nil
			case "digest":
				standing["recording_digest"] = "invalid"
			case "lane":
				doc["lane"] = "replay/wrong"
			case "offline-preimages":
				doc["preimages"] = obj(u10Baseline(t, "offline")["preimages"])
			case "live-preimage":
				doc["live_preimages"] = object{id: object{}}
			case "standing":
				standing["standing"] = "flagged"
			}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE4" {
				t.Fatal(fault, rule)
			}
		})
	}
}

func TestU10ReplayBaselineRefusal(t *testing.T) {
	// QL4/QL25: cross-mode is the judge's; other-set and missing-set replay refuse.
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, row := range []struct {
		lane, digest string
		exists       bool
		cause        string
	}{{"offline", a, false, ""}, {"live", a, false, ""}, {"replay/" + a, a, true, ""}, {"replay/" + a, a, false, "baseline_set_gone"}, {"replay/" + a, b, true, "baseline_other_set"}} {
		e := ValidateReplayBaseline(u10Baseline(t, row.lane), row.digest, row.exists)
		if row.cause == "" {
			if e != nil {
				t.Fatal(e)
			}
			continue
		}
		var refusal *BaselineRefusal
		if !errors.As(e, &refusal) || refusal.Cause != row.cause {
			t.Fatal(e, row.cause)
		}
	}
}

func TestU10RecordEnvelope(t *testing.T) {
	// QL5, QL6, QL7: every mode writes 1.2; only live/replay use standing none.
	for _, mode := range []string{"offline", "live", "replay"} {
		live := object{"grade_id": nil, "summary": object{"recording_digest": nil}}
		standing := object{"standing": "flagged"}
		r := Record{Mode: mode, Live: live, Standing: standing}
		doc := r.Document()
		if doc["record_version"] != "1.2" || doc["spec_version"] != "1.2" || doc["mode"] != mode || !strictjson.EqualJSON(doc["live"], live) {
			t.Fatal(doc)
		}
		if mode == "offline" {
			if !strictjson.EqualJSON(doc["standing"], standing) {
				t.Fatal(doc)
			}
		} else if doc["standing"] != "none" {
			t.Fatal(doc)
		}
	}
}

func TestU10LiveEntryRemoval(t *testing.T) {
	// QL25: mixed recording provenance in one live baseline is filtered per entry.
	for _, byGrade := range []bool{false, true} {
		s := u10Store(t)
		raw, e := os.ReadFile("../../" + kitpath.Active + "/cases/case-468/baseline.json")
		if e != nil {
			t.Fatal(e)
		}
		doc, rule := ParseBaseline(raw)
		if rule != "" {
			t.Fatal(rule)
		}
		doc["subject_file_path"] = "/synthetic/subject.json"
		entries, ok := obj(doc["baseline"])["entries"].(array)
		if !ok || len(entries) < 2 {
			t.Fatal("fixture entries")
		}
		selected := stringField(obj(entries[0])["check_id"])
		digest := strings.Repeat("a", 64)
		grade := strings.Repeat("b", 32)
		obj(obj(doc["standings"])[selected])["recording_digest"] = digest
		obj(obj(doc["standings"])[selected])["grade_id"] = grade
		original := u10Publish(t, s, doc)
		selection := Removal{Digest: digest, WithLive: true}
		if byGrade {
			selection.Digest = ""
			selection.GradeID = grade
		}
		paths, e := s.RemoveRecording(selection)
		if e != nil || len(paths) != 1 || paths[0] != original {
			t.Fatal(paths, e)
		}
		got, e := ReadBaselineLane(s.root, "/synthetic/subject.json", "live")
		if e != nil {
			t.Fatal(e)
		}
		remaining, ok := obj(got["baseline"])["entries"].(array)
		if !ok || len(remaining) != len(entries)-1 || len(obj(got["standings"])) != len(entries)-1 {
			t.Fatal(got)
		}
		if _, exists := obj(got["standings"])[selected]; exists {
			t.Fatal("selected standing remains")
		}
		if _, exists := obj(got["live_preimages"])[selected]; exists {
			t.Fatal("selected preimage remains")
		}
		for _, v := range remaining {
			id := stringField(obj(v)["check_id"])
			if id == selected || !strictjson.EqualJSON(obj(got["standings"])[id], obj(doc["standings"])[id]) {
				t.Fatal("other provenance changed")
			}
		}
	}
}

func TestU10StartupSweep(t *testing.T) {
	// QL27: opening the engine store sweeps expired pending approvals.
	s := u10Store(t)
	now := time.Now()
	nonce := u10Issue(t, s, now.Add(-25*time.Hour), nil)
	reopened, e := New(s.root)
	if e != nil {
		t.Fatal(e)
	}
	u10Cause(t, reopened.ConsumeApproval(nonce, strings.Repeat("a", 64), strings.Repeat("a", 64), now, nil), "nonce_unknown")
}
