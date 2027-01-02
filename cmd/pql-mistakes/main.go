// Command pql-mistakes measures whether named tests notice seeded faults.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

type options struct {
	Check, Throwaway bool
	Only             string
	Jobs             int
	Timeout          time.Duration
}

var effectiveUID = os.Geteuid

func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }
func cli(args []string, out, errOut io.Writer) (code int) {
	defer func() {
		if caught := recover(); caught != nil {
			if _, ok := caught.(outputFailure); ok {
				code = 2
			} else {
				panic(caught)
			}
		}
	}()
	var o options
	command := &cobra.Command{Use: "pql-mistakes", Short: "Check or run seeded mistakes", Long: "Check or run seeded mistakes. Interrupts and time limits stop child process groups. A program that starts its own session escapes this cleanup and the time limit.", SilenceErrors: true, SilenceUsage: true, Args: cobra.NoArgs}
	command.SetOut(out)
	command.SetErr(errOut)
	command.SetArgs(args)
	flags := command.Flags()
	flags.BoolVar(&o.Check, "check", false, "check application only; starts no test")
	flags.BoolVar(&o.Throwaway, "throwaway-environment", false, "assert this account has no credentials; the runner cannot check this")
	flags.StringVar(&o.Only, "only", "", "comma-separated mistake ids (partial success exits 3)")
	flags.IntVar(&o.Jobs, "jobs", 1, "number of workers (default 1)")
	flags.DurationVar(&o.Timeout, "timeout", 45*time.Minute, "time limit per command; kills its process group")
	code = 0
	command.Run = func(_ *cobra.Command, _ []string) { code = execute(o, out, errOut) }
	if err := command.Execute(); err != nil {
		return refuse(out, err)
	}
	return code
}
func refuse(out io.Writer, err error) int {
	printFormat(out, "Refused: %v\nResult: refused; caught=0 not_caught=0 not_evaluated=0 pending=0 waived=0\n", err)
	return 2
}
func execute(o options, out, errOut io.Writer) int {
	if o.Jobs < 1 || o.Timeout <= 0 {
		return refuse(out, fmt.Errorf("jobs and timeout must be positive"))
	}
	root, err := os.Getwd()
	if err != nil {
		return refuse(out, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	x, err := executorWithContext(ctx, o.Timeout, os.Environ())
	if err != nil {
		return refuse(out, err)
	}
	top, err := x.git(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return refuse(out, fmt.Errorf("not a git tree"))
	}
	root = strings.TrimSpace(string(top))
	if !o.Check {
		if !o.Throwaway {
			return refuse(out, fmt.Errorf("--throwaway-environment is required"))
		}
		printLine(errOut, "The runner cannot verify that this environment has no credentials. Mistakes run as you, can use the network, read your real home, and alter build caches.")
		if effectiveUID() == 0 {
			return refuse(out, fmt.Errorf("must not run as root"))
		}
		status, err := x.git(root, "status", "--porcelain", "--untracked-files=all")
		if err != nil {
			return refuse(out, err)
		}
		if len(status) != 0 {
			return refuse(out, fmt.Errorf("tree has uncommitted changes"))
		}
		pinned, err := os.ReadFile(filepath.Join(root, ".go-version"))
		if err != nil {
			return refuse(out, err)
		}
		version, err := x.command(root, "go", "env", "GOVERSION")
		if err != nil {
			return refuse(out, err)
		}
		if strings.TrimSpace(string(version)) != "go"+strings.TrimSpace(string(pinned)) {
			return refuse(out, fmt.Errorf("wrong Go version"))
		}
		if err := probeJSONSchema(x, root); err != nil {
			return refuse(out, err)
		}
	}
	ms, waivers, err := readMistakes(root)
	if err != nil {
		return refuse(out, err)
	}
	allMistakes := append([]mistake(nil), ms...)
	if o.Only != "" {
		selected := strings.Split(o.Only, ",")
		for _, id := range selected {
			if !slices.ContainsFunc(ms, func(m mistake) bool { return m.ID == id }) {
				return refuse(out, fmt.Errorf("unknown selected mistake %q", id))
			}
		}
		ms = slices.DeleteFunc(ms, func(m mistake) bool { return !slices.Contains(selected, m.ID) })
	}
	commit, err := x.git(root, "rev-parse", "HEAD")
	if err != nil {
		return refuse(out, err)
	}
	printFormat(out, "Commit: %s\nSystem: %s/%s; workers=%d\n", strings.TrimSpace(string(commit)), runtime.GOOS, runtime.GOARCH, o.Jobs)
	if err := removedMistakes(root, x, out); err != nil {
		return refuse(out, err)
	}
	commands := []string{"./cmd/pql", "./cmd/pql-relay"}
	if o.Check {
		x.Env = append(x.Env, "GOOS=linux", "GOARCH=amd64")
		rs := []result{}
		for _, m := range ms {
			if reason := waivers[m.ID]; reason != "" {
				rs = append(rs, result{ID: m.ID, State: "Waived", Reason: reason})
				continue
			}
			if m.Status == "pending" {
				rs = append(rs, result{ID: m.ID, State: "Pending", Reason: "no edits yet"})
				continue
			}
			j, err := chooseJob(jobs, m.Test)
			if err != nil {
				rs = append(rs, notEvaluated(m, 1, err.Error()))
				continue
			}
			allowed, err := x.allowed(root, j.Tags, commands)
			if err == nil {
				_, err = changedFiles(root, m.Edits, allowed)
			}
			if err == nil {
				_, err = x.topTest(root, j, m.Test)
			}
			if err != nil {
				rs = append(rs, notEvaluated(m, 1, err.Error()))
			} else {
				rs = append(rs, result{ID: m.ID, State: "Applies", Reason: "edits match; top-level test exists"})
			}
		}
		if err := checkChanges(root, allMistakes); err != nil {
			return refuse(out, err)
		}
		return report(out, rs, o.Only != "", true)
	}
	work, err := os.MkdirTemp("", "pql-mistakes-*")
	if err != nil {
		return refuse(out, err)
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			printFormat(errOut, "remove runner folder: %v\n", err)
		}
	}()
	e := engine{Root: root, Commit: strings.TrimSpace(string(commit)), Work: work, X: x, Jobs: jobs, Commands: commands, Break: brokenEngine, Workers: o.Jobs}
	rs, err := e.run(ms, waivers)
	if err != nil {
		return refuse(out, err)
	}
	return report(out, rs, o.Only != "", false)
}
func report(out io.Writer, rs []result, partial, check bool) int {
	counts := map[string]int{}
	for _, r := range rs {
		counts[r.State]++
		printFormat(out, "%s: %s", r.ID, r.State)
		if r.Step != 0 {
			printFormat(out, " (step %d)", r.Step)
		}
		printFormat(out, " — %s [%s]\n", r.Reason, r.Duration.Round(time.Millisecond))
		if r.Review {
			printFormat(out, "%s: reviewer attention required (reason instead of wrong value, or source-reading test): %s\n", r.ID, r.ReviewReason)
		}
	}
	code := 0
	if counts["Not caught"] > 0 {
		code = 1
	} else if counts["Not evaluated"] > 0 || (!check && counts["Pending"] > 0) {
		code = 2
	} else if partial {
		code = 3
	}
	state := "complete"
	if check {
		state = "checked (applies is not caught)"
	}
	if code == 1 || code == 2 {
		state = "incomplete"
	}
	if code == 3 {
		state = "partial"
	}
	printFormat(out, "Result: %s; caught=%d not_caught=%d not_evaluated=%d pending=%d waived=%d applies=%d total=%d exit=%d\n", state, counts["Caught"], counts["Not caught"], counts["Not evaluated"], counts["Pending"], counts["Waived"], counts["Applies"], len(rs), code)
	return code
}
func removedMistakes(root string, x executor, out io.Writer) error {
	data, err := os.ReadFile(filepath.Join(root, "docs/specs/approved.json"))
	if err != nil {
		return err
	}
	var list struct {
		Approved []struct {
			Name string `json:"name"`
		} `json:"approved"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	if len(list.Approved) == 0 {
		printLine(out, "No version is approved yet.")
		return nil
	}
	tag := list.Approved[len(list.Approved)-1].Name
	if tag == "" {
		return fmt.Errorf("approved version has no tag name")
	}
	old, err := x.git(root, "ls-tree", "-r", "--name-only", "refs/tags/"+tag, "--", "docs/specs")
	if err != nil {
		return fmt.Errorf("approved tag %s: %w", tag, err)
	}
	removed := 0
	for _, name := range strings.Split(strings.TrimSpace(string(old)), "\n") {
		parts := strings.Split(name, "/")
		if len(parts) != 5 || parts[3] != "mistakes" || !strings.HasSuffix(name, ".json") {
			continue
		}
		exists := false
		for _, spec := range specifications {
			if _, err := os.Stat(filepath.Join(root, "docs/specs", spec, "mistakes", parts[4])); err == nil {
				exists = true
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		if exists {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, name)); os.IsNotExist(err) {
			printFormat(out, "Removed since %s: %s\n", tag, strings.TrimSuffix(parts[4], ".json"))
			removed++
		} else if err != nil {
			return err
		}
	}
	if removed == 0 {
		printFormat(out, "Removed since %s: none\n", tag)
	}
	return nil
}
func checkChanges(root string, ms []mistake) error {
	ids := map[string][]string{}
	for _, m := range ms {
		ids[m.ID] = m.Rules
	}
	for _, spec := range specifications {
		data, err := os.ReadFile(filepath.Join(root, "docs/specs", spec, "CHANGES.md"))
		if err != nil {
			return err
		}
		lines := strings.Split(string(data), "\n")
		separator := regexp.MustCompile(`^[\s|:-]+$`)
		column, ruleColumn, tables, allTables := -1, -1, 0, 0
		for i, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), "|") {
				if column >= 0 && strings.TrimSpace(line) != "" {
					return fmt.Errorf("%s CHANGES.md:%d: table row lacks leading bar", spec, i+1)
				}
				column = -1
				continue
			}
			cells := strings.Split(strings.TrimSpace(line), "|")
			if i+1 < len(lines) && separator.MatchString(lines[i+1]) {
				column, ruleColumn = -1, -1
				allTables++
				for index, cell := range cells {
					if strings.TrimSpace(cell) == "Rule" {
						ruleColumn = index
					}
					if strings.TrimSpace(cell) == "Seeded mistake" {
						column = index
						tables++
					}
				}
				if column >= 0 && ruleColumn < 0 {
					return fmt.Errorf("%s CHANGES.md:%d: missing Rule column", spec, i+1)
				}
				continue
			}
			if column < 0 || separator.MatchString(line) {
				continue
			}
			if column >= len(cells)-1 {
				return fmt.Errorf("%s CHANGES.md:%d: missing Seeded mistake cell", spec, i+1)
			}
			if ruleColumn >= len(cells)-1 {
				return fmt.Errorf("%s CHANGES.md:%d: missing Rule cell", spec, i+1)
			}
			cell := cells[column]
			for _, match := range regexp.MustCompile("`([a-zA-Z0-9][a-zA-Z0-9_-]*-[a-zA-Z0-9_-]*)`").FindAllStringSubmatch(cell, -1) {
				if _, ok := ids[match[1]]; !ok {
					return fmt.Errorf("%s CHANGES.md:%d: unknown mistake %s", spec, i+1, match[1])
				}
			}
			waived := false
			if at := strings.Index(strings.ToLower(cell), "none:"); at >= 0 {
				reason, _, _ := strings.Cut(cell[at+5:], "|")
				waived = strings.TrimSpace(reason) != ""
			}

			found := false
			for id, rules := range ids {
				if regexp.MustCompile(`(?:^|[^a-zA-Z0-9_-])` + regexp.QuoteMeta(id) + `(?:$|[^a-zA-Z0-9_-])`).MatchString(cell) {
					matches := !regexp.MustCompile(`\b[A-Z]+[0-9]+[a-z]*\b`).MatchString(cells[ruleColumn])
					for _, rule := range rules {
						matches = matches || rowHasRule(cells[ruleColumn], rule)
					}
					if !matches {
						return fmt.Errorf("%s CHANGES.md:%d: mistake %s lists no rule from this row", spec, i+1, id)
					}
					found = true
				}
			}
			if found && strings.Contains(strings.ToLower(cell), "none:") {
				return fmt.Errorf("%s CHANGES.md:%d: Seeded mistake cell mixes a mistake id and none: reason", spec, i+1)
			}
			if !found && !waived {
				return fmt.Errorf("%s CHANGES.md:%d: row needs a mistake id or none: and a reason", spec, i+1)
			}
		}
		if tables == 0 {
			if allTables == 0 {
				approved, err := currentVersionApproved(root, spec)
				if err != nil {
					return err
				}
				if approved {
					continue
				}
			}
			return fmt.Errorf("%s CHANGES.md: no table with a Seeded mistake column", spec)
		}
	}
	return nil
}

// rowHasRule recognizes whole ids, groups, and inclusive ranges. A suffixed
// rule such as D7a lies between D7 and D8.
func rowHasRule(cell, rule string) bool {
	if regexp.MustCompile(`(?:^|[^a-zA-Z0-9_])` + regexp.QuoteMeta(rule) + `(?:$|[^a-zA-Z0-9_])`).MatchString(cell) {
		return true
	}
	parts := regexp.MustCompile(`^([A-Z]+)([0-9]+)([a-z]*)$`).FindStringSubmatch(rule)
	if parts == nil {
		return false
	}
	number, err := strconv.Atoi(parts[2])
	if err != nil {
		return false
	}
	ranges := regexp.MustCompile(`([A-Z]+)([0-9]+)([a-z]*)\s*(?:to|through|[-–—])\s*([A-Z]+)?([0-9]+)([a-z]*)`)
	for _, span := range ranges.FindAllStringSubmatch(cell, -1) {
		if span[1] != parts[1] || span[4] != "" && span[4] != span[1] {
			continue
		}
		first, firstErr := strconv.Atoi(span[2])
		last, lastErr := strconv.Atoi(span[5])
		if firstErr != nil || lastErr != nil {
			continue
		}
		atLeast := number > first || number == first && parts[3] >= span[3]
		atMost := number < last || number == last && parts[3] <= span[6]
		if atLeast && atMost {
			return true
		}
	}
	return false
}

// An incomplete report cannot be a successful measurement. The CLI catches
// only this typed I/O failure; defects in the runner retain their normal panic.
type outputFailure struct{ Err error }

func printFormat(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		panic(outputFailure{err})
	}
}
func printLine(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		panic(outputFailure{err})
	}
}

func probeJSONSchema(x executor, root string) error {
	if output, err := x.command(root, "uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B", "-c", "import jsonschema, referencing"); err != nil {
		return fmt.Errorf("offline jsonschema==4.23.0 is missing; fetch it with the network on using uv run --with jsonschema==4.23.0 python -c \"import jsonschema\".\n%s: %w", output, err)
	}
	return nil
}

// A sealed version may have no changes to list. Read the version from the
// specification being checked, rather than the runner's compiled-in rules.
func currentVersionApproved(root, spec string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, "docs/specs/approved.json"))
	if err != nil {
		return false, err
	}
	var list struct {
		Approved []struct {
			Name        string       `json:"name"`
			Judge       approvalSpec `json:"judge"`
			Conformance approvalSpec `json:"conformance"`
			Steering    approvalSpec `json:"steering"`
		} `json:"approved"`
	}
	if err := strictJSON(data, &list); err != nil {
		return false, err
	}
	if len(list.Approved) == 0 {
		return false, nil
	}
	seen := map[string]bool{}
	for _, row := range list.Approved {
		if !regexp.MustCompile(`^rules-[1-9][0-9]*$`).MatchString(row.Name) || seen[row.Name] {
			return false, fmt.Errorf("invalid approved set name %q", row.Name)
		}
		seen[row.Name] = true
		for _, value := range []approvalSpec{row.Judge, row.Conformance, row.Steering} {
			if !regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`).MatchString(value.Version) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(value.Digest) {
				return false, fmt.Errorf("invalid approved specification version or digest")
			}
		}
	}
	paths := map[string]string{"judge": "rulebook.md", "conformance": "collection-rules.md", "steering": "steering-rules.md"}
	data, err = os.ReadFile(filepath.Join(root, "docs/specs", spec, paths[spec]))
	if err != nil {
		return false, err
	}
	version := regexp.MustCompile("\\*\\*(?:Rulebook|Specification) version:\\*\\* `([^`]+)`").FindSubmatch(data)
	if len(version) != 2 {
		return false, fmt.Errorf("%s: missing current specification version", spec)
	}
	for _, row := range list.Approved {
		versions := map[string]approvalSpec{"judge": row.Judge, "conformance": row.Conformance, "steering": row.Steering}
		if versions[spec].Version == string(version[1]) {
			return true, nil
		}
	}
	return false, nil
}

type approvalSpec struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}
