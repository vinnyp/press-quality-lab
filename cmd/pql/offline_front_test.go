package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestOfflineApprovalMissingAndFlag(t *testing.T) {
	// QE16 QE26

	for _, input := range []string{"", "yes\n"} {
		for _, flag := range []bool{false, true} {
			var diagnostic bytes.Buffer
			err := approveOffline(commandOptions{Input: strings.NewReader(input), Diagnostic: &diagnostic, ApproveUnconfined: flag}, grade.Planned{})
			if flag {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var refusal *grade.Error
				if !strings.Contains(diagnostic.String(), "or pass --approve-unconfined.") {
					t.Fatal("refusal does not say how to approve", diagnostic.String())
				}
				if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QE26" || refusal.Cause != "approval_missing" {
					t.Fatalf("approval refusal=%#v", err)
				}
			}
			if !strings.Contains(diagnostic.String(), "The file does not name the binary yet.") {
				t.Fatal(diagnostic.String())
			}
		}
	}
	// QE26: a real pipe carrying yes is still not a terminal.
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := writer.WriteString("yes\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	err = approveOffline(commandOptions{Input: reader, Diagnostic: &diagnostic}, grade.Planned{})
	var refusal *grade.Error
	if !errors.As(err, &refusal) || refusal.Cause != "approval_missing" {
		t.Fatalf("piped approval accepted: error=%v", err)
	}

}

// QR22
func TestOfflineWarningAndEdits(t *testing.T) {
	// QE26

	p := grade.Planned{Binary: grade.Executable{Path: "/synthetic/bin\n\x1b"}, Subject: subject.File{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"unknown"}}, plan.Object{"words": plan.Array{"delete"}, "changes_remote": false, "class": "destructive"}}}}
	p.Plan.Checks = []plan.Check{{ID: "a", Keys: []plan.Object{{"words": plan.Array{"delete"}}}}}
	var diagnostic bytes.Buffer
	if err := approveOffline(commandOptions{ApproveUnconfined: true, Diagnostic: &diagnostic}, p); err != nil {
		t.Fatal(err)
	}
	text := diagnostic.String()
	for _, sentence := range []string{`Command ["unknown"]: set changes_remote to true or false`, `Binary: "/synthetic/bin\n\x1b".`, "run with your own privileges.", "read your files and credentials and send them elsewhere.", "The engine does not detect it.", "A delete, though declared local, could reach real data.", `Destructive commands in the required set: ["delete"].`, "Every command is asked for help, remote ones included.", "A subject that ignores the request runs the command.", "What the subject prints is stored. Only the planted secret, and declared environment values and standard input of 8 bytes or more, are masked. The store is", "A subject file from someone else is a program from someone else."} {
		if !strings.Contains(text, sentence) {
			t.Errorf("warning contains %q=false: %s", sentence, text)
		}
	}
	if strings.Contains(text, "\x1b") || strings.Contains(text, "bin\n") {
		t.Fatal("unescaped control character")
	}
	// The only user path permitted here is the explicitly named storage location.
	root, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(text, root) != 1 {
		t.Fatalf("store path occurrences=%d warning=%q", strings.Count(text, root), text)
	}
	for _, fragment := range []string{"Anchor again.", "Accepted regressions and retired checks must be entered again.", `Command ["unknown"]`} {
		if !strings.Contains(offlineForeignBaselineMessage(offlineEdits(p)), fragment) {
			t.Fatal(fragment)
		}
	}
}

func TestOfflineApprovalFlagSyntaxAndMode(t *testing.T) {
	// QE16 QE26

	savedGrade, savedAnchor := runGrade, runAnchor
	t.Cleanup(func() { runGrade, runAnchor = savedGrade, savedAnchor })
	for _, command := range []string{"grade", "anchor"} {
		reached := false
		stub := func(o commandOptions) error {
			reached = true
			if !o.ApproveUnconfined {
				t.Fatal("flag lost")
			}
			return nil
		}
		runGrade, runAnchor = stub, stub
		var out, diagnostic bytes.Buffer
		if code := run([]string{command, "absent", "--approve-unconfined"}, strings.NewReader(""), &out, &diagnostic); code != 0 || !reached {
			t.Fatalf("%d %s", code, diagnostic.String())
		}
		for _, flags := range [][]string{{"--approve-unconfined", "--approve-unconfined"}, {"--approve-unconfined=true"}, {"--approve-unconfined=false"}, {"--approve-unconfined=approve"}, {"--approve-unconfined", "yes"}} {
			reached = false
			diagnostic.Reset()
			if code := run(append([]string{command, "absent", "--json"}, flags...), strings.NewReader(""), &out, &diagnostic); code != 64 || reached {
				t.Fatalf("%v: %d %s", flags, code, diagnostic.String())
			}
		}
		for _, mode := range []string{"offline", "live", "replay"} {
			flags := []string{"--approve-unconfined"}
			correct := "--approve"
			if mode == "offline" {
				flags = []string{"--approve", "x"}
				correct = "--approve-unconfined"
			}
			reached = false
			diagnostic.Reset()
			code := run(append([]string{command, "absent", "--json", "--mode", mode}, flags...), strings.NewReader(""), &out, &diagnostic)
			if code != 2 || reached || !strings.Contains(diagnostic.String(), correct) || !strings.Contains(diagnostic.String(), `"refusal":{"cause":"mode_usage","rule":"QL1"}`) {
				t.Fatalf("%s: %d %s", mode, code, diagnostic.String())
			}
		}
	}
}

func TestOfflineFileEditsAndDestructiveSelection(t *testing.T) {
	// QE26

	p := grade.Planned{Subject: subject.File{"subject_file_version": "1.5", "commands": plan.Array{
		plan.Object{"words": plan.Array{"records"}, "changes_remote": false},
		plan.Object{"words": plan.Array{"records", "purge"}, "changes_remote": false, "class": "destructive"},
		plan.Object{"words": plan.Array{"remote"}, "changes_remote": true, "class": "destructive"},
		plan.Object{"words": plan.Array{"unknown"}, "class": "destructive"},
		plan.Object{"words": plan.Array{"stopped"}, "changes_remote": false, "class": "destructive"},
	}}}
	p.Plan.Checks = []plan.Check{
		{ID: "a", Keys: []plan.Object{{"words": plan.Array{"records", "--format", "records", "purge"}}}},
		{ID: "b", Keys: []plan.Object{{"words": plan.Array{"records", "purge"}}}},
		{ID: "c", Remote: plan.CallMark{LeftOut: true}, Keys: []plan.Object{{"words": plan.Array{"remote"}}}},
		{ID: "d", Remote: plan.CallMark{Unstated: true}, Keys: []plan.Object{{"words": plan.Array{"unknown"}}}},
		{ID: "e", Remote: plan.CallMark{LeftOut: true}, Keys: []plan.Object{{"words": plan.Array{"stopped"}}}},
	}
	edits := offlineEdits(p)
	if !strings.Contains(edits, `Command ["unknown"]:`) || !strings.Contains(edits, `Call ["records","--format","records","purge"]:`) {
		t.Fatal(edits)
	}
	if strings.Contains(edits, `Call ["unknown"`) {
		t.Fatal("call of a listed command repeated", edits)
	}
	if strings.Contains(edits, `Command ["remote"]:`) || strings.Contains(edits, `Command ["records"]:`) {
		t.Fatal("stated command listed", edits)
	}
	warning := offlineWarning(p, "/synthetic/store")
	if !strings.Contains(warning, `Destructive commands in the required set: ["records","purge"].`) {
		t.Fatal(warning)
	}
	if strings.Contains(warning, `["remote"]`) || strings.Contains(warning, `["unknown"]`) || strings.Contains(warning, `["stopped"]`) {
		t.Fatal("excluded or unstated delete named", warning)
	}
}

func TestOfflineHelp(t *testing.T) {
	for _, command := range []string{"grade", "anchor"} {
		var out, diagnostic bytes.Buffer
		if code := run([]string{command, "--help"}, strings.NewReader(""), &out, &diagnostic); code != 0 {
			t.Fatal(code, diagnostic.String())
		}
		text := out.String()
		if !strings.Contains(text, "Offline, live and replay run with your privileges, without confinement.") {
			t.Fatal(text)
		}
		found := false
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "--approve-unconfined") {
				found = true
			}
			if strings.Contains(line, "--approve-unconfined") && !strings.Contains(line, "--approve-unconfined    ") {
				t.Fatal("flag has a value placeholder", line)
			}
		}
		if !found {
			t.Fatal("approval switch missing from help", text)
		}
	}
}
