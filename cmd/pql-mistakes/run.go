package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

type result struct {
	ID, State, Reason string
	ReviewReason      string
	Step              int
	Review            bool
	Duration          time.Duration
}
type engine struct {
	Root, Work, Commit string
	X                  executor
	Jobs               []job
	Commands           []string
	Break              []edit
	Workers            int
}

var brokenEngine = []edit{
	{File: "cmd/pql/main.go", Find: "func main() {", Replace: "func main() { os.Exit(70)"},
	{File: "internal/judge/judge.go", Find: "func Judge(input []byte) (output []byte, exitCode int) {", Replace: `func Judge(input []byte) (output []byte, exitCode int) { return []byte("{}"), 70;`},
}

func selectedJob(j job, ref testRef, work string) job {
	j.Packages = []string{ref.Package}
	env := map[string]string{}
	for k, v := range j.Environment {
		env[k] = strings.ReplaceAll(v, "{work}", work)
	}
	j.Environment = env
	return j
}
func notEvaluated(m mistake, step int, reason string) result {
	return result{ID: m.ID, State: "Not evaluated", Step: step, Reason: reason, ReviewReason: m.WrongReason, Review: m.WrongReason != "" || m.Test.Package == "./internal/importguard" || m.Test.Package == "./internal/docrefs"}
}
func viable(o observation) error {
	if o.SkippedParent != "" {
		return fmt.Errorf("parent %s skipped: %s", o.SkippedParent, o.ParentOutput)
	}
	if !o.Started || !o.Ended {
		return fmt.Errorf("named test missing or did not end")
	}
	if o.Skipped {
		return fmt.Errorf("named test or a subtest skipped")
	}
	if o.Panic {
		return fmt.Errorf("panic outside assertion output")
	}
	return nil
}

type workerState struct {
	Cloned, Broken bool
	Groups         int
}

func (e engine) evaluateGroup(ms []mistake, worker string, state *workerState) []result {
	var results []result
	// Each worker's unchanged and dead-engine clones are independent of its
	// changed clone. Unchanged and dead-engine observations are reused only for
	// this exact job, package and full test name.
	first := ms[0]
	j, err := chooseJob(e.Jobs, first.Test)
	if err != nil {
		for _, m := range ms {
			results = append(results, notEvaluated(m, 1, err.Error()))
		}
		return results
	}
	ref := first.Test
	groupWork := filepath.Join(worker, fmt.Sprintf("group_%d", state.Groups))
	x, err := e.X.withWork(groupWork, max(1, runtime.NumCPU()/e.Workers))
	failAll := func(step int, err error) []result {
		rs := append([]result(nil), results...)
		for _, m := range ms {
			rs = append(rs, notEvaluated(m, step, err.Error()))
		}
		return rs
	}
	if err != nil {
		return failAll(1, err)
	}
	allowed, err := x.allowed(e.Root, j.Tags, e.Commands)
	if err != nil {
		return failAll(1, err)
	}
	var eligible []mistake
	for _, m := range ms {
		ok := true
		for _, edit := range m.Edits {
			if !allowed[edit.File] {
				results = append(results, notEvaluated(m, 1, "file is not allowed: "+edit.File))
				ok = false
				break
			}
		}
		if ok {
			eligible = append(eligible, m)
		}
	}
	ms = eligible
	if len(ms) == 0 {
		return results
	}
	plain := filepath.Join(worker, "plain")
	dead := filepath.Join(worker, "dead")
	changed := filepath.Join(worker, "changed")
	if !state.Cloned {
		for _, dir := range []string{plain, dead, changed} {
			if err := x.cloneAt(e.Root, dir, e.Commit); err != nil {
				return failAll(1, err)
			}
		}
		state.Cloned = true
	}

	// Tests may change tracked files as well as leave untracked artifacts.
	// Restore all three clones before a new group, including failed groups.
	if state.Groups > 0 {
		for _, dir := range []string{plain, dead, changed} {
			if out, err := x.git(dir, "reset", "--hard", e.Commit); err != nil {
				return failAll(1, fmt.Errorf("reset group: %s: %w", out, err))
			}
			if out, err := x.git(dir, "clean", "-fdx"); err != nil {
				return failAll(1, fmt.Errorf("clean group: %s: %w", out, err))
			}
		}
		state.Broken = false
	}
	plainWork := filepath.Join(groupWork, "unchanged")
	plainX, err := e.X.withWork(plainWork, max(1, runtime.NumCPU()/e.Workers))
	if err != nil {
		return failAll(1, err)
	}
	deadWork := filepath.Join(groupWork, "broken")
	deadX, err := e.X.withWork(deadWork, max(1, runtime.NumCPU()/e.Workers))
	if err != nil {
		return failAll(1, err)
	}

	canonical, err := x.topTest(plain, j, ref)
	if err != nil {
		return failAll(2, err)
	}
	ref.Package = canonical
	testJob := selectedJob(j, first.Test, plainWork)
	base, err := plainX.test(plain, testJob, ref)
	if err != nil {
		return failAll(2, err)
	}
	if err := viable(base); err != nil {
		return failAll(2, err)
	}
	if !base.Passed {
		return failAll(2, fmt.Errorf("unchanged test did not pass"))
	}
	if !state.Broken {
		all := map[string]bool{}
		for _, edit := range e.Break {
			all[edit.File] = true
		}
		broken, err := changedFiles(dead, e.Break, all)
		if err != nil {
			return failAll(3, fmt.Errorf("breaking edit no longer applies: %w", err))
		}
		if err := writeChanges(dead, broken); err != nil {
			return failAll(3, err)
		}
		if err := x.commit(dead); err != nil {
			return failAll(3, err)
		}
		state.Broken = true
	}

	testJob = selectedJob(j, first.Test, deadWork)
	if err := deadX.builds(dead, deadWork, testJob, e.Commands); err != nil {
		return failAll(3, err)
	}
	control, err := deadX.test(dead, testJob, ref)
	if err != nil {
		return failAll(3, err)
	}
	control.Panic = false // A completed broken-engine panic is still a valid control.
	if err := viable(control); err != nil {
		return failAll(3, err)
	}
	for index, m := range ms {
		start := time.Now()
		caseWork := filepath.Join(groupWork, fmt.Sprintf("case_%d", index))
		caseX, caseErr := e.X.withWork(caseWork, max(1, runtime.NumCPU()/e.Workers))
		if caseErr != nil {
			results = append(results, notEvaluated(m, 1, caseErr.Error()))
			continue
		}
		testJob = selectedJob(j, first.Test, caseWork)
		r := func() result {

			if strings.Contains(base.Output, m.Expect) {
				return notEvaluated(m, 2, "unchanged run prints expected text")
			}
			if strings.Contains(control.Output, m.Expect) {
				return notEvaluated(m, 3, "broken engine also prints expected text")
			}
			edits, err := changedFiles(changed, m.Edits, allowed)
			if err != nil {
				return notEvaluated(m, 4, err.Error())
			}
			if err := writeChanges(changed, edits); err != nil {
				return notEvaluated(m, 4, err.Error())
			}
			if err := x.commit(changed); err != nil {
				return notEvaluated(m, 4, err.Error())
			}
			if err := caseX.builds(changed, caseWork, testJob, e.Commands); err != nil {
				return notEvaluated(m, 4, err.Error())
			}
			observed, err := caseX.test(changed, testJob, ref)
			if err != nil {
				return notEvaluated(m, 5, err.Error())
			}
			if err := viable(observed); err != nil {
				return notEvaluated(m, 5, err.Error())
			}
			r := result{ID: m.ID, ReviewReason: m.WrongReason, Review: m.WrongReason != "" || m.Test.Package == "./internal/importguard" || m.Test.Package == "./internal/docrefs"}
			if observed.Passed {
				r.State = "Not caught"
				r.Reason = "named test passed"
			} else if observed.Failed && strings.Contains(observed.Assertion, m.Expect) {
				r.State = "Caught"
				r.Reason = matchedLine(observed.Assertion, m.Expect)
			} else {
				return notEvaluated(m, 6, "named test did not print expected assertion text")
			}
			return r
		}()
		if control.Passed {
			r.Reason += "; broken-engine control passed (control had no effect)"
		}
		r.Duration = time.Since(start)
		results = append(results, r)
		// Only our own clone is reset. The caller's tree is never written.
		// A fixed origin revision avoids depending on whether a failure happened
		// before or after the mistake commit.
		if out, err := x.git(changed, "reset", "--hard", e.Commit); err != nil {
			results[len(results)-1] = notEvaluated(m, 4, fmt.Sprintf("reset: %s: %v", out, err))
			for _, rest := range ms[index+1:] {
				results = append(results, notEvaluated(rest, 4, "worker reset failed"))
			}
			return results
		}
		if out, err := x.git(changed, "clean", "-fdx"); err != nil {
			results[len(results)-1] = notEvaluated(m, 4, fmt.Sprintf("clean: %s: %v", out, err))
			for _, rest := range ms[index+1:] {
				results = append(results, notEvaluated(rest, 4, "worker clean failed"))
			}
			return results
		}
	}
	return results
}
func matchedLine(output, expected string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, expected) {
			return line
		}
	}
	return expected
}
func (e engine) run(ms []mistake, waivers map[string]string) ([]result, error) {
	if e.Commit == "" {
		out, err := e.X.git(e.Root, "rev-parse", "HEAD")
		if err != nil {
			return nil, err
		}
		e.Commit = strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(e.Work, 0700); err != nil {
		return nil, err
	}
	snapshot := filepath.Join(e.Work, "source")
	if err := e.X.cloneAt(e.Root, snapshot, e.Commit); err != nil {
		return nil, err
	}
	e.Root = snapshot

	// A stale breaking edit is a refusal of the entire run, even when only
	// pending or waived files were selected.
	all := map[string]bool{}
	for _, edit := range e.Break {
		all[edit.File] = true
	}
	if _, err := changedFiles(e.Root, e.Break, all); err != nil {
		return nil, fmt.Errorf("breaking edit no longer applies: %w", err)
	}
	var results []result
	groups := map[testRef][]mistake{}
	for _, m := range ms {
		if reason := waivers[m.ID]; reason != "" {
			results = append(results, result{ID: m.ID, State: "Waived", Reason: reason})
		} else if m.Status == "pending" {
			results = append(results, result{ID: m.ID, State: "Pending", Reason: "no edits yet"})
		} else {
			groups[m.Test] = append(groups[m.Test], m)
		}
	}
	queue := make(chan []mistake, len(groups))
	for _, ms := range groups {
		queue <- ms
	}
	close(queue)
	var lock sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < e.Workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			state := &workerState{}
			for ms := range queue {
				work := filepath.Join(e.Work, fmt.Sprintf("worker_%d", index))
				rs := e.evaluateGroup(ms, work, state)
				state.Groups++
				lock.Lock()
				results = append(results, rs...)
				lock.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if e.X.Context != nil && e.X.Context.Err() != nil {
		return nil, e.X.Context.Err()
	}
	slices.SortFunc(results, func(a, b result) int { return strings.Compare(a.ID, b.ID) })
	return results, nil
}
