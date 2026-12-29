package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

const deletionGrade = "0123456789abcdef0123456789abcdef"

func deletionFixture(t *testing.T, complete bool) (string, string, string, string) {
	t.Helper()
	base := t.TempDir()
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(base, "runs")
	run := filepath.Join(parent, "pql-run-fixture")
	if err := os.MkdirAll(run, 0700); err != nil {
		t.Fatal(err)
	}
	set := filepath.Join(base, "set")
	w, err := recording.CreateStarted(run, deletionGrade, set, false, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct{ name, data string }{{"facts.json", `{"part":"facts","grade_id":"0123456789abcdef0123456789abcdef"}`}, {"exchanges/" + strings.Repeat("a", 64) + ".jsonl", `{"part":"exchange"}`}, {"outcomes.json", `{"part":"outcomes","outcomes":[]}`}} {
		if err = w.Write(f.name, []byte(f.data), recording.NoTraffic); err != nil {
			t.Fatal(err)
		}
	}
	digest := ""
	if complete {
		digest, err = w.Complete()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return set, digest, parent, filepath.Join(base, "store")
}

func deletionRecords(t *testing.T, root, digest string) map[string]string {
	t.Helper()
	s, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	for _, mode := range []string{"offline", "live", "replay"} {
		for _, which := range []string{"selected", "other"} {
			d, id := digest, deletionGrade
			if which == "other" {
				d = strings.Repeat("f", 64)
				id = strings.Repeat("e", 32)
			}
			path, err := s.Write(store.Record{Mode: mode, SubjectFilePath: "/synthetic/subject.json", Live: strictjson.Object{"grade_id": id, "summary": strictjson.Object{"recording_digest": d}}})
			if err != nil {
				t.Fatal(err)
			}
			paths[mode+"/"+which] = path
		}
	}
	return paths
}
func deletionBaselines(t *testing.T, root, digest string) (map[string]string, string) {
	t.Helper()
	s, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	selected := ""
	for _, lane := range []string{"live", "replay/" + digest, "replay/" + strings.Repeat("f", 64)} {
		doc, rule := store.ParseBaseline(raw)
		if rule != "" {
			t.Fatal(rule)
		}
		doc["subject_file_path"] = "/synthetic/subject.json"
		doc["lane"] = lane
		entries := liveArray(liveObject(doc["baseline"])["entries"])
		if len(entries) < 2 {
			t.Fatal("fixture lacks mixed entries")
		}
		for i, v := range entries {
			e := liveObject(v)
			id := liveString(e["check_id"])
			standing := liveObject(liveObject(doc["standings"])[id])
			if lane == "live" {
				standing["grade_id"] = strings.Repeat("e", 32)
				standing["recording_digest"] = strings.Repeat("f", 64)
				if i == 0 {
					selected = id
					standing["grade_id"] = deletionGrade
					standing["recording_digest"] = digest
				}
			} else {
				e["tier"] = "replay"
				standing["grade_id"] = nil
				standing["recording_digest"] = nil
			}
		}
		p, err := s.PrepareBaseline("/synthetic/subject.json", strictjson.Write(doc))
		if err != nil {
			t.Fatal(lane, err)
		}
		_, err = p.Publish()
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte("/synthetic/subject.json"))), "baselines", filepath.FromSlash(lane))
		names, err := os.ReadDir(dir)
		if err != nil || len(names) != 1 {
			t.Fatal(names, err)
		}
		paths[lane] = filepath.Join(dir, names[0].Name())
	}
	return paths, selected
}
func assertDeletionBaselines(t *testing.T, root, digest, selected string, paths map[string]string, replay, live bool) {
	t.Helper()
	for _, lane := range []string{"replay/" + digest, "replay/" + strings.Repeat("f", 64)} {
		_, err := os.Stat(paths[lane])
		removed := replay && lane == "replay/"+digest
		if removed && !errors.Is(err, os.ErrNotExist) || !removed && err != nil {
			t.Fatal(lane, removed, err)
		}
		if removed {
			if _, err = os.Stat(filepath.Dir(paths[lane])); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("replay lane remains", err)
			}
		}
	}
	doc, err := store.ReadBaselineLane(root, "/synthetic/subject.json", "live")
	if err != nil || doc == nil {
		t.Fatal(doc, err)
	}
	entries := liveArray(liveObject(doc["baseline"])["entries"])
	found := false
	for _, v := range entries {
		found = found || liveObject(v)["check_id"] == selected
	}
	if found == live {
		t.Fatal("selected live baseline standing", found, "removed", live)
	}
	if len(entries) == 0 {
		t.Fatal("removed unrelated live entries")
	}
}

func assertDeletionRecords(t *testing.T, paths map[string]string, replay, live bool) {
	t.Helper()
	for name, path := range paths {
		removed := name == "replay/selected" && replay || name == "live/selected" && live
		_, err := os.Stat(path)
		if removed && !errors.Is(err, os.ErrNotExist) || !removed && err != nil {
			t.Fatal(name, err, "removed", removed)
		}
	}
}
func listDeletionStarted(t *testing.T, parent string) []recording.Started {
	t.Helper()
	got := []recording.Started{}
	if err := recording.VisitStarted(parent, func(s recording.Started) (bool, error) { got = append(got, s); return false, nil }, true); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestDeleteRecordingScope(t *testing.T) {
	// QL25: directory, digest and grade-id forms have disjoint mode scopes;
	// dry run preserves both the records and the engine's ownership list.
	for _, form := range []string{"directory", "digest", "grade-id", "incomplete", "unvouched", "forged"} {
		for _, live := range []bool{false, true} {
			if form == "grade-id" && !live {
				continue
			}
			t.Run(form+map[bool]string{false: "/default", true: "/live"}[live], func(t *testing.T) {
				set, digest, parent, root := deletionFixture(t, form != "incomplete" && form != "unvouched")
				if digest == "" {
					digest = strings.Repeat("a", 64)
				}
				records := deletionRecords(t, root, digest)
				baselines, selected := deletionBaselines(t, root, digest)
				selection := store.Removal{WithLive: live, DryRun: true}
				directory := set
				if form == "digest" || form == "grade-id" {
					d, err := recording.InspectDeletion(set)
					if err != nil {
						t.Fatal(err)
					}
					if err = d.Remove(); err != nil {
						t.Fatal(err)
					}
					directory = ""
					if form == "digest" {
						selection.Digest = digest
					} else {
						selection.GradeID = deletionGrade
					}
				}
				if form == "unvouched" {
					if err := recording.VisitStarted(parent, func(recording.Started) (bool, error) { return true, nil }, false); err != nil {
						t.Fatal(err)
					}
				}
				if form == "forged" {
					if err := os.WriteFile(filepath.Join(set, "COMPLETE"), []byte(strings.Repeat("f", 64)+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				otherRun := filepath.Join(parent, "pql-run-unrelated")
				if err := os.Mkdir(otherRun, 0700); err != nil {
					t.Fatal(err)
				}
				otherSet := filepath.Join(filepath.Dir(set), "other-set")
				if err := recording.Track(otherRun, otherSet, strings.Repeat("e", 32)); err != nil {
					t.Fatal(err)
				}
				if err := recording.RememberDigest(otherRun, otherSet, strings.Repeat("f", 64)); err != nil {
					t.Fatal(err)
				}
				before := listDeletionStarted(t, parent)
				var notice bytes.Buffer
				planned, err := deleteRecording(root, parent, directory, selection, &notice)
				if err != nil {
					t.Fatal(err)
				}
				wantNotice := ""
				if form == "unvouched" || (form == "incomplete" || form == "forged") && !live {
					wantNotice = "No record removed: recording digest or grade id not verified.\n"
				}
				if notice.String() != wantNotice {
					t.Fatal("no-record notice", notice.String(), wantNotice)
				}
				assertDeletionRecords(t, records, false, false)
				assertDeletionBaselines(t, root, digest, selected, baselines, false, false)
				if !reflect.DeepEqual(before, listDeletionStarted(t, parent)) {
					t.Fatal("dry run changed list")
				}
				if directory != "" {
					if _, err = os.Stat(set); err != nil {
						t.Fatal("dry run removed set", err)
					}
				}
				replay := form == "directory" || form == "digest"
				selectedLive := live && form != "unvouched"
				wantCount := 0
				if directory != "" {
					wantCount = 5
					if form == "directory" || form == "forged" {
						wantCount = 6
					}
				}
				if replay {
					wantCount += 3
				}
				if selectedLive {
					wantCount += 2
				}
				if len(planned) != wantCount {
					t.Fatal("planned", planned, "want count", wantCount)
				}
				selection.DryRun = false
				removed, err := deleteRecording(root, parent, directory, selection, io.Discard)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(planned, removed) {
					t.Fatal("plan differs", planned, removed)
				}
				assertDeletionRecords(t, records, replay, selectedLive)
				assertDeletionBaselines(t, root, digest, selected, baselines, replay, selectedLive)
				all := listDeletionStarted(t, parent)
				left := []recording.Started{}
				for _, entry := range all {
					if !entry.Removed {
						left = append(left, entry)
					}
				}
				if len(left) != 1 || left[0].Directory != otherSet || left[0].GradeID != strings.Repeat("e", 32) {
					t.Fatal("incorrect list selection", left)
				}
				if directory != "" {
					if _, err = os.Stat(set); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("set remains", err)
					}
				}
				if _, err = deleteRecording(root, parent, directory, selection, io.Discard); err != nil {
					t.Fatal("second deletion", err)
				}
			})
		}
	}
}

func TestDeleteRecordingCommand(t *testing.T) {
	// QL25's command table: JSON stdout is exactly one list line, no grade report.
	for _, args := range [][]string{{}, {"--grade-id", deletionGrade}, {"--digest", "bad"}, {"first", "second"}, {"set", "--digest", strings.Repeat("a", 64)}, {"--grade-id", strings.ToUpper(deletionGrade), "--with-live"}} {
		var out, diagnostic bytes.Buffer
		if code := run(append([]string{"delete-recording"}, args...), strings.NewReader(""), &out, &diagnostic); code != 64 {
			t.Fatal(args, code, diagnostic.String())
		}
	}
	for _, target := range []string{filepath.Join(t.TempDir(), "gone"), filepath.Join(t.TempDir(), "absent", "gone")} {
		var out, diagnostic bytes.Buffer
		if code := run([]string{"delete-recording", target, "--dry-run", "--json"}, strings.NewReader(""), &out, &diagnostic); code != 0 {
			t.Fatal(code, diagnostic.String())
		}
		var paths []string
		if err := json.Unmarshal(out.Bytes(), &paths); err != nil || len(paths) != 0 || out.String() != "[]\n" {
			t.Fatal(out.String(), err)
		}
		if strings.Contains(diagnostic.String(), "report_version") {
			t.Fatal("unexpected report", diagnostic.String())
		}
	}
}

func TestDeleteRecordingNoSet(t *testing.T) {
	// QL25: a grade run without --record-to is deletable by grade id.
	root := filepath.Join(t.TempDir(), "store")
	records := deletionRecords(t, root, strings.Repeat("a", 64))
	if _, err := deleteRecording(root, filepath.Join(t.TempDir(), "no-runs"), "", store.Removal{GradeID: deletionGrade, WithLive: true}, io.Discard); err != nil {
		t.Fatal(err)
	}
	assertDeletionRecords(t, records, false, true)
}

func TestDeleteRecordingRefusal(t *testing.T) {
	// QL25: refusals are exit 2, do not remove the passing source set, and
	// --json emits no grade report even on a refused command.
	for _, fault := range []string{"link", "file", "foreign"} {
		t.Run(fault, func(t *testing.T) {
			set, _, _, _ := deletionFixture(t, true)
			target := set
			switch fault {
			case "link":
				target = filepath.Join(filepath.Dir(set), "link")
				if err := os.Symlink(filepath.Base(set), target); err != nil {
					t.Fatal(err)
				}
			case "file":
				target = filepath.Join(set, "facts.json")
			case "foreign":
				if err := os.WriteFile(filepath.Join(set, "foreign"), []byte("foreign"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out, diagnostic bytes.Buffer
			if code := run([]string{"delete-recording", target, "--json"}, strings.NewReader(""), &out, &diagnostic); code != 2 {
				t.Fatal(code, diagnostic.String())
			}
			if _, err := os.Stat(filepath.Join(set, "facts.json")); err != nil {
				t.Fatal("refusal removed files", err)
			}
			if out.Len() != 0 || strings.Contains(diagnostic.String(), "report_version") {
				t.Fatal(out.String(), diagnostic.String())
			}
		})
	}
}

func TestDeleteRecordingStoreFailure(t *testing.T) {
	// Command table: an inaccessible store exits 70; dry-run creates no store.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	args := []string{"delete-recording", "--digest", strings.Repeat("a", 64), "--dry-run", "--json"}
	if code := run(args, strings.NewReader(""), &out, &diagnostic); code != 0 || out.String() != "[]\n" {
		t.Fatal(code, out.String(), diagnostic.String())
	}
	if _, err = os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("dry-run created store", err)
	}
	if err = os.WriteFile(root, []byte("not a store"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diagnostic.Reset()
	if code := run(args, strings.NewReader(""), &out, &diagnostic); code != 70 {
		t.Fatal(code, diagnostic.String())
	}
}

func TestGradeStartupRecordingRecovery(t *testing.T) {
	// QL55: exercise recovery through the real grade command before its input
	// refusal, with no subject process and no API call.
	t.Setenv("TMPDIR", t.TempDir())
	parent, err := throwaway.RunParent()
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(parent, "pql-run-interrupted")
	if err = os.MkdirAll(runDir, 0700); err != nil {
		t.Fatal(err)
	}
	set := filepath.Join(t.TempDir(), "interrupted-set")
	w, err := recording.CreateStarted(runDir, deletionGrade, set, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	partial := filepath.Join(set, "facts.json.partial")
	if err = os.WriteFile(partial, []byte("interrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	if code := run([]string{"grade", filepath.Join(t.TempDir(), "missing-subject.json")}, strings.NewReader(""), &out, &diagnostic); code == 0 {
		t.Fatal("missing subject passed")
	}
	if _, err = os.Lstat(partial); err != nil {
		t.Fatal("offline grade touched recording", err)
	}
	if strings.Contains(diagnostic.String(), "Unusable recording set") {
		t.Fatal("offline grade emitted recovery notice", diagnostic.String())
	}
	out.Reset()
	diagnostic.Reset()
	code := run([]string{"grade", filepath.Join(t.TempDir(), "missing-subject.json"), "--mode", "live", "--plan-only"}, strings.NewReader(""), &out, &diagnostic)
	if code == 0 {
		t.Fatal("missing subject passed")
	}
	if _, err = os.Lstat(partial); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("startup left partial", err)
	}
	physicalSet, resolveErr := filepath.EvalSymlinks(set)
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	for _, text := range []string{"Unusable recording set", deletionGrade, "pql delete-recording '" + physicalSet + "'"} {
		if !strings.Contains(diagnostic.String(), text) {
			t.Fatal("missing recovery notice", text, diagnostic.String())
		}
	}
}

func TestDeleteRecordingJSONList(t *testing.T) {
	set, _, _, _ := deletionFixture(t, true)
	var out, diagnostic bytes.Buffer
	if code := run([]string{"delete-recording", set, "--dry-run", "--json"}, strings.NewReader(""), &out, &diagnostic); code != 0 {
		t.Fatal(code, diagnostic.String())
	}
	var got []string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(set, "COMPLETE"), filepath.Join(set, "exchanges", strings.Repeat("a", 64)+".jsonl"), filepath.Join(set, "facts.json"), filepath.Join(set, "outcomes.json"), filepath.Join(set, "exchanges"), set}
	if !reflect.DeepEqual(got, want) || bytes.Count(out.Bytes(), []byte("\n")) != 1 {
		t.Fatal(out.String(), want)
	}
	if _, err := os.Stat(filepath.Join(set, "COMPLETE")); err != nil {
		t.Fatal("dry-run removed set", err)
	}
}

func TestDeleteCopiedSetCannotVouch(t *testing.T) {
	set, _, parent, root := deletionFixture(t, false)
	records := deletionRecords(t, root, strings.Repeat("a", 64))
	original := set + "original"
	if err := os.Rename(set, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(set, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(original, "facts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(set, "facts.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	// Move the registry's directory away from the copied target, preserving its id.
	run := filepath.Join(parent, "pql-run-fixture")
	if err = os.Remove(filepath.Join(run, recording.StartedFile)); err != nil {
		t.Fatal(err)
	}
	if err = recording.Track(run, original, deletionGrade); err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	if _, err = deleteRecording(root, parent, set, store.Removal{WithLive: true}, &diagnostic); err != nil {
		t.Fatal(err)
	}
	assertDeletionRecords(t, records, false, false)
	if !strings.Contains(diagnostic.String(), "No record removed") {
		t.Fatal(diagnostic.String())
	}
}

func TestDeleteDigestSkipsBrokenEntry(t *testing.T) {
	set, digest, parent, root := deletionFixture(t, true)
	broken := filepath.Join(filepath.Dir(set), "broken")
	if err := os.WriteFile(broken, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := recording.Track(filepath.Join(parent, "pql-run-fixture"), broken, strings.Repeat("e", 32)); err != nil {
		t.Fatal(err)
	}
	records := deletionRecords(t, root, digest)
	var diagnostic bytes.Buffer
	if _, err := deleteRecording(root, parent, "", store.Removal{Digest: digest}, &diagnostic); err != nil {
		t.Fatal(err)
	}
	assertDeletionRecords(t, records, true, false)
	all := listDeletionStarted(t, parent)
	left := []recording.Started{}
	for _, entry := range all {
		if !entry.Removed {
			left = append(left, entry)
		}
	}
	if len(left) != 1 || left[0].Directory != broken {
		t.Fatal("digest list not cleared", left)
	}
	if !strings.Contains(diagnostic.String(), "Cannot inspect unrelated recording") {
		t.Fatal("missing broken entry note", diagnostic.String())
	}
}

func TestDeletePhysicalParent(t *testing.T) {
	for _, row := range []string{"Alias", "Relative"} {
		t.Run(row, func(t *testing.T) {
			set, _, parent, root := deletionFixture(t, false)
			records := deletionRecords(t, root, strings.Repeat("a", 64))
			alias := filepath.Join(t.TempDir(), "alias")
			if err := os.Symlink(filepath.Dir(set), alias); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(alias, filepath.Base(set))
			if row == "Relative" {
				t.Chdir(alias)
				target = filepath.Base(set)
			}
			if _, err := deleteRecording(root, parent, target, store.Removal{WithLive: true}, io.Discard); err != nil {
				t.Fatal(err)
			}
			assertDeletionRecords(t, records, false, true)
			if left := listDeletionStarted(t, parent); len(left) != 0 {
				t.Fatal("physical entry remains", left)
			}
		})
	}
}

func TestDeleteGradeIDClearsBrokenDirectory(t *testing.T) {
	for _, row := range []string{"Link", "File", "Unreadable"} {
		t.Run(row, func(t *testing.T) {
			set, _, parent, root := deletionFixture(t, false)
			moved := set + "moved"
			if err := os.Rename(set, moved); err != nil {
				t.Fatal(err)
			}
			switch row {
			case "Link":
				if err := os.Symlink(moved, set); err != nil {
					t.Fatal(err)
				}
			case "File":
				if err := os.WriteFile(set, []byte("foreign"), 0600); err != nil {
					t.Fatal(err)
				}
			case "Unreadable":
				if err := os.Mkdir(set, 0000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(set, 0700); err != nil {
						t.Error(err)
					}
				})
			}
			if _, err := deleteRecording(root, parent, "", store.Removal{GradeID: deletionGrade, WithLive: true}, io.Discard); err != nil {
				t.Fatal(err)
			}
			if left := listDeletionStarted(t, parent); len(left) != 0 {
				t.Fatal("broken entry remains", left)
			}
			if _, err := os.Lstat(set); err != nil {
				t.Fatal("foreign target changed", err)
			}
		})
	}
}

func TestU19DeletedDigestRetained(t *testing.T) {
	for _, form := range []string{"directory", "digest", "grade_id", "dry_run"} {
		t.Run(form, func(t *testing.T) {
			set, digest, parent, root := deletionFixture(t, true)
			for _, value := range []string{digest, strings.Repeat("f", 64)} {
				removed, err := replaySetRemovedAt(parent, value)
				if err != nil || removed {
					t.Fatal("undeleted set marked gone", removed, err)
				}
			}
			selection := store.Removal{}
			directory := set
			if form == "digest" {
				directory = ""
				selection.Digest = digest
			}
			if form == "grade_id" {
				directory = ""
				selection.GradeID = deletionGrade
				selection.WithLive = true
			}
			if form == "dry_run" {
				selection.DryRun = true
			}
			for repeat := 0; repeat < 2; repeat++ {
				if _, err := deleteRecording(root, parent, directory, selection, io.Discard); err != nil {
					t.Fatal(err)
				}
				removed, err := replaySetRemovedAt(parent, digest)
				if form == "grade_id" || form == "dry_run" {
					if err != nil || removed {
						t.Fatal("retained set marked gone", removed, err)
					}
					return
				}
				if err != nil || !removed {
					t.Fatal("deleted set not gone", removed, err)
				}
				entries := listDeletionStarted(t, parent)
				if len(entries) != 1 || entries[0].Digest != digest {
					t.Fatal("deleted digest not retained", entries)
				}
				raw, err := json.Marshal(entries[0])
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(raw, []byte(`"removed":true`)) {
					t.Fatal("digest not marked removed", string(raw))
				}
			}
		})
	}
}

func TestU19DigestWithoutStartedSet(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "runs")
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	if _, err := deleteRecording(root, parent, "", store.Removal{Digest: digest}, io.Discard); err != nil {
		t.Fatal(err)
	}
	entries := listDeletionStarted(t, parent)
	if len(entries) != 1 || entries[0].Digest != digest || !entries[0].Removed {
		t.Fatal(entries)
	}
}

func TestU19RemovedEntryDoesNotVouch(t *testing.T) {
	set, digest, parent, root := deletionFixture(t, true)
	records := deletionRecords(t, root, digest)
	if _, err := deleteRecording(root, parent, set, store.Removal{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	assertDeletionRecords(t, records, true, false)
	if err := os.Mkdir(set, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(set, "facts.json"), []byte(`{"grade_id":"`+deletionGrade+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var notice bytes.Buffer
	if _, err := deleteRecording(root, parent, set, store.Removal{WithLive: true}, &notice); err != nil {
		t.Fatal(err)
	}
	if notice.String() != "No record removed: recording digest or grade id not verified.\n" {
		t.Fatal("removed entry vouched for new directory", notice.String())
	}
	assertDeletionRecords(t, records, true, false)
}

func TestU19gUnverifiedDeletion(t *testing.T) {
	set, digest, parent, root := deletionFixture(t, true)
	if err := os.WriteFile(filepath.Join(set, "COMPLETE"), []byte(strings.Repeat("f", 64)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := deleteRecording(root, parent, set, store.Removal{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if removed, err := replaySetRemovedAt(parent, digest); err != nil || removed {
		t.Fatal("unverified set marked removed", removed, err)
	}
	if _, err := os.Stat(set); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("set remains", err)
	}
}
