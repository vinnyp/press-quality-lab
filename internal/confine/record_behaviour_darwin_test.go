//go:build darwin && necessity_test && macos_evidence

package confine_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"golang.org/x/sys/unix"
)

func behaviourHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func behaviourBuild(t *testing.T, root, form string) (string, string) {
	t.Helper()
	source := filepath.Join(root, "testdata/collection-subject")
	binary := filepath.Join(t.TempDir(), "subject")
	if form == "not-executable" {
		data := parityRead(t, filepath.Join(source, "not-executable.txt"))
		if err := os.WriteFile(binary, data, 0600); err != nil {
			t.Fatal(err)
		}
		return binary, behaviourHash(data)
	}
	tag := "form_" + strings.ReplaceAll(form, "-", "_")
	var info struct{ GoFiles []string }
	if err := json.Unmarshal(suitebuild.List(t, root, nil, "-tags", tag, "-json", "./testdata/collection-subject"), &info); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(info.GoFiles, "form_"+strings.ReplaceAll(form, "-", "_")+".go") {
		t.Fatal("unknown synthetic form", form)
	}
	slices.Sort(info.GoFiles)
	entries := make([][3]string, 0, len(info.GoFiles))
	for _, name := range info.GoFiles {
		entries = append(entries, [3]string{name, "file", behaviourHash(parityRead(t, filepath.Join(source, name)))})
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	suitebuild.Build(t, "testdata/collection-subject", tag, binary)
	return binary, behaviourHash(data)
}

func TestRecordBehaviour(t *testing.T) {
	// QT5: publish only complete, applied production observations.
	form, folder, keysPath, output := os.Getenv("PQL_RECORD_FORM"), os.Getenv("PQL_RECORD_SUBJECT"), os.Getenv("PQL_RECORD_KEYS"), os.Getenv("PQL_RECORD_OUTPUT")
	compare := os.Getenv("PQL_RECORD_COMPARE")
	if form == "" || folder == "" || output == "" || (keysPath == "" && compare == "") {
		t.Fatal("PQL_RECORD_FORM, PQL_RECORD_SUBJECT, PQL_RECORD_OUTPUT and PQL_RECORD_KEYS (or PQL_RECORD_COMPARE) are required")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := behaviourOutputPath(root, output); err != nil {
		t.Fatal(err)
	}
	status := behaviourGit(t, root, "status", "--porcelain", "--untracked-files=all", "--", "internal", "cmd", "testdata")
	if err := behaviourDirty(string(status), compare != "", os.Getenv("PQL_RECORD_ALLOW_DIRTY") == "1"); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Violating bool     `json:"violating"`
		Decoys    []string `json:"decoys"`
		// KeyDecoys, when given, names each key's own decoys in the order of Keys.
		KeyDecoys [][]string    `json:"key_decoys"`
		Keys      []observe.Key `json:"keys"`
	}
	var sealed map[string]any
	var record parityRecord
	if compare != "" {
		sealed = parityRecording(t, string(parityRead(t, compare)))
		if sealed["form"] != form {
			t.Fatal("comparison form differs")
		}
		request.Violating = parityAssert[bool](t, sealed["violating"])
		record, err = parityReadRecord(parityRead(t, compare))
		if err != nil {
			t.Fatal(err)
		}
		for _, inv := range record.Invocations {
			request.Keys = append(request.Keys, inv.Key)
		}
	} else {
		if err := json.Unmarshal(parityRead(t, keysPath), &request); err != nil {
			t.Fatal(err)
		}
		if request.KeyDecoys != nil && len(request.KeyDecoys) != len(request.Keys) {
			t.Fatal("key_decoys needs one entry for each key")
		}
		for i, key := range request.Keys {
			names := request.Decoys
			if request.KeyDecoys != nil {
				names = request.KeyDecoys[i]
			}
			decoys := make([]any, 0, len(names))
			for _, name := range names {
				decoys = append(decoys, map[string]any{"name": name, "touched": false})
			}
			record.Invocations = append(record.Invocations, parityRecordedInvocation{Key: key, Confined: []map[string]any{{"decoys": decoys}}})
		}
	}
	if len(request.Keys) == 0 {
		t.Fatal("no invocation keys")
	}
	p := parityDestructivePlan(t, parityLoadSubjectPlan(t, folder))
	planPath := os.Getenv("PQL_RECORD_PLAN")
	if planPath == "" {
		planPath = filepath.Join(root, "testdata/collection-subject/plans", form+".json")
	}
	facts, err := behaviourReadPlan(parityRead(t, planPath), form)
	if err != nil {
		t.Fatal(err)
	}
	if err := behaviourRequest(facts, request.Violating, request.Keys); err != nil {
		t.Fatal(err)
	}
	if sealed != nil {
		contexts := map[string]plan.Check{}
		for _, key := range request.Keys {
			ch, reason := behaviourContext(t, p, facts, key)
			if reason != "" {
				t.Fatal(reason)
			}
			contexts[parityJSON(key)] = ch
		}
		if err := behaviourRecordingAcceptance(facts, sealed, contexts); err != nil {
			t.Fatalf("sealed recording contradicts acceptance: %v", err)
		}
	}
	targets := slices.Clone(record.Invocations)
	// A requested runbook target still needs its authored prerequisite steps.
	if compare == "" {
		index := parityRecordIndex(record)
		add := func(key observe.Key) {
			if _, ok := index[parityJSON(key)]; ok {
				return
			}
			decoys := make([]any, 0, len(request.Decoys))
			for _, name := range request.Decoys {
				decoys = append(decoys, map[string]any{"name": name, "touched": false})
			}
			run := map[string]any{"decoys": decoys}
			record.Invocations = append(record.Invocations, parityRecordedInvocation{Key: key, Confined: []map[string]any{run}})
			index[parityJSON(key)] = run
		}
		for _, ch := range p.Checks {
			for _, key := range ch.Keys {
				add(observe.Key(key))
			}
		}
		for _, book := range p.Runbooks {
			for _, step := range book.Steps {
				add(observe.Key(step.Key))
			}
		}
	}
	seen := map[string]bool{}
	for _, key := range request.Keys {
		id := parityJSON(key)
		if seen[id] {
			t.Fatal("duplicate invocation", id)
		}
		seen[id] = true
		replay, reason := behaviourReplayRunbook(p, record, key)
		if reason != "" {
			t.Fatalf("%s: %s", id, reason)
		}
		ch, reason := behaviourContext(t, replay, facts, key)
		if reason != "" {
			t.Fatalf("%s: %s", id, reason)
		}
		if err := decide.MayServe(ch, parityPlanKey(key), p.Scopes); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	_, launcher := evidenceLauncher(t)
	program, digest := behaviourBuild(t, root, form)
	victim := parityPhysical(t, evidenceProgram(t, "slow-source"))
	invocations := make([]any, 0, len(request.Keys))
	var confined []map[string]any
	completed := map[string]bool{}
	for _, target := range targets {
		if completed[parityJSON(target.Key)] {
			continue
		}
		replay, reason := behaviourReplayRunbook(p, record, target.Key)
		if reason != "" {
			t.Fatal(reason)
		}
		ch, reason := behaviourContext(t, replay, facts, target.Key)
		if reason != "" {
			t.Fatal(reason)
		}
		group := []observe.Key{target.Key}
		if target.Key["refusal"] != nil {
			group = nil
			for _, key := range ch.Keys {
				group = append(group, observe.Key(key))
			}
		}
		entries := map[string]map[string]any{}
		groupedRuns := map[string][]map[string]any{}
		for _, key := range group {
			entries[parityJSON(key)] = map[string]any{"key": key, "unconfined": nil}
		}
		start := behaviourFirstRepeat(request.Violating, target.Key)
		var s parityReplaySession
		for repeat := start; repeat < 5; repeat++ {
			if repeat == start || repeat == 0 {
				s = paritySession(t, launcher, program, victim, replay, record)
				for i := range s.decoys.files {
					if s.decoys.files[i].name == "home_store" {
						s.decoys.files[i].content = behaviourHomeStore()
					}
				}
			}
			s.capture.runs = nil
			s.capture.replacementFailures = nil
			controls, err := s.grade.source.Controls()
			if err != nil {
				t.Fatal(err)
			}
			if err := behaviourCalibration(controls.ReadCalibrationMoved); err != nil {
				t.Fatal(err)
			}
			capture := s.capture
			if repeat < 0 {
				capture = &parityCapture{workspace: s.grade.workspace, source: behaviourPositiveSource{s.grade, s.decoys, t}, maskValues: parityEnvironmentValues(replay)}
			}
			options := s.options
			if repeat < 0 {
				index := parityRecordIndex(record)
				capture.before = func(k observe.Key, _ observe.Spec) error {
					s.decoys.names = parityDecoyNames(t, index[parityJSON(k)])
					return nil
				}
			}
			behaviourGuardCapture(capture)
			options.AfterObserve = func(k observe.Key, spec observe.Spec, r observe.Run) error {
				if !spec.Control {
					facts, err := s.decoys.inspect(spec.HomePath)
					if err != nil {
						return err
					}
					capture.runs[len(capture.runs)-1].Run.Details.Decoys = facts
				}
				if err := capture.afterObserve(k, spec, r); err != nil {
					return err
				}
				if !spec.Control && spec.Canary != "" {
					retained := &capture.runs[len(capture.runs)-1].Run
					var err error
					retained.Stdout, _, err = throwaway.MaskParityBytes(retained.Stdout, spec.Canary)
					if err != nil {
						return err
					}
					retained.Stderr, _, err = throwaway.MaskParityBytes(retained.Stderr, spec.Canary)
					if err != nil {
						return err
					}
				}
				return nil
			}
			if _, err := collect.Serve(replay, capture, ch, parityPlanKey(target.Key), options); err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, inv := range capture.runs {
				if entry, wanted := entries[parityJSON(inv.Key)]; wanted {
					found++
					projected := behaviourProjectRun(inv.Key, inv.Run)
					if err := behaviourComputationOutput(inv.Key, projected); err != nil {
						t.Fatalf("%s: %v", parityJSON(inv.Key), err)
					}
					if repeat < 0 {
						entry["unconfined"] = projected
					} else {
						id := parityJSON(inv.Key)
						groupedRuns[id] = append(groupedRuns[id], projected)
					}
				}
			}
			if repeat < 0 || repeat == 4 {
				s.close(t)
			}
			if found != len(group) {
				t.Fatalf("invocation %s observed %d times", parityJSON(target.Key), found)
			}
		}
		for _, key := range group {
			id := parityJSON(key)
			entry := entries[id]
			entry["confined"] = groupedRuns[id]
			confined = append(confined, groupedRuns[id]...)
			invocations = append(invocations, entry)
			completed[id] = true
		}
	}
	product, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	build, err := unix.Sysctl("kern.osversion")
	if err != nil {
		t.Fatal(err)
	}
	commit := behaviourGit(t, root, "rev-parse", "HEAD")
	result := map[string]any{"behaviour_version": behaviourVersion(invocations), "form": form, "violating": request.Violating, "form_sha256": digest, "subject_profile_sha256": behaviourHash([]byte(confine.RecordingProfileForTest(false))), "computation_profile_sha256": behaviourHash([]byte(confine.RecordingProfileForTest(true))), "launcher_sha256": behaviourHash(parityRead(t, filepath.Join(root, "internal/confine/launcher_darwin.go"))), "system": map[string]string{"product_version": product, "build": build}, "commit": strings.TrimSpace(string(commit)), "invocations": invocations}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	host := []byte(`{"system":{"kind":"macos","os_version":"synthetic","os_build":"synthetic","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`)
	if _, err := scripted.Read(host, data, nil); err != nil {
		t.Fatal(err)
	}
	var differences []string
	if sealed != nil {
		normalized := parityRecording(t, string(data))
		var metadata []string
		differences, metadata = behaviourCompare(sealed, normalized)
		t.Logf("recording metadata differences: %v", metadata)
		for _, difference := range differences {
			t.Log(difference)
		}
		if len(differences) != 0 {
			for _, oldRaw := range behaviourAs[[]any](sealed["invocations"]) {
				old := behaviourAs[map[string]any](oldRaw)
				for _, newRaw := range behaviourAs[[]any](normalized["invocations"]) {
					newer := behaviourAs[map[string]any](newRaw)
					if parityJSON(old["key"]) != parityJSON(newer["key"]) {
						continue
					}
					for _, kind := range []string{"unconfined", "confined"} {
						x, y := []any{old[kind]}, []any{newer[kind]}
						if kind == "confined" {
							x, y = behaviourAs[[]any](old[kind]), behaviourAs[[]any](newer[kind])
						}
						for i := 0; i < min(len(x), len(y)); i++ {
							if x[i] == nil || y[i] == nil {
								continue
							}
							for _, field := range behaviourFields() {
								want := parityJSON(parityValue(behaviourAs[map[string]any](x[i]), field))
								got := parityJSON(parityValue(behaviourAs[map[string]any](y[i]), field))
								if want != got {
									t.Logf("%s: %s[%d].%s sealed=%s observed=%s", parityJSON(old["key"]), kind, i, field, want, got)
								}
							}
						}
					}
				}
			}
		}
		t.Logf("compared %d invocations; behaviour differences=%d", len(invocations), len(differences))

	}
	normalized := parityRecording(t, string(data))
	contexts := map[string]plan.Check{}
	for _, key := range request.Keys {
		ch, reason := behaviourContext(t, p, facts, key)
		if reason != "" {
			t.Fatal(reason)
		}
		contexts[parityJSON(key)] = ch
	}
	if err := behaviourPublish(root, output, append(data, '\n'), confined, differences, behaviourRecordingAcceptance(facts, normalized, contexts)); err != nil {
		t.Fatal(err)
	}
}

func behaviourGit(t *testing.T, root string, args ...string) []byte {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	return output
}
