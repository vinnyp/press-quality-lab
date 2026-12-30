package grade

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoredSeedDeclarations(t *testing.T) {
	// QE2, QS4, QE17: digests describe the actual snapshot, including null seed.
	for _, name := range []string{"Seed", "NoSeed", "Placeholder", "EmptySeed"} {
		t.Run(name, func(t *testing.T) {
			o, d, _ := fixture(t)
			data := []byte(localSubject)
			var seed any
			if name == "Seed" || name == "EmptySeed" {
				dir := filepath.Join(filepath.Dir(o.SubjectFile), "seed")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				content := []byte("seed bytes\n")
				if err := os.WriteFile(filepath.Join(dir, "state"), content, 0600); err != nil {
					t.Fatal(err)
				}
				if name == "EmptySeed" {
					if err := os.Remove(filepath.Join(dir, "state")); err != nil {
						t.Fatal(err)
					}
				}
				// QE2: sorted [relative path, kind, content digest] entries, canonical JSON.
				entries := fmt.Sprintf(`[["state","file","%x"]]`, sha256.Sum256(content))
				seed = fmt.Sprintf("%x", sha256.Sum256([]byte(entries)))
				if name == "EmptySeed" {
					seed = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
				}
				data = []byte(strings.Replace(localSubject, `"seed":null`, `"seed":"seed"`, 1))
				if err := os.WriteFile(o.SubjectFile, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if name == "Placeholder" {
				data = []byte(strings.Replace(localSubject, `"seed":null`, `"seed":{"placeholder":"Declare seed"}`, 1))
				if err := os.WriteFile(o.SubjectFile, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			root := filepath.Join(t.TempDir(), "store")
			d.Write = nil
			d.StoreRoot = func() (string, error) { return root, nil }
			if code, err := Run(o, d, io.Discard); code != 4 || err != nil {
				t.Fatalf("%d %v", code, err)
			}
			paths, err := filepath.Glob(filepath.Join(root, "*", "*.json"))
			if err != nil || len(paths) != 1 {
				t.Fatal(paths, err)
			}
			b, err := os.ReadFile(paths[0])
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Fatal(err)
			}
			for field, want := range map[string]any{
				"subject_file_digest": fmt.Sprintf("%x", sha256.Sum256(data)),
				"binary_digest":       fmt.Sprintf("%x", sha256.Sum256([]byte("synthetic"))),
				"seed_digest":         seed,
			} {
				got, present := doc[field]
				if !present || got != want {
					t.Errorf("%s: %v want %v (present %v)", field, got, want, present)
				}
			}
		})
	}
}

// QL26 QS5: the live plan and records in both API modes keep an unfilled seed null.
func TestStoredUnfilledSeedAPIModes(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, placeholder := range []bool{false, true} {
			t.Run(string(mode)+map[bool]string{false: "_absent", true: "_placeholder"}[placeholder], func(t *testing.T) {
				o, d, _ := frontFixture(t)
				if placeholder {
					raw, err := os.ReadFile(o.SubjectFile)
					if err != nil {
						t.Fatal(err)
					}
					raw = []byte(strings.Replace(string(raw), `"seed":null`, `"seed":{"placeholder":"Declare seed"}`, 1))
					if err := os.WriteFile(o.SubjectFile, raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
				var saved store.Record
				d.Write = func(r store.Record) error { saved = r; return nil }
				if mode == plan.LiveMode {
					doc, approval := frontPlan(t, o, d)
					digests := subjectObject(doc["digests"])
					if value, present := digests["seed"]; !present || value != nil {
						t.Fatalf("plan seed=%v present=%v", value, present)
					}
					o.PlanOnly, o.Approve = false, approval
					d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
						return endingLiveSource{&testRelayEnd{errors.New("synthetic relay end")}}, func() error { return nil }, nil
					}
				} else {
					o.Mode, o.PlanOnly, o.ReplayFrom = mode, false, filepath.Join(t.TempDir(), "set")
					if err := os.Mkdir(o.ReplayFrom, 0700); err != nil {
						t.Fatal(err)
					}
					d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return &ReplaySet{Unusable: "missing COMPLETE"}, nil }
				}
				code, err := Run(o, d, io.Discard)
				if saved.JudgeInput == nil {
					t.Fatalf("no record: code=%d err=%v", code, err)
				}
				if value, present := saved.Document()["seed_digest"]; !present || value != nil {
					t.Fatalf("record seed=%v present=%v", value, present)
				}
			})
		}
	}
}
