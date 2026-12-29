package main

import (
	"bytes"
	"crypto/sha1" // Git's blob object format.
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// processEnvironment is the single QR10 environment for builds and test processes.
func processEnvironment(caller []string) []string {
	env := passEnvironment(caller, "PATH", "HOME", "TMPDIR")
	return append(env, "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly -buildvcs=true", "CGO_ENABLED=0", "UV_OFFLINE=1", "UV_NO_CONFIG=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
}
func passEnvironment(caller []string, keys ...string) []string {
	var env []string
	for _, key := range keys {
		for i := len(caller) - 1; i >= 0; i-- {
			if strings.HasPrefix(caller[i], key+"=") {
				env = append(env, caller[i])
				break
			}
		}
	}
	return env
}
func gitOutput(root string, caller []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(passEnvironment(caller, "PATH", "HOME"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1")
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return data, nil
}
func goVersion(root string, caller []string) (string, error) {
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = root
	cmd.Env = processEnvironment(caller)
	data, err := cmd.Output()
	return strings.TrimSpace(string(data)), err
}

type checkResult struct {
	Name    string
	Passed  bool
	Problem string
}
type testResult struct {
	ID, Result  string
	PassingRuns int
}

// outcome retains preflight evidence for the later execution and log writer.
type outcome struct {
	Manifest                                                       manifest
	Checks                                                         []checkResult
	Tests                                                          []testResult
	TestedCommit, ManifestSHA256, SubjectSHA256, ComputationSHA256 string
	TreeClean                                                      bool
}
type dependencies struct {
	Version func(string, []string) (string, error)
	Render  func(string, bool) ([]byte, error)
}

func defaultDependencies() dependencies { return dependencies{goVersion, renderProfile} }
func (o *outcome) check(name string, err error) bool {
	c := checkResult{Name: name, Passed: err == nil}
	if err != nil {
		c.Problem = err.Error()
	}
	o.Checks = append(o.Checks, c)
	return err == nil
}
func manifestResults(data []byte) []testResult {
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 8, NumberChars: len(data), ExponentDigits: len(data)}, nil)
	if !ok {
		return nil
	}
	o, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	tests, ok := o["tests"].(strictjson.Array)
	if !ok {
		return nil
	}
	var results []testResult
	for _, v := range tests {
		if t, ok := v.(strictjson.Object); ok {
			id, validID := t["id"].(string)
			if !validID {
				id = ""
			}
			results = append(results, testResult{ID: id, Result: "not_evaluated"})
		}
	}
	return results
}

// preflight refuses to start on a pin failure; other failures are retained as checks.
// No build, test, output directory or log is created here.
func preflight(root string, scale int, caller []string, deps dependencies) (o outcome, startErr error) {
	pin, err := os.ReadFile(filepath.Join(root, ".go-version"))
	if err != nil {
		return o, fmt.Errorf("pin: %w", err)
	}
	version, err := deps.Version(root, caller)
	if err != nil || version != "go"+strings.TrimSpace(string(pin)) {
		return o, fmt.Errorf("pin: Go version mismatch or unavailable")
	}
	data, err := os.ReadFile(filepath.Join(root, kitpath.Certified, "suite/manifest.json"))
	if err != nil {
		o.check("manifest", err)
		return o, nil
	}
	o.ManifestSHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	o.Tests = manifestResults(data)
	m, err := parseManifest(data, scale)
	if err == nil {
		err = packageDirectories(root, m)
	}
	o.Manifest = m
	if !o.check("manifest", err) {
		return o, nil
	}
	if !o.check("module_root", moduleRootCheck(root)) {
		return o, nil
	}
	commit, err := gitOutput(root, caller, "rev-parse", "HEAD")
	if err == nil {
		o.TestedCommit = strings.TrimSpace(string(commit))
		err = treeCheck(root, caller, m.TestedPaths, o.TestedCommit)
	}
	if !o.check("tree", err) {
		return o, nil
	}
	o.TreeClean = true
	for _, variant := range []struct {
		name, want  string
		computation bool
	}{{"subject", standing.SubjectProfileSHA256, false}, {"computation", standing.ComputationProfileSHA256, true}} {
		profile, err := deps.Render(root, variant.computation)
		digest := fmt.Sprintf("%x", sha256.Sum256(profile))
		if variant.computation {
			o.ComputationSHA256 = digest
		} else {
			o.SubjectSHA256 = digest
		}
		if err == nil && digest != variant.want {
			err = fmt.Errorf("profile digest mismatch")
		}
		if !o.check(variant.name+"_profile", err) {
			return o, nil
		}
	}
	return o, nil
}
func packageDirectories(root string, m manifest) error {
	packages := []string{}
	for _, test := range m.Tests {
		packages = append(packages, test.Package)
	}
	for _, pkg := range packages {
		current := root
		for _, part := range strings.Split(pkg, "/") {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("manifest: package is not a directory")
			}
		}
	}
	return nil
}

func moduleRootCheck(root string) error {
	for _, name := range []string{"go.work", "go.work.sum", "vendor"} {
		_, err := os.Lstat(filepath.Join(root, name))
		if !os.IsNotExist(err) {
			return fmt.Errorf("module root contains or cannot inspect %s", name)
		}
	}
	return nil
}
func inScope(name string, paths []string) bool {
	for _, p := range append(append([]string(nil), paths...), "named/") {
		if name == strings.TrimSuffix(p, "/") || strings.HasPrefix(name, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
	}
	return false
}
func blobID(data []byte) string {
	sum := sha1.Sum(append([]byte(fmt.Sprintf("blob %d%c", len(data), byte(0))), data...))
	return fmt.Sprintf("%x", sum)
}
func treeCheck(root string, caller, paths []string, commit string) error {
	index, err := gitOutput(root, caller, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, entry := range bytes.Split(index, []byte{0}) {
		if len(entry) < 3 {
			continue
		}
		if inScope(string(entry[2:]), paths) && (entry[0] == 'S' || entry[0] >= 'a' && entry[0] <= 'z') {
			return fmt.Errorf("index flag: %s", entry[2:])
		}
	}
	tree, err := gitOutput(root, caller, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return err
	}
	want := map[string]string{}
	for _, entry := range bytes.Split(tree, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		header, name, ok := strings.Cut(string(entry), "\t")
		if !ok {
			return fmt.Errorf("invalid git tree")
		}
		if !inScope(name, paths) {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[1] != "blob" {
			return fmt.Errorf("unsupported tree entry: %s", name)
		}
		want[name] = fields[0] + ":" + fields[2]
	}
	got := map[string]string{}
	for _, p := range append(append([]string(nil), paths...), "named/") {
		base := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(p, "/")))
		if strings.HasSuffix(p, "/") {
			info, err := os.Lstat(base)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("tested subtree is not a directory: %s", p)
			}
		}
		// Refuse symlink ancestors rather than reading outside the checked tree.
		rel := strings.TrimSuffix(p, "/")
		parts := strings.Split(rel, "/")
		for i := 1; i < len(parts); i++ {
			info, err := os.Lstat(filepath.Join(root, filepath.Join(parts[:i]...)))
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("non-directory ancestor: %s", p)
			}
		}
		err := filepath.WalkDir(base, func(file string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			name, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			name = filepath.ToSlash(name)
			var data []byte
			switch {
			case d.Type().IsRegular():
				data, err = os.ReadFile(file)
			case d.Type()&os.ModeSymlink != 0:
				var target string
				target, err = os.Readlink(file)
				data = []byte(target)
			default:
				return fmt.Errorf("unsupported filesystem entry: %s", name)
			}
			if err != nil {
				return err
			}
			mode := "100644"
			info, err := d.Info()
			if err != nil {
				return err
			}
			if d.Type()&os.ModeSymlink != 0 {
				mode = "120000"
			} else if info.Mode().Perm()&0111 != 0 {
				mode = "100755"
			}
			got[name] = mode + ":" + blobID(data)
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(got) != len(want) {
		return fmt.Errorf("tree path set differs")
	}
	for name, digest := range got {
		if want[name] != digest {
			return fmt.Errorf("tree blob differs: %s", name)
		}
	}
	return nil
}
func renderProfile(root string, computation bool) ([]byte, error) {
	p := confine.Paths{Values: map[string]string{}}
	for _, name := range strings.Fields("ROOT RUNTIME VOLUME HOME LAUNCHER BIN LAUNCHER_PARENT BIN_PARENT TRACE_DEVICE NULL_DEVICE RANDOM_DEVICE ZERO_DEVICE STDOUT_DEVICE STDERR_DEVICE ZONEFILE ZONE_RULES SERVICES PROTOCOLS PLANTED") {
		p.Values[name] = root
	}
	if computation {
		for _, name := range strings.Fields("BIN_DIR USR_BIN_DIR TTY_DEVICE SUBJECT SUBJECT_COPY") {
			p.Values[name] = root
		}
		p.Declared = []string{root}
		p.Seed = []string{root}
	} else {
		p.PlantedDirs = []string{root}
	}
	args, err := confine.Arguments(computation, false, p, nil)
	if err != nil {
		return nil, err
	}
	profile := args[1]
	if !computation {
		profile = strings.Replace(profile, "\n\n; A user lookup:", "\n; A user lookup:", 1)
	}
	return []byte(strings.NewReplacer("PLANTED_DIR_1", "PLANTED_DIR_n", "DECLARED_1", "DECLARED_n", "SEED_1", "SEED_n").Replace(profile)), nil
}
