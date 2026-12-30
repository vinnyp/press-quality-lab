package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

// Cache only ordinary builds. Each caller gets an independent executable so
// tests that overwrite, remove or stage a copy cannot affect another grade.
var packageBuilds sync.Map
var packageBuildRoot string

type packageBuild struct {
	err  error
	once sync.Once
	path string
}

func CachedPackageBuild(t testing.TB, pkg, tags, out string) {
	t.Helper()
	cachedTestBuild(t, pkg, tags, out, nil)
}

// CachedPackageBuildEnv pins settings for a build without changing the test process.
func CachedPackageBuildEnv(t testing.TB, pkg, tags, out string, env []string) {
	t.Helper()
	cachedTestBuild(t, pkg, tags, out, env)
}

func cachedTestBuild(t testing.TB, pkg, tags, out string, env []string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate package build root")
	}
	root := filepath.Join(filepath.Dir(file), "../..")
	if env == nil {
		env = os.Environ()
	}
	// These are the inputs to the Go compiler. Test-owned homes, credentials and
	// fixture paths do not change the executable. Last environment entry wins.
	settings := map[string]string{}
	for _, entry := range env {
		key, value, found := strings.Cut(entry, "=")
		if found {
			settings[key] = value
		}
	}
	key := pkg + "\x00" + tags
	for _, name := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GOTOOLCHAIN", "GOAMD64", "GOARM64"} {
		key += "\x00" + name + "=" + settings[name]
	}
	if settings["PQL_SUITE_PROVENANCE_DIR"] != "" {
		suitebuild.BuildAt(t, root, pkg, tags, out, env)
		return
	}
	value, _ := packageBuilds.LoadOrStore(key, &packageBuild{})
	build, ok := value.(*packageBuild)
	if !ok {
		t.Fatal("package build cache has wrong type")
	}
	build.once.Do(func() {
		path := filepath.Join(packageBuildRoot, fmt.Sprintf("%x", sha256.Sum256([]byte(key))))
		suitebuild.BuildAt(t, root, pkg, tags, path, env)
		build.path = path
	})
	if build.path == "" {
		t.Fatal("package build did not finish")
	}
	data, err := os.ReadFile(build.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(out, data, 0700); err != nil {
		t.Fatal(err)
	}
}

// CompleteGradeRunner keeps the complete test tree and accounts for every case after
// parallel children finish. Serial rows never enter the parallel worker pool.
func CompleteGradeRunner(t *testing.T, total int) func(string, bool, func(*testing.T)) {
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

// CachedCompileTest reuses one package test executable for worker processes.
// Each worker still receives its own copy and runs its full requested test.
func CachedCompileTest(root, pkg, tags, out string, env []string) error {
	if env == nil {
		env = os.Environ()
	}
	key := "test\x00" + root + "\x00" + pkg + "\x00" + tags
	settings := map[string]string{}
	for _, entry := range env {
		if name, value, ok := strings.Cut(entry, "="); ok {
			settings[name] = value
		}
	}
	for _, name := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GOTOOLCHAIN"} {
		key += "\x00" + name + "=" + settings[name]
	}
	if settings["PQL_SUITE_PROVENANCE_DIR"] != "" {
		return suitebuild.CompileTest(root, pkg, tags, out, env)
	}
	value, _ := packageBuilds.LoadOrStore(key, &packageBuild{})
	build, ok := value.(*packageBuild)
	if !ok {
		return fmt.Errorf("package test cache has wrong type")
	}
	build.once.Do(func() {
		path := filepath.Join(packageBuildRoot, fmt.Sprintf("%x.test", sha256.Sum256([]byte(key))))
		build.err = suitebuild.CompileTest(root, pkg, tags, path, env)
		if build.err == nil {
			build.path = path
		}
	})
	if build.err != nil {
		return build.err
	}
	data, err := os.ReadFile(build.path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
		return err
	}
	return testexecfile.WriteFile(out, data, 0700)
}
