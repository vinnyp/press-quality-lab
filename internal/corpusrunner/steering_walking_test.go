//go:build scripted

package corpusrunner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestSteeringWalkingCorpus(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("full corpus runs in check.sh")
	}
	started := time.Now()
	defer func() { t.Logf("steering walk wall time: %s", time.Since(started)) }()
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	raw, err := os.ReadFile("steering-pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	pending := steeringPending(t, string(raw))
	t.Logf("steering corpus: %d pending cases; pending failures are not passes", len(pending))
	special := formtest.BuildLiveFromManifestWithFile(t, kitpath.Steering+"/subjects/steer-forms.json", "steering", steeringOverlayFile)
	phases := steeringPhases(t, steeringKit)
	ids := make([]string, 0, len(phases))
	for id := range phases {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	scheduled := map[string]bool{}
	for _, id := range ids {
		if phases[id] != 6 && phases[id] != 7 {
			t.Fatalf("%s: unknown phase %d", id, phases[id])
		}
		scheduled[id] = true
		t.Run(id, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", id)
			caseBinary := binary
			if steeringSpecialCase(u19Read(t, filepath.Join(source, "case.json"))) {
				caseBinary = special
			}
			failure := steeringWalkCase(t, engine, caseBinary, source)
			if failure != nil {
				t.Logf("%s %v", id, failure)
			}
			if err := ratchet(pending[id], failure); err != nil {
				t.Fatal(err)
			}
		})
	}
	for id := range phases {
		if !scheduled[id] {
			t.Errorf("case was not scheduled: %s", id)
		}
	}
	for id := range pending {
		if phases[id] != 6 && phases[id] != 7 {
			t.Errorf("pending case is not phase 6 or 7: %s", id)
		}
	}
}

func steeringPending(t testing.TB, text string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, cause, ok := strings.Cut(line, " ")
		if !ok || strings.TrimSpace(cause) == "" || out[id] {
			t.Fatalf("invalid steering pending entry %q", line)
		}
		out[id] = true
	}
	return out
}

func steeringWalkCase(t *testing.T, engine, binary, source string) error {
	t.Helper()
	return steeringWalkCaseOff(t, engine, binary, source, steeringOff{})
}

// steeringOff turns off one part of a special case's extra behaviour, so a test
// can show that the part alone decides the case's result.
type steeringOff struct {
	// issued stops the API issuing the session credential.
	issued bool
	// emptyResult leaves the sealed call result, which holds the API key.
	emptyResult bool
}

func steeringWalkCaseOff(t *testing.T, engine, binary, source string, off steeringOff) error {
	t.Helper()
	c := u19Read(t, filepath.Join(source, "case.json"))
	steeringToolCount(c, u19Read(t, filepath.Join(source, "listing.json")))
	jsonSteps, heldErr := steeringExecuteErr(t, engine, binary, source, c, true, off)
	textSteps, textHeldErr := steeringExecuteErr(t, engine, binary, source, c, false, off)
	var first error
	if first = errors.Join(heldErr, textHeldErr); first != nil {
		return first
	}
	for index, value := range list(c["steps"]) {
		expected := clone(t, object(object(value)["expect"]))
		substituteResultRules(object(expected["report"]), resultRules(t, engine))
		actual := jsonSteps[index]
		actual["scorecard"] = textSteps[index]["scorecard"]
		if steeringCallOverflow(c) {
			expected = steeringOverflowOutput(expected)
			actual = steeringOverflowOutput(actual)
		}
		if err := steeringCompare(expected, actual); err != nil && first == nil {
			first = fmt.Errorf("step %d %w", index+1, err)
		}
		if err := steeringDifference("record.judge_output", expected["judge_output"], actual["record_judge_output"]); err != nil && first == nil {
			first = fmt.Errorf("step %d %w", index+1, err)
		}
	}
	return first
}

// Every expected member is compared whole. Projection applies only to the
// explicitly partial report, plan and judge-input envelopes in the kit.
func steeringCompare(want, got map[string]any) error {
	var first error
	for _, key := range []string{"exit_code", "report", "plan", "judge_input", "judge_output", "record_steering", "store", "call_log", "scorecard"} {
		expected, stated := want[key]
		if !stated {
			continue
		}
		actual, present := got[key]
		if key == "report" || key == "plan" || key == "judge_input" {
			if fields := object(expected); fields != nil && object(actual) != nil {
				if key == "judge_input" && fields["canonical_sha256"] != nil {
					fields = map[string]any{"required": nil, "trials": nil, "claimed_tier": nil}
					if object(actual)["request"] != "grade" {
						fields["request"] = nil
					}
				}
				projection := map[string]any{}
				for member := range fields {
					if value, ok := object(actual)[member]; ok {
						projection[member] = value
					}
				}
				actual = projection
			}
		}
		if !present {
			if first == nil {
				first = fmt.Errorf("%s absent: expected %s", key, steeringBrief(expected))
			}
			continue
		}
		if err := steeringDifference(key, expected, actual); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func steeringBrief(value any) string {
	raw := spelling(value)
	if len(raw) > 600 {
		return raw[:600] + "..."
	}
	return raw
}

func steeringJSON(raw []byte) map[string]any {
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&doc) != nil {
		return nil
	}
	var tail any
	if decoder.Decode(&tail) != io.EOF {
		return nil
	}
	return doc
}

func steeringWrite(t testing.TB, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func steeringExecute(t *testing.T, engine, binary, source string, c map[string]any, jsonOutput bool) []map[string]any {
	t.Helper()
	results, err := steeringExecuteErr(t, engine, binary, source, c, jsonOutput, steeringOff{})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// steeringExecuteErr returns the runner's own finding about the run, the held
// reply's, beside the steps' results. The corpus walk counts it as the case's
// failure; every other caller stops on it.
func steeringExecuteErr(t *testing.T, engine, binary, source string, c map[string]any, jsonOutput bool, off steeringOff) ([]map[string]any, error) {
	t.Helper()
	home := t.TempDir()
	account := t.TempDir()
	live := c["phase"] == json.Number("7")
	trials := filepath.Join(t.TempDir(), "trials")
	if err := os.MkdirAll(trials, 0700); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("TMPDIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(home, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(work, os.DirFS("../../testdata/live-subject/assets")); err != nil {
		t.Fatal(err)
	}
	if live {
		root, err := store.ApplicationSupportRoot()
		if err != nil {
			t.Fatal(err)
		}
		trials = filepath.Join(root, "steering")
		if err := os.MkdirAll(trials, 0700); err != nil {
			t.Fatal(err)
		}
	}
	u19Copy(t, binary, filepath.Join(work, "bin", "subject"))
	var err error
	work, err = filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(work, "subject.json")
	firstStep := object(list(c["steps"])[0])
	u19Copy(t, filepath.Join(source, stringField(firstStep["subject_file"])), path)
	built, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	runValues := steeringValues{path: path, subject: fmt.Sprintf("%x", sha256.Sum256(built)), plans: map[string]string{}, build: steeringExecutableBuild(t, engine)}
	steeringSeed(t, source, path, trials, c, runValues.subject)
	seedFiles := steeringStore(t, trials)
	runValues.seeds = seedFiles
	seedPlanFilled := false
	fixture := object(c["fixture"])
	originHost := ""
	cfg, credential := u19Config(t, map[string]any{"fixture": fixture["fake_api"], "switches": fixture["switches"]})
	api := fakeapi.Start(t, cfg, false)
	defer api.Close()
	originHost = strings.TrimPrefix(api.URL, "http://")
	var held *heldReplyAPI
	sequenced := false
	if live && steeringNeedsSession(steeringSpecialEdits(object(fixture["form_config"]))) {
		held = startHeldReplyAPI(t, api.URL, filepath.Join(account, "steering-calls.jsonl"), steeringHeldReplyLimit)
		held.noIssue.Store(off.issued)
		originHost = strings.TrimPrefix(held.URL, "http://")
	}
	formConfig := fixture["form_config"]
	results := []map[string]any{}
	for index, value := range list(c["steps"]) {
		step := object(value)
		for _, value := range list(step["edits"]) {
			edit := object(value)
			if v, ok := edit["form_config"]; ok {
				formConfig = v
			}
		}
		if live {
			steeringInstallDriver(t, object(formConfig), &runValues)
			if held != nil && !sequenced {
				sequenced = true
				sequenceLifetimeRequest(t, held, runValues.controlLog, account)
			}
		}
		subjectDoc := u19Read(t, filepath.Join(source, stringField(step["subject_file"])))
		subjectConfig := formConfig
		special := []string(nil)
		if live {
			subjectConfig = maps.Clone(object(formConfig))
			delete(object(subjectConfig), "driver")
			if special = steeringSpecialEdits(object(formConfig)); len(special) > 0 {
				if off.emptyResult {
					special = slices.DeleteFunc(special, func(name string) bool { return name == "echoed_session" })
					special = append(special, "lifetime_token")
				}
				object(subjectConfig)["overlay"] = slices.Clone(special)
			}
			if steeringNeedsSession(special) && !off.issued {
				// The runner's API issues this credential, so its temporary copy of the
				// subject file declares the response part (E-15).
				object(subjectDoc["live"])["response_credentials"] = []any{map[string]any{"header": steeringIssuedHeader}}
			}
		}
		object(object(subjectDoc["live"])["env"])["LIVE_SUBJECT_STEERING"] = spelling(subjectConfig)
		steeringWrite(t, path, subjectDoc)
		values, err := fixtureCredentials(list(object(subjectDoc["live"])["credentials"]), nil, credential)
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range values {
			t.Setenv(name, value)
		}
		if live {
			env := stringField(object(object(subjectDoc["steering"])["credential"])["env"])
			t.Setenv(env, "synthetic-claude-credential")
		}
		name, hasScript := step["script"].(string)
		scriptPath := filepath.Join(work, name)
		if hasScript {
			if _, err := os.Stat(filepath.Join(source, name)); err == nil {
				u19Copy(t, filepath.Join(source, name), scriptPath)
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		}
		args := []string{stringField(step["request"]), path, "--mode", "live", "--scope", strings.Join(u19Strings(list(step["scope"])), "+")}
		if hasScript {
			args = append(args, "--agent", "scripted", "--agent-script", scriptPath, "--trial-store", trials)
		}
		if steeringNeedsAbsentLiveAgent(step) {
			args = append(args, "--seam", "live-agent=none")
		}
		if cap, ok := step["steering_cap"].(string); ok {
			args = append(args, "--steering-cap", cap)
		}
		for _, value := range list(step["seams"]) {
			seam := object(value)
			args = append(args, "--seam", stringField(seam["name"])+"="+strings.ReplaceAll(stringField(seam["value"]), "{ACCOUNT_HOME}", account))
		}
		args = append(args, "--seam", "clock="+steeringClock)
		args = append(args, "--seam", "origin-map=http://127.0.0.1:1="+originHost)
		for _, value := range list(step["edits"]) {
			edit := object(value)
			if edit["store"] == "delete_transcript" {
				namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
				dir := filepath.Join(trials, namespace, fmt.Sprint(edit["launch"]))
				transcript := filepath.Join(dir, "transcript.jsonl")
				raw, err := os.ReadFile(transcript)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(dir, "observation.json")); errors.Is(err, os.ErrNotExist) {
					continue
				} else if err != nil {
					t.Fatal(err)
				}
				tombstone := filepath.Join(dir, "transcript.deleted.json")
				if _, err := os.Stat(tombstone); errors.Is(err, os.ErrNotExist) {
					steeringWrite(t, tombstone, map[string]any{"sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "deleted": steeringClock})
				} else if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(transcript); err != nil {
					t.Fatal(err)
				}
			}
		}
		beforeRecords := u19Records(t, home)
		oldCalls := len(steeringCallLog(t, account))
		var stated map[string]any
		if step["approval"] == "digest" || c["seed"] != nil {
			// Approval is setup, not a corpus step. Scripted planning uses a
			// private copy; live planning must use its home and restores only the
			// steering tree, leaving the approval beside it for the measured run.
			approvalStore := filepath.Join(t.TempDir(), "trials")
			steeringCopyStore(t, trials, approvalStore)
			planArgs := slices.Clone(args)
			for i, arg := range planArgs {
				if arg == "--trial-store" {
					planArgs[i+1] = approvalStore
				}
			}
			var restore func()
			var beforePlan map[string]any
			if live {
				beforePlan = steeringStore(t, trials)
				restore = steeringSavePlanningStore(t, trials)
			}
			_, out, _ := corpusLiveProcess(t, engine, append(planArgs, "--plan-only", "--json")...)
			if restore != nil {
				restore()
			}
			if live {
				if err := steeringDifference("planning changed measured store", beforePlan, steeringStore(t, trials)); err != nil {
					t.Fatal(err)
				}
			}
			stated = steeringJSON(out)
			if stated != nil {
				digest := steeringPlanDigest(t, stated)
				if !seedPlanFilled {
					runValues.rememberPlans(seedFiles, digest)
					steeringSeedPlanDigest(t, trials, digest, seedFiles)
					seedPlanFilled = true
				}
				if step["approval"] == "digest" && step["run"] != "plan_only" {
					totals := object(stated["totals"])
					args = append(args, "--approve", fmt.Sprintf("%s:%v:%v:%v", digest, totals["calls"], totals["cost"], stated["nonce"]))
				}
			}
		}
		if step["run"] == "plan_only" {
			args = append(args, "--plan-only")
		}
		if jsonOutput {
			args = append(args, "--json")
		}
		code, out, diag := steeringProcess(t, engine, args, object(step["trigger"]), path, trials, account, &runValues)
		if step["run"] == "plan_only" {
			stated = steeringJSON(bytes.Split(out, []byte{'\n'})[0])
		}
		report := map[string]any(nil)
		for _, line := range bytes.Split(diag, []byte{'\n'}) {
			doc := steeringJSON(line)
			if doc["report_version"] != nil {
				report = doc
			}
			if stated == nil && doc["nonce"] != nil {
				stated = doc
			}
		}
		if stated != nil {
			runValues.plan = steeringPlanDigest(t, stated)
		}
		var actualPlan any
		if stated != nil {
			actualPlan = map[string]any{"steering": stated["steering"], "notices": stated["notices"]}
		}
		records := u19Records(t, home)
		var record map[string]any
		for _, file := range records {
			if !slices.Contains(beforeRecords, file) {
				if record != nil {
					t.Fatalf("step %d wrote multiple records", index+1)
				}
				record = u19Read(t, file)
			}
		}
		calls := steeringCallLog(t, account)
		if oldCalls > len(calls) {
			t.Fatal("call log shrank")
		}
		calls = calls[oldCalls:]
		exit := any(json.Number(strconv.Itoa(code)))
		if code == -int(syscall.SIGKILL) {
			exit = map[string]any{"signal": "KILL"}
		}
		var judgeOutput any
		if jsonOutput && step["run"] != "plan_only" {
			if decoded := steeringJSON(out); decoded != nil {
				judgeOutput = decoded
			} else if len(bytes.TrimSpace(out)) > 0 {
				judgeOutput = string(out)
			}
		}
		actual := map[string]any{"exit_code": exit, "report": any(report), "plan": actualPlan, "judge_input": record["judge_input"], "judge_output": judgeOutput, "record_judge_output": record["judge_output"], "record_steering": record["steering"], "store": steeringStore(t, trials), "call_log": calls, "scorecard": []any{}}
		if report == nil {
			actual["report"] = nil
		}
		if !jsonOutput {
			actual["scorecard"] = steeringScorecard(string(out))
		}
		// Keep full actual envelopes and files, including pending cases, for schema QA.
		if jsonOutput {
			steeringExport(t, stringField(c["id"]), index+1, actual, record, trials)
		}
		if live {
			if err := runValues.controlOutput(trials, object(actual["store"])); err != nil {
				t.Fatal(err)
			}
		}
		runValues.rememberPlans(object(actual["store"]), runValues.plan)
		results = append(results, object(runValues.output(actual)))
	}
	if held != nil {
		return results, held.err()
	}
	return results, nil
}

func steeringCallLog(t testing.TB, account string) []any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(account, "steering-calls.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return []any{}
	}
	if err != nil {
		t.Fatal(err)
	}
	calls := []any{}
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
		if len(line) > 0 {
			calls = append(calls, object(steeringJSON(line)["params"])["name"])
		}
	}
	return calls
}

func steeringStore(t testing.TB, root string) map[string]any {
	t.Helper()
	tree := map[string]any{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".jsonl") {
			lines := []any{}
			for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
				if len(line) > 0 {
					var v any
					dec := json.NewDecoder(bytes.NewReader(line))
					dec.UseNumber()
					if err := dec.Decode(&v); err != nil {
						return err
					}
					lines = append(lines, v)
				}
			}
			tree[filepath.ToSlash(rel)] = lines
		} else {
			var v any
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&v); err != nil {
				return err
			}
			tree[filepath.ToSlash(rel)] = v
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func steeringScorecard(text string) []any {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		return []any{}
	}
	start := 0
	if strings.HasPrefix(lines[0], "pql anchor: ") {
		for i, line := range lines {
			if line == "Directories on the way to bookkeeping paths are also left out." {
				start = i + 1
				for start < len(lines) && strings.HasSuffix(lines[start], ": not masked: shorter than 8 bytes") {
					start++
				}
				break
			}
		}
	}
	for i, line := range lines {
		if line == "no baseline for this scope" || strings.HasPrefix(line, "comparison: ") {
			start = i + 1
			for start < len(lines) && strings.HasPrefix(lines[start], "  ") {
				start++
			}
		}
	}
	if start == 0 && steeringJSON([]byte(lines[0]))["nonce"] != nil {
		start = 1
		for start < len(lines) && (strings.HasPrefix(lines[start], "Plan digest: ") || strings.HasPrefix(lines[start], "Nonce: ") || strings.HasPrefix(lines[start], "--approve ")) {
			start++
		}
	}
	// Keep the complete suffix, including unrecognised and empty lines. A new or
	// misspelled steering line must never disappear through a whitelist.
	out := make([]any, 0, len(lines)-start)
	for _, line := range lines[start:] {
		out = append(out, line)
	}
	return out
}

func steeringExport(t testing.TB, id string, step int, actual, record map[string]any, trials string) {
	t.Helper()
	root := os.Getenv("PQL_STEERING_CORPUS_COPIES")
	if root == "" {
		return
	}
	dir := filepath.Join(root, id, strconv.Itoa(step))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	steeringWrite(t, filepath.Join(dir, "observed.json"), actual)
	if record != nil {
		steeringWrite(t, filepath.Join(dir, "record.json"), record)
	}
	if err := os.CopyFS(filepath.Join(dir, "store"), os.DirFS(trials)); err != nil {
		t.Fatal(err)
	}
}

func steeringProcess(t *testing.T, engine string, args []string, trigger map[string]any, path, trials, account string, liveValues ...*steeringValues) (int, []byte, []byte) {
	t.Helper()
	if trigger == nil && (len(liveValues) == 0 || liveValues[0].claudePath == "") {
		return corpusLiveProcess(t, engine, args...)
	}
	target := stringField(object(trigger["when"])["file"])
	if trigger["signal"] == "KILL" && target != "" {
		args = append(slices.Clone(args), "--seam", "trial-kill-point="+filepath.Base(target))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, engine, args...)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		descendants, cleanupErr := steeringDescendants(cmd.Process.Pid)
		for _, child := range descendants {
			if err := steeringStopChild(child, throwaway.ProcessStart, func(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }); err != nil {
				cleanupErr = errors.Join(cleanupErr, err)
			}
		}
		return errors.Join(cleanupErr, cmd.Process.Kill())
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	fired := false
	var waitErr error
loop:
	for {
		select {
		case waitErr = <-done:
			break loop
		case <-ticker.C:
			if len(liveValues) != 0 && liveValues[0].claudePath != "" {
				liveValues[0].observeLive(t, cmd.Process.Pid, trials)
			}
			if fired {
				continue
			}
			ready := false
			if target != "" {
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
				_, err := os.Stat(filepath.Join(trials, hash, strings.TrimPrefix(target, "launches/")))
				ready = err == nil
			}
			if name := stringField(object(trigger["when"])["call_log"]); name != "" {
				ready = slices.Contains(steeringCallLog(t, account), any(name))
			}
			if !ready {
				continue
			}
			fired = true
			signal := os.Interrupt
			if trigger["signal"] == "KILL" {
				signal = syscall.SIGKILL
			}
			descendants := []steeringChild{}
			if trigger["signal"] == "KILL" {
				var err error
				descendants, err = steeringDescendants(cmd.Process.Pid)
				if err != nil {
					t.Error(err)
				}
			}
			if err := cmd.Process.Signal(signal); err != nil && !errors.Is(err, os.ErrProcessDone) {
				t.Error(err)
			}
			for _, child := range descendants {
				if err := steeringStopChild(child, throwaway.ProcessStart, func(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }); err != nil {
					t.Error(err)
				}
			}
		}
	}
	if !fired && trigger != nil {
		if len(liveValues) == 0 || liveValues[0].claudePath == "" {
			t.Fatalf("trigger did not fire: %s", spelling(trigger))
		}
		t.Logf("live trigger did not fire: %s", spelling(trigger))
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	code := 0
	if waitErr != nil {
		var ending *exec.ExitError
		if !errors.As(waitErr, &ending) {
			t.Fatal(waitErr)
		}
		code = ending.ExitCode()
		if status, ok := ending.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			code = -int(status.Signal())
		}
	}
	return code, out.Bytes(), diag.Bytes()
}

// Only descendants of the process this test started are eligible for cleanup.
type steeringChild struct {
	pid   int
	start string
}

func steeringDescendants(parent int) ([]steeringChild, error) {
	raw, err := exec.Command("ps", "-axo", "pid=,ppid=").Output()
	if err != nil {
		return nil, err
	}
	children := map[int][]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		var pid, ppid int
		if _, err := fmt.Sscan(line, &pid, &ppid); err == nil {
			children[ppid] = append(children[ppid], pid)
		}
	}
	var out []int
	var visit func(int)
	visit = func(pid int) {
		for _, child := range children[pid] {
			visit(child)
			out = append(out, child)
		}
	}
	visit(parent)
	identities := make([]steeringChild, 0, len(out))
	for _, pid := range out {
		start, err := throwaway.ProcessStart(pid)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return identities, err
		}
		identities = append(identities, steeringChild{pid: pid, start: start})
	}
	return identities, nil
}

func steeringCopyStore(t testing.TB, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The fixture build provides the corpus clock and cannot supply release evidence.
func steeringBinary(t *testing.T) string {
	t.Helper()
	engine := corpusLiveBinary(t)
	suitebuild.BuildSteeringCorpus(t, engine)
	return engine
}

func steeringStopChild(child steeringChild, lookup func(int) (string, error), kill func(int) error) error {
	current, err := lookup(child.pid)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if current != child.start {
		return nil
	}
	err = kill(child.pid)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// The sealed listing supplies the subject configuration in temporary case data.
func steeringToolCount(c, listing map[string]any) {
	if c["phase"] != json.Number("7") {
		return
	}
	count := 0
	for _, page := range list(listing["pages"]) {
		count += len(list(object(page)["tools"]))
	}
	apply := func(config any) {
		if fields := object(config); fields != nil {
			fields["tool_count"] = json.Number(strconv.Itoa(count))
		}
	}
	apply(object(c["fixture"])["form_config"])
	for _, step := range list(c["steps"]) {
		for _, edit := range list(object(step)["edits"]) {
			apply(object(edit)["form_config"])
		}
	}
}

func steeringNeedsAbsentLiveAgent(step map[string]any) bool {
	refusal := object(object(object(step["expect"])["report"])["refusal"])
	_, hasScript := step["script"]
	steeringScope := false
	for _, scope := range list(step["scope"]) {
		if scope == "steering" {
			steeringScope = true
		}
	}
	return hasScript && step["script"] == nil && step["request"] == "grade" && steeringScope && refusal["rule"] == "QL1" && refusal["cause"] == "mode_usage"
}
