//go:build scripted

package corpusrunner

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func steeringInstallDriver(t *testing.T, config map[string]any, values *steeringValues) {
	t.Helper()
	driver := object(config["driver"])
	edits := []string{}
	for _, edit := range list(driver["edits"]) {
		if name, ok := edit.(string); ok {
			edits = append(edits, name)
		}
	}
	capture := fakeCapture(t, stringField(driver["capture"]))
	capture, helperEdits := steeringObjectCapture(t, capture, list(driver["edits"]))
	for _, edit := range edits {
		if edit == "not_connected" {
			helperEdits = append(helperEdits, map[string]any{"pending_status": true})
		}
	}
	version := stringField(u19Read(t, filepath.Join(capture, "meta.json"))["claude_code"])
	if values.controlLog == "" {
		values.controlLog = filepath.Join(t.TempDir(), "control.jsonl")
	}
	values.controlCapture = filepath.Join(capture, "control.jsonl")
	installed := reinstallFakeClaude(t, t.TempDir(), capture, edits, version, values.controlLog)
	steeringObjectHelper(t, installed, helperEdits)
	t.Setenv("PATH", filepath.Dir(installed)+string(os.PathListSeparator)+os.Getenv("PATH"))
	resolved, err := filepath.EvalSymlinks(installed)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		t.Fatal(err)
	}
	values.claudePath = resolved
	values.claudeDigest = fmt.Sprintf("%x", sha256.Sum256(raw))
	if values.claudeCopies == nil {
		values.claudeCopies = map[string]bool{}
	}
	if values.identities == nil {
		values.identities = map[string]steeringChild{}
	}
	if values.launchCopies == nil {
		values.launchCopies = map[string]string{}
	}
}

// Planning may recover orphans but must leave the measured run the original
// steering tree. Approvals live beside that tree and remain in the same home.
func steeringSavePlanningStore(t testing.TB, trials string) func() {
	t.Helper()
	saved := filepath.Join(t.TempDir(), "steering")
	steeringCopyStore(t, trials, saved)
	return func() {
		if err := os.RemoveAll(trials); err != nil {
			t.Fatal(err)
		}
		steeringCopyStore(t, saved, trials)
	}
}

// Observe filesystem copies and process identities independently while the
// invocation is alive. Never learn a replacement value from a stored record.
func (v *steeringValues) observeLive(t *testing.T, parent int, trials string) {
	t.Helper()
	copies, err := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "pql-workspaces-*", "pql-run-*", "staging-claude-*", "claude"))
	if err != nil {
		t.Fatal(err)
	}
	currentCopies := []string{}
	for _, path := range copies {
		raw, err := os.ReadFile(path)
		if err == nil && fmt.Sprintf("%x", sha256.Sum256(raw)) == v.claudeDigest {
			resolved, err := filepath.EvalSymlinks(path)
			if err == nil {
				v.claudeCopies[resolved] = true
				currentCopies = append(currentCopies, resolved)
			}
		}
	}
	children, err := steeringDescendants(parent)
	if err != nil {
		t.Fatal(err)
	}
	active := []steeringChild{}
	for _, child := range children {
		group, err := syscall.Getpgid(child.pid)
		if err != nil || group != child.pid {
			continue
		}
		executablePath, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(child.pid), "exe"))
		if err != nil {
			executable, psErr := exec.Command("ps", "-p", strconv.Itoa(child.pid), "-o", "comm=").Output()
			if psErr != nil {
				continue
			}
			executablePath = strings.TrimSpace(string(executable))
		}
		if v.claudeCopies[executablePath] {
			active = append(active, child)
		}
	}
	files, err := filepath.Glob(filepath.Join(trials, "*", "*", "launch.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		relative, err := filepath.Rel(trials, file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.ToSlash(relative)
		if v.seeds[name] != nil {
			continue
		}
		if v.launchCopies[name] == "" && len(currentCopies) == 1 {
			v.launchCopies[name] = currentCopies[0]
		}
		process := strings.TrimSuffix(name, "launch.json") + "process.json"
		if v.identities[process].pid == 0 && len(active) == 1 {
			if _, err := os.Stat(filepath.Join(filepath.Dir(file), "process.json")); err == nil {
				v.identities[process] = active[0]
			}
		}
	}
}

// A recorded launch of the fake Claude Code: its identity and the executable it
// ran from.
type steeringLaunch struct {
	steeringChild
	pgid       int
	executable string
}

// A fake Claude Code records its own pid, process group, process start and
// executable the moment it starts, beside the control log it writes, so a launch
// that ends before any poll sees it still has an identity. These records are the
// harness's own, never a stored value learned back from the engine. A fake
// installed with a control log is expected to leave them, so no record for a
// stored process leaves its value unmapped; only a harness with no control log
// falls back to the identity a poll observed.
func (v steeringValues) launchRecords() ([]steeringLaunch, error) {
	if v.controlLog == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(v.controlLog + ".launches")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	records := []steeringLaunch{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, " ", 4)
		if len(fields) != 4 {
			return nil, fmt.Errorf("launch record %q is not a pid, a group, a start and an executable", line)
		}
		pid, pidErr := strconv.Atoi(fields[0])
		pgid, pgidErr := strconv.Atoi(fields[1])
		if pidErr != nil || pgidErr != nil || pid <= 0 || pgid <= 0 || fields[2] == "" || fields[3] == "" {
			return nil, fmt.Errorf("launch record %q is not a pid, a group, a start and an executable", line)
		}
		records = append(records, steeringLaunch{steeringChild: steeringChild{pid: pid, start: fields[2]}, pgid: pgid, executable: fields[3]})
	}
	return records, nil
}

// launchLookup is what the launch records say about one stored process record.
type launchLookup struct {
	record steeringLaunch
	// found is set when a recorded launch leading the stored group matched.
	found bool
	// expected is set when a fake was installed with a control log, so a missing
	// record is a fault and not a reason to trust a poll.
	expected bool
	// reason is set when the records could not be read; the mapped value then
	// carries it and the case fails through the expected-value comparison.
	reason string
}

// launchedRecord returns the recorded launch that a stored process record
// describes: the one whose pid is the stored process group and which led that
// group itself, preferring the one whose start also equals the stored start. A
// stored group that no recorded launch led has no record, so the caller maps it
// to nothing.
func (v steeringValues) launchedRecord(stored map[string]any) launchLookup {
	lookup := launchLookup{expected: v.controlLog != ""}
	records, err := v.launchRecords()
	if err != nil {
		lookup.reason = err.Error()
		return lookup
	}
	for _, record := range records {
		if record.pgid != record.pid || fmt.Sprint(stored["pgid"]) != strconv.Itoa(record.pid) {
			continue
		}
		lookup.record, lookup.found = record, true
		if stored["start"] == record.start {
			break
		}
	}
	return lookup
}

func launchRecordError(reason string) map[string]any {
	return map[string]any{"launch_record_error": reason}
}

// launchedIdentity is the identity of the launch a stored process record
// describes, and the reason the records could not be read, if any. With no
// control log to expect records from, the identity the poll observed stands.
func (v steeringValues) launchedIdentity(name string, stored map[string]any) (steeringChild, string) {
	lookup := v.launchedRecord(stored)
	switch {
	case lookup.reason != "":
		return steeringChild{}, lookup.reason
	case lookup.found:
		return lookup.record.steeringChild, ""
	case lookup.expected:
		return steeringChild{}, ""
	}
	return v.identities[name], ""
}

// launchedCopy is the executable a launch record's process ran from, and the
// reason the records could not be read, if any. It takes the recorded launch of
// the process record beside the launch record; with no control log it falls back
// to the copy the poll observed.
func (v steeringValues) launchedCopy(name string, tree map[string]any) (string, string) {
	if process := object(tree[strings.TrimSuffix(name, "launch.json")+"process.json"]); process != nil {
		lookup := v.launchedRecord(process)
		switch {
		case lookup.reason != "":
			return "", lookup.reason
		case lookup.found:
			return lookup.record.executable, ""
		case lookup.expected:
			return "", ""
		}
	}
	return v.launchCopies[name], ""
}

func (v steeringValues) claudeOutput(value any, path string) any {
	fields := object(value)
	if fields == nil || v.claudePath == "" {
		return value
	}
	out := map[string]any{}
	for key, current := range fields {
		out[key] = current
	}
	out["path"] = steeringRunValue(fields["path"], path, "/synthetic/claude")
	out["digest"] = steeringRunValue(fields["digest"], v.claudeDigest, strings.Repeat("0", 64))
	return out
}

func TestSteeringLiveValues(t *testing.T) {
	v := steeringValues{claudePath: "/installed/claude", claudeDigest: strings.Repeat("a", 64), claudeCopies: map[string]bool{"/staged/claude": true}, identities: map[string]steeringChild{"new/process.json": {pid: 42, start: "actual-start"}}, launchCopies: map[string]string{"new/launch.json": "/staged/claude"}, seeds: map[string]any{"seed/process.json": true, "seed/launch.json": true}}
	zero := strings.Repeat("0", 64)
	for _, member := range []string{"control", "plan_path", "plan_digest", "launch_path", "launch_digest", "group", "start"} {
		t.Run(member, func(t *testing.T) {
			planCopy := map[string]any{"path": "/installed/claude", "digest": v.claudeDigest}
			launchCopy := map[string]any{"path": "/staged/claude", "digest": v.claudeDigest}
			process := map[string]any{"pgid": json.Number("42"), "start": "actual-start"}
			switch member {
			case "plan_path":
				planCopy["path"] = "/wrong/claude"
			case "plan_digest":
				planCopy["digest"] = zero
			case "launch_path":
				launchCopy["path"] = "/wrong/claude"
			case "launch_digest":
				launchCopy["digest"] = zero
			case "group":
				process["pgid"] = json.Number("43")
			case "start":
				process["start"] = "wrong-start"
			}
			actual := map[string]any{"plan": map[string]any{"steering": map[string]any{"claude_code": planCopy}}, "store": map[string]any{"new/launch.json": map[string]any{"claude_code": launchCopy}, "new/process.json": process}}
			want := steeringJSON([]byte(`{"plan":{"steering":{"claude_code":{"path":"/synthetic/claude","digest":"` + zero + `"}}},"store":{"new/launch.json":{"claude_code":{"path":"/synthetic/claude","digest":"` + zero + `"}},"new/process.json":{"pgid":1,"start":"synthetic-live"}}}`))
			err := steeringDifference("output", want, v.output(actual))
			if (err == nil) != (member == "control") {
				t.Fatalf("%s: %v", member, err)
			}
			if member != "control" {
				field := ".path"
				if strings.HasSuffix(member, "digest") {
					field = ".digest"
				}
				if member == "group" {
					field = ".pgid"
				}
				if member == "start" {
					field = ".start"
				}
				if !strings.Contains(err.Error(), field) {
					t.Fatal(err)
				}
			}
		})
	}
	seed := steeringJSON([]byte(`{"seed/launch.json":{"claude_code":{"path":"/synthetic/claude","digest":"` + zero + `"}},"seed/process.json":{"pgid":1,"start":"synthetic-different"}}`))
	if err := steeringDifference("seed", seed, v.storeOutput(seed)); err != nil {
		t.Fatal(err)
	}
}

// A fake Claude Code that ends before any poll sees it still has the identity
// it recorded at start-up. No poll identity or observed copy is given here, so
// only the records can map a value, and a stored value that no record led or
// spelled stays unmapped, as does every value when the records hold no match or
// cannot be read.
func TestSteeringLiveValuesFromLaunchRecords(t *testing.T) {
	const records = "42 42 earlier-start /earlier/claude\n42 42 actual-start /staged/claude\n99 99 other-start /other/claude\n"
	mapped := `{"pgid":1,"start":"synthetic-live"}`
	broken := `{"pgid":{"launch_record_error":"REASON"},"start":{"launch_record_error":"REASON"}}`
	for _, row := range []struct {
		name, launches, pgid, start, path string
		want                              string
		field                             string
	}{
		{"control", records, "42", "actual-start", "/staged/claude", mapped, ""},
		{"reused_pid_takes_the_matching_start", records, "42", "earlier-start", "/earlier/claude", mapped, ""},
		{"second_launch", records, "99", "other-start", "/other/claude", mapped, ""},
		{"group_never_recorded", records, "43", "actual-start", "", mapped, ".pgid"},
		{"start_differs", records, "42", "wrong-start", "/staged/claude", mapped, ".start"},
		{"start_of_another_launch", records, "42", "other-start", "/staged/claude", mapped, ".start"},
		{"path_of_another_launch", records, "42", "actual-start", "/other/claude", mapped, ".path"},
		{"record_pgid_differs_from_pid", "42 7 actual-start /staged/claude\n", "42", "actual-start", "", mapped, ".pgid"},
		{"no_record_is_unmapped_not_polled", "", "42", "actual-start", "", mapped, ".pgid"},
		{"path_with_spaces", "42 42 actual-start /staged dir/claude\n", "42", "actual-start", "/staged dir/claude", mapped, ""},
		{"malformed_pid", "x 42 actual-start /staged/claude\n", "42", "actual-start", "", strings.ReplaceAll(broken, "REASON", `launch record \"x 42 actual-start /staged/claude\" is not a pid, a group, a start and an executable`), ""},
		{"missing_fields", "42 42 actual-start\n", "42", "actual-start", "", strings.ReplaceAll(broken, "REASON", `launch record \"42 42 actual-start\" is not a pid, a group, a start and an executable`), ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "control.jsonl")
			if err := os.WriteFile(log+".launches", []byte(row.launches), 0600); err != nil {
				t.Fatal(err)
			}
			v := steeringValues{controlLog: log, claudePath: "/installed/claude", claudeDigest: strings.Repeat("a", 64), claudeCopies: map[string]bool{}, identities: map[string]steeringChild{"new/process.json": {pid: 42, start: "actual-start"}}, launchCopies: map[string]string{"new/launch.json": "/staged/claude"}}
			zero := strings.Repeat("0", 64)
			process := map[string]any{"pgid": json.Number(row.pgid), "start": row.start}
			store := map[string]any{"new/process.json": process}
			wantStore := `"new/process.json":` + row.want
			if row.path != "" {
				store["new/launch.json"] = map[string]any{"claude_code": map[string]any{"path": row.path, "digest": v.claudeDigest}}
				wantStore += `,"new/launch.json":{"claude_code":{"path":"/synthetic/claude","digest":"` + zero + `"}}`
			}
			actual := map[string]any{"store": store}
			want := steeringJSON([]byte(`{"store":{` + wantStore + `}}`))
			err := steeringDifference("output", want, v.output(actual))
			if (err == nil) != (row.field == "") {
				t.Fatalf("%s: %v", row.name, err)
			}
			if row.field != "" && !strings.Contains(err.Error(), row.field) {
				t.Fatal(err)
			}
		})
	}
}

func TestSteeringPlanningRestoresCrashKeepsApproval(t *testing.T) {
	root := t.TempDir()
	trials := filepath.Join(root, "steering")
	steeringWrite(t, filepath.Join(trials, "one", "launch.json"), map[string]any{"status": "launched"})
	before := steeringStore(t, trials)
	restore := steeringSavePlanningStore(t, trials)
	steeringWrite(t, filepath.Join(trials, "one", "observation.json"), map[string]any{"recovered": true})
	steeringWrite(t, filepath.Join(root, "approvals", "pending.json"), map[string]any{"nonce": "pending"})
	restore()
	if err := steeringDifference("store", before, steeringStore(t, trials)); err != nil {
		t.Fatal(err)
	}
	approval := u19Read(t, filepath.Join(root, "approvals", "pending.json"))
	if approval["nonce"] != "pending" {
		t.Fatal("pending approval lost")
	}
}

func TestSteeringLiveCrashPlanning(t *testing.T) {
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	source := filepath.Join(steeringKit, "cases", "case-240")
	c := u19Read(t, filepath.Join(source, "case.json"))
	steeringToolCount(c, u19Read(t, filepath.Join(source, "listing.json")))
	results := steeringExecute(t, engine, binary, source, c, true)
	if object(results[0]["exit_code"])["signal"] != "KILL" {
		t.Fatalf("first launch was not interrupted: %v", results[0]["exit_code"])
	}
	second := results[1]
	if object(second["report"])["refusal"] != nil {
		t.Fatalf("approval refused: %v", second["report"])
	}
	var recovered bool
	for name, value := range object(second["store"]) {
		if strings.HasSuffix(name, "/1/observation.json") && object(value)["recovered"] == true {
			recovered = true
		}
	}
	if !recovered {
		t.Fatal("measured invocation did not recover interrupted launch")
	}
	if steeringUnmapped(second) {
		t.Fatal("live identity was not independently observed")
	}
}

func TestSteeringLiveDriverStepEdits(t *testing.T) {
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	source := filepath.Join(steeringKit, "cases", "case-150")
	c := u19Read(t, filepath.Join(source, "case.json"))
	steeringToolCount(c, u19Read(t, filepath.Join(source, "listing.json")))
	results := steeringExecute(t, engine, binary, source, c, true)
	for i, wantErrored := range []json.Number{"0", "1"} {
		report := object(object(results[i]["report"])["steering"])
		if report["trials"] != json.Number("1") || report["errored"] != wantErrored || report["spent"] != "0.0303039" {
			t.Fatalf("step %d did not apply its driver edits: %v", i+1, report)
		}
	}
}

func TestSteeringHelperAndStatusLaunches(t *testing.T) {
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	for _, number := range []string{"226", "228", "118"} {
		t.Run(number, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", "case-"+number)
			c := u19Read(t, filepath.Join(source, "case.json"))
			steeringToolCount(c, u19Read(t, filepath.Join(source, "listing.json")))
			got := steeringExecute(t, engine, binary, source, c, true)[0]
			want := object(object(list(c["steps"])[0])["expect"])
			if err := steeringDifference("launch_failures", object(want["record_steering"])["launch_failures"], object(got["record_steering"])["launch_failures"]); err != nil {
				t.Fatal(err)
			}
			if number != "118" {
				if err := steeringDifference("report", object(want["report"])["steering"], object(got["report"])["steering"]); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
