package collectionkit

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

func TestCollectionKitExecutableModes(t *testing.T) {
	root := kitpath.Resolve(".", ".")
	active := filepath.Join(root, kitpath.Certified)
	kitRun(t, "ComputationShebangs", func(t *testing.T) {
		kits, err := os.ReadDir(filepath.Join(root, "docs/specs"))
		if err != nil {
			t.Fatal(err)
		}
		activeChecked := 0
		for _, kit := range kits {
			if !kit.IsDir() || !(strings.HasPrefix(kit.Name(), "conformance-collection-") || strings.HasPrefix(kit.Name(), "steering-collection-")) {
				continue
			}
			kitDir := filepath.Join(root, "docs/specs", kit.Name())
			computations, err := filepath.Glob(filepath.Join(kitDir, "subjects/*/computations"))
			if err != nil {
				t.Fatal(err)
			}
			for _, directory := range computations {
				err := filepath.WalkDir(directory, func(path string, _ fs.DirEntry, walkErr error) error {
					if walkErr != nil {
						return walkErr
					}
					info, err := os.Lstat(path)
					if err != nil || !info.Mode().IsRegular() {
						return err
					}
					content, err := os.ReadFile(path)
					if err != nil {
						return err
					}
					if bytes.HasPrefix(content, []byte("#!")) {
						if kitDir == active {
							activeChecked++
						}
						if info.Mode().Perm()&0100 == 0 {
							relative, err := filepath.Rel(root, path)
							if err != nil {
								return err
							}
							t.Errorf("%s: computation shebang rule requires owner execute bit", relative)
						}
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		if activeChecked == 0 {
			t.Fatal("computation shebang rule examined no scripts in the active kit")
		}
	})
	kitRun(t, "CopiedExecutables", func(t *testing.T) {
		source := filepath.Join(root, kitpath.Collection12Dir)
		compared := 0
		err := filepath.WalkDir(source, func(path string, _ fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
				return err
			}
			relative, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			copyPath := filepath.Join(active, relative)
			copyInfo, err := os.Lstat(copyPath)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			compared++
			if !copyInfo.Mode().IsRegular() || copyInfo.Mode().Perm()&0111 == 0 {
				t.Errorf("%s: copied executable rule requires an executable regular file", filepath.Join(kitpath.Certified, relative))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if compared == 0 {
			t.Fatal("copied executable rule compared no executable files")
		}
	})
}

// Kept here because the scripted gate also exercises this file on its own.
// A selected parent must evaluate every child it registers. In particular,
// -skip, SkipNow and Fatal before the end cannot silently shrink its inventory.
func kitRun(t *testing.T, name string, run func(*testing.T)) {
	t.Helper()
	invoked := false
	t.Run(name, func(t *testing.T) {
		invoked = true
		returned := false
		t.Cleanup(func() {
			if !returned || t.Skipped() {
				t.Error("case skipped or did not reach its end")
			}
		})
		run(t)
		returned = true
	})
	if !invoked {
		t.Errorf("case %s was not reached", name)
	}
}
