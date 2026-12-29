package standing

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// QE12, QR3: this test checks the clause's behavior.
func TestGateCause(t *testing.T) {
	arm := "arm64"
	other := "x86_64"
	type condition struct {
		name, kind           string
		arch                 *string
		subject, computation observe.VariantResult
		self                 bool
		want                 string
	}
	applied := observe.VariantResult{Applied: true}
	exit := func(code int) observe.VariantResult { return observe.VariantResult{SandboxExecExit: &code} }
	conditions := []condition{
		{"system", "other", &arm, applied, applied, true, "not_macos"},
		{"subject 65", "macos", &arm, exit(65), applied, true, "profile_rejected"},
		{"computation 65", "macos", &arm, applied, exit(65), true, "profile_rejected"},
		{"subject 71", "macos", &arm, exit(71), applied, true, "nested_sandbox"},
		{"computation 71", "macos", &arm, applied, exit(71), true, "nested_sandbox"},
		{"subject absent", "macos", &arm, exit(12), applied, true, "not_applied"},
		{"computation absent", "macos", &arm, applied, observe.VariantResult{}, true, "not_applied"},
		{"unsupported", "macos", &other, applied, applied, true, "self_test_architecture"},
		{"unread architecture", "macos", nil, applied, applied, true, "self_test_architecture"},
		{"failed", "macos", &arm, applied, applied, false, "self_test_failed"},
		{"passed ignores aggregate", "macos", &arm, applied, applied, true, ""},
	}
	for _, r := range conditions {
		t.Run(r.name, func(t *testing.T) {
			stale := 65
			c := observe.Controls{SubjectVariant: r.subject, ComputationVariant: r.computation, SelfTestPassed: r.self, SandboxExecExit: &stale}
			got := GateCause(true, r.kind, r.arch, c)
			want := r.want
			if got == nil {
				if want != "" {
					t.Fatalf("nil want %s", want)
				}
			} else if *got != want {
				t.Fatalf("%s want %s", *got, want)
			}
		})
	}
	// Every pair of table rows has a witness with both predicates true.
	for i := 0; i < 6; i++ {
		for j := i + 1; j < 6; j++ {
			t.Run(conditionsName(i, j), func(t *testing.T) {
				kind := "macos"
				arch := &arm
				c := observe.Controls{SubjectVariant: applied, ComputationVariant: applied, SelfTestPassed: true}
				set := func(row int, second bool) {
					switch row {
					case 0:
						kind = "other"
					case 1:
						c.SubjectVariant = exit(65)
					case 2:
						if second && i == 1 {
							c.ComputationVariant = exit(71)
						} else {
							c.SubjectVariant = exit(71)
						}
					case 3:
						if second && (i == 1 || i == 2) {
							c.ComputationVariant = observe.VariantResult{}
						} else {
							c.SubjectVariant = observe.VariantResult{}
						}
					case 4:
						arch = &other
					case 5:
						c.SelfTestPassed = false
					}
				}
				set(i, false)
				set(j, true)
				wants := []string{"not_macos", "profile_rejected", "nested_sandbox", "not_applied", "self_test_architecture", "self_test_failed"}
				got := GateCause(true, kind, arch, c)
				if got == nil || *got != wants[i] {
					t.Fatalf("got %v want %s", got, wants[i])
				}
			})
		}
	}
	got := GateCause(false, "other", nil, observe.Controls{})
	if got == nil || *got != "not_run" {
		t.Fatal(got)
	}
	// The subject's 71 must not hide the computation's higher-priority 65.
	got = GateCause(true, "macos", &arm, observe.Controls{SubjectVariant: exit(71), ComputationVariant: exit(65)})
	if got == nil || *got != "profile_rejected" {
		t.Fatal(got)
	}
}
func conditionsName(i, j int) string { return string(rune('A'+i)) + " before " + string(rune('A'+j)) }

// QE12: this test checks the clause's behavior.
func TestGateCauseTable(t *testing.T) {
	data, e := os.ReadFile(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "collection-contract.md"))
	if e != nil {
		t.Fatal(e)
	}
	start := strings.Index(string(data), "**The gate's cause**")
	end := strings.Index(string(data)[start:], "**An invocation's cause.**")
	table := string(data)[start : start+end]
	re := regexp.MustCompile("(?m)^  \\| `([a-z_]+)` \\|")
	want := []string{}
	for _, m := range re.FindAllStringSubmatch(table, -1) {
		want = append(want, m[1])
	}
	sort.Strings(want)
	// Exercise the package, rather than checking a second copy of a cause enum.
	arm := "arm64"
	x86 := "x86_64"
	ok := observe.VariantResult{Applied: true}
	c65, c71 := 65, 71
	inputs := []struct {
		kind string
		arch *string
		c    observe.Controls
	}{
		{"other", &arm, observe.Controls{}},
		{"macos", &arm, observe.Controls{SubjectVariant: observe.VariantResult{SandboxExecExit: &c65}}},
		{"macos", &arm, observe.Controls{SubjectVariant: observe.VariantResult{SandboxExecExit: &c71}}},
		{"macos", &arm, observe.Controls{}},
		{"macos", &x86, observe.Controls{SubjectVariant: ok, ComputationVariant: ok}},
		{"macos", &arm, observe.Controls{SubjectVariant: ok, ComputationVariant: ok}},
	}
	got := []string{}
	for _, in := range inputs {
		v := GateCause(true, in.kind, in.arch, in.c)
		if v == nil {
			t.Fatal("missing cause")
		}
		got = append(got, *v)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("causes %v; specification %v", got, want)
	}
}
