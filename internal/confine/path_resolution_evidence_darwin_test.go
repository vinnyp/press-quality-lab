//go:build darwin && arm64 && necessity_test && macos_evidence

package confine

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacOSSubjectPathResolution(t *testing.T) {
	// QH15: path questions do not grant directory contents or other mounts.
	binary := necessityBuild(t, true)
	s := newNecessityScenario(t, binary, false)
	home := necessityPaths(t, s)["HOME"]
	value := filepath.Join(home, "value")
	beside := filepath.Join(filepath.Dir(home), "beside")
	if err := os.WriteFile(value, []byte("clean_value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(beside, 0700); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, target string }{{"inside_link", value}, {"outside_link", beside}, {"ancestor_link", filepath.Dir(home)}} {
		if err := os.Symlink(row.target, filepath.Join(home, row.name)); err != nil {
			t.Fatal(err)
		}
	}
	// QR18 retains the per-instance placeholder and removes the empty process line.
	old := strings.NewReplacer("{{PROCESS_TARGET}}", "self", "{{PROCESS_RULES}}\n", "", "{{FILE_RULES}}", strings.TrimSuffix(subjectFiles, "\n")).Replace(profileTemplate)
	for _, line := range []string{
		`(allow fs-info (subpath (param "HOME")))`,
		`(allow fs-info (require-all (path-ancestors (param "HOME")) (require-not (literal (param "ROOT")))))`,
	} {
		var err error
		old, err = necessityProfile(old, nil, line)
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(old))); got != "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67" {
		t.Fatalf("1.4 profile digest=%s", got)
	}
	// AncestorStatfs, HomeStatfs and SiblingStatfs were answered before the two
	// lines as well; none is a witness of those lines.
	for _, row := range []pathResolutionRow{
		{"HomeFile", "resolve", value, "resolved=value", false},
		{"HomeLink", "resolve", filepath.Join(home, "inside_link"), "resolved=value", false},
		{"AncestorLink", "resolve", filepath.Join(home, "ancestor_link"), "resolved=" + filepath.Base(filepath.Dir(home)), false},
		{"KernelOutsideLink", "follow", filepath.Join(home, "outside_link"), "<nil>", true},
		{"KernelHomeLink", "follow", filepath.Join(home, "inside_link"), "<nil>", false},
		{"AncestorStatfs", "volume", filepath.Dir(home), "<nil>", false},
		{"HomeStatfs", "volume", home, "<nil>", false},
		// A volume's UUID needs the named path covered as well as the mount point.
		// Its name asks no fs-info question.
		{"HomeUUID", "volume_uuid", home, "<nil>", false},
		{"AncestorUUID", "volume_uuid", filepath.Dir(home), "<nil>", false},
		{"SiblingUUID", "volume_uuid", beside, "<nil>", true},
		{"RootUUID", "volume_uuid", "/", "<nil>", true},
		{"SiblingVolumeName", "volume_name", beside, "<nil>", false},
		{"RootVolumeName", "volume_name", "/", "<nil>", false},
		{"SiblingStatfs", "volume", beside, "<nil>", false},
		{"AncestorListing", "list", filepath.Dir(home), "listed=true", true},
		{"Sibling", "resolve", beside, "resolved=beside", true},
		{"OutsideLink", "resolve", filepath.Join(home, "outside_link"), "resolved=beside", true},
		{"RootStatfs", "volume", "/", "<nil>", true},
		{"OtherMount", "volume", "/dev", "<nil>", true},
		{"MountList", "mounts", "", "mounts=true", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			checkPathResolution(t, binary, s, row)
			words := []string{SelfTestMode, "u16_allowance", row.operation, row.path}
			if row.name == "HomeFile" {
				// A single removal mutation can remove the two-line block, with an exact
				// occurrence check. The resulting source is the digest-checked 1.4 text.
				block := "(allow fs-info (subpath (param \"HOME\")))\n(allow fs-info (require-all (path-ancestors (param \"HOME\")) (require-not (literal (param \"ROOT\")))))"
				if !strings.Contains(render(false, false, 0, 0, 0), block+"\n") {
					t.Fatal("missing two-line block")
				}
				r := s.run(t, words, nil, block, "")
				if !necessityAllowanceRemoval(necessityAllowance{operation: "resolve"}, r) {
					t.Fatalf("1.4 did not kill resolve: %+v", r)
				}
			}
		})
	}
	t.Run("ComputationHomeFile", func(t *testing.T) { testComputationPathResolution(t, binary) })
}

// QH15: the computation profile does not gain the subject's path allowances.
func testComputationPathResolution(t *testing.T, binary string) {
	s := newNecessityScenario(t, binary, true)
	value := filepath.Join(necessityPaths(t, s)["HOME"], "value")
	if err := os.WriteFile(value, []byte("clean_value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	checkPathResolution(t, binary, s, pathResolutionRow{"ComputationHomeFile", "resolve", value, "resolved=value", true})
}

type pathResolutionRow struct {
	name, operation, path, result string
	killed                        bool
}

func checkPathResolution(t *testing.T, binary string, s *necessityScenario, row pathResolutionRow) {
	t.Helper()
	words := []string{SelfTestMode, "u16_allowance", row.operation, row.path}
	// The same attempt must return its exact result without confinement.
	log, err := os.CreateTemp(t.TempDir(), "control")
	if err != nil {
		t.Fatal(err)
	}
	p, startErr := os.StartProcess(binary, append([]string{binary}, words...), &os.ProcAttr{Env: []string{}, Files: []*os.File{nil, log, log}})
	if startErr != nil {
		_ = log.Close()
		t.Fatal(startErr)
	}
	state, waitErr := p.Wait()
	closeErr := log.Close()
	output, readErr := os.ReadFile(log.Name())
	want := "attempt_" + row.operation + "\nreturned " + row.result + "\n"
	if waitErr != nil || closeErr != nil || readErr != nil || !state.Success() || string(output) != want {
		t.Fatalf("unconfined state=%v errors=%v/%v/%v output=%q want=%q", state, waitErr, closeErr, readErr, output, want)
	}
	r := s.run(t, words, nil, "", "")
	if !necessityEvaluated(r, true) || len(r.Stderr) != 0 {
		t.Fatalf("not evaluated: %+v", r)
	}
	if row.killed {
		if r.End.Signal != 9 || string(r.Stdout) != "attempt_"+row.operation+"\n" {
			t.Fatalf("not killed at attempt: %+v", r)
		}
	} else if r.End.Signal != 0 || r.End.Code != 0 || string(r.Stdout) != want {
		t.Fatalf("not answered: %+v", r)
	}
}

func TestMacOSSubjectPathResolutionOtherVolume(t *testing.T) {
	// QH15: per-path questions about ancestors cross volumes, while statfs
	// questions are judged by the mount point of the volume holding the path.
	binary := necessityBuild(t, true)
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(directory, "home.dmg")
	mount := filepath.Join(directory, "mounted")
	if err := os.Mkdir(mount, 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := pathResolutionHdiutil(t, directory, "create", "-size", "64m", "-fs", "APFS", "-volname", "synthetic-home", image); err != nil {
		t.Fatalf("create image: %v: %s", err, out)
	}
	if out, err := pathResolutionHdiutil(t, directory, "attach", "-nobrowse", "-mountpoint", mount, image); err != nil {
		t.Fatalf("attach image: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if out, err := pathResolutionHdiutil(t, directory, "detach", "-force", mount); err != nil {
			t.Errorf("detach image: %v: %s", err, out)
		}
	})
	t.Setenv("TMPDIR", mount)
	// A fresh testing.T makes its temporary directory after TMPDIR is set.
	t.Run("MountedHome", func(t *testing.T) {
		s := newNecessityScenario(t, binary, false)
		paths := necessityPaths(t, s)
		home := paths["HOME"]
		if paths["VOLUME"] != mount || !strings.HasPrefix(home, mount+"/") {
			t.Fatalf("home=%s volume=%s mount=%s", home, paths["VOLUME"], mount)
		}
		value := filepath.Join(home, "value")
		if err := os.WriteFile(value, []byte("clean_value\n"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, row := range []pathResolutionRow{
			{"HomeFile", "resolve", value, "resolved=value", false},
			{"Ancestor", "resolve", directory, "resolved=" + filepath.Base(directory), false},
			{"HomeStatfs", "volume", home, "<nil>", false},
			{"HomeUUID", "volume_uuid", home, "<nil>", false},
			{"AncestorStatfs", "volume", directory, "<nil>", true},
			{"AncestorUUID", "volume_uuid", directory, "<nil>", true},
			{"AncestorVolumeName", "volume_name", directory, "<nil>", false},
			{"RootStatfs", "volume", "/", "<nil>", true},
		} {
			t.Run(row.name, func(t *testing.T) { checkPathResolution(t, binary, s, row) })
		}
	})
}

func pathResolutionHdiutil(t *testing.T, directory string, args ...string) ([]byte, error) {
	t.Helper()
	log, err := os.CreateTemp(directory, "hdiutil-")
	if err != nil {
		return nil, err
	}
	process, startErr := os.StartProcess("/usr/bin/hdiutil", append([]string{"hdiutil"}, args...), &os.ProcAttr{Env: []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}, Files: []*os.File{nil, log, log}})
	if startErr != nil {
		return nil, errors.Join(startErr, log.Close())
	}
	state, waitErr := process.Wait()
	closeErr := log.Close()
	out, readErr := os.ReadFile(log.Name())
	if err := errors.Join(waitErr, closeErr, readErr); err != nil {
		return out, err
	}
	if !state.Success() {
		return out, fmt.Errorf("hdiutil: %s", state)
	}
	return out, nil
}
