package grade

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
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
	b, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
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
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, nil }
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
	assertFailure(t, code, err, 70, "QE16", "live source hook required")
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
	for _, fault := range []string{"approval", "copy", "home", "relay-before", "relay-after"} {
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
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
				guardCalls++
				if fault == "home" {
					return nil, failure(70, "QL22", "real_home_unreadable")
				}
				return nil, nil
			}
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				return strings.Repeat("b", 64), func() (bool, error) {
					relayChecks++
					if _, err := os.Stat(pending); fault == "relay-after" && relayChecks == 2 && !errors.Is(err, os.ErrNotExist) {
						t.Fatal("relay launch check preceded consumption")
					}
					return fault == "relay-after" && relayChecks == 2 || fault == "relay-before", nil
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
			case "copy", "relay-before":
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
			if (fault == "copy" || fault == "approval" || fault == "relay-before") && guardCalls != 0 {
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
	for _, tail := range []string{":999:0:", ":0:999:", ":0.0:0:", ":+0:0:", ":0e0:0:", ":0:1e0:", ":00:0:", ":0:0.0:", ":0:.0:", ":0:0.:", ":0:00:"} {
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
			o, d, result := frontFixture(t)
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
			if row.name == "key" {
				want := strictjson.Object{"report_version": "6", "listed": nil, "mode": "live", "live": nil, "refusal": strictjson.Object{"rule": "QL11", "cause": "key_missing"}, "host": "not_determined", "standing": "not_determined", "baseline_standing": nil, "rules": result.Rules.Document(), "offline": nil}
				if !reflect.DeepEqual(result.Report(), want) {
					t.Fatalf("report=%v; want %v", result.Report(), want)
				}
			}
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
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, failure(70, "QL22", "real_home_unreadable") }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, nil }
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

func TestLiveFrontInteractive(t *testing.T) {
	for _, yes := range []bool{false, true} {
		t.Run(fmt.Sprint(yes), func(t *testing.T) {
			o, d, _ := frontFixture(t)
			o.PlanOnly = false
			var diagnostic bytes.Buffer
			d.Stderr = &diagnostic
			called := 0
			d.LiveConfirm = func() (bool, error) {
				if !strings.Contains(diagnostic.String(), "Nonce: ") {
					t.Fatal("plan buffered while awaiting approval")
				}
				called++
				return yes, nil
			}
			code, err := Run(o, d, io.Discard)
			if yes {
				assertFailure(t, code, err, 70, "QE16", "live source hook required")
			} else {
				assertFailure(t, code, err, 2, "QL27", "approval_declined")
			}
			if called != 1 || strings.Contains(diagnostic.String(), "--approve") || !strings.Contains(diagnostic.String(), "Nonce: ") {
				t.Fatal(diagnostic.String(), called)
			}
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			pending, err := filepath.Glob(filepath.Join(root, "approvals", "*.pending"))
			if err != nil || len(pending) != 0 {
				t.Fatalf("redeemable approval remains: %v %v", pending, err)
			}
			consumed, err := filepath.Glob(filepath.Join(root, "approvals", "*.consumed"))
			if err != nil || len(consumed) != 1 {
				t.Fatalf("same-run nonce not consumed: %v %v", consumed, err)
			}
		})
	}
}

func TestLiveFrontMissingApprovalState(t *testing.T) {
	o, d, r := frontFixture(t)
	o.PlanOnly = false
	d.Host = func() (Host, error) {
		return HostFromSystem(strictjson.Object{"kind": "other", "os_version": "synthetic", "os_build": "build", "arch": "arch"}), nil
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_missing")
	want := strictjson.Object{"report_version": "6", "listed": nil, "mode": "live", "refusal": strictjson.Object{"rule": "QL27", "cause": "approval_missing"},
		"host": strictjson.Object{"os_version": "synthetic", "os_build": "build", "arch": "arch"}, "standing": "none", "baseline_standing": nil, "rules": r.Rules.Document(), "offline": nil}
	want["listed"] = strictjson.Object{"probes": nil, "refusals": nil, "hints": nil, "masks": nil, "stdin": nil,
		"rows":       strictjson.Object{"read": strictjson.Number("1"), "unproven": strictjson.Array{strictjson.Object{"words": strictjson.Array{}}}, "none": strictjson.Array{}, "may_be_empty": strictjson.Array{}, "locations": strictjson.Array{}, "unused": strictjson.Array{}},
		"exclusions": strictjson.Object{"declared": strictjson.Number("0"), "ran": strictjson.Number("0"), "entries": strictjson.Array{}, "gaps": strictjson.Array{}, "destructive_tools": strictjson.Array{}}}
	report := r.Report()
	// TestU18ApprovalRefusalPlan checks the stated plan carried here.
	delete(report, "live")
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("report=%v; want %v", report, want)
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending, err := filepath.Glob(filepath.Join(root, "approvals", "*.pending"))
	if err != nil || len(pending) != 0 {
		t.Fatal("missing approval issued a nonce", pending, err)
	}
	o.ApproveSet = true
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
}

func TestApprovalDecimalSyntax(t *testing.T) {
	for _, row := range []struct {
		s            string
		point, valid bool
	}{
		{"0", false, true}, {"12", false, true}, {"00", false, false}, {"01", false, false},
		{"0", true, true}, {"0.06", true, true}, {"12.5", true, true},
		{".5", true, false}, {"1.", true, false}, {"1.0", true, false}, {"1.50", true, false},
		{"00.1", true, false}, {"+0", true, false}, {"0e0", true, false}, {"", true, false},
		{"1.2.3", true, false}, {"0.1", false, false},
	} {
		if got := approvalDecimal(row.s, row.point); got != row.valid {
			t.Fatalf("%+v: %v", row, got)
		}
	}
}

func TestLiveFrontTextPlan(t *testing.T) {
	o, d, _ := frontFixture(t)
	o.JSON = false
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 6 || err != nil {
		t.Fatal(code, err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[3], "--approve ") || !strings.HasPrefix(lines[1], "Plan digest: ") || !strings.HasPrefix(lines[2], "Nonce: ") {
		t.Fatalf("text plan: %s", out.String())
	}
}

func TestLiveFrontAnchorApproval(t *testing.T) {
	o, d, _ := frontFixture(t)
	doc, approval := frontPlan(t, o, d)
	if doc["request"] != "grade" {
		t.Fatal(doc)
	}
	o.PlanOnly, o.Approve, o.Anchor = false, approval, true
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
	o.PlanOnly, o.Approve = true, ""
	doc, _ = frontPlan(t, o, d)
	if doc["request"] != "anchor" {
		t.Fatal(doc)
	}
}

func TestLiveFrontBaselineLane(t *testing.T) {
	o, d, _ := frontFixture(t)
	o.PlanOnly = false
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "store")
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), "baselines")
	if err := os.MkdirAll(filepath.Join(dir, "live"), 0700); err != nil {
		t.Fatal(err)
	}
	// A corrupt offline baseline must not affect this live grade.
	raw := []byte("{}")
	filename := fmt.Sprintf("%x.json", sha256.Sum256(raw))
	if err := os.WriteFile(filepath.Join(dir, filename), raw, 0600); err != nil {
		t.Fatal(err)
	}
	d.ReadStoreRoot = func() (string, error) { return root, nil }
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_missing")
	// The same corruption in live must be read and refused.
	if err := os.WriteFile(filepath.Join(dir, "live", filename), raw, 0600); err != nil {
		t.Fatal(err)
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE17", "invalid stored baseline: QE4")
}

func TestU19MissingApprovalPlan(t *testing.T) {
	o, d, r := frontFixture(t)
	old, approval := frontPlan(t, o, d)
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(old["nonce"]))+".pending")
	before, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	d.Stderr = &diagnostic
	o.PlanOnly = false
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL27", "approval_missing")
	line := bytes.SplitN(diagnostic.Bytes(), []byte("\n"), 2)[0]
	value, ok := strictjson.Read(line, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	shown, isObject := value.(strictjson.Object)
	if !ok || !isObject {
		t.Fatalf("no stated plan on stderr: %s", diagnostic.String())
	}
	nonce := stringValue(shown["nonce"])
	if !approvalHex(nonce, 32) || nonce == strings.Repeat("0", 32) || nonce == old["nonce"] {
		t.Fatal("nonce was not freshly issued", shown)
	}
	digest, err := plan.PlanDigest(shown)
	if err != nil {
		t.Fatal(err)
	}
	if subjectObject(subjectObject(r.Live["summary"])["plan"])["digest"] != digest {
		t.Fatal("shown plan differs from report", r.Report())
	}
	after, err := os.ReadFile(pending)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("earlier approval changed", err)
	}
	files, err := filepath.Glob(filepath.Join(root, "approvals", "*.pending"))
	if err != nil || len(files) != 1 {
		t.Fatal("refusal kept a pending nonce", files, err)
	}
	o.Approve = approval
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "live source hook required")
}

func TestLiveFrontSubjectVersion(t *testing.T) {
	o, d, _ := frontFixture(t)
	data, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	s, failure := subject.Parse(data)
	if failure != nil {
		t.Fatal(failure)
	}
	s["subject_file_version"] = "1.2"
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	doc, _ := frontPlan(t, o, d)
	if doc["plan_version"] != "3" {
		t.Fatalf("plan version: %v", doc["plan_version"])
	}
}

func TestSteeringRejectedReport(t *testing.T) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			o, d, result := frontFixture(t)
			o.Mode = mode
			data, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, parseErr := subject.Parse(data)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			s["subject_file_version"] = "1.2"
			s["steering"] = strictjson.Object{
				"steering_version": "1.0", "model": "claude-sonnet-5-5",
				"credential": strictjson.Object{"env": "SYNTHETIC_SUBSCRIPTION", "kind": "subscription"},
				"estimate":   "0", "live_safe": strictjson.Array{},
				"prompts": strictjson.Array{strictjson.Object{"name": "list", "text": "List items.", "acceptable": strictjson.Array{"list_items"}, "forbidden": strictjson.Array{}}},
			}
			if _, failure := subject.Parse(strictjson.Write(s)); failure != nil {
				t.Fatal("valid control", failure)
			}
			subjectObject(s["steering"])["estimate"] = "101"
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QS2", "invalid subject file")
			report := result.Report()
			if refusal, exists := report["refusal"]; !exists || refusal != nil {
				t.Fatalf("refusal must be present and null: %v", report)
			}
			if report["host"] != "not_determined" || mode != plan.OfflineMode && report["standing"] != "not_determined" {
				t.Fatalf("rejection must precede host facts: %v", report)
			}
		})
	}
}
