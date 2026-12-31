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
	// QE23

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
			if row.name == "NamedList" && newCollectionCommand("grade").Flags().Lookup("named-list") == nil {
				row.code = 64
			}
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
			if !strings.HasSuffix(diagnostic.String(), "\n") {
				t.Fatal("report lacks terminal newline")
			}
			reportSchema(t, report)
			wantMode := "not_determined"
			if (row.name == "NamedList" && newCollectionCommand("grade").Flags().Lookup("named-list") != nil) || (row.name == "UnknownVerifier" && newCollectionCommand("grade").Flags().Lookup("verifier") != nil) {
				wantMode = "offline"
			}
			if report["mode"] != wantMode {
				t.Fatal("mode", report)
			}
			if len(report) != 8 || report["report_version"] != "6" || report["host"] != "not_determined" {
				t.Fatal(report)
			}
			for _, key := range []string{"standing", "baseline_standing", "withdrawn"} {
				if _, present := report[key]; present {
					t.Fatal("obsolete member", key, report)
				}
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
	if bytes.Contains(p, []byte(`"report_version"`)) {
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
	good := `{"host":"not_determined","report_version":"6","listed":null,"mode":"not_determined","live":null,"offline":null,"rules":null,"refusal":null}` + "\n"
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
	want := "QR6: named list override refused"
	if command.Flags().Lookup("named-list") == nil {
		want = "unknown flag: --named-list"
	}
	if e := command.Execute(); e == nil || !strings.Contains(e.Error(), want) {
		t.Fatal(e)
	}
}
