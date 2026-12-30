package grade

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// syntheticInfoPlist is a well-formed Info.plist for a fake bundle.
const syntheticInfoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string><key>CFBundleIdentifier</key><string>org.example.synthetic-claude</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>
`

func claudeCredentialFixture(t *testing.T) (Options, Dependencies) {
	t.Helper()
	o, d, _ := frontFixture(t)
	s, e := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
	if e != nil {
		t.Fatal(e)
	}
	template, e := subject.Parse(mustReadSteeringPlan(t, "../../"+kitpath.Current+"/cases/case-718/subject.json"))
	if e != nil {
		t.Fatal(e)
	}
	s["subject_file_version"], s["steering"] = "1.2", template["steering"]
	subjectObject(s["live"])["credentials"] = subjectObject(template["live"])["credentials"]
	for _, v := range subjectArray(subjectObject(s["live"])["credentials"]) {
		t.Setenv(stringValue(subjectObject(v)["env"]), "pql-synthetic-key0000000000000000000000000")
	}
	subjectObject(s["live"])["mcp"] = subjectObject(template["live"])["mcp"]
	subjectObject(subjectObject(s["steering"])["credential"])["env"] = "PQL_TEST_CLAUDE"
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	o.Scope, o.Agent, o.SteeringCap = []string{"conformance", "steering"}, "claude-code", "100"

	bundle := filepath.Join(t.TempDir(), "Synthetic.app", "Contents")
	installed := filepath.Join(bundle, "MacOS", "claude")
	if err := os.MkdirAll(filepath.Dir(installed), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"Info.plist": syntheticInfoPlist, "resource": "synthetic bundle resource"} {
		if err := os.WriteFile(filepath.Join(bundle, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte("synthetic native executable fixture")
	if err := os.WriteFile(installed, data, 0700); err != nil {
		t.Fatal(err)
	}
	d.SteeringPreflight = func() (plan.Object, error) {
		return plan.Object{"path": installed, "digest": fmt.Sprintf("%x", sha256.Sum256(data)), "version": "2.1.346"}, nil
	}
	return o, d
}

func TestClaudeCredentialApproval(t *testing.T) {
	for _, row := range []struct{ name, planned, graded, cause string }{
		{"same", "subscription_alpha", "subscription_alpha", ""},
		{"changed", "subscription_alpha", "subscription_beta", "approval_mismatch"},
		{"unset_plan", "", "subscription_beta", ""},
		{"empty_plan", "", "subscription_beta", ""},
		{"empty_grade", "subscription_alpha", "", "key_missing"},
		{"empty_plan_and_grade", "", "", "key_missing"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			t.Setenv("PQL_TEST_CLAUDE", row.planned)
			if row.name == "unset_plan" {
				if err := os.Unsetenv("PQL_TEST_CLAUDE"); err != nil {
					t.Fatal(err)
				}
			}
			doc, approval := frontPlan(t, o, d)
			root, rootErr := d.StoreRoot()
			if rootErr != nil {
				t.Fatal(rootErr)
			}
			pending, readErr := os.ReadFile(filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !bytes.Contains(pending, []byte(`"bindings"`)) || !bytes.Contains(pending, []byte(`"hmac"`)) || !bytes.Contains(pending, []byte(`"salt"`)) {
				t.Fatal("missing stored binding material")
			}
			if bytes.Contains(pending, []byte("subscription_")) {
				t.Fatal("stored raw Claude value")
			}
			bound := bytes.Contains(pending, []byte(`"env":"PQL_TEST_CLAUDE"`))
			if bound != (row.planned != "") {
				t.Fatal("wrong stored Claude binding presence")
			}
			if strings.Contains(approval, "subscription_") {
				t.Fatal("raw value in approval")
			}
			t.Setenv("PQL_TEST_CLAUDE", row.graded)
			o.PlanOnly, o.Approve = false, approval
			// Stop at the next boundary, proving the credential and approval passed.
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, failure(70, "QL22", "real_home_unreadable") }
			code, err := Run(o, d, io.Discard)
			switch row.cause {
			case "":
				assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
			case "key_missing":
				assertFailure(t, code, err, 2, "QL11", "key_missing")
			default:
				assertFailure(t, code, err, 2, "QL27", row.cause)
			}
		})
	}
	t.Run("unset_grade", func(t *testing.T) {
		o, d := claudeCredentialFixture(t)
		t.Setenv("PQL_TEST_CLAUDE", "subscription_alpha")
		_, approval := frontPlan(t, o, d)
		if err := os.Unsetenv("PQL_TEST_CLAUDE"); err != nil {
			t.Fatal(err)
		}
		o.PlanOnly, o.Approve = false, approval
		code, err := Run(o, d, io.Discard)
		assertFailure(t, code, err, 2, "QL11", "key_missing")
	})
}

func TestClaudeCredentialSubjectBoundary(t *testing.T) {
	o, d := claudeCredentialFixture(t)
	const value = "subscription_not_a_synthetic_subject_value"
	t.Setenv("PQL_TEST_CLAUDE", value)
	handed := 0
	d.SteeringCredential = func(got string) {
		handed++
		if got != value {
			t.Fatal("wrong agent credential")
		}
	}
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	location, source := false, false
	d.LiveRecordingLocation = func(_ string, s subject.File, values map[string]string) error {
		location = true
		if s["live"] == nil || values == nil {
			t.Fatal("missing recording inputs")
		}
		if len(values) != 1 || values["LIVE_SUBJECT_API_KEY"] != "pql-synthetic-key0000000000000000000000000" {
			t.Fatal("Claude credential entered recording eligibility inputs")
		}
		return nil
	}
	d.LiveSource = func(p Planned, _ *throwaway.Workspace, masker *record.Masker) (observe.LiveSource, func() error, error) {
		source = true
		if masker.Live() == nil || masker.Live().ContainsCredential(value) {
			t.Fatal("Claude credential entered subject recording masker")
		}
		if bytes.Contains(strictjson.Write(p.Subject), []byte(value)) {
			t.Fatal("Claude credential entered subject configuration")
		}
		if p.LiveBindings == nil || p.Subject["live"] == nil {
			t.Fatal("missing subject inputs")
		}
		if len(p.LiveBindings) != 1 || p.LiveBindings["LIVE_SUBJECT_API_KEY"] != "pql-synthetic-key0000000000000000000000000" {
			t.Fatal("Claude credential entered subject and relay bindings")
		}
		return nil, nil, failure(70, "QE16", "boundary_checked")
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "boundary_checked")
	if !location || !source || handed != 2 {
		t.Fatalf("boundaries location=%v source=%v agent_reads=%d", location, source, handed)
	}
}

func TestClaudeCredentialScope(t *testing.T) {
	for _, kind := range []string{"scripted", "conformance", "replay"} {
		t.Run(kind, func(t *testing.T) {
			o, _ := claudeCredentialFixture(t)
			t.Setenv("PQL_TEST_CLAUDE", "")
			s, e := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
			if e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "scripted":
				o.Agent = "scripted"
			case "conformance":
				o.Scope = []string{"conformance"}
			case "replay":
				o.Mode = "replay"
			}
			o.PlanOnly = false
			b, err := readClaudeCredential(o, s)
			if err != nil || b.Env != "" || b.Value != "" {
				t.Fatal("out of scope credential read")
			}
		})
	}
}

func TestClaudeCredentialMissingPrecedesFormAndIdentity(t *testing.T) {
	for _, row := range []struct{ name, value, rule, cause string }{
		{"form", "wrong", "QL11", "credential_form_mismatch"},
		{"identity", "subscription_subject_key0000000000000000", "QL10", "identity_check"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			s, e := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
			if e != nil {
				t.Fatal(e)
			}
			if row.name == "identity" {
				c := subjectObject(subjectArray(subjectObject(s["live"])["credentials"])[0])
				subjectObject(c["form"])["prefix"] = "subscription_"
				if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("LIVE_SUBJECT_API_KEY", row.value)
			t.Setenv("PQL_TEST_CLAUDE", "")
			o.PlanOnly = false
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QL11", "key_missing")
			t.Setenv("PQL_TEST_CLAUDE", "subscription_alpha")
			code, err = Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, row.rule, row.cause)
		})
	}
}
