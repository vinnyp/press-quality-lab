package recording

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestRecoveryBoundaries(t *testing.T) {
	for _, row := range []string{"control", "publicparent", "linkedparent", "active", "brokenlist", "brokenset", "linkedset", "unreadableset", "completed", "mismatched", "remembered", "partiallink"} {
		t.Run(row, func(t *testing.T) {
			parent := t.TempDir()
			if err := os.Chmod(parent, 0700); err != nil {
				t.Fatal(err)
			}
			run := filepath.Join(parent, "pql-run-recovery")
			if err := os.Mkdir(run, 0700); err != nil {
				t.Fatal(err)
			}
			set := filepath.Join(t.TempDir(), "set")
			w, err := CreateStarted(run, lifecycleGrade, set, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			partial := filepath.Join(set, "facts.json.partial")
			writeLifecycle(t, partial, "pending")
			switch row {
			case "publicparent":
				if err = os.Chmod(parent, 0777); err != nil {
					t.Fatal(err)
				}
			case "linkedparent":
				link := filepath.Join(t.TempDir(), "link")
				if err = os.Symlink(parent, link); err != nil {
					t.Fatal(err)
				}
				parent = link
			case "active":
				start, e := throwaway.ProcessStart(os.Getpid())
				if e != nil {
					t.Fatal(e)
				}
				writeLifecycle(t, filepath.Join(run, "process.json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"start_time":"`+start+`"}`)
			case "brokenlist":
				bad := filepath.Join(parent, "pql-run-bad")
				if err = os.Mkdir(bad, 0700); err != nil {
					t.Fatal(err)
				}
				writeLifecycle(t, filepath.Join(bad, StartedFile), "invalid")
			case "brokenset":
				bad := filepath.Join(t.TempDir(), "file")
				writeLifecycle(t, bad, "file")
				if err = Track(run, bad, lifecycleGrade); err != nil {
					t.Fatal(err)
				}
				// Visit the broken entry first: stopping silently must leave the good
				// set's partial behind and fail this row's cleanup assertion.
				writeLifecycle(t, filepath.Join(run, StartedFile), "[{\"directory\":"+strconv.Quote(bad)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"},{\"directory\":"+strconv.Quote(set)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"}]")
			case "linkedset":
				bad := filepath.Join(t.TempDir(), "link")
				if err = os.Symlink(set, bad); err != nil {
					t.Fatal(err)
				}
				if err = Track(run, bad, lifecycleGrade); err != nil {
					t.Fatal(err)
				}
				// Visit the broken entry first: stopping silently must leave the good
				// set's partial behind and fail this row's cleanup assertion.
				writeLifecycle(t, filepath.Join(run, StartedFile), "[{\"directory\":"+strconv.Quote(bad)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"},{\"directory\":"+strconv.Quote(set)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"}]")
			case "unreadableset":
				if os.Geteuid() == 0 {
					t.Skip("permission refusal requires unprivileged user")
				}
				bad := t.TempDir()
				if err = Track(run, bad, lifecycleGrade); err != nil {
					t.Fatal(err)
				}
				// Visit the broken entry first: stopping silently must leave the good
				// set's partial behind and fail this row's cleanup assertion.
				writeLifecycle(t, filepath.Join(run, StartedFile), "[{\"directory\":"+strconv.Quote(bad)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"},{\"directory\":"+strconv.Quote(set)+",\"grade_id\":"+strconv.Quote(lifecycleGrade)+"}]")
				if err = os.Chmod(bad, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if e := os.Chmod(bad, 0700); e != nil {
						t.Error(e)
					}
				})
			case "completed", "mismatched", "remembered":
				digest := strings.Repeat("b", 64)
				if err = RememberDigest(run, set, digest); err != nil {
					t.Fatal(err)
				}
				if row == "completed" {
					writeLifecycle(t, filepath.Join(set, "COMPLETE"), digest+"\n")
				}
				if row == "mismatched" {
					writeLifecycle(t, filepath.Join(set, "COMPLETE"), strings.Repeat("c", 64)+"\n")
				}
			case "partiallink":
				if err = os.Remove(partial); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink("absent", partial); err != nil {
					t.Fatal(err)
				}
			}
			var report bytes.Buffer
			if err = Recover(parent, &report); err != nil {
				t.Fatalf("recovery aborted: %v", err)
			}
			_, err = os.Lstat(partial)
			preserve := row == "publicparent" || row == "linkedparent" || row == "active" || row == "completed" || row == "partiallink"
			if preserve && err != nil {
				t.Fatalf("protected partial removed: %v", err)
			}
			if !preserve && !os.IsNotExist(err) {
				t.Fatalf("stale partial remains: %v", err)
			}
			if row == "partiallink" && !strings.HasPrefix(report.String(), "Unusable recording set ") {
				t.Fatalf("partial link was inspected: %s", &report)
			}
			if row == "active" || row == "completed" {
				if report.Len() != 0 {
					t.Fatalf("healthy run reported: %s", &report)
				}
			} else if report.Len() == 0 {
				t.Fatal("problem not reported")
			}
		})
	}
}

func TestRecoveryVanishingRun(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pql-run-a", "pql-run-b", "pql-run-c"} {
		run := filepath.Join(parent, name)
		if err := os.Mkdir(run, 0700); err != nil {
			t.Fatal(err)
		}
		if err := Track(run, filepath.Join(parent, name+"set"), lifecycleGrade); err != nil {
			t.Fatal(err)
		}
	}
	var report bytes.Buffer
	visits := 0
	err := VisitStarted(parent, func(s Started) (bool, error) {
		visits++
		if visits == 1 {
			gone := filepath.Join(parent, "pql-run-b")
			if e := os.Remove(filepath.Join(gone, StartedFile)); e != nil {
				t.Fatal(e)
			}
			if e := os.Remove(gone); e != nil {
				t.Fatal(e)
			}
		}
		return false, nil
	}, true, &report)
	if err != nil || visits != 2 {
		t.Fatalf("vanishing run aborted visit: %d %v", visits, err)
	}
	if !strings.Contains(report.String(), "pql-run-b") {
		t.Fatalf("vanished run not reported: %s", &report)
	}
}

func TestRecoverySafeDiagnostic(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(parent, "pql-run-report")
	if err := os.Mkdir(run, 0700); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(parent, "missing\x1b[2J\nset")
	if err := Track(run, directory, lifecycleGrade); err != nil {
		t.Fatal(err)
	}
	var report bytes.Buffer
	if err := Recover(parent, &report); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(report.String(), '\x1b') || strings.Count(report.String(), "\n") != 1 {
		t.Fatalf("unsafe diagnostic: %q", report.String())
	}
	if !strings.Contains(report.String(), "Unusable recording set") {
		t.Fatalf("missing diagnostic: %q", report.String())
	}
}
