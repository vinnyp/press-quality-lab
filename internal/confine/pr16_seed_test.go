package confine_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type seedWitness struct {
	t    *testing.T
	want []byte
	seen bool
	stop error
}

func (*seedWitness) Controls() (observe.Controls, error) {
	return observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, ConfinementApplied: true, SelfTestPassed: true, PrivateCopyUnchanged: true, KnownFastWithin: true, ReadCalibrationMoved: true}, nil
}
func (s *seedWitness) Observe(_ observe.Key, spec observe.Spec) (observe.Run, error) {
	data, err := os.ReadFile(filepath.Join(spec.HomePath, "data.json"))
	if err == nil {
		if !bytes.Equal(data, s.want) {
			s.t.Fatalf("copied re-pointed seed: %q want %q", data, s.want)
		}
		s.seen = true
		return observe.Run{}, s.stop
	}
	if !os.IsNotExist(err) {
		return observe.Run{}, err
	}
	output := []byte("Usage: subject\n")
	return observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: output, StdoutSeen: int64(len(output))}, nil
}

func TestPR16SeedRelink(t *testing.T) {
	// QA4, QS9: planning resolves a seed link once; argv, SEED_n and copied homes retain its target.
	for _, repoint := range []bool{false, true} {
		name := "Unchanged"
		if repoint {
			name = "Repointed"
		}
		t.Run(name, func(t *testing.T) {
			file, _ := gateSubject(t)
			root := filepath.Dir(file)
			seed := filepath.Join(root, "seed")
			canonicalSeed, err := filepath.EvalSymlinks(seed)
			if err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(root, "seed_alias")
			if err := os.Symlink(seed, alias); err != nil {
				t.Fatal(err)
			}
			decoy := filepath.Join(root, "decoy")
			if err := os.CopyFS(decoy, os.DirFS(seed)); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(decoy, "data.json"), []byte("decoy"), 0600); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			data = bytes.Replace(data, []byte(`"seed": "seed"`), []byte(`"seed": "seed_alias"`), 1)
			if !bytes.Contains(data, []byte(`"seed": "seed_alias"`)) {
				t.Fatal("seed fixture replacement missed")
			}
			converted, parseErr := subject.Parse(data)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			converted["subject_file_version"] = "1.5"
			for _, value := range requireFixtureType[strictjson.Array](t, converted["commands"]) {
				requireFixtureType[strictjson.Object](t, value)["changes_remote"] = false
			}
			data = strictjson.Write(converted)
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(seed, "data.json"))
			if err != nil {
				t.Fatal(err)
			}
			witness := &seedWitness{t: t, want: want, stop: errors.New("seed witness complete")}
			resolved := false
			d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, IDs: func() (int, int) { return 1000, 1000 }, Source: func(p grade.Planned, _ *throwaway.Workspace) (observe.Source, func() error, error) {
				if p.SeedDirectory != canonicalSeed {
					t.Fatalf("planned seed %q want %q", p.SeedDirectory, canonicalSeed)
				}
				if repoint {
					if err := os.Remove(alias); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(decoy, alias); err != nil {
						t.Fatal(err)
					}
				}
				resolver := confine.Resolver{Planned: p}
				for _, ch := range p.Plan.Checks {
					for _, comp := range decide.Computations(ch) {
						argv, ok := comp["argv"].(strictjson.Array)
						if !ok {
							t.Fatal("argv is not an array")
						}
						if !bytes.Contains(strictjson.Write(argv), []byte("{SEED}")) {
							continue
						}
						inv, err := resolver.Resolve(observe.Key{"computation": argv}, observe.Spec{CheckID: ch.ID, CapturePaths: map[string]string{"first": "/scratch/first"}})
						if err != nil {
							t.Fatal(err)
						}
						sawArg := false
						for _, arg := range inv.Words {
							if strings.Contains(arg, canonicalSeed) {
								sawArg = true
							}
							if strings.Contains(arg, decoy) {
								t.Fatalf("decoy argv %v", inv.Words)
							}
						}
						if !sawArg || len(inv.Paths.Seed) == 0 {
							t.Fatalf("seed absent from computation %+v", inv)
						}
						for _, path := range inv.Paths.Seed {
							if !strings.HasPrefix(path, canonicalSeed+string(os.PathSeparator)) {
								t.Fatalf("seed parameter %s", path)
							}
						}
						resolved = true
					}
				}
				return witness, func() error { return nil }, nil
			}}
			code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, io.Discard)
			if code != 70 || err == nil || !strings.Contains(err.Error(), witness.stop.Error()) || !witness.seen || !resolved {
				t.Fatalf("grade %d %v seen %v resolved %v", code, err, witness.seen, resolved)
			}
		})
	}
}
