package record_test

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// These checks spell the four shapes independently from the builders and use no
// schema interpreter. Relations stated by the prose are checked as well.
type shape func(any) bool

func closed(v any, fields map[string]shape) bool {
	o, ok := v.(map[string]any)
	if !ok || len(o) != len(fields) {
		return false
	}
	for k, check := range fields {
		value, ok := o[k]
		if !ok || !check(value) {
			return false
		}
	}
	return true
}
func count(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	i, e := strconv.ParseInt(string(n), 10, 64)
	return e == nil && i >= 0 && i <= 9007199254740991
}
func positive(v any) bool        { return count(v) && v != json.Number("0") }
func boolean(v any) bool         { _, ok := v.(bool); return ok }
func nullable(check shape) shape { return func(v any) bool { return v == nil || check(v) } }
func pattern(p string) shape {
	r := regexp.MustCompile(p)
	return func(v any) bool { s, ok := v.(string); return ok && r.MatchString(s) }
}
func enumeration(s string) shape {
	return func(v any) bool { text, ok := v.(string); return ok && slices.Contains(strings.Fields(s), text) }
}
func list(check shape) shape {
	return func(v any) bool {
		a, ok := v.([]any)
		if !ok {
			return false
		}
		for _, item := range a {
			if !check(item) {
				return false
			}
		}
		return true
	}
}
func unique(v any) bool {
	a, ok := v.([]any)
	if !ok {
		return false
	}
	for i, item := range a {
		for _, prior := range a[:i] {
			if reflect.DeepEqual(item, prior) {
				return false
			}
		}
	}
	return true
}
func stringList(check shape) shape { return func(v any) bool { return list(check)(v) && unique(v) } }

var digest = pattern(`^[0-9a-f]{64}$`)
var promptName = pattern(`^[a-z][a-z0-9_-]{0,63}$`)
var decimal = pattern(`^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`)
var version shape = func(v any) bool { s, ok := v.(string); return ok && len([]rune(s)) >= 1 && len([]rune(s)) <= 256 }
var errorRow = enumeration("operator_interrupt claude_credential_seen relay_failure request_bound usage_limit recovered model_service transcript_truncated transcript_unclassified permission_mode call_mismatch gateway_failure record_bound")
var endKind = enumeration("result turn_limit dollar_limit timeout harness_stop interrupt no_result")
var launchRow = enumeration("launch_interrupted launch_subject launch_claude launch_isolation launch_control launch_tools launch_model")
var stopKind = enumeration("completed cap_reached condition_changed prompt_tool_absent prompt_vacuous model_changed launch_failed run_error errored_in_a_row request_bound interrupt")

func histogram(keys shape) shape {
	return func(v any) bool {
		o, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for key, n := range o {
			if !keys(key) || !positive(n) {
				return false
			}
		}
		return true
	}
}
func integer(v any) int {
	n, ok := v.(json.Number)
	if !ok {
		return -1
	}
	i, err := strconv.Atoi(string(n))
	if err != nil {
		return -1
	}
	return i
}
func poolShape(v any) bool {
	if !closed(v, map[string]shape{"sequence": nullable(positive), "trials": count, "counted": count, "held": count, "errored": histogram(errorRow), "ends": histogram(endKind), "cap_refused": count, "builds": stringList(digest), "versions": stringList(version)}) {
		return false
	}
	o := object(v)
	n := integer(o["trials"])
	scored := integer(o["counted"])
	if integer(o["held"]) > scored || scored > n {
		return false
	}
	errors := 0
	for _, n := range object(o["errored"]) {
		errors += integer(n)
	}
	ends := 0
	for _, n := range object(o["ends"]) {
		ends += integer(n)
	}
	if ends != n || scored+errors > n {
		return false
	}
	return (n == 0 && o["sequence"] == nil && len(objects(o["builds"])) == 0) || (n > 0 && o["sequence"] != nil && len(objects(o["builds"])) > 0)
}
func earlierShape(v any) bool {
	if !closed(v, map[string]shape{"condition": digest, "sequence": positive, "counts": poolShape, "judged": boolean}) {
		return false
	}
	o := object(v)
	return o["sequence"] == object(o["counts"])["sequence"]
}
func declared(v any) bool { return count(v) && integer(v) >= 16 && integer(v) <= 100 }
func promptShape(v any) bool {
	return closed(v, map[string]shape{"name": promptName, "check_id": digest, "condition": nullable(digest), "declared_count": declared, "pool": poolShape, "earlier": list(earlierShape)})
}
func trialShape(v any) bool {
	return closed(v, map[string]shape{"launch": positive, "prompt": promptName, "index": count, "outcome": enumeration("held not_held"), "errored_row": nullable(errorRow), "end": endKind, "cost_charged": decimal, "claude_code_version": nullable(version)})
}
func failureShape(v any) bool {
	if !closed(v, map[string]shape{"launch": nullable(positive), "prompt": nullable(promptName), "row": launchRow}) {
		return false
	}
	o := object(v)
	return (o["launch"] == nil) == (o["prompt"] == nil) && (o["launch"] != nil || o["row"] == "launch_subject")
}
func stopShape(v any) bool {
	if !closed(v, map[string]shape{"kind": stopKind, "prompt": nullable(promptName), "tool": nullable(version)}) {
		return false
	}
	o := object(v)
	switch o["kind"] {
	case "prompt_tool_absent":
		return o["prompt"] != nil && o["tool"] != nil
	case "prompt_vacuous":
		return o["prompt"] != nil && o["tool"] == nil
	default:
		return o["prompt"] == nil && o["tool"] == nil
	}
}
func recordShape(v any) bool {
	disclosures := enumeration("sampling_unknown cost_estimate data_to_model writers_live p0_until_renamed claude_code_other acceptable_not_forwarded")
	if !closed(v, map[string]shape{"steering_version": enumeration("1.0"), "agent": enumeration("scripted claude-code"), "frozen": func(v any) bool {
		return closed(v, map[string]shape{"before": nullable(digest), "after": nullable(digest)})
	}, "prompts": list(promptShape), "trials": list(trialShape), "launch_failures": list(failureShape), "spent": decimal, "cap": nullable(decimal), "stop": stopShape, "complete": boolean, "real_home_changed": boolean, "disclosures": stringList(disclosures)}) {
		return false
	}
	o := object(v)
	prompts := objects(o["prompts"])
	if len(prompts) < 1 || len(prompts) > 16 {
		return false
	}
	stop := object(o["stop"])["kind"]
	if o["complete"] != (stop == "completed") {
		return false
	}
	frozen := object(o["frozen"])
	if (frozen["before"] != frozen["after"]) != (stop == "condition_changed") {
		return false
	}
	for _, p := range prompts {
		if (object(p)["condition"] == nil) != (frozen["after"] == nil) {
			return false
		}
	}
	if frozen["before"] == nil && len(objects(o["trials"])) > 0 {
		return false
	}
	failures := objects(o["launch_failures"])
	trials := objects(o["trials"])
	if stop == "launch_failed" && (len(failures) == 0 || object(failures[len(failures)-1])["row"] == "launch_interrupted") {
		return false
	}
	if stop == "run_error" && (len(trials) == 0 || !enumeration("claude_credential_seen relay_failure usage_limit")(object(trials[len(trials)-1])["errored_row"])) {
		return false
	}
	if stop == "errored_in_a_row" && (len(trials) < 2 || object(trials[len(trials)-1])["errored_row"] == nil || object(trials[len(trials)-2])["errored_row"] == nil) {
		return false
	}
	return true
}
func reportShape(v any) bool {
	if v == nil {
		return true
	}
	if !closed(v, map[string]shape{"stop": nullable(stopKind), "trials": count, "launch_failures": count, "errored": count, "spent": decimal, "complete": boolean}) {
		return false
	}
	o := object(v)
	return o["complete"] == (o["stop"] == "completed") && integer(o["errored"]) <= integer(o["trials"]) && (o["stop"] != nil || integer(o["trials"]) == integer(o["errored"]))
}
func decode(t *testing.T, raw []byte) any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
func TestSteeringShapesExamples(t *testing.T) {
	indexRaw, err := os.ReadFile("../../" + kitpath.Steering + "/examples/index.json")
	if err != nil {
		t.Fatal(err)
	}
	index := object(decode(t, indexRaw))
	for name, check := range map[string]shape{"record-steering": recordShape, "report-steering": reportShape, "pool-counts": poolShape, "earlier-pool": earlierShape} {
		for _, invalid := range []bool{false, true} {
			dir := "../../" + kitpath.Steering + "/examples"
			if invalid {
				dir += "/invalid"
			}
			paths, err := filepath.Glob(filepath.Join(dir, name+"-*.json"))
			if err != nil || len(paths) == 0 {
				t.Fatalf("examples %s: %v", name, err)
			}
			for _, path := range paths {
				t.Run(filepath.Base(path), func(t *testing.T) {
					raw, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					value := decode(t, raw)
					key := filepath.Base(path)
					if invalid {
						key = "invalid/" + key
					}
					entry := object(index[key])
					got := check(value)
					if reason := object(entry["reason"]); reason["semantic"] != nil && got {
						got = contextShape(value, entry)
					}
					if got == invalid {
						t.Fatalf("shape accepted=%v, invalid=%v", got, invalid)
					}
				})
			}
		}
	}
}

func TestSteeringMembersAndPoolSpan(t *testing.T) {
	id, err := steering.PromptID("find-listing")
	if err != nil {
		t.Fatal(err)
	}
	versionA, versionB := "v-a", "v-b"
	pool := steering.Pool{PoolKey: steering.PoolKey{CheckID: id, Condition: strings.Repeat("c", 64)}, Sequence: 2, DeclaredCount: 16}
	for i := 0; i < 18; i++ {
		o := steering.Observation{Trial: steering.Trial{Tier: "live", Outcome: "held", End: "result"}, Index: i, Launch: i + 1, SubjectDigest: strings.Repeat("b", 64), Version: &versionB, CostCharged: "0.1", CapRefused: 1}
		if i == 0 || i == 17 {
			o.ErroredRow = "model_service"
			o.End = "harness_stop"
		}
		pool.Observations = append(pool.Observations, o)
	}
	pool.Observations[1].Version = &versionA
	pool.Observations[1].SubjectDigest = strings.Repeat("a", 64)
	// A foreign tier contributes neither counts nor builds.
	pool.Observations = append(pool.Observations, steering.Observation{Trial: steering.Trial{Tier: "scripted"}, SubjectDigest: "foreign"})
	counts := record.SteeringPoolCounts(pool, "live")
	want := `{"builds":["` + strings.Repeat("a", 64) + `","` + strings.Repeat("b", 64) + `"],"cap_refused":18,"counted":16,"ends":{"harness_stop":2,"result":16},"errored":{"model_service":1},"held":16,"sequence":2,"trials":18,"versions":["v-a","v-b"]}`
	if got := strings.TrimSpace(string(strictjson.Write(counts))); got != want {
		t.Fatalf("pool counts got %s want %s", got, want)
	}
	old := pool
	old.Condition = strings.Repeat("d", 64)
	old.Sequence = 1
	in := record.SteeringInput{Agent: "scripted", Tier: "live", FrozenBefore: &pool.Condition, FrozenAfter: &pool.Condition, Prompts: []steering.Prompt{{Name: "find-listing", Condition: pool.Condition, Count: 16}}, Pools: []steering.Pool{pool, old}, Kept: map[steering.PoolKey]bool{pool.PoolKey: true}, Added: []record.SteeringTrial{{Prompt: "find-listing", Observation: pool.Observations[0]}}, Failures: []record.SteeringLaunchFailure{{Launch: 19, Prompt: "find-listing", Row: "launch_interrupted"}}, Spent: "0.1", Stop: steering.Stop{Kind: "cap_reached"}}
	member, err := record.Steering(in)
	if err != nil {
		t.Fatal(err)
	}
	if !recordShape(decode(t, strictjson.Write(member))) {
		t.Fatalf("record shape: %s", strictjson.Write(member))
	}
	report := grade.SteeringReport(in, false)
	if !reportShape(decode(t, strictjson.Write(report))) {
		t.Fatal("report shape")
	}
	if got := strings.TrimSpace(string(strictjson.Write(report))); got != `{"complete":false,"errored":1,"launch_failures":1,"spent":"0.1","stop":"cap_reached","trials":1}` {
		t.Fatal(got)
	}
	in.Stop = steering.Stop{}
	in.Added = nil
	in.Failures = nil
	in.Spent = "0"
	if got := grade.SteeringReport(in, true); got != nil {
		t.Fatalf("before plan: %v", got)
	}
	if got := grade.SteeringReport(in, false); !reportShape(decode(t, strictjson.Write(got))) {
		t.Fatal("plan-only shape")
	}
	empty := record.SteeringPoolCounts(steering.Pool{DeclaredCount: 16}, "live")
	if got := strings.TrimSpace(string(strictjson.Write(empty))); got != `{"builds":[],"cap_refused":0,"counted":0,"ends":{},"errored":{},"held":0,"sequence":null,"trials":0,"versions":[]}` {
		t.Fatal(fmt.Sprint(got))
	}
}

func objects(v any) []any {
	a, ok := v.([]any)
	if !ok {
		return nil
	}
	return a
}
func object(v any) map[string]any {
	o, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return o
}
func rat(v any) *big.Rat {
	s, ok := v.(string)
	if !ok {
		return new(big.Rat)
	}
	n, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return n
}

// Context rows in the index are not schema failures. Their surrounding facts
// exercise the prose's relationships independently from the production builder.
func contextShape(value any, entry map[string]any) bool {
	o := object(value)
	ctx := object(entry["context"])
	reason := object(entry["reason"])["semantic"]
	switch reason {
	case "builds_order", "versions_order":
		key := "builds"
		if reason == "versions_order" {
			key = "versions"
		}
		a := objects(o[key])
		for i := 1; i < len(a); i++ {
			if stringValue(a[i-1]) >= stringValue(a[i]) {
				return false
			}
		}
	case "disclosures_order":
		order := strings.Fields("sampling_unknown cost_estimate data_to_model writers_live p0_until_renamed claude_code_other acceptable_not_forwarded")
		last := -1
		for _, v := range objects(o["disclosures"]) {
			at := slices.Index(order, stringValue(v))
			if at <= last {
				return false
			}
			last = at
		}
	case "agent_disclosures":
		for _, code := range []string{"sampling_unknown", "cost_estimate", "data_to_model"} {
			if slices.Contains(objects(o["disclosures"]), any(code)) != (o["agent"] == "claude-code") {
				return false
			}
		}
	case "completed_pools":
		for _, p := range objects(o["prompts"]) {
			p := object(p)
			pool := object(p["pool"])
			errors := 0
			for _, n := range object(pool["errored"]) {
				errors += integer(n)
			}
			if integer(pool["counted"]) < integer(p["declared_count"]) && errors*4 <= integer(p["declared_count"]) {
				return false
			}
		}
	case "home_without_launch":
		own := false
		for _, l := range objects(ctx["launches"]) {
			if object(l)["launch"] != nil && !slices.Contains(objects(ctx["recovered_launches"]), object(l)["launch"]) {
				own = true
			}
		}
		if o["real_home_changed"] == true && !own {
			return false
		}
	case "record_prompt_order":
		names := objects(object(object(ctx["subject"])["steering"])["prompts"])
		prompts := objects(o["prompts"])
		if len(names) != len(prompts) {
			return false
		}
		for i, p := range names {
			if object(p)["name"] != object(prompts[i])["name"] {
				return false
			}
		}
	case "trial_summaries":
		observations := objects(ctx["observations"])
		trials := objects(o["trials"])
		if len(observations) != len(trials) {
			return false
		}
		for i, v := range trials {
			for _, k := range strings.Fields("launch prompt index outcome errored_row end cost_charged claude_code_version") {
				if !reflect.DeepEqual(object(v)[k], object(observations[i])[k]) {
					return false
				}
			}
		}
	case "writer_disclosure":
		if (len(objects(object(ctx["plan"])["writers"])) > 0) != slices.Contains(objects(o["disclosures"]), any("writers_live")) {
			return false
		}
	case "p0_disclosure":
		certain := false
		for _, p := range objects(o["prompts"]) {
			p := object(p)
			n := 0
			for _, v := range object(object(p["pool"])["errored"]) {
				n += integer(v)
			}
			certain = certain || n*4 > integer(p["declared_count"])
		}
		if certain != slices.Contains(objects(o["disclosures"]), any("p0_until_renamed")) {
			return false
		}
	case "report_summary":
		record := object(ctx["record"])
		trials := objects(record["trials"])
		errors := 0
		for _, trial := range trials {
			if object(trial)["errored_row"] != nil {
				errors++
			}
		}
		if integer(o["trials"]) != len(trials) || integer(o["errored"]) != errors || integer(o["launch_failures"]) != len(objects(record["launch_failures"])) || o["spent"] != record["spent"] {
			return false
		}
	case "report_recovery_only":
		if o["stop"] == nil && integer(o["errored"]) != integer(o["trials"]) {
			return false
		}
	case "stop_error_streak":
		streak := 0
		for _, trial := range objects(o["trials"]) {
			t := object(trial)
			if t["errored_row"] == "recovered" {
				continue
			}
			if t["errored_row"] == nil {
				streak = 0
			} else {
				streak++
			}
		}
		if object(o["stop"])["kind"] == "errored_in_a_row" && streak < 2 {
			return false
		}
	case "launch_without_frozen":
		if object(o["frozen"])["after"] == nil {
			return false
		}
	case "launch_failure_null_once", "launch_failure_order", "launch_failure_recovery_first":
		last := 0
		nulls := 0
		for i, failure := range objects(o["launch_failures"]) {
			f := object(failure)
			if f["launch"] == nil {
				nulls++
				if i != len(objects(o["launch_failures"]))-1 {
					return false
				}
				continue
			}
			n := integer(f["launch"])
			if n <= last {
				return false
			}
			last = n
		}
		if nulls > 1 {
			return false
		}
	case "trial_charge":
		for _, trial := range objects(ctx["observations"]) {
			t := object(trial)
			if t["cost_reported"] != nil && t["end"] != "timeout" && t["end"] != "no_result" && t["cost_charged"] != t["cost_reported"] {
				return false
			}
		}
	case "spent_charges":
		sum := new(big.Rat)
		for _, trial := range objects(o["trials"]) {
			sum.Add(sum, rat(object(trial)["cost_charged"]))
		}
		for _, launch := range objects(ctx["launch_records"]) {
			l := object(launch)
			if l["status"] == "stopped" {
				sum.Add(sum, rat(l["cost"]))
			}
		}
		if sum.Cmp(rat(o["spent"])) != 0 {
			return false
		}
		// Home metadata is read around this run's own launches, not recovery.
		if len(objects(o["trials"])) == 0 && len(objects(o["launch_failures"])) == 0 && o["real_home_changed"] == true {
			return false
		}
	case "cap_own_launches":
		own := new(big.Rat)
		for _, trial := range objects(o["trials"]) {
			t := object(trial)
			if t["errored_row"] != "recovered" {
				own.Add(own, rat(t["cost_charged"]))
			}
		}
		if object(o["stop"])["kind"] == "cap_reached" && new(big.Rat).Add(own, rat(ctx["next_worst_case"])).Cmp(rat(o["cap"])) <= 0 {
			return false
		}
	}
	return true
}

func stringValue(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func TestSteeringUnrequiredPools(t *testing.T) {
	in := record.SteeringInput{Prompts: []steering.Prompt{{Name: "find-listing"}}, Pools: []steering.Pool{
		{PoolKey: steering.PoolKey{CheckID: "removed", Condition: "later"}, Sequence: 3},
		{PoolKey: steering.PoolKey{CheckID: "a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8", Condition: "current"}, Sequence: 2},
		{PoolKey: steering.PoolKey{CheckID: "removed", Condition: "earlier"}, Sequence: 1},
	}}
	got, err := record.SteeringUnrequiredPools(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"check_id":"removed","condition":"earlier","sequence":1},{"check_id":"removed","condition":"later","sequence":3}]`
	if strings.TrimSpace(string(strictjson.Write(got))) != want {
		t.Fatalf("unrequired pools = %s want %s", strictjson.Write(got), want)
	}
}
