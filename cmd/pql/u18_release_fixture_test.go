package main

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func U18ReleaseSubject(t *testing.T, origin string) string {
	t.Helper()
	path, _ := frontHookSubject(t)
	raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	binary, err := os.ReadFile(formtest.BuildLive(t, "known_good"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(path), "subject"), binary, 0700); err != nil {
		t.Fatal(err)
	}
	s["binary"], s["seed"] = "subject", "seed"
	seedStore := filepath.Join(filepath.Dir(path), "seed", ".local", "share", "live-subject")
	if err = os.MkdirAll(seedStore, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(seedStore, "store.json"), []byte(`{"records":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	l := liveObject(s["live"])
	l["origin"] = origin
	commands := liveArray(s["commands"])
	bare := strictjson.Object{"words": strictjson.Array{}, "class": "safe", "writes": false, "exit_codes": strictjson.Array{strictjson.Number("0")}, "byte_bound": strictjson.Number("65536"), "budget_seconds": strictjson.Number("30")}
	s["commands"] = append(commands, bare)
	decls := liveArray(l["commands"])
	for _, v := range decls {
		d := liveObject(v)
		if d["remote_effect"] == "writes" {
			d["remote_safe"] = true
		}
	}
	bareDecl := strictjson.Object{}
	for k, v := range liveObject(decls[2]) {
		bareDecl[k] = v
	}
	bareDecl["words"], bareDecl["live_args"], bareDecl["store_only_args"] = strictjson.Array{}, strictjson.Array{}, nil
	l["commands"] = append(decls, bareDecl)
	s["declared_count"] = strictjson.Number("6")
	if err = os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func U18ReleaseApproval(t *testing.T, path string, args []string) string {
	t.Helper()
	code, out, diag := frontProcess(t, path, append(append([]string{}, args...), "--plan-only", "--json")...)
	if code != 6 {
		t.Fatalf("plan %d %s", code, diag)
	}
	v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal(string(out))
	}
	doc := liveObject(v)
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals := liveObject(doc["totals"])
	return fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], doc["nonce"])
}
func U18ReleaseHeldChecks(t *testing.T, raw []byte) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal(string(raw))
	}
	doc := liveObject(v)
	checks := liveArray(doc["checks"])
	if len(checks) == 0 {
		t.Fatal("no checks")
	}
	for _, v := range checks {
		c := liveObject(v)
		if c["result"] != "held_crediting" && c["result"] != "held_non_crediting" && c["result"] != "out_of_scope" {
			t.Errorf("check %v", c)
		}
	}
	return doc
}

func U18ReleaseBinary(t *testing.T, tags string) string {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		t.Setenv("GOOS", "darwin")
		t.Setenv("GOARCH", "arm64")
	case "linux/amd64":
		t.Setenv("GOOS", "linux")
		t.Setenv("GOARCH", "amd64")
	default:
		t.Skip("release process rows run on darwin/arm64 and linux/amd64")
	}
	t.Setenv("CGO_ENABLED", "0")
	// Preserve the dependency cache before a subject fixture replaces HOME.
	if os.Getenv("GOMODCACHE") == "" {
		t.Setenv("GOMODCACHE", suitebuild.Env(t, "GOMODCACHE"))
	}
	cmd := exec.Command("sh", "-c", `set -eu
 task_dir=$(mktemp -d "${TMPDIR:-/tmp}/pql-u18-release.XXXXXX")
 test -n "$task_dir"
 git archive HEAD | tar -x -C "$task_dir"
 printf '%s' "$task_dir"`)
	cmd.Dir = "../.."
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := string(b)
	if !filepath.IsAbs(dir) {
		t.Fatal("scratch repository is not absolute")
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	// Archive supplies the tracked file set; overlay the current task's edits.
	diff := exec.Command("git", "diff", "--binary", "HEAD")
	diff.Dir = "../.."
	patch, err := diff.Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(patch) > 0 {
		apply := exec.Command("git", "apply", "-")
		apply.Dir = dir
		apply.Stdin = bytes.NewReader(patch)
		if out, err := apply.CombinedOutput(); err != nil {
			t.Fatalf("overlay: %v %s", err, out)
		}
	}
	// Include new source files as well as edits: workers leave additions unstaged.
	additions := exec.Command("git", "ls-files", "--others", "--exclude-standard", "-z", "--", "*.go")
	additions.Dir = "../.."
	names, err := additions.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range bytes.Split(names, []byte{0}) {
		if len(name) == 0 {
			continue
		}
		rel := string(name)
		data, err := os.ReadFile(filepath.Join("../..", rel))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"-C", dir, "init", "-q"}, {"-C", dir, "add", "-A"}, {"-C", dir, "-c", "user.name=Synthetic Builder", "-c", "user.email=builder@users.noreply.github.com", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-qm", "test: release fixture"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("scratch git: %v %s", err, out)
		}
	}
	outDir := t.TempDir()
	for _, name := range []string{"pql", "pql-relay"} {
		env := []string{}
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "SSL_CERT_FILE=") && !strings.HasPrefix(entry, "SSL_CERT_DIR=") && !strings.HasPrefix(entry, "GODEBUG=") {
				env = append(env, entry)
			}
		}
		suitebuild.BuildAt(t, dir, "cmd/"+name, tags, filepath.Join(outDir, name), env)
	}
	return filepath.Join(outDir, "pql")
}
func U18ReleaseProcess(t *testing.T, path string, args ...string) (int, []byte, []byte) {
	return frontProcess(t, path, args...)
}

// U18ReleaseAnchorSubject fills the dimensions the generated families do not cover.
func U18ReleaseAnchorSubject(t *testing.T, origin string) string {
	t.Helper()
	path := U18ReleaseSubject(t, origin)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	fixture, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/cases/case-630/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	authored, e := subject.Parse(fixture)
	if e != nil {
		t.Fatal(e)
	}
	liveObject(s["live"])["runbooks"] = liveObject(authored["live"])["runbooks"]
	if err = os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
