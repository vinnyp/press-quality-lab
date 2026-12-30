package collectionkit

import (
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

var kitBuildDirectory string
var kitBuilds sync.Map

type kitBuild struct {
	once sync.Once
	path string
}

func TestMain(m *testing.M) {
	var err error
	kitBuildDirectory, err = os.MkdirTemp("", "collectionkit-builds-*")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	if err := os.RemoveAll(kitBuildDirectory); err != nil {
		panic(err)
	}
	os.Exit(code)
}

// Normal builds are immutable and shared only inside this test process. Each
// caller still gets its own copy; overlay builds retain their separate boundary.
func kitBuildSubject(t *testing.T, pkg, tag, destination string) {
	t.Helper()
	if pkg != "testdata/collection-subject" {
		t.Fatal("unexpected fixture package", pkg)
	}
	value, _ := kitBuilds.LoadOrStore(tag, &kitBuild{})
	build, ok := value.(*kitBuild)
	if !ok {
		t.Fatal("invalid build cache entry")
	}
	build.once.Do(func() {
		path := filepath.Join(kitBuildDirectory, tag)
		suitebuild.Build(t, pkg, tag, path)
		build.path = path
	})
	if build.path == "" {
		t.Fatal("fixture build did not finish", tag)
	}
	info, err := os.Stat(build.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(destination, read(t, build.path), info.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
}

// Only independent outer cases use parallel scheduling; nested calls remain
// sequential inside a case and share its slot. Cleanup follows parallel children.
func kitRunner(t *testing.T, total int) func(string, func(*testing.T)) {
	t.Helper()
	slots := make(chan struct{}, min(4, runtime.GOMAXPROCS(0)))
	registered := 0
	var completed atomic.Int32
	t.Cleanup(func() {
		if registered != total || int(completed.Load()) != total {
			t.Errorf("evaluated %d of %d cases (%d registered)", completed.Load(), total, registered)
		}
		t.Logf("inventory: %d cases, %d evaluated, concurrency <= %d", total, completed.Load(), cap(slots))
	})
	return func(name string, run func(*testing.T)) {
		registered++
		kitRun(t, name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			run(t)
			completed.Add(1)
		})
	}
}
