package grade

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QR20
func TestResultRulesBeforeSubject(t *testing.T) {
	o, d, _ := fixture(t)
	var result Result
	d.Result = &result
	d.Rules = func() (ruleset.Result, error) { return ruleset.Result{}, errors.New("broken approved list") }
	d.Open = func(string) (io.ReadCloser, error) {
		t.Fatal("subject read before approved list refusal")
		return nil, nil
	}
	d.Stderr = io.Discard
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QR20", "broken approved list")
	if result.Report()["rules"] != nil {
		t.Fatal("failed list reported rules")
	}
}

// QE22 QE27: publication preserves rules identity and statements on every surface.
// QR20
func TestResultRulesSurfaces(t *testing.T) {
	// QE23

	for _, mode := range []string{"offline", "live", "replay"} {
		for _, kind := range []string{"unknown_commit", "no_match", "approved"} {
			t.Run(mode+"/"+kind, func(t *testing.T) {
				o, d, saved := fixture(t)
				// A completed offline collection provides the actual publication path. The
				// same record then exercises each mode's presentation without a live API.
				var result Result
				d.Result = &result
				d.Stderr = io.Discard
				r := ruleset.Result{Commit: strings.Repeat("a", 40), Judge: ruleset.Specification{Version: "1.1", Digest: strings.Repeat("1", 64)}, Conformance: ruleset.Specification{Version: "2.0", Digest: strings.Repeat("2", 64)}, Steering: ruleset.Specification{Version: "1.3", Digest: strings.Repeat("3", 64)}}
				if kind == "approved" {
					name := "rules-9"
					r.Name = &name
				} else {
					reason := kind
					r.Reason = &reason
					if kind == "unknown_commit" {
						r.Commit = "unknown"
					}
				}
				d.Rules = func() (ruleset.Result, error) { return r, nil }
				var card bytes.Buffer
				_, err := Run(o, d, &card)
				if err != nil {
					t.Fatal(err)
				}
				if saved.JudgeOutput == nil {
					t.Fatal("no collection record")
				}
				doc := saved.Document()
				result.Mode = mode
				doc["mode"] = mode
				card.Reset()
				if err := scorecard.Render(&card, doc, nil, func(s string) string { return s }, nil); err != nil {
					t.Fatal(err)
				}
				// Literal field expectations do not come from the production encoder.
				want := strictjson.Object{"approved": nil, "reason": nil, "commit": r.Commit, "judge": strictjson.Object{"version": "1.1", "digest": strings.Repeat("1", 64)}, "conformance": strictjson.Object{"version": "2.0", "digest": strings.Repeat("2", 64)}, "steering": strictjson.Object{"version": "1.3", "digest": strings.Repeat("3", 64)}}
				first := "These rules are not approved: the build's commit is unknown."
				if kind == "approved" {
					want["approved"] = "rules-9"
					first = "Rules: approved as rules-9 (judge 1.1, conformance 2.0, steering 1.3). Built from commit " + r.Commit + "."
				} else {
					want["reason"] = kind
					if kind == "no_match" {
						first = "These rules are not approved: they match no approved version. Built from commit " + r.Commit + "."
					}
				}
				for surface, value := range map[string]any{"record": doc["rules"], "report": result.Report()["rules"]} {
					if !reflect.DeepEqual(value, want) {
						t.Fatalf("%s rules: %v", surface, value)
					}
				}
				for _, line := range []string{first, "Judge rules digest: " + strings.Repeat("1", 64), "Conformance rules digest: " + strings.Repeat("2", 64), "Steering rules digest: " + strings.Repeat("3", 64)} {
					if !strings.Contains(card.String(), line+"\n") {
						t.Fatalf("scorecard missing %q: %s", line, card.String())
					}
				}
				statements := subjectArray(doc["statements"])
				if len(statements) != 6 {
					t.Fatalf("offline statements: %v", statements)
				}
				result.Mode = "offline"
				if !reflect.DeepEqual(subjectObject(result.Report()["offline"])["statements"], statements) {
					t.Fatal("record/report statement mismatch")
				}
				for _, statement := range statements {
					if !strings.Contains(card.String(), requireFixtureType[string](t, statement)+"\n") {
						t.Fatal("scorecard lost statement", statement)
					}
				}
			})
		}
	}
}

// QE27: exact sentences, ordering and all conditional combinations.
func TestOfflineResultStatements(t *testing.T) {
	common := strictjson.Array{
		"This grade ran without confinement. The subject and its computations ran with your privileges, in temporary homes set by environment only.",
		"Network use was not checked, and a result may depend on the network.",
		"Files outside the temporary homes and the compared places were not watched.",
	}
	for _, compared := range []bool{false, true} {
		for _, unused := range []bool{false, true} {
			for _, held := range []bool{false, true} {
				f := OfflineHomeFacts{LiveConfigPathsUnused: unused}
				want := append(strictjson.Array{}, common...)
				if compared {
					f.Compared = []string{"data/store", ".config/one", ".config/two"}
					want = append(want, "Compared in your real home: data/store, .config/one, .config/two.")
				} else {
					want = append(want, "Nothing in your real home was compared.")
				}
				if unused {
					want = append(want, "The list live.config_paths was not used. To compare those paths offline, list them in config_paths at the root of the file.")
				}
				want = append(want, "Every command was asked for help. A command that ignores the request runs.")
				outcome := "not_held"
				if held {
					outcome = "held"
					want = append(want, "The planted secret was judged by its file's access time, which the subject or another program can change. Sending the secret over the network was not checked.")
				}
				want = append(want, "This record may hold anything the subject printed.")
				checks := []collect.Check{{Plan: plan.Check{Preimage: plan.Object{"probe": "planted_secret"}}, Result: decide.Result{Outcome: decide.Outcome(outcome)}}}
				if got := offlineStatements(f, checks); !reflect.DeepEqual(got, want) {
					t.Fatalf("statements: %v; want %v", got, want)
				}
			}
		}
	}
}
