package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"io"
	"strings"
	"testing"
)

// QE23: this test checks the clause's behavior.
func TestRejectedJSONReport(t *testing.T) {
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) { return 1000, 1000 }
		return d
	}
	for _, row := range []struct {
		name   string
		args   []string
		code   int
		report bool
	}{
		{"UnknownFlag", []string{"grade", "--json", "--unknown"}, 64, true},
		{"UnknownVerifier", []string{"grade", "--json", "--verifier", "unknown", "missing"}, 64, true},
		{"NamedList", []string{"grade", "--json", "--named-list", "x", "missing"}, 2, true},
		{"MissingValue", []string{"grade", "--json", "--named-list"}, 64, true},
		{"JSONTrue", []string{"grade", "--json=true", "missing"}, 64, false},
		{"JSONFalse", []string{"grade", "--json=false", "missing"}, 64, false},
		{"JSONMixed", []string{"grade", "--json", "--json=false", "missing"}, 64, false},
		{"JSONEmpty", []string{"grade", "--json="}, 64, false},
		{"NoJSON", []string{"grade", "--unknown"}, 64, false},
		{"AfterSeparator", []string{"grade", "--", "--json", "extra"}, 64, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			var out, diagnostic bytes.Buffer
			code := run(row.args, strings.NewReader(""), &out, &diagnostic)
			// Root refusal may precede named-list refusal; parsing failures remain 64.
			if code != row.code {
				t.Fatal(code, diagnostic.String())
			}
			lines := strings.Split(strings.TrimSuffix(diagnostic.String(), "\n"), "\n")
			var report map[string]any
			err := json.Unmarshal([]byte(lines[len(lines)-1]), &report)
			if !row.report {
				if err == nil {
					t.Fatal("unexpected report", report)
				}
				return
			}
			if err != nil {
				t.Fatal(err, diagnostic.String())
			}
			reportSchema(t, report)
			wantMode := "not_determined"
			if row.name == "NamedList" || row.name == "UnknownVerifier" {
				wantMode = "offline"
			}
			if report["mode"] != wantMode {
				t.Fatal("mode", report)
			}
			withdrawn, ok := report["withdrawn"].([]any)
			if !ok {
				t.Fatal("withdrawn is not an array", report)
			}
			if len(report) != 9 || report["report_version"] != "4" || report["host"] != "not_determined" || report["standing"] != "not_determined" || report["baseline_standing"] != nil || len(withdrawn) != 0 {
				t.Fatal(report)
			}
			if out.Len() != 0 {
				t.Fatal(out.String())
			}
		})
	}
}

// diagnosticsBeforeReport preserves exact assertions on the earlier free text.
func diagnosticsBeforeReport(s string) string {
	lines := strings.SplitAfter(s, "\n")
	if len(lines) < 2 {
		return s
	}
	var report map[string]any
	if json.Unmarshal([]byte(lines[len(lines)-2]), &report) != nil {
		return s
	}
	if reportSchemaError(nil, report) != nil {
		return s
	}
	return strings.Join(lines[:len(lines)-2], "")
}

type reportFailWriter struct{ bytes.Buffer }

func (w *reportFailWriter) Write(p []byte) (int, error) {
	if bytes.HasPrefix(p, []byte(`{"baseline_standing"`)) {
		return 0, errors.New("injected report failure")
	}
	return w.Buffer.Write(p)
}
func TestReportWriteFailure(t *testing.T) {
	// QE16/QE23: failure of the final report overrides a command-line refusal.
	var diagnostic reportFailWriter
	if code := run([]string{"grade", "--json", "--unknown"}, strings.NewReader(""), io.Discard, &diagnostic); code != 70 {
		t.Fatal(code, diagnostic.String())
	}
}

// QE23: this test checks the clause's behavior.
func TestDiagnosticsBeforeReport(t *testing.T) {
	good := `{"baseline_standing":null,"host":"not_determined","report_version":"4","listed":null,"mode":"not_determined","live":null,"refusal":null,"standing":"not_determined","withdrawn":[]}` + "\n"
	if got := diagnosticsBeforeReport("diagnostic\n" + good); got != "diagnostic\n" {
		t.Fatal(got)
	}
	for _, bad := range []string{"diagnostic\n", "diagnostic\n{}\n", "diagnostic\n{invalid}\n"} {
		if got := diagnosticsBeforeReport(bad); got != bad {
			t.Fatal(got)
		}
	}
}

func TestU10NilCommandResult(t *testing.T) {
	// QE23: optional report capture cannot panic after successful flag parsing.
	command := collectionCommand("grade", nil)
	var diagnostic bytes.Buffer
	command.SetOut(io.Discard)
	command.SetErr(&diagnostic)
	command.SetArgs([]string{"--named-list", "x", "missing"})
	if e := command.Execute(); e == nil || !strings.Contains(e.Error(), "QR6: named list override refused") {
		t.Fatal(e)
	}
}
