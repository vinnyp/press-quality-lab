//go:build scripted

package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"

	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestAnchorPublishedStanding(t *testing.T) {
	// QE22/QE23: an anchor describes only the baseline it successfully publishes.
	for _, stage := range []string{"Success", "Cleanup", "Prepare", "Record", "Publish", "Refused"} {
		t.Run(stage, func(t *testing.T) {
			o, d, root := scriptedAnchorFixture(t)
			if code, err := Run(o, d, io.Discard); code != 0 || err != nil {
				t.Fatal("seed anchor", code, err)
			}
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			prior, err := store.ReadBaseline(root, canonical)
			if err != nil {
				t.Fatal(err)
			}
			earlierProbeBaseline(prior)
			prior["baseline_version"], prior["spec_version"], prior["created_at"] = "1.0", "1.0", "2026-11-29T12:00:01Z"
			delete(prior, "standings")
			delete(prior, "lane")
			delete(prior, "live_preimages")
			storeFixture(t, root, canonical, prior)
			if stage == "Prepare" {
				d.StoreRoot = func() (string, error) { return "", errors.New("injected prepare") }
			}
			if stage == "Record" {
				d.Write = func(store.Record) error { return errors.New("injected record") }
			}
			if stage == "Publish" {
				d.Write = func(store.Record) error {
					temps, err := filepath.Glob(filepath.Join(root, "*", ".baseline-*"))
					if err != nil || len(temps) != 1 {
						t.Fatal(temps, err)
					}
					raw, err := os.ReadFile(temps[0])
					if err != nil {
						t.Fatal(err)
					}
					return os.Mkdir(filepath.Join(filepath.Dir(temps[0]), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(raw))), 0700)
				}
			}
			if stage == "Cleanup" {
				d.Write = func(store.Record) error {
					temps, err := filepath.Glob(filepath.Join(root, "*", ".baseline-*"))
					if err != nil || len(temps) != 1 {
						t.Fatal(temps, err)
					}
					raw, err := os.ReadFile(temps[0])
					if err != nil {
						t.Fatal(err)
					}
					// Keep publication readable while denying temporary-file cleanup.
					dest := filepath.Join(filepath.Dir(temps[0]), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(raw)))
					if err := os.Link(temps[0], dest); err != nil {
						t.Fatal(err)
					}
					parent := filepath.Dir(temps[0])
					t.Cleanup(func() {
						if err := os.Chmod(parent, 0700); err != nil {
							t.Error(err)
						}
					})
					return os.Chmod(parent, 0500)
				}
			}
			if stage == "Refused" {
				o.Scope = []string{"steering"}
			}
			var result Result
			d.Result = &result
			var out, diagnostic bytes.Buffer
			d.Stderr = &diagnostic
			code, err := Run(o, d, &out)
			if stage == "Cleanup" {
				dirs, globErr := filepath.Glob(filepath.Join(root, "*"))
				if globErr != nil || len(dirs) != 1 {
					t.Fatal(dirs, globErr)
				}
				if chmodErr := os.Chmod(dirs[0], 0700); chmodErr != nil {
					t.Fatal(chmodErr)
				}
			}
			if stage == "Success" || stage == "Cleanup" {
				if stage == "Success" && (code != 0 || err != nil) {
					t.Fatal(code, err)
				}
				if stage == "Cleanup" && (code != 70 || err == nil || !strings.Contains(diagnostic.String(), "new baseline is in use")) {
					t.Fatal(code, err, diagnostic.String())
				}
				if result.BaselineStanding != "flagged" || result.Report()["baseline_standing"] != "flagged" || !strings.Contains(out.String(), "Baseline: flagged.") {
					t.Fatal(code, err, result, out.String())
				}
				saved, err := store.ReadBaseline(root, canonical)
				if err != nil || saved["baseline_version"] != kitpath.Version {
					t.Fatal(saved, err)
				}
			} else {
				if stage != "Refused" && (code != 70 || err == nil) {
					t.Fatal(code, err)
				}
				if result.BaselineStanding != "" || result.Report()["baseline_standing"] != nil || len(result.WithdrawalNote) != 0 || strings.Contains(out.String(), "Baseline:") {
					t.Fatal(result, out.String())
				}
				// Verify no replacement baseline was published; the deliberate obstruction is a directory.
				files, err := filepath.Glob(filepath.Join(root, "*", "baselines", "*.json"))
				if err != nil {
					t.Fatal(err)
				}
				for _, file := range files {
					info, err := os.Stat(file)
					if err != nil {
						t.Fatal(err)
					}
					if info.IsDir() {
						continue
					}
					raw, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}
					v, rule := store.ParseBaseline(raw)
					if rule != "" {
						t.Fatal(rule)
					}
					if v["created_at"] != "2026-11-29T12:00:00Z" && v["created_at"] != "2026-11-29T12:00:01Z" {
						t.Fatal("unexpected published baseline", v)
					}
				}
			}
		})
	}
}
