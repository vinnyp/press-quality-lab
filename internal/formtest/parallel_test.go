package formtest

import (
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// Only this package's tests share these builds. Exported fixture builders still
// return private binaries to callers that may deliberately alter them.
var offlineBuilds sync.Map
var offlineBuildDir string

type offlineBuild struct {
	once sync.Once
	path string
}

func TestMain(m *testing.M) {
	var err error
	offlineBuildDir, err = os.MkdirTemp("", "formtest-builds-*")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	if err := os.RemoveAll(offlineBuildDir); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func sharedOffline(t *testing.T, form string) string {
	t.Helper()
	// A cache hit never bypasses the audit, including its source digests.
	if err := CheckOfflineAudit(offlineSource(t)); err != nil {
		t.Fatal(err)
	}
	value, _ := offlineBuilds.LoadOrStore(form, &offlineBuild{})
	build, ok := value.(*offlineBuild)
	if !ok {
		t.Fatal("shared offline build has the wrong type", form)
	}
	build.once.Do(func() {
		binary := BuildOffline(t, form)
		info, err := os.Stat(binary)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(offlineBuildDir, form)
		if err := testexecfile.WriteFile(path, read(t, binary), info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
		build.path = path
	})
	if build.path == "" {
		t.Fatal("shared offline build did not finish", form)
	}
	return build.path
}

// formRunner preserves the test tree while bounding active independent cases.
// Timing and process-observation cases pass parallel=false and remain serial.
// Cleanup runs after parallel children, so skipped or unreached cases cannot
// quietly reduce the inventory, including when -run selects only some cases.
func formRunner(t *testing.T, total int) func(string, bool, func(*testing.T)) {
	t.Helper()
	slots := make(chan struct{}, min(4, runtime.GOMAXPROCS(0)))
	var completed atomic.Int32
	registered := 0
	t.Cleanup(func() {
		if registered != total || int(completed.Load()) != total {
			t.Errorf("evaluated %d of %d cases (%d registered)", completed.Load(), total, registered)
		}
		t.Logf("inventory: %d cases, %d evaluated, concurrency <= %d", total, completed.Load(), cap(slots))
	})
	return func(name string, parallel bool, run func(*testing.T)) {
		registered++
		t.Run(name, func(t *testing.T) {
			if parallel {
				t.Parallel()
				slots <- struct{}{}
				defer func() { <-slots }()
			}
			returned := false
			t.Cleanup(func() {
				if !returned || t.Skipped() {
					t.Error("case skipped or did not reach its end")
					return
				}
				completed.Add(1)
			})
			run(t)
			returned = true
		})
	}
}
