package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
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
				u10Cause(t, e, "nonce_unknown")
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
	for range 2 {
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			close(proceed)
			t.Fatal("consumers did not reach rename")
		}
	}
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
	if e := s.SweepApprovals(now.Add(22 * time.Hour)); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, nonceName(consumed)+".consumed")); e != nil {
		t.Fatal("consumed removed at exactly 24 hours", e)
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
			want := 3
			if withLive {
				want = 4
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
				entry["kind"] = "comparison"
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
		removed      bool
		cause        string
	}{{"offline", a, false, ""}, {"live", a, false, ""}, {"replay/" + a, a, true, ""}, {"replay/" + a, a, false, ""}, {"replay/" + a, b, false, "baseline_other_set"}, {"replay/" + a, b, true, "baseline_set_gone"}} {
		e := ValidateReplayBaseline(u10Baseline(t, row.lane), row.digest, row.removed)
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
	// QL5, QL6, QL7: every mode writes the active version; only live/replay use standing none.
	for _, mode := range []string{"offline", "live", "replay"} {
		live := object{"grade_id": nil, "summary": object{"recording_digest": nil}}
		if mode == "offline" {
			live = nil
		}
		standing := object{"standing": "flagged"}
		r := Record{Mode: mode, Live: live, Standing: standing}
		doc := r.Document()
		if doc["record_version"] != kitpath.Version || doc["spec_version"] != kitpath.Version || doc["mode"] != mode || !(mode == "offline" && doc["live"] == nil || mode != "offline" && strictjson.EqualJSON(doc["live"], live)) {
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
		selection.DryRun = true
		before, e := os.ReadDir(filepath.Dir(original))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.RemoveRecording(selection); e != nil {
			t.Fatal(e)
		}
		after, e := os.ReadDir(filepath.Dir(original))
		if e != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("dry run changed file set", before, after, e)
		}
		unchanged, e := ReadBaselineLane(s.root, "/synthetic/subject.json", "live")
		if e != nil || !reflect.DeepEqual(unchanged, doc) {
			t.Fatal("dry run changed baseline", unchanged, e)
		}
		selection.DryRun = false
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

func TestU10ApprovalVerificationOrder(t *testing.T) {
	// QL59 and section 12: mismatch, unknown, expired pending, consumed.
	now := time.Now().UTC()
	digest, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, scenario := range []string{"verify", "expiredDigest", "expiredBinding", "consumedPlan", "consumedDigest", "consumedExpired", "consumed"} {
		t.Run(scenario, func(t *testing.T) {
			s := u10Store(t)
			bindings := []Binding{{"SYNTHETIC", "value"}}
			nonce := u10Issue(t, s, now, bindings)
			pending := filepath.Join(s.root, "approvals", nonceName(nonce)+".pending")
			before, e := os.ReadFile(pending)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.VerifyApproval(nonce, digest, digest, now, bindings); e != nil {
				t.Fatal("positive control", e)
			}
			after, e := os.ReadFile(pending)
			if e != nil || !bytes.Equal(before, after) {
				t.Fatal("verify changed pending", e)
			}
			approved, planned, stamp := digest, digest, now
			want := "approval_mismatch"
			if strings.HasPrefix(scenario, "consumed") {
				if e = s.ConsumeApproval(nonce, digest, digest, now, bindings); e != nil {
					t.Fatal(e)
				}
			}
			switch scenario {
			case "expiredDigest":
				approved, planned, stamp = other, other, now.Add(24*time.Hour)
			case "expiredBinding":
				bindings[0].Value = "changed"
				stamp = now.Add(24 * time.Hour)
			case "consumedPlan":
				planned = other
			case "consumedDigest":
				approved, planned = other, other
			case "consumedExpired":
				stamp = now.Add(24 * time.Hour)
				want = "nonce_consumed"
			case "consumed":
				want = "nonce_consumed"
			case "verify":
				if e = s.ConsumeApproval(nonce, digest, digest, now, bindings); e != nil {
					t.Fatal(e)
				}
				return
			}
			u10Cause(t, s.VerifyApproval(nonce, approved, planned, stamp, bindings), want)
		})
	}
}

func TestU10NonceDigest(t *testing.T) {
	// QL27 section 12: SHA-256 of the 32 lowercase hexadecimal ASCII digits.
	const nonce = "0123456789abcdef0123456789abcdef"
	const want = "3eb1bd439947eb762998e566ccc2e099c791118b2f40579cc4f7da2b5061b7f9"
	if NonceDigest(nonce) != want || nonceName(nonce) != want {
		t.Fatal(NonceDigest(nonce), nonceName(nonce))
	}
}

func TestU10DamagedApprovals(t *testing.T) {
	// QL27: unrelated damaged files cannot disable store startup. An interrupted
	// consumption retains no binding material and is stamped when first swept.
	for _, scenario := range []string{"halfConsumed", "corrupt", "shape", "link", "mode"} {
		t.Run(scenario, func(t *testing.T) {
			s := u10Store(t)
			now := time.Now().UTC().Truncate(time.Second)
			digest := strings.Repeat("a", 64)
			nonce := u10Issue(t, s, now, nil)
			pending := filepath.Join(s.root, "approvals", nonceName(nonce)+".pending")
			path := pending
			switch scenario {
			case "halfConsumed":
				path = strings.TrimSuffix(pending, ".pending") + ".consumed"
				if e := os.Rename(pending, path); e != nil {
					t.Fatal(e)
				}
				if e := os.Chtimes(path, now, now); e != nil {
					t.Fatal(e)
				}
			case "corrupt":
				if e := os.WriteFile(path, []byte("{"), 0600); e != nil {
					t.Fatal(e)
				}
			case "shape":
				if e := os.WriteFile(path, []byte("{}"), 0600); e != nil {
					t.Fatal(e)
				}
			case "link":
				if e := os.Rename(path, path+".saved"); e != nil {
					t.Fatal(e)
				}
				if e := os.Symlink(path+".saved", path); e != nil {
					t.Fatal(e)
				}
			case "mode":
				if e := os.Chmod(path, 0644); e != nil {
					t.Fatal(e)
				}
			}
			reopened := s
			stamp := now.Add(23 * time.Hour)
			e := reopened.SweepApprovals(stamp)
			if e != nil {
				t.Fatal("sweep", e)
			}
			if scenario != "halfConsumed" {
				u10Cause(t, reopened.ConsumeApproval(nonce, digest, digest, now, nil), "nonce_unknown")
				return
			}
			doc, e := readApproval(path)
			if e != nil || len(doc) != 3 || doc["consumed"] != stamp.Format(time.RFC3339Nano) || doc["salt"] != nil || doc["bindings"] != nil {
				t.Fatal("not scrubbed", doc, e)
			}
			if e = reopened.SweepApprovals(stamp.Add(24 * time.Hour)); e != nil {
				t.Fatal(e)
			}
			if _, e = os.Stat(path); e != nil {
				t.Fatal("removed at boundary", e)
			}
			if e = reopened.SweepApprovals(stamp.Add(24*time.Hour + time.Nanosecond)); e != nil {
				t.Fatal(e)
			}
			if _, e = os.Stat(path); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("retained after boundary", e)
			}
		})
	}
}

func TestU10RemovalMetadata(t *testing.T) {
	// QL25: a deeply nested diagnostic input and a corrupt unrelated record
	// cannot prevent selected records from being removed.
	for _, corrupt := range []bool{false, true} {
		s := u10Store(t)
		digest, grade := strings.Repeat("a", 64), strings.Repeat("b", 32)
		deep := any(strictjson.Number("0"))
		for range 63 {
			deep = array{deep}
		}
		input := object{"diagnostic": deep} // depth 64, depth 65 inside a record
		unrelated, e := s.Write(Record{SubjectFilePath: "/synthetic/subject.json", JudgeInput: input})
		if e != nil {
			t.Fatal(e)
		}
		if corrupt {
			if e = os.WriteFile(unrelated, []byte("{"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		selected, e := s.Write(Record{Mode: "live", SubjectFilePath: "/synthetic/subject.json", Live: object{"grade_id": grade, "summary": object{"recording_digest": digest}}})
		if e != nil {
			t.Fatal(e)
		}
		paths, e := s.RemoveRecording(Removal{GradeID: grade, WithLive: true})
		if corrupt {
			if e == nil || !strings.Contains(e.Error(), "stored content digest differs") || !strings.Contains(e.Error(), unrelated) {
				t.Fatal("missing unreadable-record report", e)
			}
		} else if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(paths, []string{selected}) {
			t.Fatal(paths)
		}
		if _, e = os.Stat(selected); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("selected remains", e)
		}
		if _, e = os.Stat(unrelated); e != nil {
			t.Fatal("unrelated removed", e)
		}
	}
}

func TestU10RemovalSelection(t *testing.T) {
	// QL25: exactly one valid selector; grade ids require live opt-in.
	s := u10Store(t)
	for _, selection := range []Removal{{GradeID: strings.Repeat("b", 32)}, {Digest: strings.Repeat("a", 64), GradeID: strings.Repeat("b", 32), WithLive: true}, {}, {Digest: "bad"}, {GradeID: "bad", WithLive: true}} {
		if _, e := s.RemoveRecording(selection); e == nil || e.Error() != "invalid recording selection" {
			t.Fatal(selection, e)
		}
	}
}

func TestU10AdditionalLaneFaults(t *testing.T) {
	// QL4/QL7: lane documents cannot mix preimages or standing provenance.
	for _, fault := range []string{"offlineLivePreimages", "offlineNone", "replayGrade", "replayDigest", "replayFlagged", "directory"} {
		t.Run(fault, func(t *testing.T) {
			lane := "replay/" + strings.Repeat("a", 64)
			doc := u10Baseline(t, lane)
			id := strings.Repeat("a", 64)
			entry := object{"check_id": id, "kind": "plain", "dimension": "execution", "result": "held", "rulebook_version": "1.0", "tier": "replay", "condition": nil, "k": nil, "n": nil}
			standing := object{"standing": "none", "grade_id": nil, "recording_digest": nil}
			doc["baseline"], doc["standings"] = object{"entries": array{entry}}, object{id: standing}
			if strings.HasPrefix(fault, "offline") {
				doc = u10Baseline(t, "offline")
			}
			if fault == "directory" {
				doc = u10Baseline(t, "live")
			}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
				t.Fatal("positive control", rule)
			}
			switch fault {
			case "offlineLivePreimages":
				raw, e := os.ReadFile("../../" + kitpath.Active + "/cases/case-468/baseline.json")
				if e != nil {
					t.Fatal(e)
				}
				live, rule := ParseBaseline(raw)
				if rule != "" {
					t.Fatal(rule)
				}
				doc["live_preimages"] = live["live_preimages"]
			case "offlineNone":
				entries, ok := obj(doc["baseline"])["entries"].(array)
				if !ok {
					t.Fatal("fixture entries")
				}
				obj(doc["standings"])[stringField(obj(entries[0])["check_id"])] = standing
			case "replayGrade":
				standing["grade_id"] = strings.Repeat("b", 32)
			case "replayDigest":
				standing["recording_digest"] = strings.Repeat("b", 64)
			case "replayFlagged":
				obj(doc["standings"])[id] = object{"standing": "flagged", "os_version": nil, "os_build": nil, "arch": nil, "promotions": array{}}
			case "directory":
				s := u10Store(t)
				// Create a valid target directory, then plant a valid live doc in it.
				path := u10Publish(t, s, u10Baseline(t, lane))
				data := strictjson.Write(doc)
				planted := filepath.Join(filepath.Dir(path), fmt.Sprintf("%x.json", sha256.Sum256(data)))
				if e := os.WriteFile(planted, data, 0600); e != nil {
					t.Fatal(e)
				}
				if _, e := ReadBaselineLane(s.root, "/synthetic/subject.json", lane); e == nil || e.Error() != "invalid stored baseline: QE4: baseline lane differs" {
					t.Fatal(e)
				}
				return
			}
			if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "QE4" {
				t.Fatal(rule)
			}
		})
	}
}

func TestU10EmptyLiveRemoval(t *testing.T) {
	// QL25: removing all entries deletes the file instead of publishing an
	// empty document that can hide an older intact baseline.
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
	older := u10Publish(t, s, doc)
	doc["created_at"] = "2099-01-01T00:00:00Z"
	digest := strings.Repeat("a", 64)
	for _, v := range obj(doc["standings"]) {
		obj(v)["recording_digest"] = digest
	}
	original := u10Publish(t, s, doc)
	if _, e = s.RemoveRecording(Removal{Digest: digest, WithLive: true}); e != nil {
		t.Fatal(e)
	}
	files, e := os.ReadDir(filepath.Dir(original))
	if e != nil || len(files) != 1 || files[0].Name() != filepath.Base(older) {
		t.Fatal(files, e)
	}
	got, e := ReadBaselineLane(s.root, "/synthetic/subject.json", "live")
	if e != nil || got == nil || got["created_at"] == "2099-01-01T00:00:00Z" {
		t.Fatal(got, e)
	}
}

func TestU10RemovalPublishFailure(t *testing.T) {
	// QL25: preparation preserves the original; failed publication retains
	// the filtered bytes at the temporary path named in the error.
	for _, fault := range []string{"prepare", "publish"} {
		t.Run(fault, func(t *testing.T) {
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
			if !ok || len(entries) == 0 {
				t.Fatal("fixture baseline has no entries")
			}
			digest := strings.Repeat("a", 64)
			selected := stringField(obj(entries[0])["check_id"])
			obj(obj(doc["standings"])[selected])["recording_digest"] = digest
			originalBytes := strictjson.Write(doc)
			original := u10Publish(t, s, doc)
			obj(doc["baseline"])["entries"] = entries[1:]
			delete(obj(doc["standings"]), selected)
			delete(obj(doc["live_preimages"]), selected)
			want := strictjson.Write(doc)
			var temporaryPath string
			s.io = &fileIO{createTemp: func(dir, prefix string) (privateFile, error) {
				if fault == "prepare" {
					return nil, errors.New("prepare fault")
				}
				f, err := os.CreateTemp(dir, prefix)
				if err == nil {
					temporaryPath = f.Name()
				}
				return f, err
			}, link: func(string, string) error { return errors.New("publish fault") }}
			_, e = s.RemoveRecording(Removal{Digest: digest, WithLive: true})
			if e == nil || !strings.Contains(e.Error(), fault+" fault") {
				t.Fatal(e)
			}
			if fault == "prepare" {
				got, err := os.ReadFile(original)
				if err != nil || !bytes.Equal(got, originalBytes) {
					t.Fatal("original lost", err)
				}
				return
			}
			if _, err := os.Stat(original); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("original selectable", err)
			}
			got, err := ReadBaselineLane(s.root, "/synthetic/subject.json", "live")
			if err != nil || got != nil {
				t.Fatal("removed entries selectable", got, err)
			}
			retained, err := os.ReadFile(temporaryPath)
			if err != nil || !bytes.Equal(retained, want) || !strings.Contains(e.Error(), "bytes retained at "+temporaryPath) {
				t.Fatal("kept bytes not retained and named", temporaryPath, err, e)
			}
		})
	}
}

func TestU10ApprovalTemporaryPrefix(t *testing.T) {
	// Approval staging files have their own namespace.
	s := u10Store(t)
	prefixes := []string{}
	s.io = &fileIO{createTemp: func(dir, prefix string) (privateFile, error) {
		prefixes = append(prefixes, prefix)
		return os.CreateTemp(dir, prefix)
	}}
	u10Issue(t, s, time.Now(), nil)
	if !reflect.DeepEqual(prefixes, []string{".approval-"}) {
		t.Fatal(prefixes)
	}
}

func TestU10VerifyUnknownNoWrites(t *testing.T) {
	// QL27: verification has no creation path, even for an unknown approval.
	s := u10Store(t)
	before, e := os.ReadDir(s.root)
	if e != nil {
		t.Fatal(e)
	}
	digest := strings.Repeat("a", 64)
	u10Cause(t, s.VerifyApproval(strings.Repeat("a", 32), digest, digest, time.Now(), nil), "nonce_unknown")
	after, e := os.ReadDir(s.root)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("verification wrote files", before, after, e)
	}
}

// QL27/QL59: damaged or absent approvals are unknown, while read failures
// remain engine errors rather than approval refusals.
func TestApprovalReadErrorClassification(t *testing.T) {
	for _, row := range []struct {
		err     error
		unknown bool
	}{
		{os.ErrNotExist, true}, {syscall.ELOOP, true}, {errApprovalMode, true}, {errApprovalShape, true},
		{syscall.EACCES, false}, {syscall.EIO, false}, {syscall.EMFILE, false},
	} {
		if got := approvalUnknown(&os.PathError{Op: "open", Path: "synthetic", Err: row.err}); got != row.unknown {
			t.Fatal(row.err, got)
		}
	}
}

// A child confines the descriptor-limit fault to its own process. Its parent
// owns the store directory; the child creates no temporary directories.
func TestApprovalReadFailure(t *testing.T) {
	const helper = "PQL_APPROVAL_READ_FAILURE"
	if os.Getenv(helper) == "1" {
		var limit syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
			t.Fatal(err)
		}
		reduced := limit
		reduced.Cur = 64
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &reduced); err != nil {
			t.Fatal(err)
		}
		files := []*os.File{}
		for {
			f, err := os.Open(os.DevNull)
			if err != nil {
				if !errors.Is(err, syscall.EMFILE) {
					t.Fatal(err)
				}
				break
			}
			files = append(files, f)
		}
		s := &Store{root: os.Getenv("PQL_APPROVAL_ROOT")}
		digest := strings.Repeat("a", 64)
		err := s.VerifyApproval(os.Getenv("PQL_APPROVAL_NONCE"), digest, digest, time.Now(), nil)
		for _, f := range files {
			if e := f.Close(); e != nil {
				t.Fatal(e)
			}
		}
		if e := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); e != nil {
			t.Fatal(e)
		}
		var refusal *ApprovalError
		if !errors.Is(err, syscall.EMFILE) || errors.As(err, &refusal) {
			t.Fatal("read failure became refusal", err)
		}
		return
	}
	s := u10Store(t)
	nonce := u10Issue(t, s, time.Now(), nil)
	digest := strings.Repeat("a", 64)
	if err := s.VerifyApproval(nonce, digest, digest, time.Now(), nil); err != nil {
		t.Fatal("positive control", err)
	}
	t.Setenv(helper, "1")
	t.Setenv("PQL_APPROVAL_ROOT", s.root)
	t.Setenv("PQL_APPROVAL_NONCE", nonce)
	cmd := exec.Command(os.Args[0], "-test.run=^TestApprovalReadFailure$")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
