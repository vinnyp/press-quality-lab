package docrefs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QE18: masking is portable in the current unconfined rules. The sealed
// collection still requires its original tagged macOS evidence, and a pending
// proof never becomes satisfied merely by opting into the portable policy.
func TestCurrentMaskingProofPolicy(t *testing.T) {
	root := t.TempDir()
	source := "package fixture\nimport \"testing\"\n// QE18\nfunc TestProof(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(root, "proof_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cases := "and the cases do not cite them:\n\n- QE18: masking\n\n## Not expressible as a case\n- QE18: masking\n"
	rules := map[string]bool{"QE18": true}
	mapping := map[string][]ruleProof{"QE18": {{Kind: "test", File: "proof_test.go", Function: "TestProof"}}}
	if got := ledgerProblemsWithPolicy(root, cases, rules, mapping, nil, true); len(got) != 0 {
		t.Fatal(got)
	}
	if got := ledgerProblems(root, cases, rules, mapping, nil); !reflect.DeepEqual(got, []string{"QE18: macos_evidence required"}) {
		t.Fatal(got)
	}
	if got := ledgerProblemsWithPolicy(root, cases, rules, nil, nil, true); !reflect.DeepEqual(got, []string{"QE18: neither mapped nor listed", "QE18: test required"}) {
		t.Fatal(got)
	}
}
