package recording

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

const lifecycleGrade = "0123456789abcdef0123456789abcdef"

func writeLifecycle(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func lifecycleSet(t *testing.T) (string, string) {
	t.Helper()
	w, path := writerFixture(t)
	for _, f := range []struct{ name, data string }{
		{"facts.json", "{\"part\":\"facts\",\"origin\":\"https://api.example\"}\n"},
		{"exchanges/" + strings.Repeat("a", 64) + ".jsonl", "{\"part\":\"exchange\",\"body\":\"pqlmasked00000001\"}\n"},
		{"outcomes.json", "{\"part\":\"outcomes\",\"outcomes\":[]}\n"},
	} {
		if err := w.Write(f.name, []byte(f.data), NoTraffic); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := w.Complete()
	if err != nil {
		t.Fatal(err)
	}
	if digest != "30d8139edfb3971b11dbdbd367f02e550c64211236bc71d0ed470244283f8c9c" {
		t.Fatal(digest)
	}
	return path, digest
}

func TestLifecycleRecovery(t *testing.T) {
	// QL55: the next start removes interrupted publications, keeps foreign files,
	// lists the unusable set, and QE20 never removes the ownership list.
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := throwaway.Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Publish(throwaway.Process{PID: 42, StartTime: "gone"}); err != nil {
		t.Fatal(err)
	}
	set := filepath.Join(t.TempDir(), "set")
	writer, err := CreateStarted(w.Path(), lifecycleGrade, set, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(set, "exchanges"), 0700); err != nil {
		t.Fatal(err)
	}
	partials := []string{"facts.json.partial", "outcomes.json.partial", "refusals.jsonl.partial", "COMPLETE.partial", "exchanges/" + strings.Repeat("a", 64) + ".jsonl.partial"}
	for _, p := range partials {
		writeLifecycle(t, filepath.Join(set, p), "interrupted")
	}
	writeLifecycle(t, filepath.Join(set, "foreign.partial"), "foreign")
	decoy := filepath.Join(t.TempDir(), "decoy")
	writeLifecycle(t, decoy, "untouched")
	if err = os.Symlink(decoy, filepath.Join(set, "refusals.jsonl")); err != nil {
		t.Fatal(err)
	}
	writeLifecycle(t, filepath.Join(w.Path(), "scratch"), "disposable")
	if err = throwaway.Sweep(parent, func(int) (string, error) { return "", os.ErrNotExist }); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(w.Path(), StartedFile)); err != nil {
		t.Fatal("swept list", err)
	}
	if _, err = os.Stat(filepath.Join(w.Path(), "scratch")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("scratch remains", err)
	}
	var report bytes.Buffer
	if err = Recover(parent, &report); err != nil {
		t.Fatal(err)
	}
	for _, p := range partials {
		if _, err = os.Lstat(filepath.Join(set, p)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(p, err)
		}
	}
	for _, p := range []string{"foreign.partial", "refusals.jsonl"} {
		if _, err = os.Lstat(filepath.Join(set, p)); err != nil {
			t.Fatal(p, err)
		}
	}
	if got, err := os.ReadFile(decoy); err != nil || string(got) != "untouched" {
		t.Fatal(string(got), err)
	}
	expected := "Unusable recording set " + `"` + set + `"` + " (grade " + lifecycleGrade + "); remove with pql delete-recording '" + set + "'\n"
	if report.String() != expected {
		t.Fatalf("got %q want %q", report.String(), expected)
	}
}

func TestLifecycleDeletionValidation(t *testing.T) {
	// QL25: every refusal is a single change to a passing recording.
	for _, fault := range []string{"control", "link", "non-directory", "foreign", "nested-foreign", "file-link", "partial-link", "forged-complete", "partial"} {
		t.Run(fault, func(t *testing.T) {
			set, digest := lifecycleSet(t)
			control, err := InspectDeletion(set)
			if err != nil || control.Digest != digest || len(control.Files) != 4 {
				t.Fatal(control, err)
			}
			target := set
			linkTarget := ""
			switch fault {
			case "link":
				target = filepath.Join(filepath.Dir(set), "link")
				if err = os.Symlink(filepath.Base(set), target); err != nil {
					t.Fatal(err)
				}
			case "non-directory":
				target = filepath.Join(set, "facts.json")
			case "foreign":
				writeLifecycle(t, filepath.Join(set, "foreign"), "foreign")
			case "nested-foreign":
				writeLifecycle(t, filepath.Join(set, "exchanges", "foreign"), "foreign")
			case "file-link":
				if err = os.Remove(filepath.Join(set, "outcomes.json")); err != nil {
					t.Fatal(err)
				}
				linkTarget = filepath.Join(t.TempDir(), "untouched")
				writeLifecycle(t, linkTarget, "foreign bytes")
				if err = os.Symlink(linkTarget, filepath.Join(set, "outcomes.json")); err != nil {
					t.Fatal(err)
				}
			case "partial-link":
				linkTarget = filepath.Join(t.TempDir(), "untouched")
				writeLifecycle(t, linkTarget, "foreign bytes")
				if err = os.Symlink(linkTarget, filepath.Join(set, "facts.json.partial")); err != nil {
					t.Fatal(err)
				}
			case "forged-complete":
				writeLifecycle(t, filepath.Join(set, "COMPLETE"), strings.Repeat("b", 64)+"\n")
			case "partial":
				writeLifecycle(t, filepath.Join(set, "facts.json.partial"), "interrupted")
			}
			got, err := InspectDeletion(target)
			refused := fault == "link" || fault == "non-directory" || fault == "foreign" || fault == "nested-foreign"
			if refused {
				if err == nil {
					t.Fatal("accepted", fault)
				}
				if _, err = os.Stat(set); err != nil {
					t.Fatal("refusal mutated set", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (fault == "forged-complete" || fault == "partial" || fault == "file-link" || fault == "partial-link") && got.Digest != "" {
				t.Fatal("unverified digest", got)
			}
			if err = got.Remove(); err != nil {
				t.Fatal(err)
			}
			if linkTarget != "" {
				data, e := os.ReadFile(linkTarget)
				if e != nil || string(data) != "foreign bytes" {
					t.Fatal("link destination changed", string(data), e)
				}
			}
			if _, err = os.Stat(set); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			again, err := InspectDeletion(set)
			if err != nil {
				t.Fatal(err)
			}
			if err = again.Remove(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLifecycleListSelection(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(parent, "pql-run-retained")
	if err := os.Mkdir(run, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "set")
	if err := Track(run, path, lifecycleGrade); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("b", 64)
	if err := RememberDigest(run, path, digest); err != nil {
		t.Fatal(err)
	}
	var got []Started
	if err := VisitStarted(parent, func(s Started) (bool, error) { got = append(got, s); return true, nil }, true); err != nil {
		t.Fatal(err)
	}
	want := []Started{{Directory: path, GradeID: lifecycleGrade, Digest: digest}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	got = nil
	if err := VisitStarted(parent, func(s Started) (bool, error) { got = append(got, s); return true, nil }, false); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("dry run changed list", got)
	}
	if _, err := os.Stat(filepath.Join(run, StartedFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("entry remains", err)
	}
}

func TestLifecycleNoFollowRead(t *testing.T) {
	// QL55: a link to identical bytes is refused rather than silently read.
	dir := t.TempDir()
	writeLifecycle(t, filepath.Join(dir, "regular"), "same bytes")
	if err := os.Symlink("regular", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := readRegular(root, "regular", 64)
	if err != nil || string(data) != "same bytes" {
		t.Fatal(string(data), err)
	}
	if data, err = readRegular(root, "link", 64); err == nil {
		t.Fatal("followed link", string(data))
	}
}

func TestLifecycleRefusalNotTracked(t *testing.T) {
	// QL24/QL55: refusing an existing target never registers ownership of it.
	set, _ := lifecycleSet(t)
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(parent, "pql-run-refused")
	if err := os.Mkdir(run, 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := CreateStarted(run, lifecycleGrade, set, false, false)
	if err == nil {
		if e := writer.Close(); e != nil {
			t.Fatal(e)
		}
		t.Fatal("existing set accepted")
	}
	count := 0
	if err = VisitStarted(parent, func(Started) (bool, error) { count++; return false, nil }, true); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("registered refused target", count)
	}
}

func TestLifecycleRegistryFailurePreventsComplete(t *testing.T) {
	// QL55: a failed ownership update must not leave a completion marker.
	run := t.TempDir()
	set := filepath.Join(t.TempDir(), "set")
	w, err := CreateStarted(run, lifecycleGrade, set, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, f := range []struct{ name, data string }{{"facts.json", `{"part":"facts"}`}, {"outcomes.json", `{"part":"outcomes","outcomes":[]}`}} {
		if err = w.Write(f.name, []byte(f.data), NoTraffic); err != nil {
			t.Fatal(err)
		}
	}
	writeLifecycle(t, filepath.Join(run, StartedFile), "invalid list")
	if _, err = w.Complete(); err == nil {
		t.Fatal("completed despite failed registry")
	}
	assertNoComplete(t, set)
	if !w.Unusable() {
		t.Fatal("failed writer remained usable")
	}
}

func TestLifecycleDeleteIsNotRecursive(t *testing.T) {
	// QL25: a foreign name appearing after validation survives deletion.
	set, _ := lifecycleSet(t)
	d, err := InspectDeletion(set)
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(set, "foreign")
	if err = os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	writeLifecycle(t, filepath.Join(foreign, "kept"), "foreign bytes")
	if err = d.Remove(); err == nil {
		t.Fatal("removed directory containing a foreign name")
	}
	data, err := os.ReadFile(filepath.Join(foreign, "kept"))
	if err != nil || string(data) != "foreign bytes" {
		t.Fatal(string(data), err)
	}
}
