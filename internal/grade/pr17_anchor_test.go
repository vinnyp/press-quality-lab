package grade

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func scriptedAnchorFixture(t *testing.T) (Options, Dependencies, string) {
	t.Helper()
	const kit = "../../" + kitpath.Current
	path := anchorSubject(t, kit, "case-069")
	passingKnownGood(t, path)
	root := filepath.Join(t.TempDir(), "store")
	deps := Dependencies{OfflineApproval: func(Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return root, nil }, StoreRoot: func() (string, error) { return root, nil }, Now: func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }, IDs: func() (int, int) { return 1000, 1000 }, Source: func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return statedAnchorSource(t, nil), func() error { return nil }, nil
	}}
	return Options{SubjectFile: path, Scope: []string{"conformance"}, Anchor: true}, deps, root
}
func TestPR17Anchor(t *testing.T) {
	// QE4, QE1, QE5, QE17, N7: the real judge anchors real-tier evidence collected from stated observations.
	o, d, root := scriptedAnchorFixture(t)
	for _, stamp := range []string{"2026-11-29T12:00:00Z", "2026-11-29T12:00:01Z"} {
		code, err := Run(o, d, io.Discard)
		if code != 0 || err != nil {
			t.Fatal(code, err)
		}
		canonical, err := filepath.EvalSymlinks(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := store.ReadBaseline(root, canonical)
		if err != nil {
			t.Fatal(err)
		}
		if doc["created_at"] != stamp || doc["baseline_version"] != "2.0" || doc["spec_version"] != "2.0" || doc["rulebook_version"] != "1.1" {
			t.Fatal(doc)
		}
		subjectBytes, err := os.ReadFile(o.SubjectFile)
		if err != nil {
			t.Fatal(err)
		}
		if doc["subject_file_digest"] != fmt.Sprintf("%x", sha256.Sum256(subjectBytes)) || doc["subject_file_path"] != canonical {
			t.Fatal("subject identity", doc)
		}
		leftovers, err := filepath.Glob(filepath.Join(root, "*", ".baseline-*"))
		if err != nil || len(leftovers) != 0 {
			t.Fatal("temporary baseline after successful link", leftovers, err)
		}
		if len(subjectObject(doc["preimages"])) == 0 {
			t.Fatal("no exported preimages")
		}
		if export := os.Getenv("PQL_BASELINE_EXPORTS"); export != "" {
			published := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(strictjson.Write(doc))))
			data, err := os.ReadFile(published)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(export, "TestPR17Anchor_"+strings.ReplaceAll(stamp, ":", "_")+".json"), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
