package recording

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writerFixture(t *testing.T) (*Writer, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "set")
	w, err := Create(path, false, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	return w, path
}

func assertNoComplete(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(path, "COMPLETE")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("COMPLETE present or unreadable: %v", err)
	}
}

func TestWriterPublication(t *testing.T) {
	// QL55: bytes are preserved, permissions private, outcomes precede COMPLETE.
	w, path := writerFixture(t)
	facts := []byte("{\"part\":\"facts\",\"origin\":\"https://api.example\"}\n")
	if err := w.Write("facts.json", facts, NoTraffic); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Complete(); err == nil || err.Error() != "recording outcomes missing" {
		t.Fatalf("missing outcomes: %v", err)
	}
	assertNoComplete(t, path)
	// A failed completion permanently prevents later publication.
	if !w.Unusable() {
		t.Fatal("failed completion did not poison set")
	}
	w, path = writerFixture(t)
	if err := w.Write("facts.json", facts, NoTraffic); err != nil {
		t.Fatal(err)
	}
	name := "exchanges/" + strings.Repeat("a", 64) + ".jsonl"
	exchange := []byte("{\"part\":\"exchange\",\"body\":\"pqlmasked00000001\"}\n")
	if err := w.Write(name, exchange, Confirmed(exchange, func() bool { return false })); err != nil {
		t.Fatal(err)
	}
	if err := w.Write("outcomes.json", []byte("{\"part\":\"outcomes\",\"outcomes\":[]}\n"), NoTraffic); err != nil {
		t.Fatal(err)
	}
	assertNoComplete(t, path)
	digest, err := w.Complete()
	if err != nil {
		t.Fatal(err)
	}
	// Independent QE2 calculation is pinned by a literal digest below.
	if digest != "30d8139edfb3971b11dbdbd367f02e550c64211236bc71d0ed470244283f8c9c" {
		t.Fatalf("digest %s", digest)
	}
	for _, file := range []string{"facts.json", name, "outcomes.json", "COMPLETE"} {
		info, err := os.Stat(filepath.Join(path, file))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("%s mode %o", file, info.Mode().Perm())
		}
	}
	for _, dir := range []string{path, filepath.Join(path, "exchanges")} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0700 {
			t.Fatalf("directory mode %o", info.Mode().Perm())
		}
	}
	got, err := os.ReadFile(filepath.Join(path, "facts.json"))
	if err != nil || !bytes.Equal(got, facts) {
		t.Fatalf("facts changed: %q %v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(path, "COMPLETE"))
	if err != nil || string(got) != digest+"\n" {
		t.Fatalf("marker: %q %v", got, err)
	}
	if err := w.Write("refusals.jsonl", nil, NoTraffic); !errors.Is(err, ErrUnusable) {
		t.Fatalf("write after COMPLETE: %v", err)
	}
}

func TestWriterFaults(t *testing.T) {
	// QL55: each fault discards the partial and prevents COMPLETE, even if a
	// caller tries again after the failure. Fault rows have a passing twin.
	for _, fault := range []string{"control", "scan", "short", "compare", "rename"} {
		t.Run(fault, func(t *testing.T) {
			w, path := writerFixture(t)
			scan := NoTraffic
			switch fault {
			case "scan":
				scan = Confirmed([]byte("safe"), func() bool { return true })
			case "short":
				w.write = func(f *os.File, b []byte) (int, error) { return f.Write(b[:len(b)-1]) }
			case "compare":
				w.beforeCompare = func(r *os.Root, name string) error { return r.WriteFile(name, []byte("changed"), 0600) }
			case "rename":
				w.beforeRename = func() error { return io.ErrClosedPipe }
			}
			err := w.Write("facts.json", []byte("safe"), scan)
			if fault == "control" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			switch fault {
			case "scan":
				if err == nil || err.Error() != "recording masking unconfirmed" {
					t.Fatalf("scan: %v", err)
				}
			case "short":
				if !errors.Is(err, io.ErrShortWrite) {
					t.Fatalf("short: %v", err)
				}
			case "compare":
				if err == nil || err.Error() != "recording read-back mismatch" {
					t.Fatalf("compare: %v", err)
				}
			case "rename":
				if !errors.Is(err, io.ErrClosedPipe) {
					t.Fatalf("rename: %v", err)
				}
			}
			files, e := os.ReadDir(path)
			if e != nil {
				t.Fatal(e)
			}
			if len(files) != 0 {
				t.Fatalf("fault kept files: %v", files)
			}
			if !w.Unusable() {
				t.Fatal("fault did not poison set")
			}
			if _, e = w.Complete(); !errors.Is(e, ErrUnusable) {
				t.Fatalf("complete after fault: %v", e)
			}
			assertNoComplete(t, path)
		})
	}
}

func TestWriterBound(t *testing.T) {
	// QL32: refusal bytes are separate; COMPLETE's bytes count in the set.
	w, path := writerFixture(t)
	w.limit = 100
	if err := w.Write("facts.json", bytes.Repeat([]byte{'x'}, 99), NoTraffic); err != nil {
		t.Fatal(err)
	}
	if err := w.Write("refusals.jsonl", bytes.Repeat([]byte{'x'}, 100), NoTraffic); err != nil {
		t.Fatal(err)
	}
	if err := w.Write("outcomes.json", []byte("x"), NoTraffic); !errors.Is(err, ErrBound) {
		t.Fatalf("bound: %v", err)
	}
	if !w.Unusable() {
		t.Fatal("bound did not poison set")
	}
	assertNoComplete(t, path)
	if _, err := os.Stat(filepath.Join(path, "outcomes.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("bound kept file: %v", err)
	}
}

func TestWriterFinalScan(t *testing.T) {
	for _, fault := range []string{"control", "scan", "changed", "changed-outcomes", "foreign", "link"} {
		t.Run(fault, func(t *testing.T) {
			w, path := writerFixture(t)
			hit := false
			scans := 0
			scan := Confirmed([]byte("safe"), func() bool { scans++; return hit })
			if err := w.Write("facts.json", []byte("safe"), scan); err != nil {
				t.Fatal(err)
			}
			if err := w.Write("outcomes.json", []byte("outcomes"), NoTraffic); err != nil {
				t.Fatal(err)
			}
			switch fault {
			case "scan":
				hit = true
			case "changed":
				if err := os.WriteFile(filepath.Join(path, "facts.json"), []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			case "changed-outcomes":
				if err := os.WriteFile(filepath.Join(path, "outcomes.json"), []byte("Outcomes"), 0600); err != nil {
					t.Fatal(err)
				}
			case "foreign":
				if err := os.WriteFile(filepath.Join(path, "foreign"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "link":
				if err := os.Symlink("facts.json", filepath.Join(path, "foreign")); err != nil {
					t.Fatal(err)
				}
			}
			_, err := w.Complete()
			if fault == "control" {
				if err != nil {
					t.Fatal(err)
				}
				if scans != 2 {
					t.Fatalf("scans %d", scans)
				}
				return
			}
			want := map[string]string{"scan": "recording masking unconfirmed", "changed": "recording changed before completion", "changed-outcomes": "recording changed before completion", "foreign": "foreign recording entry", "link": "foreign recording entry"}[fault]
			if err == nil || err.Error() != want {
				t.Fatalf("got %v want %s", err, want)
			}
			assertNoComplete(t, path)
		})
	}
}

func TestRecordingLocation(t *testing.T) {
	// QL24: both synthetic facts are needed for the git exception; existing
	// empty directories and final symlinks are refused beside an absent twin.
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, facts := range [][2]bool{{false, false}, {false, true}, {true, false}, {true, true}} {
		path := filepath.Join(base, boolWord(facts[0])+"-"+boolWord(facts[1]))
		w, err := Create(path, facts[0], facts[1])
		if facts[0] && facts[1] {
			if err != nil {
				t.Fatal(err)
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
		} else if err == nil || err.Error() != "recording location inside git working tree" {
			t.Fatalf("facts %v: %v", facts, err)
		}
	}
	path := filepath.Join(t.TempDir(), "set")
	if err := CheckLocation(path, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := CheckLocation(path, false); err == nil || err.Error() != "recording location exists" {
		t.Fatalf("existing precheck: %v", err)
	}
	if w, err := Create(path, false, false); err == nil {
		if closeErr := w.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		t.Fatal("existing set accepted")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := CheckLocation(link, false); err == nil || err.Error() != "recording location exists" {
		t.Fatalf("link precheck: %v", err)
	}
	if w, err := Create(link, false, false); err == nil {
		if closeErr := w.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		t.Fatal("linked set accepted")
	}
}
func boolWord(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func TestWriterCompleteAndRefusalBounds(t *testing.T) {
	for _, limit := range []uint64{100, 101} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "set")
			w, err := Create(path, false, false, Config{SetLimit: limit})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := w.Close(); err != nil {
					t.Error(err)
				}
			}()
			if err := w.Write("facts.json", bytes.Repeat([]byte{'f'}, 34), NoTraffic); err != nil {
				t.Fatal(err)
			}
			if err := w.Write("refusals.jsonl", bytes.Repeat([]byte{'r'}, 100), NoTraffic); err != nil {
				t.Fatal(err)
			}
			if err := w.Write("outcomes.json", []byte("o"), NoTraffic); err != nil {
				t.Fatal(err)
			}
			_, err = w.Complete()
			if limit == 100 {
				if !errors.Is(err, ErrBound) {
					t.Fatalf("COMPLETE bound: %v", err)
				}
				assertNoComplete(t, path)
			} else if err != nil {
				t.Fatal("limit control", err)
			}
		})
	}
	w, _ := writerFixture(t)
	w.limit = 101
	if err := w.Write("facts.json", bytes.Repeat([]byte{'f'}, 34), NoTraffic); err != nil {
		t.Fatal(err)
	}
	if err := w.Write("refusals.jsonl", bytes.Repeat([]byte{'r'}, 100), NoTraffic); err != nil {
		t.Fatal(err)
	}
	if err := w.Write("outcomes.json", bytes.Repeat([]byte{'o'}, 66), NoTraffic); err != nil {
		t.Fatal("refusal bytes entered set bound", err)
	}
}

func TestWriterInputGuards(t *testing.T) {
	for _, kind := range []string{"control", "nil-scan", "name", "duplicate", "first", "last"} {
		t.Run(kind, func(t *testing.T) {
			w, path := writerFixture(t)
			name, data, scan := "facts.json", []byte("facts"), Scan(NoTraffic)
			want := ""
			wantFiles := ""
			switch kind {
			case "nil-scan":
				scan = nil
				want = "recording scan required"
			case "name":
				if err := w.Write(name, data, scan); err != nil {
					t.Fatal(err)
				}
				wantFiles = "facts.json"
				name = "foreign"
				want = "invalid recording file name"
			case "first":
				name = "outcomes.json"
				want = "recording facts must be first"
			case "duplicate":
				wantFiles = "facts.json"
				if err := w.Write(name, data, scan); err != nil {
					t.Fatal(err)
				}
				want = "recording file already written"
			case "last":
				wantFiles = "facts.json,outcomes.json"
				if err := w.Write(name, data, scan); err != nil {
					t.Fatal(err)
				}
				if err := w.Write("outcomes.json", []byte("outcomes"), scan); err != nil {
					t.Fatal(err)
				}
				name = "refusals.jsonl"
				want = "recording outcomes must be last"
			}
			err := w.Write(name, data, scan)
			if want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || err.Error() != want || !w.Unusable() {
				t.Fatalf("guard %s: %v unusable=%v", kind, err, w.Unusable())
			}
			entries, readErr := os.ReadDir(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if strings.Join(names, ",") != wantFiles {
				t.Fatalf("guard %s changed files: %v", kind, names)
			}
			assertNoComplete(t, path)
		})
	}
}

func TestRecordingLocationPhysicalParent(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "real", "deep")
	if err := os.MkdirAll(deep, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(deep, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	// Concatenation deliberately preserves link/.. for filesystem resolution.
	path := root + "/link/../set"
	got, err := ResolveTarget(path)
	real, resolveErr := filepath.EvalSymlinks(filepath.Join(root, "real"))
	if err != nil || resolveErr != nil || got != filepath.Join(real, "set") {
		t.Fatalf("physical location: %s %v %v", got, err, resolveErr)
	}
}

func TestRecordingTargetTrailingSeparator(t *testing.T) {
	root := t.TempDir()
	target := root + "/set/"
	w, err := Create(target, false, false)
	if err != nil {
		t.Fatal("creatable target with trailing separator", err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveTarget(target)
	if err != nil || resolved != filepath.Join(physical, "set") {
		t.Fatalf("resolved trailing separator: %s %v", resolved, err)
	}
}

func TestStartedWriterLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set")
	w, err := CreateStarted(t.TempDir(), lifecycleGrade, path, false, false, Config{SetLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := w.Close(); e != nil {
			t.Error(e)
		}
	}()
	if err := w.Write("facts.json", []byte("{}"), NoTraffic); !errors.Is(err, ErrBound) {
		t.Fatalf("started bound: %v", err)
	}
	assertNoComplete(t, path)
}

func TestRecordingTargetDanglingParent(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("absent", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ResolveTarget(root + "/link/set")
	if err != nil || got != physical+"/absent/set" {
		t.Fatalf("dangling parent: %q %v", got, err)
	}
}

func TestCreateApprovedTarget(t *testing.T) {
	root := t.TempDir()
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	approved := filepath.Join(physical, "set")
	alias := filepath.Join(root, "link")
	if err = os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	w, err := Create(filepath.Join(alias, "set"), false, false, Config{ApprovedTarget: approved})
	if err != nil {
		t.Fatal("control", err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err = os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(other, alias); err != nil {
		t.Fatal(err)
	}
	w, err = Create(filepath.Join(alias, "set"), false, false, Config{ApprovedTarget: approved})
	if err == nil {
		if e := w.Close(); e != nil {
			t.Error(e)
		}
		t.Fatal("changed approved target accepted")
	}
	if err.Error() != "recording_location" {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(other, "set")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created unapproved set", err)
	}
}
