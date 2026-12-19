package grade

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestClaudePlanInstalledAndCopied(t *testing.T) {
	o, d := claudeCredentialFixture(t)
	t.Setenv("PQL_TEST_CLAUDE", "synthetic_subscription")
	installed, err := d.SteeringPreflight()
	if err != nil {
		t.Fatal(err)
	}
	// Recovery's plan snapshot must retain the installed executable too.
	d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
	doc, approval := frontPlan(t, o, d)
	block := subjectObject(doc["steering"])
	if !bytes.Equal(strictjson.Write(block["claude_code"]), strictjson.Write(installed)) {
		t.Fatalf("installed = %v", block["claude_code"])
	}
	if !reflect.DeepEqual(block["credential"], strictjson.Object{"env": "PQL_TEST_CLAUDE", "kind": "subscription"}) {
		t.Fatalf("credential = %v", block["credential"])
	}
	root, err := d.StoreRoot()
	if err != nil {
		t.Fatal(err)
	}
	pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
	copied := false
	d.SteeringCopy = func(copy store.ClaudeCodeCopy) {
		copied = true
		resource, resourceErr := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(copy.Path)), "resource"))
		if resourceErr != nil || string(resource) != "synthetic bundle resource" {
			t.Fatalf("bundle resource missing: %v", resourceErr)
		}
		if copy.Path == installed["path"] || copy.Digest != installed["digest"] {
			t.Fatal(copy)
		}
		data, err := os.ReadFile(copy.Path)
		if err != nil || string(data) != "synthetic native executable fixture" {
			t.Fatalf("copy bytes %q %v", data, err)
		}
		if _, err := os.Stat(pending); err != nil {
			t.Fatalf("nonce consumed before copy: %v", err)
		}
	}
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "live source hook required")
	if !copied {
		t.Fatal("copy not handed to run")
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nonce not consumed after copy: %v", err)
	}
}

func TestClaudeCopyFailurePreservesApproval(t *testing.T) {
	for _, mode := range []string{"changed", "removed", "uncopyable", "unapproved"} {
		t.Run(mode, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			t.Setenv("PQL_TEST_CLAUDE", "synthetic_subscription")
			installed, err := d.SteeringPreflight()
			if err != nil {
				t.Fatal(err)
			}
			source := stringValue(installed["path"])
			original, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			doc, approval := frontPlan(t, o, d)
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			pending := filepath.Join(root, "approvals", store.NonceDigest(stringValue(doc["nonce"]))+".pending")
			d.SteeringCopy = func(store.ClaudeCodeCopy) { t.Fatal("copy failure reached run hook") }
			// Alter only after rebuilding the approved plan, at relay preflight.
			preflight := d.LivePreflight
			d.LivePreflight = func(w *throwaway.Workspace) (string, func() (bool, error), error) {
				if mode == "removed" {
					if err := os.Remove(source); err != nil {
						t.Fatal(err)
					}
				} else if mode == "uncopyable" {
					if err := os.Symlink("/outside", filepath.Join(filepath.Dir(filepath.Dir(source)), "outside")); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.WriteFile(source, []byte("changed synthetic executable"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				return preflight(w)
			}
			o.PlanOnly, o.Approve = false, approval
			if mode == "unapproved" {
				o.Approve = strings.Repeat("0", 64) + approval[64:]
			}
			code, err := Run(o, d, io.Discard)
			switch mode {
			case "changed", "removed":
				assertFailure(t, code, err, 70, "QL21", "copy_changed")
			case "unapproved":
				assertFailure(t, code, err, 2, "QL27", "approval_mismatch")
			default:
				var refusal *Error
				if code != 70 || !errors.As(err, &refusal) || refusal.Rule != "QE16" {
					t.Fatalf("copy fault: %d %v", code, err)
				}
				if d.Result.Refusal != nil {
					t.Fatalf("copy fault has refusal: %v", d.Result.Refusal)
				}
			}
			if _, err := os.Stat(pending); err != nil {
				t.Fatalf("nonce lost after failure: %v", err)
			}
			if err := os.WriteFile(source, original, 0700); err != nil {
				t.Fatal(err)
			}
			if mode == "uncopyable" {
				if err := os.Remove(filepath.Join(filepath.Dir(filepath.Dir(source)), "outside")); err != nil {
					t.Fatal(err)
				}
			}
			d.LivePreflight = preflight
			d.SteeringCopy = nil
			o.Approve = approval
			// The original approval still verifies and reaches the next boundary.
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, failure(70, "QL22", "real_home_unreadable") }
			code, err = Run(o, d, io.Discard)
			assertFailure(t, code, err, 70, "QL22", "real_home_unreadable")
		})
	}
}

func TestClaudeAgentRefusalBeforeApproval(t *testing.T) {
	for _, cause := range []string{"agent_policy_managed", "agent_unavailable", "model_unpriced"} {
		t.Run(cause, func(t *testing.T) {
			o, d := claudeCredentialFixture(t)
			// Positive control: all other declarations allow a plan.
			frontPlan(t, o, d)
			if cause == "model_unpriced" {
				raw := mustReadSteeringPlan(t, o.SubjectFile)
				s, e := subject.Parse(raw)
				if e != nil {
					t.Fatal(e)
				}
				subjectObject(s["steering"])["model"] = "unpriced-model"
				if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
					t.Fatal(err)
				}
			}
			called := false
			d.SteeringPreflight = func() (plan.Object, error) {
				called = true
				return nil, failure(2, "LS37", func() string {
					if cause == "model_unpriced" {
						return "agent_policy_managed"
					}
					return cause
				}())
			}
			root, err := d.StoreRoot()
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadDir(filepath.Join(root, "approvals"))
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			code, err := Run(o, d, &output)
			assertFailure(t, code, err, 2, "LS37", cause)
			if called != (cause != "model_unpriced") {
				t.Fatal("wrong refusal order")
			}
			after, err := os.ReadDir(filepath.Join(root, "approvals"))
			if err != nil {
				t.Fatal(err)
			}
			if len(before) != len(after) || output.Len() != 0 || d.Result.statedPlan != nil {
				t.Fatal("agent refusal issued approval")
			}
			if fmt.Sprint(d.Result.Report()["standing"]) != "not_determined" {
				t.Fatal(d.Result.Report())
			}
		})
	}
}
