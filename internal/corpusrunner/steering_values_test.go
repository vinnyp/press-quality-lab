//go:build scripted

package corpusrunner

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type steeringValues struct {
	controlLog, controlCapture string
	transcriptRefs             map[string]map[string]any
	claudePath, claudeDigest   string
	claudeCopies               map[string]bool
	identities                 map[string]steeringChild
	launchCopies               map[string]string
	path, subject              string
	plan                       string
	plans                      map[string]string
	build                      string
	seeds                      map[string]any
}

// Only specification-defined metadata is normalized. Subject evidence,
// transcript values and sampling retain their literal JSON values.
func (v steeringValues) output(value any) any {
	doc := object(value)
	if doc == nil {
		return value
	}
	out := maps.Clone(doc)
	if plan := object(doc["plan"]); plan != nil && v.claudePath != "" {
		plan = maps.Clone(plan)
		if section := object(plan["steering"]); section != nil {
			section = maps.Clone(section)
			if claude, ok := section["claude_code"]; ok {
				section["claude_code"] = v.claudeOutput(claude, v.claudePath)
			}
			plan["steering"] = section
		}
		out["plan"] = plan
	}
	if item, ok := doc["store"]; ok {
		out["store"] = v.storeOutput(item)
	}
	if item, ok := doc["record_steering"]; ok {
		out["record_steering"] = v.recordOutput(item)
	}
	if lines, ok := doc["scorecard"].([]any); ok {
		mapped := make([]any, len(lines))
		for i, line := range lines {
			if text, ok := line.(string); ok {
				mapped[i] = v.scorecardLine(text)
			} else {
				mapped[i] = line
			}
		}
		out["scorecard"] = mapped
	}
	return out
}

func steeringRunValue(value any, actual, standin string) any {
	if actual != "" && value == actual {
		return standin
	}
	return map[string]any{"unmapped_run_value": value}
}

func (v steeringValues) storeOutput(value any) any {
	tree := object(value)
	if tree == nil {
		return value
	}
	out := map[string]any{}
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(v.path)))
	standin := fmt.Sprintf("%x", sha256.Sum256([]byte("/synthetic/subject.json")))
	zero := strings.Repeat("0", 64)
	for name, item := range tree {
		mapped := name
		if strings.HasPrefix(name, namespace+"/") {
			mapped = standin + strings.TrimPrefix(name, namespace)
		} else if strings.HasPrefix(name, standin+"/") {
			mapped = "unmapped_namespace/" + name
		}
		kind := filepath.Base(name)
		if v.claudePath != "" && v.seeds[name] == nil {
			if fields := object(item); fields != nil {
				fields = maps.Clone(fields)
				if kind == "launch.json" {
					if claude, ok := fields["claude_code"]; ok {
						copyPath, reason := v.launchedCopy(name, tree)
						output := v.claudeOutput(claude, copyPath)
						if out := object(output); out != nil && reason != "" {
							out = maps.Clone(out)
							out["path"] = launchRecordError(reason)
							output = out
						}
						fields["claude_code"] = output
					}
				}
				if kind == "process.json" {
					identity, reason := v.launchedIdentity(name, fields)
					start := identity.start
					if reason != "" {
						fields["pgid"] = launchRecordError(reason)
						fields["start"] = launchRecordError(reason)
					} else if identity.pid == 0 || fmt.Sprint(fields["pgid"]) != strconv.Itoa(identity.pid) {
						fields["pgid"] = map[string]any{"unmapped_run_value": fields["pgid"]}
					} else {
						fields["pgid"] = json.Number("1")
					}
					if reason == "" {
						fields["start"] = steeringRunValue(fields["start"], start, "synthetic-live")
					}
				}
				item = fields
			}
		}
		if fields := object(item); fields != nil && (kind == "launch.json" || kind == "observation.json") {
			fields = maps.Clone(fields)
			for member, current := range fields {
				switch member {
				case "pql_build":
					if kind == "observation.json" && v.seeds[name] == nil && !(fields["recovered"] == true && current == nil) {
						fields[member] = steeringRunValue(current, v.build, "synthetic")
					}
				case "subject_file":
					if kind == "launch.json" {
						fields[member] = steeringRunValue(current, v.path, "/synthetic/subject.json")
					}
				case "subject_digest":
					fields[member] = steeringRunValue(current, v.subject, zero)
				case "plan_digest":
					if kind == "launch.json" {
						digest := v.plans[name]
						if digest == "" {
							digest = v.plan
						}
						fields[member] = steeringRunValue(current, digest, zero)
					}
				}
			}
			item = fields
		}
		out[mapped] = item
	}
	return out
}

func (v steeringValues) recordOutput(value any) any {
	doc := object(value)
	if doc == nil {
		return value
	}
	out := maps.Clone(doc)
	if prompts, ok := doc["prompts"].([]any); ok {
		mapped := make([]any, len(prompts))
		for i, prompt := range prompts {
			mapped[i] = v.promptOutput(prompt)
		}
		out["prompts"] = mapped
	}
	return out
}

func (v steeringValues) promptOutput(value any) any {
	doc := object(value)
	if doc == nil {
		return value
	}
	out := maps.Clone(doc)
	if counts, ok := doc["pool"]; ok {
		out["pool"] = v.countsOutput(counts)
	}
	if earlier, ok := doc["earlier"].([]any); ok {
		mapped := make([]any, len(earlier))
		for i, pool := range earlier {
			mapped[i] = v.earlierOutput(pool)
		}
		out["earlier"] = mapped
	}
	return out
}

func (v steeringValues) earlierOutput(value any) any {
	doc := object(value)
	if doc == nil {
		return value
	}
	out := maps.Clone(doc)
	if counts, ok := doc["counts"]; ok {
		out["counts"] = v.countsOutput(counts)
	}
	return out
}

func (v steeringValues) countsOutput(value any) any {
	doc := object(value)
	if doc == nil {
		return value
	}
	out := maps.Clone(doc)
	if builds, ok := doc["builds"].([]any); ok {
		mapped := make([]any, len(builds))
		for i, build := range builds {
			mapped[i] = steeringRunValue(build, v.subject, strings.Repeat("0", 64))
		}
		out["builds"] = mapped
	}
	return out
}

var steeringBuildsText = regexp.MustCompile(`"builds"\s*:\s*\[[^\]]*\]`)

func (v steeringValues) scorecardLine(text string) string {
	doc := steeringJSON([]byte(strings.TrimSuffix(text, " not judged")))
	if doc == nil {
		return text
	}
	var mapped any
	if _, ok := doc["pool"]; ok {
		mapped = v.promptOutput(doc)
	} else if _, ok := doc["counts"]; ok {
		mapped = v.earlierOutput(doc)
	} else {
		return text
	}
	if steeringUnmapped(mapped) {
		return "unmapped run-dependent value: " + text
	}
	// Keep every other byte, including whitespace, other digests and the suffix.
	return steeringBuildsText.ReplaceAllStringFunc(text, func(builds string) string {
		return strings.ReplaceAll(builds, `"`+v.subject+`"`, `"`+strings.Repeat("0", 64)+`"`)
	})
}

func TestSteeringRunValues(t *testing.T) {
	v := steeringValues{path: "/run/subject.json", subject: strings.Repeat("a", 64), plan: strings.Repeat("b", 64)}
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(v.path)))
	standin := fmt.Sprintf("%x", sha256.Sum256([]byte("/synthetic/subject.json")))
	zero := strings.Repeat("0", 64)
	want := map[string]any{standin + "/1/launch.json": map[string]any{"subject_file": "/synthetic/subject.json", "subject_digest": zero, "plan_digest": zero, "claude_code": map[string]any{"digest": zero}}}
	for _, field := range []string{"control", "subject_file", "subject_digest", "plan_digest", "namespace", "standin_namespace", "standin_subject_digest", "standin_subject_file", "standin_plan_digest"} {
		t.Run(field, func(t *testing.T) {
			doc := map[string]any{"subject_file": v.path, "subject_digest": v.subject, "plan_digest": v.plan, "claude_code": map[string]any{"digest": zero}}
			key := namespace + "/1/launch.json"
			if field == "namespace" {
				key = strings.Repeat("c", 64) + "/1/launch.json"
			} else if field == "standin_namespace" {
				key = standin + "/1/launch.json"
			} else if strings.HasPrefix(field, "standin_") {
				member := strings.TrimPrefix(field, "standin_")
				doc[member] = zero
				if member == "subject_file" {
					doc[member] = "/synthetic/subject.json"
				}
			} else if field != "control" {
				doc[field] = strings.Repeat("c", 64)
			}
			err := steeringDifference("store", want, v.storeOutput(map[string]any{key: doc}))
			if (err == nil) != (field == "control") {
				t.Fatalf("comparison: %v", err)
			}
			if err != nil {
				member := "." + strings.TrimPrefix(field, "standin_")
				if strings.HasSuffix(field, "namespace") {
					member = "/1/launch.json"
				}
				if !strings.Contains(err.Error(), member) {
					t.Fatalf("wrong differing member: %v", err)
				}
			}
		})
	}
}

func steeringPlanDigest(t testing.TB, doc map[string]any) string {
	t.Helper()
	raw, err := steeringCanonical(doc)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// Only untouched seed placeholders are filled. Previously measured launches
// retain the plan digest under which they actually ran.
func steeringSeedPlanDigest(t testing.TB, root, digest string, seed map[string]any) {
	t.Helper()
	for name, value := range seed {
		doc := object(value)
		if doc["plan_digest"] == strings.Repeat("0", 64) {
			doc["plan_digest"] = digest
			steeringWrite(t, filepath.Join(root, filepath.FromSlash(name)), doc)
		}
	}
}

func (v *steeringValues) rememberPlans(tree map[string]any, digest string) {
	for name := range tree {
		if strings.HasSuffix(name, "/launch.json") && v.plans[name] == "" {
			v.plans[name] = digest
		}
	}
}

func TestSteeringRunValuesKeepSpelling(t *testing.T) {
	v := steeringValues{path: "/run/subject.json", subject: strings.Repeat("a", 64)}
	zero := strings.Repeat("0", 64)
	line := `{ "pool":{"builds":["` + v.subject + `"]}} not judged`
	want := `{ "pool":{"builds":["` + zero + `"]}} not judged`
	if got := v.scorecardLine(line); got != want {
		t.Fatalf("scorecard bytes: got %q want %q", got, want)
	}
	claude := map[string]any{"1/launch.json": map[string]any{"claude_code": map[string]any{"digest": strings.Repeat("c", 64)}}}
	if err := steeringDifference("crash", claude, v.storeOutput(claude)); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringRunValuesPlanBelongsToLaunch(t *testing.T) {
	first, second := strings.Repeat("b", 64), strings.Repeat("c", 64)
	v := steeringValues{path: "/run/subject.json", subject: strings.Repeat("a", 64), plan: second, plans: map[string]string{"one/launch.json": first, "two/launch.json": second}}
	want := map[string]any{"one/launch.json": map[string]any{"plan_digest": strings.Repeat("0", 64)}, "two/launch.json": map[string]any{"plan_digest": strings.Repeat("0", 64)}}
	for _, wrong := range []bool{false, true} {
		actual := map[string]any{"one/launch.json": map[string]any{"plan_digest": first}, "two/launch.json": map[string]any{"plan_digest": second}}
		if wrong {
			object(actual["two/launch.json"])["plan_digest"] = first
		}
		err := steeringDifference("store", want, v.storeOutput(actual))
		if (err != nil) != wrong {
			t.Fatalf("wrong=%v: %v", wrong, err)
		}
		if wrong && !strings.Contains(err.Error(), "two/launch.json.plan_digest") {
			t.Fatalf("wrong differing launch: %v", err)
		}
	}
}

func steeringUnmapped(value any) bool {
	switch x := value.(type) {
	case map[string]any:
		if _, ok := x["unmapped_run_value"]; ok {
			return true
		}
		for _, item := range x {
			if steeringUnmapped(item) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if steeringUnmapped(item) {
				return true
			}
		}
	}
	return false
}

func TestSteeringSeedPlanKeepsMeasuredFiles(t *testing.T) {
	root := t.TempDir()
	zero, digest := strings.Repeat("0", 64), strings.Repeat("b", 64)
	steeringWrite(t, filepath.Join(root, "1", "launch.json"), map[string]any{"plan_digest": zero})
	seed := steeringStore(t, root)
	steeringWrite(t, filepath.Join(root, "2", "launch.json"), map[string]any{"plan_digest": zero})
	steeringSeedPlanDigest(t, root, digest, seed)
	got := steeringStore(t, root)
	if object(got["1/launch.json"])["plan_digest"] != digest {
		t.Fatal("seed plan digest was not filled")
	}
	if object(got["2/launch.json"])["plan_digest"] != zero {
		t.Fatal("measured launch was rewritten")
	}
}

func TestSteeringRunValuesKeepSubjectData(t *testing.T) {
	v := steeringValues{path: "/run/subject.json", subject: strings.Repeat("a", 64), plan: strings.Repeat("b", 64)}
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(v.path)))
	standin := fmt.Sprintf("%x", sha256.Sum256([]byte("/synthetic/subject.json")))
	const data = `{"subject_file":"/user/data","subject_digest":"user digest","plan_digest":"user plan","builds":["user build"]}`
	actual := steeringJSON([]byte(fmt.Sprintf(`{"store":{"%s/1/launch.json":{"subject_file":"%s","subject_digest":"%s","plan_digest":"%s","sampling":%s},"%s/1/transcript.jsonl":[{"value":%s}]},"judge_input":{"evidence":[{"value":%s}]}}`, namespace, v.path, v.subject, v.plan, data, namespace, data, data)))
	zero := strings.Repeat("0", 64)
	want := steeringJSON([]byte(fmt.Sprintf(`{"store":{"%s/1/launch.json":{"subject_file":"/synthetic/subject.json","subject_digest":"%s","plan_digest":"%s","sampling":%s},"%s/1/transcript.jsonl":[{"value":%s}]},"judge_input":{"evidence":[{"value":%s}]}}`, standin, zero, zero, data, standin, data, data)))
	if err := steeringDifference("output", want, v.output(actual)); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringRunValuesKeepOtherDigests(t *testing.T) {
	v := steeringValues{subject: strings.Repeat("a", 64)}
	line := fmt.Sprintf(`{ "condition":"%s","pool":{"builds":["%s"]}}`, v.subject, v.subject)
	want := fmt.Sprintf(`{ "condition":"%s","pool":{"builds":["%s"]}}`, v.subject, strings.Repeat("0", 64))
	if got := v.scorecardLine(line); got != want {
		t.Fatalf("other digest changed: got %s want %s", got, want)
	}
	actualRecord := map[string]any{"record_steering": map[string]any{"prompts": []any{map[string]any{"condition": v.subject, "pool": map[string]any{"builds": []any{v.subject}}}}}}
	wantRecord := map[string]any{"record_steering": map[string]any{"prompts": []any{map[string]any{"condition": v.subject, "pool": map[string]any{"builds": []any{strings.Repeat("0", 64)}}}}}}
	if err := steeringDifference("output", wantRecord, v.output(actualRecord)); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringRunValuesPoolBuilds(t *testing.T) {
	v := steeringValues{subject: strings.Repeat("a", 64)}
	zero := strings.Repeat("0", 64)
	want := map[string]any{"record_steering": map[string]any{"prompts": []any{map[string]any{"pool": map[string]any{"builds": []any{zero}}, "earlier": []any{map[string]any{"counts": map[string]any{"builds": []any{zero}}}}}}}}
	for _, row := range []struct {
		name, current, earlier string
		pass                   bool
	}{
		{"actual", v.subject, v.subject, true},
		{"wrong_current", strings.Repeat("c", 64), v.subject, false},
		{"standin_current", zero, v.subject, false},
		{"wrong_earlier", v.subject, strings.Repeat("c", 64), false},
		{"standin_earlier", v.subject, zero, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			actual := map[string]any{"record_steering": map[string]any{"prompts": []any{map[string]any{"pool": map[string]any{"builds": []any{row.current}}, "earlier": []any{map[string]any{"counts": map[string]any{"builds": []any{row.earlier}}}}}}}}
			err := steeringDifference("output", want, v.output(actual))
			if (err == nil) != row.pass {
				t.Fatalf("pool comparison: %v", err)
			}
			if err != nil {
				member := ".pool.builds"
				if strings.Contains(row.name, "earlier") {
					member = ".earlier[0].counts.builds"
				}
				if !strings.Contains(err.Error(), member) {
					t.Fatalf("wrong differing pool: %v", err)
				}
			}
		})
	}
}

func TestSteeringRunValuesRejectChangedSubjectData(t *testing.T) {
	v := steeringValues{path: "/run/subject.json", subject: strings.Repeat("a", 64)}
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(v.path)))
	standin := fmt.Sprintf("%x", sha256.Sum256([]byte("/synthetic/subject.json")))
	zero := strings.Repeat("0", 64)
	data := map[string]any{"subject_digest": zero}
	actual := map[string]any{"store": map[string]any{namespace + "/1/transcript.jsonl": []any{map[string]any{"value": data}}}}
	want := map[string]any{"store": map[string]any{standin + "/1/transcript.jsonl": []any{map[string]any{"value": map[string]any{"subject_digest": zero}}}}}
	if err := steeringDifference("output", want, v.output(actual)); err != nil {
		t.Fatal("clean subject data differs:", err)
	}
	data["subject_digest"] = v.subject
	err := steeringDifference("output", want, v.output(actual))
	if err == nil {
		t.Fatal("changed subject data passed")
	}
	if !strings.Contains(err.Error(), "/1/transcript.jsonl[0].value.subject_digest differs:") {
		t.Fatalf("wrong differing data: %v", err)
	}
}

// Read the executable itself, independently of the engine's revision helper.
func steeringExecutableBuild(t testing.TB, path string) string {
	t.Helper()
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	revision, modified := "", false
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			revision = setting.Value
		}
		if setting.Key == "vcs.modified" {
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return "unknown"
	}
	if modified {
		revision += "+dirty"
	}
	return revision
}

func TestSteeringRunValuesPQLBuild(t *testing.T) {
	for _, build := range []string{"unknown", "abc123", "abc123+dirty"} {
		t.Run(build, func(t *testing.T) {
			v := steeringValues{build: build, seeds: map[string]any{"seed/observation.json": true}}
			for _, row := range []struct {
				name, path  string
				input, want any
				recovered   bool
				pass        bool
			}{
				{"actual", "new/observation.json", build, "synthetic", false, true},
				{"wrong", "new/observation.json", "wrong", "synthetic", false, false},
				{"standin", "new/observation.json", "synthetic", "synthetic", false, false},
				{"seed", "seed/observation.json", build, build, false, true},
				{"recovered", "new/observation.json", nil, nil, true, true},
				{"not_recovered", "new/observation.json", nil, "synthetic", false, false},
				{"launch", "new/launch.json", build, build, false, true},
				{"subject_data", "new/data.json", build, build, false, true},
			} {
				t.Run(row.name, func(t *testing.T) {
					actual := map[string]any{row.path: map[string]any{"pql_build": row.input, "recovered": row.recovered, "other": build}}
					want := map[string]any{row.path: map[string]any{"pql_build": row.want, "recovered": row.recovered, "other": build}}
					err := steeringDifference("store", want, v.storeOutput(actual))
					if (err == nil) != row.pass {
						t.Fatalf("build comparison: %v", err)
					}
					if err != nil && !strings.Contains(err.Error(), ".pql_build") {
						t.Fatal(err)
					}
				})
			}
		})
	}
}
