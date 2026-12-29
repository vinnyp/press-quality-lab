package plan

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func liveRead(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func liveJSON(t *testing.T, name string) Object {
	t.Helper()
	b := liveRead(t, name)
	v, ok := strictjson.Read(b, strictjson.Bounds{Bytes: len(b), Depth: 100, NumberChars: 4096, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("fixture JSON")
	}
	return obj(v)
}
func liveCanonical(t *testing.T, v any) string {
	t.Helper()
	b, e := jcs.Canonical(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func liveInput(t *testing.T, source string, meta Object) Input {
	t.Helper()
	s := liveJSON(t, filepath.Join(source, text(obj(meta["input"])["subject_file"])))
	in := Input{Subject: s, Mode: Mode(text(obj(meta["input"])["mode"])), Files: map[string][]byte{}}
	for _, v := range arr(obj(meta["input"])["scope"]) {
		in.Scopes = append(in.Scopes, rulebook.Scope(text(v)))
	}
	root := "../../testdata/live-subject/assets"
	if !in.Mode.IsLive() {
		root = filepath.Join("../../", kitpath.Current, "subjects", text(obj(meta["input"])["form"]))
	}
	if seed, ok := s["seed"].(string); ok {
		base := filepath.Join(root, seed)
		e := filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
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
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	base := filepath.Join(root, "computations")
	if _, e := os.Stat(base); e == nil {
		e = filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() {
				rel, e := filepath.Rel(root, p)
				if e != nil {
					return e
				}
				in.Files[filepath.ToSlash(rel)] = liveRead(t, p)
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	return in
}

// QT6 supplies independent preimages, required entries and QL26 documents. This
// test exercises declaration placement, rather than rehashing expected preimages.
func TestLiveCorpus(t *testing.T) {
	paths, e := formtest.CaseFiles(".")
	if e != nil {
		t.Fatal(e)
	}
	pending := readCorpusPending(t, paths)
	ids, plans, skipped, ran, declaredPlans := 0, 0, 0, 0, 0
	defer func() {
		t.Logf("live corpus: %d pending cases skipped; %d cases ran; %d stated plans compared", skipped, ran, plans)
		if ran == 0 {
			t.Log("zero live cases evaluated")
		}
	}()
	for _, p := range paths {
		meta := liveJSON(t, p)
		mode := Mode(text(obj(meta["input"])["mode"]))
		if !mode.IsLive() {
			continue
		}
		source := filepath.Dir(p)
		if _, e := os.Stat(filepath.Join(source, "preimages.json")); os.IsNotExist(e) {
			continue
		}
		ids++
		if text(obj(obj(meta["input"])["live"])["plan"]) != "" {
			declaredPlans++
		}
		if pending[filepath.Base(source)] {
			skipped++
			continue
		}
		ran++
		t.Run(strings.ReplaceAll(filepath.Base(source), "-", ""), func(t *testing.T) {
			in := liveInput(t, source, meta)
			// The corpus supplies this synthetic current-condition snapshot;
			// its plan-only document separately exercises an absent frozen list.
			in.SteeringConditions = map[string]string{"find-listing": "36c09f50557530e4649ad024c9998b5fee96d948ee45e1bd465a238f54c1ab0b"}
			got, e := Build(in)
			if e != nil {
				t.Fatal(e)
			}
			expectedCauses := map[string]string{}
			for _, v := range arr(obj(meta["live_expect"])["causes"]) {
				c := obj(v)
				expectedCauses[text(c["check_id"])] = text(c["cause"])
			}
			for id, cause := range plannedCauses(got) {
				if expectedCauses[id] != cause {
					t.Errorf("check %s planned cause %s, corpus cause %s", id, cause, expectedCauses[id])
				}
			}
			wantPreimages := liveJSON(t, filepath.Join(source, "preimages.json"))
			actual := plannedCauses(got)
			wantCounts, gotCounts := map[string]int{}, map[string]int{}
			for id, cause := range expectedCauses {
				pre := obj(wantPreimages[id])
				f, probe := pre["family"], pre["probe"]
				live := obj(in.Subject["live"])
				// QL49 canary form; QL12 unfilled MCP; QL48 unfilled output budget; QL52 unfilled sync.
				decided := cause == "canary_form_short" || cause == "placeholder_unfilled" &&
					(f == "mcp" && (placeholder(live["mcp"]) || probe == "forced_budget" && placeholder(obj(live["mcp"])["output_budget"])) || f == "sync" && placeholder(live["sync"]))
				if decided {
					wantCounts[cause]++
					if actual[id] != cause {
						t.Errorf("check %s missing planned cause %s (got %s)", id, cause, actual[id])
					}
				}
			}
			for _, cause := range actual {
				gotCounts[cause]++
			}
			if !reflect.DeepEqual(gotCounts, wantCounts) {
				t.Errorf("planned cause counts %v, want %v", gotCounts, wantCounts)
			}
			pres := Object{}
			required := Object{}
			for _, ch := range got.Checks {
				pres[ch.ID] = ch.Preimage
				required[ch.ID] = ch.Required
			}
			expectedKeys := map[string]bool{}
			placedKeys := map[string]bool{}
			for _, v := range arr(meta["invocations"]) {
				expectedKeys[liveCanonical(t, v)] = true
			}
			for _, ch := range got.Checks {
				if ch.Required["kind"] != "prompt" && !store.LivePreimageValid(ch.Preimage) {
					t.Error("preimage envelope refused")
				}
				for _, k := range ch.Keys {
					// Corpus invocation rows describe subject invocations; computation keys
					// are tested independently below.
					if k["computation"] != nil {
						continue
					}
					placedKeys[liveCanonical(t, k)] = true
					if k["kind"] == "tool_call" {
						placedKeys[liveCanonical(t, k["start"])] = true
					}
					if !expectedKeys[liveCanonical(t, k)] {
						t.Errorf("unexpected invocation: %s", liveCanonical(t, k))
					}
				}
			}
			for _, v := range arr(meta["invocations"]) {
				k := obj(v)
				if !placedKeys[liveCanonical(t, k)] && !corpusDynamicKey(in.Subject, got, k) {
					t.Errorf("unplanned corpus invocation: %s", liveCanonical(t, k))
				}
			}

			want := liveJSON(t, filepath.Join(source, "preimages.json"))
			if liveCanonical(t, pres) != liveCanonical(t, want) {
				for id, pre := range want {
					if _, ok := pres[id]; !ok {
						t.Errorf("missing %s: %s/%v %v", id, obj(pre)["family"], obj(pre)["probe"], obj(pre)["invocation"])
					}
				}
				for id, pre := range pres {
					if _, ok := want[id]; !ok {
						t.Errorf("extra %s: %s", id, liveCanonical(t, pre))
					}
				}
				t.Error("preimages differ")
			}
			wantRequired := Object{}
			for _, v := range arr(liveJSON(t, filepath.Join(source, "input.json"))["required"]) {
				wantRequired[text(obj(v)["id"])] = v
			}
			if liveCanonical(t, required) != liveCanonical(t, wantRequired) {
				liveDiff(t, "required", required, wantRequired)
			}
			planPath := text(obj(obj(meta["input"])["live"])["plan"])
			if planPath == "" {
				return
			}
			wantPlan := liveJSON(t, filepath.Join(source, planPath))
			steeringInput := SteeringPlanInput{}
			if args := obj(meta["input"]); args["agent"] != nil {
				steeringInput.Agent = text(args["agent"])
				steeringInput.Script = liveRead(t, filepath.Join(source, text(args["agent_script"])))
				steeringInput.Cap = args["steering_cap"]
			}
			doc, e := got.StatedPlan(StatedInput{Steering: steeringInput, Request: text(obj(meta["input"])["request"]), Nonce: text(wantPlan["nonce"]), SubjectBytes: liveRead(t, filepath.Join(source, text(obj(meta["input"])["subject_file"]))), BinaryDigest: text(obj(wantPlan["digests"])["binary"]), RelayDigest: text(obj(wantPlan["digests"])["relay"]), MCPDigest: obj(wantPlan["digests"])["mcp_executable"], RecordTo: wantPlan["record_to"]})
			if e != nil {
				t.Fatal(e)
			}
			plans++
			if liveCanonical(t, doc) != liveCanonical(t, wantPlan) {
				liveDiff(t, "plan", doc, wantPlan)
			}
		})
	}
	// Collection 1.3 adds seven live/replay identity cases and four plans:
	// three steering scope cells and the version 1.2 conformance control.
	// Collection 1.4 adds the live and replay cases for hints, exclusions and rows.
	// Collection 1.5 adds 65 with ids and 28 plans, for the mask, JSON escape,
	// guard, store description and version 1.4 file cases.
	if ids != 616 || declaredPlans != 298 {
		t.Fatalf("corpus inventory: ids=%d plans=%d", ids, plans)
	}
	if ids == 0 {
		t.Fatal("no live corpus")
	}
	t.Logf("compared %d id cases and %d stated plans", ran, plans)
}

func liveDiff(t *testing.T, path string, got, want any) {
	t.Helper()
	if liveCanonical(t, got) == liveCanonical(t, want) {
		return
	}
	g, w := obj(got), obj(want)
	if g != nil && w != nil {
		for k, v := range w {
			liveDiff(t, path+"."+k, g[k], v)
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				t.Errorf("%s.%s extra", path, k)
			}
		}
		return
	}
	ga, wa := arr(got), arr(want)
	if ga != nil && wa != nil && len(ga) == len(wa) {
		for i := range wa {
			liveDiff(t, path+"["+strconv.Itoa(i)+"]", ga[i], wa[i])
		}
		return
	}
	t.Errorf("%s got %s want %s", path, liveCanonical(t, got), liveCanonical(t, want))
}

func liveFixture(t *testing.T, id string) Input {
	t.Helper()
	source := filepath.Join("../../", kitpath.Current, "cases", id)
	return liveInput(t, source, liveJSON(t, filepath.Join(source, "case.json")))
}
func mustLive(t *testing.T, in Input) Plan {
	t.Helper()
	p, e := Build(in)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func findLive(t *testing.T, p Plan, f string, probe any, words Array) Check {
	t.Helper()
	for _, ch := range p.Checks {
		pre := ch.Preimage
		if pre["family"] == f && pre["probe"] == probe && (words == nil || same(obj(pre["invocation"])["words"], words)) {
			return ch
		}
	}
	t.Fatalf("missing %s/%v %v", f, probe, words)
	return Check{}
}
func statedFixture(t *testing.T, p Plan) (Object, string) {
	t.Helper()
	in := StatedInput{Request: "grade", Nonce: strings.Repeat("0", 32), SubjectBytes: []byte(liveCanonical(t, p.input.Subject)), BinaryDigest: strings.Repeat("0", 64), RelayDigest: strings.Repeat("0", 64)}
	doc, e := p.StatedPlan(in)
	if e != nil {
		t.Fatal(e)
	}
	d, e := PlanDigest(doc)
	if e != nil {
		t.Fatal(e)
	}
	return doc, d
}

func TestLiveIdentityRules(t *testing.T) {
	in := liveFixture(t, "case-182")
	a := mustLive(t, in)
	b := mustLive(t, in)
	liveDiff(t, "repeat", findLive(t, a, "byte_bound", nil, Array{"list"}).Preimage, findLive(t, b, "byte_bound", nil, Array{"list"}).Preimage)
	in.Mode = ReplayMode
	r := mustLive(t, in)
	if findLive(t, a, "byte_bound", nil, Array{"list"}).ID != findLive(t, r, "byte_bound", nil, Array{"list"}).ID {
		t.Fatal("replay changed id")
	}
	in.Mode = OfflineMode
	o := mustLive(t, in)
	off := ""
	for _, ch := range o.Checks {
		if ch.Preimage["probe"] == "byte_bound" && same(ch.Preimage["words"], Array{"list"}) {
			off = ch.ID
		}
	}
	if off == "" || off == findLive(t, a, "byte_bound", nil, Array{"list"}).ID {
		t.Fatal("offline and live schemes collided")
	}
	in.Mode = LiveMode
	decl := obj(arr(obj(in.Subject["live"])["commands"])[0])
	decl["volatile"] = Object{"request": Array{}, "response": Array{"/time"}, "output": Array{}}
	changed := mustLive(t, in)
	for i, ch := range changed.Checks {
		pre := ch.Preimage
		target := obj(pre["invocation"])
		wantChange := same(target["words"], Array{"list"}) || pre["family"] == "sync" && (pre["probe"] == "list" || pre["probe"] == "completeness")
		if (a.Checks[i].ID != ch.ID) != wantChange {
			t.Fatalf("volatile scope %s/%v", pre["family"], pre["probe"])
		}
	}
	// Changing the base-URL variable, credentials' form, and pacing is outside
	// the id, except the key-leak check's declared names and locations.
	before := mustLive(t, in)
	live := obj(in.Subject["live"])
	live["base_url"] = Object{"env": "DIFFERENT_BASE"}
	live["pacing_ms"] = number(17)
	obj(arr(live["credentials"])[0])["form"] = Object{"prefix": "synthetic-", "length": number(30), "alphabet": "hex-lower"}
	after := mustLive(t, in)
	for i, ch := range before.Checks {
		if ch.ID != after.Checks[i].ID {
			t.Fatal("transport or credential form entered id")
		}
	}
}
func TestStatedDigestAndCounts(t *testing.T) {
	in := liveFixture(t, "case-182")
	p := mustLive(t, in)
	a, ad := statedFixture(t, p)
	if obj(a["totals"])["calls"] != number(55) {
		t.Fatal("planned calls")
	}
	doc := copyObject(a)
	doc["request"] = "anchor"
	bd, e := PlanDigest(doc)
	if e != nil || bd == ad {
		t.Fatal("request omitted from digest")
	}
	doc = copyObject(a)
	doc["nonce"] = strings.Repeat("1", 32)
	bd, e = PlanDigest(doc)
	if e != nil || bd == ad {
		t.Fatal("nonce omitted from digest")
	}
	live := obj(in.Subject["live"])
	live["origin"] = "https://changed.example"
	b, bd := statedFixture(t, mustLive(t, in))
	if bd == ad || liveCanonical(t, a["totals"]) != liveCanonical(t, b["totals"]) {
		t.Fatal("origin digest/totals")
	}
	c := obj(arr(live["commands"])[4])
	c["remote_safe"] = true
	with := mustLive(t, in)
	d, _ := statedFixture(t, with)
	if intValue(obj(d["totals"])["calls"]) <= 55 || !strings.Contains(liveCanonical(t, d["notices"]), "remote_writes") {
		t.Fatal("writer count or notice missing")
	}
}
func TestRunOncePlacement(t *testing.T) {
	in := liveFixture(t, "case-182")
	c := obj(arr(obj(in.Subject["live"])["commands"])[4])
	c["remote_safe"] = "once"
	p := mustLive(t, in)
	doc, _ := statedFixture(t, p)
	entry := obj(arr(doc["invocations"])[4])
	if entry["invocations"] != number(1) || entry["remote_write_runs"] != number(1) {
		t.Fatalf("run-once counts %v", entry)
	}
	var shared Object
	for _, ch := range p.Checks {
		pre := ch.Preimage
		if !same(obj(pre["invocation"])["words"], Array{"create"}) {
			continue
		}
		if pre["family"] == "error_path" && (pre["probe"] == "injected_429" || pre["probe"] == "injected_5xx") {
			t.Fatal("writer repeated")
		}
		if pre["family"] == "byte_bound" || pre["family"] == "exit_codes" {
			if len(ch.Keys) != 1 {
				t.Fatal("no shared run")
			}
			if shared == nil {
				shared = ch.Keys[0]
			} else {
				liveDiff(t, "shared", ch.Keys[0], shared)
			}
		}
	}
	if shared == nil {
		t.Fatal("writer never planned")
	}
	omissions := 0
	for _, o := range p.Omitted {
		if o.Cause == "run_once" {
			omissions++
		}
	}
	if omissions != 2 {
		t.Fatal("repeat omissions")
	}
}
func TestModeAndAbsencePlacement(t *testing.T) {
	in := liveFixture(t, "case-182")
	live := obj(in.Subject["live"])
	sync := obj(live["sync"])
	sync["search"] = "absent"
	sync["count"] = "absent"
	p := mustLive(t, in)
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "sync" {
			switch ch.Preimage["probe"] {
			case "search", "nonsense", "count":
				t.Fatal("absence placed")
			}
		}
	}
	n := 0
	for _, o := range p.Omitted {
		if o.Cause == "declared_absent" {
			n++
		}
	}
	if n != 3 {
		t.Fatal("absences not listed")
	}
	for _, mode := range []Mode{"unknown", LiveMode} {
		bad := in
		bad.Mode = mode
		if mode == LiveMode {
			bad.Scopes = []rulebook.Scope{rulebook.CompareScope}
		}
		_, e := Build(bad)
		f, ok := e.(*Fault)
		if !ok || f.Rule != "QL1" {
			t.Fatalf("mode/scope guard %v", e)
		}
	}
}
func TestInvocationKeyForms(t *testing.T) {
	s := Object{"live": Object{"env": Object{"Z": "last", "A": "first"}}}
	liveDiff(t, "step", LiveStepKey(s, "book", "read", 2, Array{"list", "--json"}), Object{"kind": "step", "runbook": "book", "step": "read", "position": number(2), "words": Array{"list", "--json"}, "env": Array{"A", "Z"}})
	liveDiff(t, "probe", ProbeKey("determinism", nil, Array{"read"}, 2), Object{"kind": "probe", "family": "determinism", "probe": nil, "words": Array{"read"}, "occurrence": number(2)})
	start := ServerStartKey(nil, "mcp", 1)
	liveDiff(t, "start", start, Object{"kind": "server_start", "runbook": nil, "family": "mcp", "occurrence": number(1)})
	liveDiff(t, "tool", ToolCallKey(start, "read", Object{"id": "a"}, 3), Object{"kind": "tool_call", "start": Object{"kind": "server_start", "runbook": nil, "family": "mcp", "occurrence": number(1)}, "tool": "read", "arguments": Object{"id": "a"}, "position": number(3)})
	liveDiff(t, "enumeration", EnumerationKey("after", 4), Object{"kind": "enumeration", "when": "after", "page": number(4)})
	liveDiff(t, "writer", commandInvocation(Object{"live_args": Array{"--json"}, "per_grade_arg": Object{"flag": "--grade"}}, Array{"create"}), Object{"words": Array{"create"}, "args": Array{"--json", "--grade={PER_GRADE}"}})
	liveDiff(t, "writer tool", toolArguments(Object{"per_grade_arg": Object{"argument": "grade"}}, Object{"id": "a"}), Object{"id": "a", "grade": "{PER_GRADE}"})
}
func TestBehaviourPrecedence(t *testing.T) {
	for _, row := range []struct {
		family    string
		probe     any
		dimension string
		inv       Object
		credit    bool
		want      string
		qualifies bool
	}{
		{"error_path", "canary_bad_key", "idempotency", Object{"tool": "write"}, true, "auth_and_errors", true},
		{"sync", "list", "execution", Object{"tool": "read"}, true, "sync", true},
		{"sync", "run", "execution", nil, true, "sync", false},
		{"mcp", "call", "execution", nil, true, "mcp", true},
		{"", "", "idempotency", Object{"tool": "write"}, true, "sync", true},
		{"", "", "execution", nil, true, "response_handling", true},
		{"", "", "execution", nil, false, "", false},
	} {
		ch := Check{Required: Object{"crediting": row.credit}, Preimage: Object{"family": row.family, "probe": row.probe, "dimension": row.dimension, "invocation": row.inv, "parameters": Object{"calls": Object{"min": number(1)}}, "expected": Object{"reads": Array{"read"}}}}
		got, q := placementBehaviour(ch)
		if got != row.want || q != row.qualifies {
			t.Fatalf("%s/%v tag %s/%v want %s/%v", row.family, row.probe, got, q, row.want, row.qualifies)
		}
	}
}
func TestExactPlanCosts(t *testing.T) {
	for _, r := range []struct {
		s    string
		n    int
		want string
	}{{"0.002", 22, "0.044"}, {"0.00000000000000000001", 65536, "0.00000000000000065536"}, {"12.5", 0, "0"}, {"1.25", 8, "10"}} {
		if got := DecimalProduct(r.s, r.n); got != r.want {
			t.Fatalf("decimal product %s want %s", got, r.want)
		}
	}
}

func TestLivePreimageEnvelope(t *testing.T) {
	p := mustLive(t, liveFixture(t, "case-184"))
	for _, ch := range p.Checks {
		if !store.LivePreimageValid(ch.Preimage) {
			t.Fatalf("valid preimage refused: %s/%v", ch.Preimage["family"], ch.Preimage["probe"])
		}
	}
	positive := findLive(t, p, "byte_bound", nil, Array{"list"}).Preimage
	for _, row := range []struct {
		name   string
		change func(Object)
	}{
		{"scheme", func(o Object) { o["scheme"] = "pql-check-id-1" }},
		{"offline field", func(o Object) { o["offline_args"] = Array{} }},
		{"missing field", func(o Object) { delete(o, "family") }},
		{"environment", func(o Object) { o["env"] = Object{"SETTING": "literal"} }},
		{"volatile index", func(o Object) {
			o["volatile"] = Array{Object{"invocation": Object{"words": Array{"list"}}, "request": Array{Object{"path": number(256)}}, "response": Array{}, "output": Array{}}}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			v := copyObject(positive)
			row.change(v)
			if store.LivePreimageValid(v) {
				t.Fatal("bad preimage accepted")
			}
		})
	}
}

// QT6 includes hypothetical targets of unobserved checks. QD2 help walks and
// QL52 search samples depend on observations, so placement fixes only their
// family and declaration-based words; the corpus supplies the observed suffix.
func corpusDynamicKey(s Object, p Plan, k Object) bool {
	if k["kind"] != "probe" || k["occurrence"] != number(1) {
		return false
	}
	words := arr(k["words"])
	has := func(f string, probe any) bool {
		for _, ch := range p.Checks {
			if ch.Preimage["family"] == f && ch.Preimage["probe"] == probe {
				return true
			}
		}
		return false
	}
	if k["family"] == "discovery" && k["probe"] == nil && len(words) > 0 && words[len(words)-1] == "--help" {
		return has("discovery", nil)
	}
	if k["family"] == "error_path" && k["probe"] == "canary_bad_key" {
		for _, ch := range p.Checks {
			if ch.Preimage["family"] == "error_path" && ch.Preimage["probe"] == "canary_bad_key" && len(ch.Keys) == 0 {
				inv := obj(ch.Preimage["invocation"])
				expected := append(append(Array{}, arr(inv["words"])...), arr(inv["args"])...)
				if same(words, expected) {
					return true
				}
			}
		}
		return false
	}
	if k["family"] != "sync" || (k["probe"] != "search" && k["probe"] != "nonsense") || !has("sync", k["probe"]) {
		return false
	}
	search := obj(obj(obj(s["live"])["sync"])["search"])
	prefix := append(append(Array{}, arr(search["words"])...), arr(search["store_only_args"])...)
	if len(words) != len(prefix)+1 || !same(words[:len(prefix)], prefix) {
		return false
	}
	query := text(words[len(prefix)])
	flag := obj(search["query"])["flag"]
	if flag != nil {
		return strings.HasPrefix(query, text(flag)+"=")
	}
	return obj(search["query"])["positional"] == true
}

// plannedCauses covers declaration decisions already made by placement, without
// inferring an outcome from absent run evidence.
func plannedCauses(p Plan) map[string]string {
	out := map[string]string{}
	for _, ch := range p.Checks {
		if len(ch.Keys) != 0 {
			continue
		}
		f, probe := ch.Preimage["family"], ch.Preimage["probe"]
		live := obj(ch.Subject["live"])
		if f == "mcp" && (placeholder(live["mcp"]) || probe == "forced_budget" && placeholder(obj(live["mcp"])["output_budget"])) || f == "sync" && placeholder(live["sync"]) {
			out[ch.ID] = "placeholder_unfilled"
		}
		for _, o := range p.Omitted {
			if o.Cause == "canary_form_short" && f == o.Family && probe == o.Probe && same(obj(ch.Preimage["invocation"])["words"], o.Target["words"]) {
				out[ch.ID] = o.Cause
			}
		}
	}
	return out
}
func TestPlannedCausesMatchEachCheck(t *testing.T) {
	for _, row := range []struct{ fixture, family, probe, cause string }{{"case-489", "error_path", "canary_bad_key", "canary_form_short"}, {"case-184", "mcp", "forced_budget", "placeholder_unfilled"}} {
		t.Run(row.cause, func(t *testing.T) {
			in := liveFixture(t, row.fixture)
			if row.cause == "placeholder_unfilled" {
				obj(obj(in.Subject["live"])["mcp"])["output_budget"] = Object{"placeholder": "Supply budget."}
			}
			p := mustLive(t, in)
			ch := findLive(t, p, row.family, row.probe, nil)
			got := plannedCauses(p)
			if got[ch.ID] != row.cause {
				t.Fatalf("causes=%v, want %s for %s", got, row.cause, ch.ID)
			}
			if _, exists := got["unrelated"]; exists {
				t.Fatal("unrelated check acquired cause")
			}
		})
	}
}

func TestLiveComputationKeysPlanned(t *testing.T) {
	p := mustLive(t, liveFixture(t, "case-294"))
	var found bool
	for _, ch := range p.Checks {
		if ch.Preimage["runbook"] != "reads" || ch.Preimage["step"] != "list-all" {
			continue
		}
		for _, key := range ch.Keys {
			if key["computation"] == nil {
				continue
			}
			want := Object{"computation": Array{"/usr/bin/printf", "0"}, "runbook": "reads", "step": "list-all", "words": nil, "home": "scratch"}
			if !reflect.DeepEqual(key, want) {
				t.Fatalf("got %+v want %+v", key, want)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("plan lacks expected computation key")
	}
}

func corpusPending(data string, ids map[string]bool) (map[string]bool, error) {
	pending := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		id := strings.TrimSpace(line)
		if id == "" || strings.HasPrefix(id, "#") {
			continue
		}
		if !ids[id] {
			return nil, fmt.Errorf("unknown pending case %s", id)
		}
		if pending[id] {
			return nil, fmt.Errorf("duplicate pending case %s", id)
		}
		pending[id] = true
	}
	return pending, nil
}

func readCorpusPending(t *testing.T, paths []string) map[string]bool {
	t.Helper()
	ids := map[string]bool{}
	for _, p := range paths {
		ids[filepath.Base(filepath.Dir(p))] = true
	}
	pending, err := corpusPending(string(liveRead(t, "../corpusrunner/pending.txt")), ids)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func TestCorpusPendingControls(t *testing.T) {
	for _, row := range []struct {
		name, text, fault string
		count             int
	}{
		{"empty", "# comment\n", "", 0},
		{"known", "case-001\n# reason\n", "", 1},
		{"unknown", "case-999\n", "unknown pending case case-999", 0},
		{"duplicate", "case-001\ncase-001\n", "duplicate pending case case-001", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := corpusPending(row.text, map[string]bool{"case-001": true})
			fault := ""
			if err != nil {
				fault = err.Error()
			}
			if fault != row.fault || len(got) != row.count {
				t.Fatalf("got %v, %q; want count %d, %q", got, fault, row.count, row.fault)
			}
		})
	}
}
