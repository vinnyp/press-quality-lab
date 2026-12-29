package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// offlineApprovalFlag accepts a single occurrence with no explicit value.
// The private no-option sentinel cannot be supplied as an explicit value either:
// run checks that spelling before Cobra parses it.
type offlineApprovalFlag struct{ approved *bool }

func (f *offlineApprovalFlag) String() string { return "false" }
func (f *offlineApprovalFlag) Type() string   { return "approval" }
func (f *offlineApprovalFlag) Set(value string) error {
	if value != "approve" || *f.approved {
		return errors.New("--approve-unconfined takes no value and may occur only once")
	}
	*f.approved = true
	return nil
}

// offlineEdits is also the input to the foreign-baseline message: QR22 can
// report every outstanding edit without asking the approval question.
func offlineEdits(p grade.Planned) string {
	var lines []string
	seen := map[string]bool{}
	add := func(line string) {
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	commands, _ := p.Subject["commands"].(strictjson.Array)
	for _, value := range commands {
		c, _ := value.(strictjson.Object)
		if p.Subject["subject_file_version"] != "1.5" || (c["changes_remote"] != true && c["changes_remote"] != false) {
			add(fmt.Sprintf("Command %s: set changes_remote to true or false in a version 1.5 subject file.", strings.TrimSuffix(string(strictjson.Write(c["words"])), "\n")))
		}
	}
	checks := append([]plan.Check(nil), p.Plan.Checks...)
	sort.SliceStable(checks, func(i, j int) bool { return checks[i].ID < checks[j].ID })
	for _, check := range checks {
		for _, key := range check.Keys {
			if key["computation"] != nil || check.Preimage["probe"] == "discovery" {
				continue
			}
			words := plan.CallWords(key)
			statement := subject.StatementByFile(p.Subject, words)
			// Step 0 is the command's own missing statement, listed above.
			if statement.Statement == subject.Unstated && statement.Step == 2 {
				add(fmt.Sprintf("Call %s: the word %q is also the name of a longer declared command. Reword the call, or declare the command it runs.", strings.TrimSuffix(string(strictjson.Write(words)), "\n"), statement.Matched))
			}
		}
	}
	if len(lines) == 0 {
		return "No commands or calls without a statement."
	}
	return strings.Join(lines, "\n")
}

func offlineForeignBaselineMessage(edits string) string {
	return "Anchor again. Accepted regressions and retired checks must be entered again.\n" + edits
}

func offlineWarning(p grade.Planned, root string) string {
	binary := "The file does not name the binary yet."
	if p.Binary.Path != "" {
		binary = fmt.Sprintf("Binary: %q.", p.Binary.Path)
	}
	var destructive []string
	seen := map[string]bool{}
	for _, check := range p.Plan.Checks {
		if check.Remote.LeftOut || check.Remote.Unstated {
			continue
		}
		for _, key := range check.Keys {
			if key["computation"] != nil {
				continue
			}
			statement := subject.StatementByFile(p.Subject, plan.CallWords(key))
			command := plan.DeclaredCommand(p.Subject, statement.Command)
			if command["class"] != "destructive" || statement.Statement != subject.Local {
				continue
			}
			words := strings.TrimSuffix(string(strictjson.Write(statement.Command)), "\n")
			if !seen[words] {
				seen[words] = true
				destructive = append(destructive, words)
			}
		}
	}
	deletes := "No destructive commands in the required set."
	if len(destructive) > 0 {
		deletes = "Destructive commands in the required set: " + strings.Join(destructive, ", ") + "."
	}
	return binary + "\nThe subject and the subject file's computations run with your own privileges. They can read your files and credentials and send them elsewhere. The engine does not detect it.\nA delete, though declared local, could reach real data. " + deletes + "\nEvery command is asked for help, remote ones included. A subject that ignores the request runs the command.\nWhat the subject prints is stored. Only the planted secret, and declared environment values and standard input of 8 bytes or more, are masked. The store is " + fmt.Sprintf("%q", root) + ".\nA subject file from someone else is a program from someone else.\n"
}

func approveOffline(o commandOptions, p grade.Planned) error {
	root, err := store.ApplicationSupportRoot()
	if err != nil {
		return err
	}
	diagnostic := o.Diagnostic
	if diagnostic == nil {
		diagnostic = io.Discard
	}
	if _, err := io.WriteString(diagnostic, offlineEdits(p)+"\n"+offlineWarning(p, root)); err != nil {
		return err
	}
	if o.ApproveUnconfined {
		return nil
	}
	f, terminal := o.Input.(*os.File)
	if !terminal || !liveApprovalTerminal(f) {
		if _, err := io.WriteString(diagnostic, "Not approved, so nothing ran. Type yes at a terminal, or pass --approve-unconfined.\n"); err != nil {
			return err
		}
		return &grade.Error{Code: 2, Rule: "QE26", Cause: "approval_missing"}
	}
	if _, err := io.WriteString(diagnostic, "Approve this offline run? Type yes: "); err != nil {
		return err
	}
	yes, err := liveYes(f)
	if err != nil {
		return err
	}
	if !yes {
		if _, err := io.WriteString(diagnostic, "Not approved, so nothing ran. Only the word yes approves.\n"); err != nil {
			return err
		}
		return &grade.Error{Code: 2, Rule: "QE26", Cause: "approval_declined"}
	}
	return nil
}
