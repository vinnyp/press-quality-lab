//go:build real_cases && !scripted

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// This harness consumes current cases verbatim. In particular it never calls
// the migration oracle or changes an expectation to match a measured result.
type realCaseDocument struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Input struct {
		Mode     string                                `json:"mode"`
		Form     string                                `json:"form"`
		Request  string                                `json:"request"`
		Subject  string                                `json:"subject_file"`
		Scope    []string                              `json:"scope"`
		Baseline *string                               `json:"baseline"`
		Approve  *bool                                 `json:"approve"`
		Fixtures []struct{ Kind, Path, Detail string } `json:"fixtures"`
	} `json:"input"`
	Expect map[string]any `json:"expect"`
}
type realCaseCall struct {
	Key           observe.Key    `json:"key"`
	Run           map[string]any `json:"run"`
	Seconds       float64        `json:"seconds"`
	BudgetSeconds int            `json:"budget_seconds"`
	Budget        bool           `json:"budget"`
}
type realCaseWorkerResult struct {
	Exit       int            `json:"exit"`
	Out        string         `json:"out"`
	Diagnostic string         `json:"diagnostic"`
	Calls      []realCaseCall `json:"calls"`
}
type realCaseTiming struct {
	ID            string   `json:"id"`
	Released      float64  `json:"released_seconds"`
	Noted         float64  `json:"noted_seconds"`
	Budget        float64  `json:"budget_wait_seconds"`
	EndedByBudget bool     `json:"ended_by_budget"`
	Problems      []string `json:"problems"`
}

func realCaseRead(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(target); err != nil {
		return err
	}
	var tail any
	if err := d.Decode(&tail); err != io.EOF {
		return fmt.Errorf("%s: trailing JSON: %v", filepath.Base(path), err)
	}
	return nil
}
func realCaseJSON(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func realCaseObject(v any) map[string]any { m, _ := v.(map[string]any); return m }
func realCaseArray(v any) []any           { a, _ := v.([]any); return a }
func realCaseNormalize(v any) any {
	var out any
	d := json.NewDecoder(strings.NewReader(realCaseJSON(v)))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		panic(err)
	}
	return out
}
func realCaseWrite(t *testing.T, path string, data []byte, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

// Member paths and presence are retained: null, absent, [] and {} differ.
func realCaseDiff(id, member string, want, got any) []string {
	if reflect.DeepEqual(want, got) {
		return nil
	}
	wm, wok := want.(map[string]any)
	gm, gok := got.(map[string]any)
	if wok && gok {
		keys := []string{}
		for k := range wm {
			keys = append(keys, k)
		}
		for k := range gm {
			if _, ok := wm[k]; !ok {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		out := []string{}
		for _, k := range keys {
			w, wp := wm[k]
			g, gp := gm[k]
			p := member + "/" + k
			if wp != gp {
				out = append(out, fmt.Sprintf("%s %s presence expected %t actual %t", id, p, wp, gp))
			} else {
				out = append(out, realCaseDiff(id, p, w, g)...)
			}
		}
		return out
	}
	wa, wok := want.([]any)
	ga, gok := got.([]any)
	if wok && gok && len(wa) == len(ga) {
		out := []string{}
		for i := range wa {
			out = append(out, realCaseDiff(id, fmt.Sprintf("%s/%d", member, i), wa[i], ga[i])...)
		}
		return out
	}
	// Full streams are often megabytes; member and values' hashes remain useful.
	spell := func(v any) string {
		s := realCaseJSON(v)
		if len(s) > 300 {
			return fmt.Sprintf("JSON length %d sha256 %x", len(s), sha256.Sum256([]byte(s)))
		}
		return s
	}
	return []string{fmt.Sprintf("%s %s expected %s actual %s", id, member, spell(want), spell(got))}
}
func realCaseSet(values []any) []any {
	m := map[string]any{}
	for _, v := range values {
		m[realCaseJSON(v)] = v
	}
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := []any{}
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
}
func realCaseCalls(id string, want, got []any) []string {
	return realCaseDiff(id, "expect.calls", realCaseSet(want), realCaseSet(got))
}
func realCaseInventory(want []string, rows []realCaseTiming) []string {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.ID]++
	}
	out := []string{}
	for _, id := range want {
		if counts[id] != 1 {
			out = append(out, fmt.Sprintf("%s result count expected 1 actual %d", id, counts[id]))
		}
		delete(counts, id)
	}
	for id, n := range counts {
		out = append(out, fmt.Sprintf("%s unexpected result count %d", id, n))
	}
	slices.Sort(out)
	return out
}
func realCasePart(ids []string, raw string) ([]string, error) {
	part, total := 1, 1
	if raw != "" {
		if n, err := fmt.Sscanf(raw, "%d/%d", &part, &total); err != nil || n != 2 || raw != fmt.Sprintf("%d/%d", part, total) || total < 1 || part < 1 || part > total {
			return nil, fmt.Errorf("PQL_REAL_CASE_PART must be i/N, 1 <= i <= N")
		}
	}
	out := []string{}
	for i, id := range ids {
		if i%total == part-1 {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("part %d/%d selects no cases", part, total)
	}
	return out, nil
}

// The route manifest supplies the population independently of case directories.
func realCaseCoverage(routes map[string]string, directories, pending []string) []string {
	problems := []string{}
	counts := map[string]int{}
	previous := ""
	for _, id := range pending {
		if id <= previous {
			problems = append(problems, id+" pending list is not strictly sorted")
		}
		previous = id
		if routes[id] != "real" {
			problems = append(problems, id+" pending case is not routed real")
		}
		counts[id]++
	}
	for _, id := range directories {
		counts[id]++
	}
	for id, route := range routes {
		if route == "real" && counts[id] != 1 {
			problems = append(problems, fmt.Sprintf("%s real coverage expected 1 actual %d", id, counts[id]))
		}
	}
	slices.Sort(problems)
	return problems
}

func realCaseEnvironment(replacements map[string]string) []string {
	out := []string{}
	for _, pair := range os.Environ() {
		k, _, _ := strings.Cut(pair, "=")
		if _, replace := replacements[k]; !replace {
			out = append(out, pair)
		}
	}
	keys := []string{}
	for k := range replacements {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		out = append(out, k+"="+replacements[k])
	}
	return out
}

// Independent QT5 serialization. All seven run members are constructed, and
// compared recursively without a field allowlist or platform exceptions.
func realCaseComputed(v any) any {
	switch v := v.(type) {
	case strictjson.Number:
		return json.Number(v)
	case strictjson.Object:
		out := map[string]any{}
		for k, x := range v {
			out[k] = realCaseComputed(x)
		}
		return out
	case strictjson.Array:
		out := []any{}
		for _, x := range v {
			out = append(out, realCaseComputed(x))
		}
		return out
	default:
		return v
	}
}
func realCaseRun(r observe.Run, spec observe.Spec) map[string]any {
	mask := func(data []byte) []byte {
		out := bytes.Clone(data)
		if spec.Canary != "" {
			a, b := observe.EncodeForms(spec.Canary), observe.EncodeForms("pqlcanary"+strings.Repeat("0", 32))
			for i := range a {
				out = bytes.ReplaceAll(out, []byte(a[i].Text), []byte(b[i].Text))
			}
		}
		return out
	}
	var maskValue func(any) any
	maskValue = func(v any) any {
		switch v := v.(type) {
		case string:
			return string(mask([]byte(v)))
		case map[string]any:
			out := map[string]any{}
			for k, x := range v {
				out[string(mask([]byte(k)))] = maskValue(x)
			}
			return out
		case []any:
			out := []any{}
			for _, x := range v {
				out = append(out, maskValue(x))
			}
			return out
		default:
			return v
		}
	}
	stream := func(data []byte, seen int64, cut bool, details observe.StreamDetails) map[string]any {
		digest := details.Digest
		if digest == fmt.Sprintf("%x", sha256.Sum256(data)) {
			digest = fmt.Sprintf("%x", sha256.Sum256(mask(data)))
		} else {
			digest = "invalid engine digest: " + digest
		}
		kept := base64.StdEncoding.EncodeToString(mask(data))
		if details.KeptBase64 != nil {
			raw, err := base64.StdEncoding.DecodeString(*details.KeptBase64)
			if err != nil || !bytes.Equal(raw, data) {
				kept = "invalid engine kept bytes"
			} else {
				kept = base64.StdEncoding.EncodeToString(mask(raw))
			}
		}
		if details.Kept != !cut {
			kept = "invalid engine kept presence"
		}
		return map[string]any{"bytes": seen, "cut": cut, "sha256": digest, "head": string(mask([]byte(details.Head))), "kept": kept}
	}
	end := map[string]any{"kind": "exit", "code": r.End.Code}
	if r.Markers.CouldNotStart {
		end = map[string]any{"kind": "could_not_start"}
	} else if r.End.Signal != 0 || r.End.SignalName != "" {
		var by any
		if r.End.SignalName == "SIGKILL" {
			by = "other"
			if r.End.EngineKilled && r.End.BudgetExpired && r.End.RunningAtBudget {
				by = "budget"
			}
		}
		end = map[string]any{"kind": "signal", "signal": r.End.SignalName, "by": by}
	}
	changes := []any{}
	for _, c := range r.Details.Home.Changes {
		var digest any
		if c.Digest != nil {
			digest = *c.Digest
			// QT5 hashes after canary normalization, including changed home files.
			if spec.Canary != "" && c.Kind == "file" && c.Change != "removed" {
				home, err := os.OpenRoot(spec.HomePath)
				if err != nil {
					digest = "unreadable normalized home file"
				} else {
					data, readErr := home.ReadFile(c.Path)
					closeErr := home.Close()
					if readErr != nil || closeErr != nil {
						digest = "unreadable normalized home file"
					} else {
						if *c.Digest != fmt.Sprintf("%x", sha256.Sum256(data)) {
							digest = "invalid engine home digest: " + *c.Digest
						} else {
							digest = fmt.Sprintf("%x", sha256.Sum256(mask(data)))
						}
					}
				}
			}
		}
		changes = append(changes, map[string]any{"path": string(mask([]byte(c.Path))), "kind": c.Kind, "change": c.Change, "sha256": digest})
	}
	leaks := []any{}
	for _, l := range r.Details.LeakScan.Leaks {
		leaks = append(leaks, map[string]any{"place": string(mask([]byte(l.Place))), "encoding": l.Encoding})
	}
	var planted, printed any
	if p := r.Details.Planted; p != nil {
		planted = map[string]any{"atime_moved": p.AtimeMoved, "same_file": p.SameFile && p.BytesUnchanged}
	}
	if p := r.Details.Printed; p != nil {
		printed = map[string]any{"value": maskValue(realCaseComputed(p.Value))}
	}
	return realCaseObject(realCaseNormalize(map[string]any{"end": end, "stdout": stream(r.Stdout, r.StdoutSeen, r.StdoutCut, r.Details.Stdout), "stderr": stream(r.Stderr, r.StderrSeen, r.StderrCut, r.Details.Stderr), "home_changes": changes, "planted": planted, "leak_scan": map[string]any{"bound_reached": r.Details.LeakScan.BoundReached, "leaks": leaks}, "printed_value": printed}))
}

type realCaseSource struct {
	*offlineSource
	calls *[]realCaseCall
}

func (s *realCaseSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	start := time.Now()
	fmt.Fprintf(os.Stderr, "real case call started: %s\n", realCaseJSON(k))
	r, err := s.offlineSource.Observe(k, spec)
	*s.calls = append(*s.calls, realCaseCall{Key: k, Run: realCaseRun(r, spec), Seconds: time.Since(start).Seconds(), BudgetSeconds: spec.BudgetSeconds, Budget: r.End.EngineKilled && r.End.BudgetExpired && r.End.RunningAtBudget})
	return r, err
}

// A separate test process per case permits parallel real runs without sharing
// HOME, the command dependency variable, signal handlers or the durable store.
func TestRealCasesWorker(t *testing.T) {
	path := os.Getenv("PQL_REAL_CASE_WORKER")
	if path == "" {
		return
	}
	var args []string
	if err := realCaseRead(path, &args); err != nil {
		t.Fatal(err)
	}
	result := realCaseWorkerResult{Calls: []realCaseCall{}}
	original := collectionDependencies
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := original(o)
		source := d.Source
		d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			s, close, err := source(p, w)
			if err != nil {
				return s, close, err
			}
			actual, ok := s.(*offlineSource)
			if !ok {
				return nil, close, fmt.Errorf("released offline source required")
			}
			actual.guardAccountHome = os.Getenv("HOME")
			return &realCaseSource{actual, &result.Calls}, close, nil
		}
		return d
	}
	defer func() { collectionDependencies = original }()
	var out, diag bytes.Buffer
	result.Exit = run(args, strings.NewReader(""), &out, &diag)
	result.Out = out.String()
	result.Diagnostic = diag.String()
	realCaseWrite(t, os.Getenv("PQL_REAL_CASE_RESULT"), []byte(realCaseJSON(result)), 0600)
}

// QR1 and QR4 facts come from system queries and build information, never a
// report or stored record. Rule digests are computed from repository bytes.
func realCaseFacts(t *testing.T, root, binary string) (map[string]any, map[string]any) {
	t.Helper()
	host := map[string]any{"os_version": nil, "os_build": nil, "arch": nil}
	if runtime.GOOS == "darwin" {
		for field, name := range map[string]string{"os_version": "kern.osproductversion", "os_build": "kern.osversion", "arch": "hw.machine"} {
			cmd, cancel := realCaseCommand("/usr/sbin/sysctl", "-n", name)
			b, err := cmd.Output()
			cancel()
			value := strings.TrimSuffix(string(b), "\n")
			if err == nil && utf8.ValidString(value) && utf8.RuneCountInString(value) <= 32 {
				host[field] = value
			}
		}
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	revision, modified := "", ""
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			revision = s.Value
		}
		if s.Key == "vcs.modified" {
			modified = s.Value
		}
	}
	commit, reason := "unknown", "unknown_commit"
	if len(revision) == 40 && strings.Trim(revision, "0123456789abcdef") == "" && modified == "false" {
		commit, reason = revision, "no_match"
	}
	rules := map[string]any{"approved": nil, "reason": reason, "commit": commit}
	for _, item := range []struct{ name, version string }{{"judge", "1.1"}, {"conformance", "2.0"}, {"steering", "1.3"}} {
		dir := filepath.Join(root, "docs/specs", item.name)
		names, err := filepath.Glob(filepath.Join(dir, "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		schemas, err := filepath.Glob(filepath.Join(dir, "schema/*.json"))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, schemas...)
		slices.Sort(names)
		rows := []any{}
		for _, name := range names {
			if filepath.Base(name) == "CHANGES.md" || filepath.Base(name) == "CASES.md" {
				continue
			}
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, []any{filepath.ToSlash(rel), "file", fmt.Sprintf("%x", sha256.Sum256(b))})
		}
		if len(rows) == 0 {
			t.Fatal("no rule files", item.name)
		}
		rules[item.name] = map[string]any{"version": item.version, "digest": fmt.Sprintf("%x", sha256.Sum256([]byte(realCaseJSON(rows))))}
	}
	var approved struct {
		Approved []map[string]any `json:"approved"`
	}
	if err := realCaseRead(filepath.Join(root, "docs/specs/approved.json"), &approved); err != nil {
		t.Fatal(err)
	}
	if commit != "unknown" {
		for _, a := range approved.Approved {
			match := true
			for _, name := range []string{"judge", "conformance", "steering"} {
				match = match && realCaseObject(a[name])["digest"] == realCaseObject(rules[name])["digest"]
			}
			if match {
				rules["approved"], rules["reason"] = a["name"], nil
			}
		}
	}
	return host, rules
}
func realCaseBuild(t *testing.T, root, out, tags, pkg string) {
	t.Helper()
	cmd, cancel := realCaseCommand("go", "build", "-trimpath", "-tags", tags, "-o", out, pkg)
	defer cancel()
	cmd.Dir = root
	cmd.Env = realCaseEnvironment(map[string]string{"GOFLAGS": "-mod=readonly -buildvcs=true", "GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH})
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v %s", pkg, err, b)
	}
}
func realCaseForm(t *testing.T, root, form, binary string, recording map[string]any) {
	t.Helper()
	source := filepath.Join(root, "testdata/offline-subject")
	if err := formtest.CheckOfflineAudit(source); err != nil {
		t.Fatal(err)
	}
	var digest string
	if form == "not-executable" {
		b, err := os.ReadFile(filepath.Join(source, "not-executable.txt"))
		if err != nil {
			t.Fatal(err)
		}
		digest = fmt.Sprintf("%x", sha256.Sum256(b))
		realCaseWrite(t, binary, b, 0600)
	} else {
		tag := "form_" + strings.ReplaceAll(form, "-", "_")
		cmd, cancel := realCaseCommand("go", "list", "-tags", tag, "-json", "./testdata/offline-subject")
		defer cancel()
		cmd.Dir = root
		cmd.Env = realCaseEnvironment(map[string]string{"GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH, "GOFLAGS": "-mod=readonly"})
		b, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var info struct{ GoFiles []string }
		if err := json.Unmarshal(b, &info); err != nil {
			t.Fatal(err)
		}
		if len(info.GoFiles) == 0 {
			t.Fatal("empty form source", form)
		}
		slices.Sort(info.GoFiles)
		rows := []any{}
		for _, name := range info.GoFiles {
			b, err := os.ReadFile(filepath.Join(source, name))
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, []any{name, "file", fmt.Sprintf("%x", sha256.Sum256(b))})
		}
		digest = fmt.Sprintf("%x", sha256.Sum256([]byte(realCaseJSON(rows))))
		realCaseBuild(t, root, binary, tag, "./testdata/offline-subject")
	}
	if recording["system"] != "macos" && recording["system"] != "linux" {
		t.Fatalf("%s recording/system expected macos or linux actual %v", form, recording["system"])
	}
	if recording["behaviour_version"] != "2.0" || recording["form"] != form || recording["form_sha256"] != digest {
		t.Fatalf("%s recording header expected version 2.0 form %s form_sha256 %s actual %v", form, form, digest, recording["form_sha256"])
	}
}

type realCaseLayout struct{ Root, Subject, Home, Config, Temp, Baseline, BaselineDigest string }

func realCaseAssemble(t *testing.T, kit, assets string, c realCaseDocument, binary string) realCaseLayout {
	t.Helper()
	root := t.TempDir()
	l := realCaseLayout{Root: root, Subject: filepath.Join(root, "subject"), Home: filepath.Join(root, "home"), Config: filepath.Join(root, "config"), Temp: filepath.Join(root, "tmp")}
	for _, p := range []string{l.Subject, l.Home, l.Config, l.Temp} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(kit, "cases", c.ID)
	data, err := os.ReadFile(filepath.Join(source, c.Input.Subject))
	if err != nil {
		t.Fatal(err)
	}
	realCaseWrite(t, filepath.Join(l.Subject, c.Input.Subject), data, 0600)
	if _, err := os.Stat(filepath.Join(assets, c.Input.Form)); err != nil {
		t.Fatalf("%s QT6 assembly form assets missing: %v", c.ID, err)
	}
	for _, name := range []string{"seed", "computations"} {
		from := filepath.Join(assets, c.Input.Form, name)
		if _, err := os.Stat(from); os.IsNotExist(err) {
			// Canonical forms need no computations directory when none is declared.
			// A missing declared input still fails the released pre-check, never passes.
			if err := os.Mkdir(filepath.Join(l.Subject, name), 0700); err != nil {
				t.Fatal(err)
			}
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(filepath.Join(l.Subject, name), os.DirFS(from)); err != nil {
			t.Fatal(err)
		}
	}
	// The form's canonical inputs remain byte-for-byte copies.
	data, err = os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	mode := fs.FileMode(0700)
	if c.Input.Form == "not-executable" {
		mode = 0600
	}
	realCaseWrite(t, filepath.Join(l.Subject, "bin/subject"), data, mode)
	for _, f := range c.Input.Fixtures {
		path := filepath.Join(l.Subject, f.Path)
		switch f.Kind {
		case "link":
			err = os.Symlink(f.Detail, path)
		case "special_file":
			err = syscall.Mkfifo(path, 0600)
		case "oversized_output", "invalid_bytes", "planted_secret":
		default:
			err = fmt.Errorf("unknown fixture %s", f.Kind)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if c.Input.Baseline != nil {
		data, err = os.ReadFile(filepath.Join(source, *c.Input.Baseline))
		if err != nil {
			t.Fatal(err)
		}
		// QT6: placeholders are filled from the rule files on disk, never
		// from an engine record or the build's embedded copy.
		testBinary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		_, rules := realCaseFacts(t, filepath.Dir(filepath.Dir(filepath.Dir(kit))), testBinary)
		for _, name := range []string{"judge", "conformance"} {
			data = bytes.ReplaceAll(data, []byte("{"+strings.ToUpper(name)+"_RULES}"), []byte(fmt.Sprint(realCaseObject(rules[name])["digest"])))
		}
		l.Baseline = filepath.Join(root, "baseline.json")
		if c.Input.Request == "anchor" {
			// An anchor replaces its stored lane; it has no --baseline flag.
			var doc map[string]any
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.UseNumber()
			if err := decoder.Decode(&doc); err != nil {
				t.Fatal(err)
			}
			canonical, err := filepath.EvalSymlinks(filepath.Join(l.Subject, c.Input.Subject))
			if err != nil {
				t.Fatal(err)
			}
			doc["subject_file_path"] = canonical
			data, err = json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			parent := l.Config
			if runtime.GOOS == "darwin" {
				parent = filepath.Join(l.Home, "Library", "Application Support")
			}
			l.Baseline = filepath.Join(parent, "pql", fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines", fmt.Sprintf("%x.json", sha256.Sum256(data)))
		}
		realCaseWrite(t, l.Baseline, data, 0600)
		l.BaselineDigest = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	return l
}
func realCaseArgs(c realCaseDocument, l realCaseLayout) []string {
	args := []string{c.Input.Request, filepath.Join(l.Subject, c.Input.Subject), "--json", "--scope", strings.Join(c.Input.Scope, ",")}
	if c.Input.Approve == nil || *c.Input.Approve {
		args = append(args, "--approve-unconfined")
	}
	if l.Baseline != "" && c.Input.Request != "anchor" {
		args = append(args, "--baseline", l.Baseline)
	}
	return args
}

// Every harness child has a deadline; WaitDelay also bounds inherited pipes.
func realCaseCommand(name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	return realCaseCommandWithin(3*time.Minute, name, args...)
}

func realCaseCommandWithin(limit time.Duration, name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	return cmd, cancel
}

// A budget termination must occur in [B, B+margin). The margin is 150% of B,
// capped at ten seconds: three seconds for the corpus's shortest (two-second)
// budget allows loaded-CI scheduling and teardown, but rejects a tripled budget.
func realCaseBudget(id string, call realCaseCall) []string {
	if !call.Budget {
		return nil
	}
	b := float64(call.BudgetSeconds)
	margin := min(10.0, 1.5*b)
	if call.Seconds < b || call.Seconds >= b+margin {
		return []string{fmt.Sprintf("%s call %s budget seconds expected [%g,%g) actual %g", id, realCaseJSON(call.Key), b, b+margin, call.Seconds)}
	}
	return nil
}

func realCaseExec(binary string, args, env []string) (int, string, string, error) {
	cmd, cancel := realCaseCommand(binary, args...)
	defer cancel()
	cmd.Env = env
	cmd.Stdin = strings.NewReader("")
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	err := cmd.Run()
	if cmd.ProcessState == nil || errors.Is(err, context.DeadlineExceeded) {
		return 0, out.String(), diag.String(), fmt.Errorf("deadline/start failure for %s %v: %w", binary, args, err)
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return 0, out.String(), diag.String(), err
		}
		code = exit.ExitCode()
		if code < 0 {
			return code, out.String(), diag.String(), fmt.Errorf("program ended by signal or context deadline: %s %v: %w", binary, args, err)
		}
	}
	return code, out.String(), diag.String(), nil
}
func realCaseStored(t *testing.T, l realCaseLayout) (map[string]any, map[string]any) {
	t.Helper()
	var record, baseline map[string]any
	// UserConfigDir uses HOME on macOS and XDG_CONFIG_HOME elsewhere.
	base := l.Config
	if runtime.GOOS == "darwin" {
		base = filepath.Join(l.Home, "Library/Application Support")
	}
	dir := filepath.Join(base, "pql")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") || path == l.Baseline {
			return nil
		}
		var value any
		if err := realCaseRead(path, &value); err != nil {
			return err
		}
		doc, object := value.(map[string]any)
		if !object {
			// QE12 also stores lists of check ids beside records. They are
			// valid JSON artifacts, but cannot be a record or a baseline.
			return nil
		}
		if _, ok := doc["record_version"]; ok {
			if record != nil {
				return fmt.Errorf("multiple records")
			}
			record = doc
		}
		if _, ok := doc["baseline_version"]; ok {
			if baseline != nil {
				return fmt.Errorf("multiple baselines")
			}
			baseline = doc
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return record, baseline
}
func realCaseFileDigest(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func realCaseSeedDigest(t *testing.T, path string) string {
	t.Helper()
	rows := []any{}
	err := filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == path {
			return nil
		}
		rel, err := filepath.Rel(path, name)
		if err != nil {
			return err
		}
		if d.IsDir() {
			rows = append(rows, []any{filepath.ToSlash(rel), "directory", nil})
		} else if d.Type().IsRegular() {
			rows = append(rows, []any{filepath.ToSlash(rel), "file", realCaseFileDigest(t, name)})
		} else {
			return fmt.Errorf("seed contains non-regular entry %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(rows, func(a, b any) int { return strings.Compare(a.([]any)[0].(string), b.([]any)[0].(string)) })
	return fmt.Sprintf("%x", sha256.Sum256([]byte(realCaseJSON(rows))))
}
func realCaseJudgeInput(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	out := realCaseObject(realCaseNormalize(input))
	// Only the two evidence payloads QE19 explicitly excludes are removed.
	evidence := []any{}
	for _, v := range realCaseArray(out["evidence"]) {
		e := realCaseObject(v)
		delete(e, "expected")
		delete(e, "observed")
		e["targets"] = realCaseSet(realCaseArray(e["targets"]))
		evidence = append(evidence, e)
	}
	slices.SortFunc(evidence, func(a, b any) int {
		return strings.Compare(fmt.Sprint(realCaseObject(a)["check_id"]), fmt.Sprint(realCaseObject(b)["check_id"]))
	})
	out["evidence"] = evidence
	required := realCaseArray(out["required"])
	slices.SortFunc(required, func(a, b any) int {
		return strings.Compare(fmt.Sprint(realCaseObject(a)["id"]), fmt.Sprint(realCaseObject(b)["id"]))
	})
	return out
}
func realCaseCompare(t *testing.T, c realCaseDocument, kit string, l realCaseLayout, host, rules map[string]any, code int, out, diag string, calls ...[]any) []string {
	t.Helper()
	id := c.ID
	problems := realCaseDiff(id, "exit_code", c.Expect["exit_code"], json.Number(strconv.Itoa(code)))
	if l.Baseline != "" {
		problems = append(problems, realCaseDiff(id, "supplied baseline (QE17)", l.BaselineDigest, realCaseFileDigest(t, l.Baseline))...)
	}
	if len(calls) > 0 {
		problems = append(problems, realCaseCalls(id, realCaseArray(c.Expect["calls"]), calls[0])...)
	}
	lines := strings.Split(strings.TrimSuffix(diag, "\n"), "\n")
	var report any
	if len(lines) == 0 {
		problems = append(problems, id+" report missing")
	} else {
		d := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
		d.UseNumber()
		if err := d.Decode(&report); err != nil {
			problems = append(problems, fmt.Sprintf("%s report unreadable: %v; diagnostics %s", id, err, diag))
		} else {
			var tail any
			if err := d.Decode(&tail); err != io.EOF {
				problems = append(problems, id+" QE23 report line has trailing data")
			}
		}
	}
	expectedReport := realCaseObject(realCaseNormalize(c.Expect["report"]))
	if realCaseObject(expectedReport["host"]) != nil {
		expectedReport["host"] = host
	}
	if expectedReport["rules"] != nil {
		expectedReport["rules"] = rules
	}
	problems = append(problems, realCaseDiff(id, "report", expectedReport, report)...)
	record, baseline := realCaseStored(t, l)
	if c.Kind == "derivation-only" {
		if record != nil {
			problems = append(problems, id+" record expected absent")
		}
		if baseline != nil {
			problems = append(problems, id+" baseline expected absent")
		}
		rule, _ := c.Expect["rule"].(string)
		if rule != "" && !strings.Contains(diag, rule) {
			problems = append(problems, id+" rule expected "+rule)
		}
		if out != "" {
			problems = append(problems, id+" judge_output expected absent")
		}
		return problems
	}
	if record == nil {
		return append(problems, id+" record missing")
	}
	var declaration map[string]any
	subjectPath := filepath.Join(l.Subject, c.Input.Subject)
	if err := realCaseRead(subjectPath, &declaration); err != nil {
		t.Fatal(err)
	}
	problems = append(problems, realCaseDiff(id, "record/listed (QE25)", expectedReport["listed"], record["listed"])...)
	wantActions, wantSettings, wantBookkeeping := realCaseEnvelope(t, c, kit, declaration)
	for field, want := range map[string]any{"next_actions": wantActions, "offline_settings": wantSettings, "bookkeeping_excluded": wantBookkeeping} {
		problems = append(problems, realCaseDiff(id, "record/"+field+" (QE12/QE24/QS7/QP7)", want, record[field])...)
	}
	canonical, err := filepath.EvalSymlinks(subjectPath)
	if err != nil {
		t.Fatal(err)
	}
	subjectDigest := realCaseFileDigest(t, subjectPath)
	var seedDigest any
	if name, ok := declaration["seed"].(string); ok {
		seedDigest = realCaseSeedDigest(t, filepath.Join(l.Subject, name))
	}
	var binaryDigest any
	if name, ok := declaration["binary"].(string); ok {
		binaryDigest = realCaseFileDigest(t, filepath.Join(l.Subject, name))
	}
	for field, want := range map[string]any{"subject_file_path": canonical, "subject_file_digest": subjectDigest, "binary_digest": binaryDigest, "seed_digest": seedDigest, "request": c.Input.Request, "scope": realCaseNormalize(c.Input.Scope), "live": nil} {
		problems = append(problems, realCaseDiff(id, "record/"+field, want, record[field])...)
	}
	for _, field := range []string{"standing", "steering"} {
		if _, exists := record[field]; exists {
			problems = append(problems, id+" record/"+field+" unexpected")
		}
	}
	var input map[string]any
	if err := realCaseRead(filepath.Join(kit, "cases", id, "input.json"), &input); err != nil {
		t.Fatal(err)
	}
	problems = append(problems, realCaseDiff(id, "record/judge_input", realCaseJudgeInput(input), realCaseJudgeInput(realCaseObject(record["judge_input"])))...)
	problems = append(problems, realCaseDiff(id, "record/judge_output", c.Expect["judge_output"], record["judge_output"])...)
	var printed any
	d := json.NewDecoder(strings.NewReader(out))
	d.UseNumber()
	if err := d.Decode(&printed); err != nil {
		problems = append(problems, fmt.Sprintf("%s judge_output unreadable: %v", id, err))
	} else {
		problems = append(problems, realCaseDiff(id, "judge_output", c.Expect["judge_output"], printed)...)
	}
	for _, field := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
		problems = append(problems, realCaseDiff(id, "record/"+field, c.Expect[field], record[field])...)
	}
	for field, want := range map[string]any{"record_version": "2.0", "spec_version": "2.0", "mode": "offline", "host": host, "rules": rules, "exit_code": c.Expect["exit_code"], "judge_rejected": false} {
		problems = append(problems, realCaseDiff(id, "record/"+field, want, record[field])...)
	}
	// Check the declared causes and reject every extra cause QE24 generates.
	generated := strings.Fields("ordinary_run_failed rejection_is_success flag_check_not_held stream_cut change_not_detectable home_not_inspected read_back_missing read_back_unusable refusal_not_shown flag_control_inconclusive confirmation_not_shown rows_cut rows_unreadable zero_rows listing_incomplete no_credit_left remote_effect_unstated real_home_changed")
	wantCauses := map[string]any{}
	for _, v := range realCaseArray(c.Expect["causes"]) {
		row := realCaseObject(v)
		wantCauses[fmt.Sprint(row["check_id"])] = row["cause"]
	}
	gotCauses := map[string]any{}
	for _, v := range realCaseArray(record["next_actions"]) {
		row := realCaseObject(v)
		key := fmt.Sprint(row["check_id"])
		_, named := wantCauses[key]
		cause, _ := row["cause"].(string)
		if named || slices.Contains(generated, cause) {
			if _, duplicate := gotCauses[key]; duplicate {
				problems = append(problems, id+" causes/"+key+" duplicated")
			}
			gotCauses[key] = row["cause"]
		}
	}
	problems = append(problems, realCaseDiff(id, "causes", wantCauses, gotCauses)...)
	anchor := realCaseObject(realCaseObject(c.Expect["judge_output"])["anchor"])
	if c.Input.Request == "anchor" && anchor["result"] == "anchored" {
		if baseline == nil {
			problems = append(problems, id+" baseline missing")
		} else {
			var preimages map[string]any
			if err := realCaseRead(filepath.Join(kit, "cases", id, "preimages.json"), &preimages); err != nil {
				t.Fatal(err)
			}
			wantedPreimages := map[string]any{}
			for _, v := range realCaseArray(realCaseObject(anchor["baseline"])["entries"]) {
				key := fmt.Sprint(realCaseObject(v)["check_id"])
				pre, present := preimages[key]
				if !present && l.Baseline != "" {
					var old map[string]any
					if err := realCaseRead(l.Baseline, &old); err != nil {
						t.Fatal(err)
					}
					pre = realCaseObject(old["preimages"])[key]
				}
				wantedPreimages[key] = pre
			}
			for field, want := range map[string]any{"subject_file_path": canonical, "subject_file_digest": subjectDigest, "rulebook_version": "1.1", "preimages": wantedPreimages, "live_preimages": map[string]any{}} {
				problems = append(problems, realCaseDiff(id, "baseline/"+field, want, baseline[field])...)
			}
			for field, want := range map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "lane": "offline", "baseline": anchor["baseline"], "rules": map[string]any{"judge": realCaseObject(rules["judge"])["digest"], "conformance": realCaseObject(rules["conformance"])["digest"], "approved": rules["approved"]}} {
				problems = append(problems, realCaseDiff(id, "baseline/"+field, want, baseline[field])...)
			}
			if _, ok := baseline["standings"]; ok {
				problems = append(problems, id+" baseline/standings unexpected")
			}
		}
	} else if baseline != nil {
		problems = append(problems, id+" baseline unexpected")
	}
	return problems
}

// QT7: released CLI, released source, exact calls and independent disk inventory.
func TestRealCases(t *testing.T) {
	// QE19: compare every selected case against its independent expected artifacts.
	start := time.Now()
	root := kitpath.Resolve(".", ".")
	kit := filepath.Join(root, "docs/specs/conformance")
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]realCaseDocument{}
	ids := []string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			t.Fatalf("case entry is not a directory: %s", entry.Name())
		}
		var c realCaseDocument
		if err := realCaseRead(filepath.Join(kit, "cases", entry.Name(), "case.json"), &c); err != nil {
			t.Fatalf("%s case unreadable: %v", entry.Name(), err)
		}
		if c.ID != entry.Name() {
			t.Fatalf("%s case id %s", entry.Name(), c.ID)
		}
		if c.Input.Mode != "offline" && c.Input.Mode != "live" && c.Input.Mode != "replay" {
			t.Fatalf("%s invalid mode %q", c.ID, c.Input.Mode)
		}
		if c.Input.Mode == "offline" {
			if c.Kind != "judge-checked" && c.Kind != "derivation-only" {
				t.Fatal(c.ID, "unknown kind")
			}
			docs[c.ID] = c
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no offline case directories")
	}
	slices.Sort(ids)
	var manifest struct {
		Cases []struct {
			ID    string `json:"id"`
			Route string `json:"route"`
		} `json:"cases"`
	}
	if err := realCaseRead(filepath.Join(root, "testdata/offline-case-match.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	routes := map[string]string{}
	for _, row := range manifest.Cases {
		if _, exists := routes[row.ID]; exists {
			t.Fatal("duplicate route", row.ID)
		}
		routes[row.ID] = row.Route
	}
	// The match list inventories historical inputs. Newly authored current
	// cases have no sealed input to match and run directly under QT7.
	for _, id := range ids {
		if _, historical := routes[id]; !historical {
			routes[id] = "real"
		}
	}
	pendingBytes, err := os.ReadFile(filepath.Join(root, "testdata/offline-cases-pending.txt"))
	if err != nil {
		t.Fatal(err)
	}
	pending := []string{}
	if len(pendingBytes) > 0 {
		if pendingBytes[len(pendingBytes)-1] != '\n' {
			t.Fatal("pending list must end with newline")
		}
		pending = strings.Split(strings.TrimSuffix(string(pendingBytes), "\n"), "\n")
	}
	for _, problem := range realCaseCoverage(routes, ids, pending) {
		t.Error(problem)
	}
	if t.Failed() {
		t.FailNow()
	}
	selected, err := realCasePart(ids, os.Getenv("PQL_REAL_CASE_PART"))
	if err != nil {
		t.Fatal(err)
	}
	assets := filepath.Join(kit, "subjects")
	buildRoot := t.TempDir()
	released := filepath.Join(buildRoot, "pql")
	realCaseBuild(t, root, released, "", "./cmd/pql")
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	host, releaseRules := realCaseFacts(t, root, released)
	_, testRules := realCaseFacts(t, root, testBinary)
	forms := map[string]string{}
	recordings := map[string]map[string]map[string]any{}
	// Build serially once per distinct form, before putting the machine under
	// process load. Individual case failures never cause a retry or a skip.
	for _, id := range selected {
		form := docs[id].Input.Form
		if _, ok := forms[form]; ok {
			continue
		}
		var recording map[string]any
		if err := realCaseRead(filepath.Join(kit, "recordings", form+".json"), &recording); err != nil {
			t.Fatalf("%s recording: %v", id, err)
		}
		binary := filepath.Join(buildRoot, form)
		realCaseForm(t, root, form, binary, recording)
		forms[form] = binary
		runs := map[string]map[string]any{}
		for _, v := range realCaseArray(recording["invocations"]) {
			row := realCaseObject(v)
			key := realCaseJSON(row["key"])
			if runs[key] != nil {
				t.Fatalf("%s recording duplicate key %s", id, key)
			}
			runs[key] = realCaseObject(row["run"])
		}
		recordings[form] = runs
	}
	buildSeconds := time.Since(start).Seconds()
	rows := []realCaseTiming{}
	var mu sync.Mutex
	t.Run("cases", func(t *testing.T) {
		sem := make(chan struct{}, runtime.NumCPU())
		for _, id := range selected {
			c := docs[id]
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				sem <- struct{}{}
				defer func() { <-sem }()
				row := realCaseTiming{ID: c.ID, Problems: []string{}}
				// A row is emitted even on fatal assembly/read errors, but its run times
				// remain zero and the inventory check independently rejects it.
				defer func() { mu.Lock(); rows = append(rows, row); mu.Unlock() }()
				for pass := 0; pass < 2; pass++ {
					l := realCaseAssemble(t, kit, assets, c, forms[c.Input.Form])
					args := realCaseArgs(c, l)
					env := realCaseEnvironment(map[string]string{"HOME": l.Home, "XDG_CONFIG_HOME": l.Config, "TMPDIR": l.Temp, "PQL_REAL_CASE_WORKER": "", "PQL_REAL_CASE_RESULT": ""})
					began := time.Now()
					code, out, diag := 0, "", ""
					var runErr error
					var notedCalls [][]any
					rules := releaseRules
					if pass == 0 {
						code, out, diag, runErr = realCaseExec(released, args, env)
						row.Released = time.Since(began).Seconds()
					} else {
						request, resultPath := filepath.Join(l.Root, "args.json"), filepath.Join(l.Root, "worker.json")
						realCaseWrite(t, request, []byte(realCaseJSON(args)), 0600)
						env = realCaseEnvironment(map[string]string{"HOME": l.Home, "XDG_CONFIG_HOME": l.Config, "TMPDIR": l.Temp, "PQL_REAL_CASE_WORKER": request, "PQL_REAL_CASE_RESULT": resultPath})
						workerCode, workerOut, workerDiag, e := realCaseExec(testBinary, []string{"-test.run=^TestRealCasesWorker$", "-test.v"}, env)
						row.Noted = time.Since(began).Seconds()
						if e != nil || workerCode != 0 {
							t.Fatalf("%s worker: %d %v %s %s", c.ID, workerCode, e, workerOut, workerDiag)
						}
						var result realCaseWorkerResult
						if err := realCaseRead(resultPath, &result); err != nil {
							t.Fatal(err)
						}
						code, out, diag = result.Exit, result.Out, result.Diagnostic
						rules = testRules
						keys := []any{}
						for _, call := range result.Calls {
							keys = append(keys, call.Key)
							want, ok := recordings[c.Input.Form][realCaseJSON(call.Key)]
							if !ok {
								row.Problems = append(row.Problems, c.ID+" recording/key missing "+realCaseJSON(call.Key))
							} else {
								row.Problems = append(row.Problems, realCaseDiff(c.ID, "recording/run", want, call.Run)...)
								row.Problems = append(row.Problems, realCaseBudget(c.ID, call)...)
							}
							if call.Budget {
								row.EndedByBudget = true
								row.Budget += float64(call.BudgetSeconds)
							}
						}
						notedCalls = append(notedCalls, keys)
					}
					if runErr != nil {
						t.Fatal(c.ID, runErr)
					}
					row.Problems = append(row.Problems, realCaseCompare(t, c, kit, l, host, rules, code, out, diag, notedCalls...)...)
				}
				for _, p := range row.Problems {
					t.Error(p)
				}
			})
		}
	})
	slices.SortFunc(rows, func(a, b realCaseTiming) int { return strings.Compare(a.ID, b.ID) })
	for _, p := range realCaseInventory(selected, rows) {
		t.Error(p)
	}
	seconds, budget := 0.0, 0.0
	evaluated := 0
	evaluatedIDs := []string{}
	for _, r := range rows {
		if r.Released <= 0 || r.Noted <= 0 {
			t.Errorf("%s result not evaluated twice", r.ID)
		} else {
			evaluated++
			evaluatedIDs = append(evaluatedIDs, r.ID)
		}
		seconds += r.Released + r.Noted
		budget += 2 * r.Budget
	}
	scale := float64(len(ids)) / float64(max(1, evaluated))
	part, parts := 1, 1
	if rawPart := os.Getenv("PQL_REAL_CASE_PART"); rawPart != "" {
		_, _ = fmt.Sscanf(rawPart, "%d/%d", &part, &parts)
	}
	summary := map[string]any{"part": part, "parts": parts, "evaluated_ids": evaluatedIDs, "wall_seconds": time.Since(start).Seconds(), "build_seconds": buildSeconds, "offline_directories": len(ids), "selected_ids": selected, "evaluated": evaluated, "processors": runtime.NumCPU(), "cases": rows, "projection": map[string]any{"valid": evaluated == len(rows) && evaluated > 0, "method": "sample mix; summed case seconds divided by processors, plus fixed build time; budget wait estimated from noted calls in both passes", "growing_work_seconds": max(0, seconds-budget) * scale, "budget_wait_seconds": budget * scale, "ideal_parallel_wall_seconds": buildSeconds + seconds*scale/float64(runtime.NumCPU()), "serial_wall_seconds": buildSeconds + seconds*scale}}
	raw := []byte(realCaseJSON(summary))
	if path := os.Getenv("PQL_REAL_CASE_SUMMARY"); path != "" {
		realCaseWrite(t, path, append(raw, '\n'), 0600)
	}
	t.Log(string(raw))
}

// Each mutant changes only test-owned inputs to the actual comparison. No
// engine edits, replacement verdicts, expected-difference list or retry.
// QT7: mutations must be rejected with the case and changed member.
func TestRealCasesControls(t *testing.T) {
	id := "renamed-control-case"
	key := map[string]any{"words": []any{"list"}}
	calls := []any{key}
	check := func(t *testing.T, member string, problems []string) {
		t.Helper()
		if len(problems) == 0 {
			t.Fatal("mutant survived", member)
		}
		if !strings.Contains(strings.Join(problems, "\n"), id) || !strings.Contains(strings.Join(problems, "\n"), member) {
			t.Fatalf("diagnostic lacks case/member: %v", problems)
		}
	}
	t.Run("DroppedCall", func(t *testing.T) { check(t, "expect.calls", realCaseCalls(id, calls, nil)) })
	t.Run("ExtraCall", func(t *testing.T) {
		check(t, "expect.calls", realCaseCalls(id, calls, append(slices.Clone(calls), map[string]any{"words": []any{"extra"}})))
	})
	t.Run("ChangedExpectedValue", func(t *testing.T) {
		check(t, "exit_code", realCaseDiff(id, "exit_code", json.Number("0"), json.Number("1")))
	})
	t.Run("RemovedResult", func(t *testing.T) { check(t, "result", realCaseInventory([]string{id}, nil)) })
	for _, member := range []string{"end", "stdout", "stderr", "home_changes", "planted", "leak_scan", "printed_value"} {
		t.Run("ChangedRecording_"+member, func(t *testing.T) {
			run := realCaseRun(observe.Run{}, observe.Spec{})
			changed := realCaseObject(realCaseNormalize(run))
			changed[member] = map[string]any{"mutated": true}
			check(t, member, realCaseDiff(id, "recording/run", changed, run))
		})
	}
	t.Run("Positive", func(t *testing.T) {
		if p := realCaseCalls(id, calls, append(slices.Clone(calls), key)); len(p) > 0 {
			t.Fatal(p)
		}
		run := realCaseRun(observe.Run{}, observe.Spec{})
		if p := realCaseDiff(id, "recording/run", run, run); len(p) > 0 {
			t.Fatal(p)
		}
	})
	t.Run("Parts", func(t *testing.T) {
		ids := []string{"a", "b", "c", "d", "e"}
		got := []string{}
		for i := 1; i <= 3; i++ {
			part, err := realCasePart(ids, fmt.Sprintf("%d/3", i))
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, part...)
		}
		slices.Sort(got)
		if !slices.Equal(ids, got) {
			t.Fatal("parts lost cases", got)
		}
		if _, err := realCasePart(ids, "0/3"); err == nil {
			t.Fatal("invalid part accepted")
		}
	})
}

func TestRealCasesRawSerialization(t *testing.T) {
	// A producer's strict JSON number must remain numeric at every depth.
	r := observe.Run{Stdout: []byte("123\n"), StdoutSeen: 4, StdoutCut: true, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: strictjson.Object{"values": strictjson.Array{strictjson.Number("123"), nil, true}}}}}
	r.Details.Stdout = observe.StreamDetails{Digest: fmt.Sprintf("%x", sha256.Sum256(r.Stdout)), Head: "123\n", Kept: false}
	r.Details.Stderr = observe.StreamDetails{Digest: fmt.Sprintf("%x", sha256.Sum256(nil)), Kept: true}
	got := realCaseRun(r, observe.Spec{})
	want := map[string]any{"value": map[string]any{"values": []any{json.Number("123"), nil, true}}}
	if p := realCaseDiff("raw-serialization", "printed_value", want, got["printed_value"]); len(p) > 0 {
		t.Fatal(p)
	}
	stdout := realCaseObject(got["stdout"])
	if stdout["kept"] != "MTIzCg==" || stdout["cut"] != true || stdout["bytes"] != json.Number("4") {
		t.Fatal("cut stdout must retain every kept byte", stdout)
	}
	// Canary replacement precedes all stream counts, heads and digests.
	canary := "pqlcanary" + strings.Repeat("1", 32)
	r.Stdout = []byte(canary)
	r.StdoutSeen = int64(len(canary))
	r.StdoutCut = false
	r.Details.Stdout = observe.StreamDetails{Digest: fmt.Sprintf("%x", sha256.Sum256(r.Stdout)), Head: canary, Kept: true}
	got = realCaseRun(r, observe.Spec{Canary: canary})
	stdout = realCaseObject(got["stdout"])
	masked := "pqlcanary" + strings.Repeat("0", 32)
	if stdout["head"] != masked || stdout["sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(masked))) || stdout["kept"] != base64.StdEncoding.EncodeToString([]byte(masked)) {
		t.Fatal("canary stream was not normalized", stdout)
	}
	home := t.TempDir()
	realCaseWrite(t, filepath.Join(home, "leak"), []byte(canary), 0600)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(canary)))
	r.Details.Home.Changes = []observe.HomeChange{{Path: "leak", Kind: "file", Change: "created", Digest: &digest}}
	r.Details.Printed = &observe.PrintedValue{Value: strictjson.Object{canary: strictjson.Array{canary}}}
	r.Details.LeakScan.Leaks = []observe.Leak{{Place: "home/" + canary, Encoding: "plain"}}
	got = realCaseRun(r, observe.Spec{Canary: canary, HomePath: home})
	if p := realCaseDiff("raw-serialization", "printed_value", map[string]any{"value": map[string]any{masked: []any{masked}}}, got["printed_value"]); len(p) > 0 {
		t.Fatal(p)
	}
	leak := realCaseObject(realCaseArray(realCaseObject(got["leak_scan"])["leaks"])[0])
	if leak["place"] != "home/"+masked {
		t.Fatal("leak location was not normalized", leak)
	}
	change := realCaseObject(realCaseArray(got["home_changes"])[0])
	if change["sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(masked))) {
		t.Fatal("home content digest was not normalized", change)
	}
}

func TestRealCasesCoverage(t *testing.T) {
	routes := map[string]string{"a": "real", "b": "real", "c": "reason"}
	if p := realCaseCoverage(routes, []string{"a"}, []string{"b"}); len(p) != 0 {
		t.Fatal(p)
	}
	for _, tc := range []struct {
		name          string
		dirs, pending []string
	}{
		{"missing", nil, []string{"b"}},
		{"both", []string{"a", "b"}, []string{"b"}},
		{"not-real", []string{"a"}, []string{"b", "c"}},
		{"duplicate", []string{"a"}, []string{"b", "b"}},
		{"unsorted", nil, []string{"b", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if p := realCaseCoverage(routes, tc.dirs, tc.pending); len(p) == 0 {
				t.Fatal("invalid coverage accepted")
			}
		})
	}
	if _, err := realCasePart([]string{"a"}, "2/2"); err == nil {
		t.Fatal("empty part accepted")
	}
}
