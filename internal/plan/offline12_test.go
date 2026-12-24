//go:build scripted

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestOffline12Corpus(t *testing.T) {
	kit := filepath.Join("../../", kitpath.Active)
	paths, e := filepath.Glob(filepath.Join(kit, "cases/*/case.json"))
	if e != nil {
		t.Fatal(e)
	}
	pending := readCorpusPending(t, paths)
	checked, skipped, ran := 0, 0, 0
	defer func() {
		t.Logf("offline corpus: %d pending cases skipped; %d cases ran", skipped, ran)
		if ran == 0 {
			t.Log("zero offline cases evaluated")
		}
	}()
	for _, name := range paths {
		meta := liveJSON(t, name)
		if obj(meta["input"])["mode"] != "offline" || meta["kind"] != "judge-checked" {
			continue
		}
		checked++
		if pending[filepath.Base(filepath.Dir(name))] {
			skipped++
			continue
		}
		ran++
		t.Run(filepath.Base(filepath.Dir(name)), func(t *testing.T) {
			var c caseassembly.Case
			if e := caseassembly.Read(name, &c); e != nil {
				t.Fatal(e)
			}
			source := filepath.Dir(name)
			layout := caseassembly.Assemble(t, kit, source, c)
			s, e := subject.Parse(liveRead(t, filepath.Join(layout.Subject, c.Input.SubjectFile)))
			if e != nil {
				t.Fatal(e)
			}
			in := Input{Subject: s, Mode: OfflineMode, Files: map[string][]byte{}}
			for _, scope := range c.Input.Scope {
				in.Scopes = append(in.Scopes, rulebook.Scope(scope))
			}
			if seed, ok := s["seed"].(string); ok {
				base := filepath.Join(layout.Subject, seed)
				if e := filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if p == base {
						return nil
					}
					rel, e := filepath.Rel(base, p)
					if e != nil {
						return e
					}
					entry := Entry{Path: filepath.ToSlash(rel), Directory: d.IsDir()}
					if !d.IsDir() {
						entry.Data = liveRead(t, p)
					}
					in.Seed = append(in.Seed, entry)
					return nil
				}); e != nil {
					t.Fatal(e)
				}
			}
			base := filepath.Join(layout.Subject, "computations")
			if e := filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if !d.IsDir() {
					rel, e := filepath.Rel(layout.Subject, p)
					if e != nil {
						return e
					}
					in.Files[filepath.ToSlash(rel)] = liveRead(t, p)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			got, buildErr := Build(in)
			if buildErr != nil {
				t.Fatal(buildErr)
			}
			pre, required := Object{}, Object{}
			for _, ch := range got.Checks {
				pre[ch.ID] = ch.Preimage
				required[ch.ID] = ch.Required
			}
			liveDiff(t, "preimages", pre, liveJSON(t, filepath.Join(source, "preimages.json")))
			want := Object{}
			for _, v := range arr(liveJSON(t, filepath.Join(source, "input.json"))["required"]) {
				want[text(obj(v)["id"])] = v
			}
			liveDiff(t, "required", required, want)
		})
	}
	// Collection 1.3 adds the version 1.2 steering-ignored case and its 1.1 control.
	if checked != 146 {
		t.Fatalf("offline corpus: %d cases, want 146", checked)
	}
	t.Logf("compared %d migrated offline id and required sets", ran)
}
