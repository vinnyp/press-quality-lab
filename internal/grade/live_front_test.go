package grade

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func frontFixture(t *testing.T) (Options, Dependencies, *Result) {
	t.Helper()
	o, d, _ := fixture(t)
	b, err := os.ReadFile("../../" + kitpath.Active + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	original, e := subject.Parse([]byte(validSubject))
	if e != nil {
		t.Fatal(e)
	}
	original["subject_file_version"], original["live"] = "1.1", s["live"]
	l := subjectObject(original["live"])
	l["commands"], l["mcp"], l["sync"], l["runbooks"] = strictjson.Array{}, "none", "none", strictjson.Array{}
	l["credentials"] = strictjson.Array{}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(original), 0600); err != nil {
		t.Fatal(err)
	}
	o.Mode, o.JSON, o.PlanOnly = plan.LiveMode, true, true
	d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
		return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
	}
	d.LiveGuard = func(subject.File) error { return nil }
	d.Stderr = io.Discard
	r := &Result{}
	d.Result = r
	return o, d, r
}
func frontPlan(t *testing.T, o Options, d Dependencies) (strictjson.Object, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code != 6 {
		t.Fatalf("plan: %d %v %s", code, err, out.String())
	}
	v, ok := strictjson.Read(out.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	doc, isObj := v.(strictjson.Object)
	if !ok || !isObj {
		t.Fatal(out.String())
	}
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals := subjectObject(doc["totals"])
	return doc, fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
}
func TestLiveFrontPlanAndConsumption(t *testing.T) {
	o, d, r := frontFixture(t)
	d.ReadStoreRoot = func() (string, error) { t.Fatal("plan-only read baseline"); return "", nil }
	doc, approval := frontPlan(t, o, d)
	summary := subjectObject(r.Live["summary"])
	if r.Mode != "live" || r.Standing.Standing != "none" || subjectObject(summary["plan"])["digest"] != strings.Split(approval, ":")[0] || summary["complete"] != false || r.Report()["live"] == nil {
		t.Fatal(r.Report())
	}
	if doc["origin"] != "http://127.0.0.1:1" {
		t.Fatal(doc)
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
	if _, err := os.Stat(pending); err != nil {
		t.Fatal(err)
	}
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "U12a next slice: start relay and collect live evidence")
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pending survived %v", err)
	}
	consumed := strings.TrimSuffix(pending, ".pending") + ".consumed"
	b, err := os.ReadFile(consumed)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(`"salt"`)) || bytes.Contains(b, []byte(`"bindings"`)) {
		t.Fatal(string(b))
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "nonce_consumed")
}
func TestLiveFrontGuardOrder(t *testing.T) {
	for _, fault := range []string{"approval", "copy", "home", "relay-after"} {
		t.Run(fault, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			doc, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			root, e := d.StoreRoot()
			if e != nil {
				t.Fatal(e)
			}
			pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
			guardCalls, relayChecks := 0, 0
			d.LiveGuard = func(subject.File) error {
				guardCalls++
				if fault == "home" {
					return failure(70, "QL22", "real_home_unreadable")
				}
				return nil
			}
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				return strings.Repeat("b", 64), func() (bool, error) {
					relayChecks++
					if _, err := os.Stat(pending); fault == "relay-after" && relayChecks == 2 && !errors.Is(err, os.ErrNotExist) {
						t.Fatal("relay launch check preceded consumption")
					}
					return fault == "relay-after" && relayChecks == 2, nil
				}, nil
			}
			if fault == "approval" {
				o.Approve = strings.Repeat("0", 64) + approval[64:]
			}
			if fault == "copy" || fault == "approval" {
				d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
					if err := os.WriteFile(filepath.Join(filepath.Dir(o.SubjectFile), "bin/subject"), []byte("changed"), 0600); err != nil {
						t.Fatal(err)
					}
					return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
				}
			}
			code, err := Run(o, d, io.Discard)
			switch fault {
			case "approval":
				assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
			case "copy":
				assertFailure(t, code, err, 70, "QL21", "copy_changed")
			case "home":
				assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			case "relay-after":
				assertFailure(t, code, err, 70, "QL29", "copy_changed")
			}
			_, err = os.Stat(pending)
			if fault == "relay-after" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal("guard consumed nonce", err)
			}
			if (fault == "copy" || fault == "approval") && guardCalls != 0 {
				t.Fatal("home guard ran before earlier refusal")
			}
		})
	}
}
func TestLiveFrontApprovalAndForms(t *testing.T) {
	o, d, r := frontFixture(t)
	_, approval := frontPlan(t, o, d)
	o.PlanOnly = false
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_missing")
	if r.Refusal["cause"] != "approval_missing" {
		t.Fatal(r.Report())
	}
	for _, tail := range []string{":999:0:", ":0:999:"} {
		parts := strings.Split(approval, ":")
		o.Approve = parts[0] + tail + parts[3]
		code, err = Run(o, d, io.Discard)
		assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
	}
	for _, row := range []struct {
		value, alphabet string
		valid           bool
	}{{"preabc=", "base64", true}, {"preab==", "base64", true}, {"prea=b=", "base64", false}, {"preabc=", "alnum", false}, {"pre1234", "digits", true}, {"preabcd", "digits", false}} {
		form := strictjson.Object{"prefix": "pre", "length": strictjson.Number("7"), "alphabet": row.alphabet}
		if got := credentialMatches(row.value, form); got != row.valid {
			t.Fatalf("%+v got %v", row, got)
		}
	}
}

func TestLiveFrontDeclarations(t *testing.T) {
	for _, row := range []struct{ name, rule, cause string }{
		{"version", "QL9", "live_declarations_missing"}, {"origin", "QL10", "live_declarations_missing"}, {"form", "QL11", "live_declarations_missing"}, {"price", "QL26", "live_declarations_missing"}, {"key", "QL11", "key_missing"}, {"shape", "QL11", "credential_form_mismatch"}, {"synthetic", "QL10", "identity_check"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			o.PlanOnly = false
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, e := subject.Parse(raw)
			if e != nil {
				t.Fatal(e)
			}
			l := subjectObject(s["live"])
			credential := strictjson.Object{"env": "LIVE_FRONT_TEST_KEY", "location": strictjson.Object{"header": "X-API-Key", "scheme": nil}, "secret": true, "part_of": nil, "form": strictjson.Object{"prefix": "", "length": strictjson.Number("32"), "alphabet": "printable"}}
			l["credentials"] = strictjson.Array{credential}
			t.Setenv("LIVE_FRONT_TEST_KEY", "pql-synthetic-abcdefghijklmnopqr")
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			// The held twin reaches approval, so none of these rows hides behind another guard.
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QL27", "approval_missing")
			switch row.name {
			case "version":
				s["subject_file_version"] = "1.0"
				delete(s, "live")
			case "origin":
				l["origin"] = strictjson.Object{"placeholder": "Declare origin"}
			case "form":
				credential["form"] = strictjson.Object{"placeholder": "Declare form"}
			case "price":
				l["cost_unit"] = strictjson.Object{"placeholder": "Declare cost unit"}
			case "key":
				t.Setenv("LIVE_FRONT_TEST_KEY", "")
			case "shape":
				t.Setenv("LIVE_FRONT_TEST_KEY", "short")
			case "synthetic":
				t.Setenv("LIVE_FRONT_TEST_KEY", strings.Repeat("x", 32))
			}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			code, err = Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, row.rule, row.cause)
		})
	}
}

func TestLiveFrontSeedAndBinding(t *testing.T) {
	for _, kind := range []string{"seed", "binding"} {
		t.Run(kind, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, e := subject.Parse(raw)
			if e != nil {
				t.Fatal(e)
			}
			var seedFile string
			if kind == "seed" {
				seed := filepath.Join(filepath.Dir(o.SubjectFile), "seed")
				if err := os.Mkdir(seed, 0700); err != nil {
					t.Fatal(err)
				}
				seedFile = filepath.Join(seed, "data")
				if err := os.WriteFile(seedFile, []byte("approved"), 0600); err != nil {
					t.Fatal(err)
				}
				s["seed"] = "seed"
			} else {
				subjectObject(s["live"])["credentials"] = strictjson.Array{strictjson.Object{"env": "LIVE_FRONT_BOUND_KEY", "location": strictjson.Object{"header": "X-API-Key", "scheme": nil}, "secret": true, "part_of": nil, "form": strictjson.Object{"prefix": "pql-synthetic-", "length": strictjson.Number("32"), "alphabet": "printable"}}}
				t.Setenv("LIVE_FRONT_BOUND_KEY", "pql-synthetic-abcdefghijklmnopqr")
			}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			doc, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			// The same plan first reaches the final guard, before consumption.
			d.LiveGuard = func(subject.File) error { return failure(70, "QL22", "real_home_unreadable") }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			d.LiveGuard = func(subject.File) error { return nil }
			if kind == "seed" {
				d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
					if err := os.WriteFile(seedFile, []byte("changed after planning"), 0600); err != nil {
						t.Fatal(err)
					}
					return strings.Repeat("b", 64), func() (bool, error) { return false, nil }, nil
				}
			} else {
				t.Setenv("LIVE_FRONT_BOUND_KEY", "pql-synthetic-qrstuvwxyzabcdefgh")
			}
			code, err = Run(o, d, io.Discard)
			if kind == "seed" {
				assertFailure(t, code, err, 70, "QL21", "copy_changed")
			} else {
				assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
			}
			root, storeErr := d.StoreRoot()
			if storeErr != nil {
				t.Fatal(storeErr)
			}
			if _, err := os.Stat(filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")); err != nil {
				t.Fatal("refusal consumed approval", err)
			}
		})
	}
}
