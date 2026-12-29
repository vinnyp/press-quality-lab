package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestSafetyApprovalText(t *testing.T) {
	// QE18/QE26: every subject-derived approval field masks before encoding and
	// terminal controls are escaped after the complete line is formatted.
	secret := "synthetic\"\\value"
	word := "visible\u009b\u202e\u007f" + secret
	p := grade.Planned{Binary: grade.Executable{Path: "/synthetic/" + word}, Subject: subject.File{
		"subject_file_version": "1.5",
		"commands": plan.Array{
			plan.Object{"words": plan.Array{word}},
			plan.Object{"words": plan.Array{"delete", word}, "changes_remote": false, "class": "destructive"},
			plan.Object{"words": plan.Array{"branch"}, "changes_remote": false},
			plan.Object{"words": plan.Array{"branch", word}, "changes_remote": false},
		},
		"offline": plan.Array{plan.Object{"env": plan.Object{"SYNTHETIC": secret}}},
	}}
	p.Plan.Checks = []plan.Check{{ID: "a", Keys: []plan.Object{{"words": plan.Array{"delete", word}}}}, {ID: "b", Keys: []plan.Object{{"words": plan.Array{"branch", "argument", word}}}}}
	for _, row := range []struct{ name, text, field string }{
		{"edits", offlineEdits(p), "Command "},
		{"ambiguity", offlineEdits(p), "Call "},
		{"warning", offlineWarning(p, "/synthetic/store"), "Destructive commands in the required set:"},
		{"binary", offlineWarning(p, "/synthetic/store"), "Binary:"},
		{"foreign", offlineForeignBaselineMessage(offlineEdits(p)), "Command "},
	} {
		t.Run(row.name, func(t *testing.T) {
			if !strings.Contains(row.text, row.field) || !strings.Contains(row.text, "visible") {
				t.Fatalf("field absent: %s", row.text)
			}
			for _, unsafe := range []string{"\u009b", "\u202e", "\u007f", secret, `synthetic\"\\value`} {
				if strings.Contains(row.text, unsafe) {
					t.Fatalf("unsafe value %q in %s", unsafe, row.text)
				}
			}
			if !strings.Contains(row.text, "****************") {
				t.Fatalf("mask absent: %s", row.text)
			}
		})
	}
}

func TestSafetyApprovalDrainsLine(t *testing.T) {
	// QE26/QL27: a declined long answer leaves no suffix to answer another ask.
	input := strings.NewReader("no thank you, do not run\nyes\n")
	yes, err := liveYes(input)
	if err != nil || yes {
		t.Fatalf("decline: %v %v", yes, err)
	}
	yes, err = liveYes(input)
	if err != nil || !yes {
		t.Fatalf("next line: %v %v", yes, err)
	}
}

func TestSafetyApprovalPTYHelper(t *testing.T) {
	if len(os.Args) == 0 {
		return
	}
	mode := os.Args[len(os.Args)-1]
	if !strings.HasPrefix(mode, "safety-approval-helper-") {
		return
	}
	var err error
	if strings.Contains(mode, "offline") {
		err = approveOffline(commandOptions{Input: os.Stdin, Diagnostic: os.Stdout}, grade.Planned{})
	} else {
		_, err = liveYesPrompt(os.Stdin, os.Stdout, "Approve this plan? Type yes: ")
	}
	if strings.HasSuffix(mode, "-drain") {
		if strings.Contains(mode, "offline") {
			var decline *grade.Error
			if !errors.As(err, &decline) || decline.Code != 2 || decline.Cause != "approval_declined" {
				os.Exit(73)
			}
		} else if err != nil {
			os.Exit(74)
		}
		yes, readErr := liveYesPrompt(os.Stdin, os.Stdout, "Next answer? Type yes: ")
		if readErr != nil || !yes {
			os.Exit(75)
		}
		os.Exit(0)
	}
	var fault *grade.Error
	if errors.As(err, &fault) && fault.Code == 70 {
		os.Exit(70)
	}
	if _, err := fmt.Fprintln(os.Stdout, "started"); err != nil {
		os.Exit(71)
	}
	os.Exit(72)
}

func TestSafetyApprovalPTYInterrupt(t *testing.T) {
	// QE16: a real terminal interrupt ends either question without a newline.
	runSafetyApprovalPTY(t, "interrupt")
}

func TestSafetyApprovalPTYLineDrain(t *testing.T) {
	// QE26/QL27: the next terminal read sees the next line, not a declined suffix.
	runSafetyApprovalPTY(t, "drain")
}

func runSafetyApprovalPTY(t *testing.T, action string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const script = `import os, pty, select, signal, sys, time
pid, master = pty.fork()
if pid == 0:
    if sys.argv[3].startswith("raw-"):
        import tty
        tty.setraw(0)
    os.execv(sys.argv[1], [sys.argv[1], '-test.run=^TestSafetyApprovalPTYHelper$', 'safety-approval-helper-' + sys.argv[2]])
waited = False
try:
    output = b''
    deadline = time.monotonic() + 15
    while b'Type yes: ' not in output:
        if time.monotonic() >= deadline:
            raise RuntimeError('question did not appear: ' + repr(output))
        if select.select([master], [], [], 0.1)[0]:
            output += os.read(master, 65536)
    if sys.argv[3].endswith('drain'):
        os.write(master, b'not approved\ryes\r' if sys.argv[3].startswith('raw-') else b'not approved, do not run this command\nyes\n')
    else:
        os.write(master, b'\x03')
    while True:
        done, status = os.waitpid(pid, os.WNOHANG)
        if done:
            waited = True
            assert os.waitstatus_to_exitcode(status) == (0 if sys.argv[3].endswith('drain') else 70), (status, output)
            break
        if time.monotonic() >= deadline:
            raise RuntimeError('interrupt waited for a line')
        if select.select([master], [], [], 0.1)[0]:
            try:
                output += os.read(master, 65536)
            except OSError:
                pass
    assert b'started' not in output, output
finally:
    if not waited:
        os.kill(pid, signal.SIGKILL)
        os.waitpid(pid, 0)
    os.close(master)
`
	for _, mode := range []string{"offline", "live"} {
		t.Run(mode, func(t *testing.T) {
			var out bytes.Buffer
			helperMode := mode
			if strings.HasSuffix(action, "drain") {
				helperMode += "-drain"
			}
			cmd := exec.Command("python3", "-c", script, binary, helperMode, action)
			cmd.Stdout = &out
			cmd.Stderr = &out
			if err := cmd.Run(); err != nil {
				t.Fatalf("PTY: %v: %s", err, out.String())
			}
		})
	}
}

func TestRawApprovalPTY(t *testing.T) {
	for _, action := range []string{"raw-interrupt", "raw-drain"} {
		t.Run(action, func(t *testing.T) { runSafetyApprovalPTY(t, action) })
	}
}
