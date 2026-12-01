package standing

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"runtime/debug"
	"strings"
	"testing"
)

func TestParseActiveBounds(t *testing.T) {
	lines := strings.Split(string(corpusBytes(t)), "\n")
	promotion := func(i int, release string) string {
		return strings.ReplaceAll(strings.ReplaceAll(lines[1], "53f6f4a0c54f1b589865f156f954b53c1f4b32a780fa52dee943d6a91feec5e4", fmt.Sprintf("%064x", i)), "X-test.1", release) + "\n"
	}
	withdrawal := `{"kind":"withdrawal","evidence_sha256":"` + fmt.Sprintf("%064x", 0) + `","reason":"synthetic","date":"2026-11-29"}` + "\n"
	for _, r := range []struct {
		name             string
		count            int
		withdraw, second bool
		want             string
	}{
		{"WithdrawnDuplicate", 1, true, false, "QR6: duplicate promotion"},
		{"SixtyFiveOneWithdrawn", 65, true, false, ""},
		{"SeparateRelease", 64, false, true, ""},
		{"OverSeparateRelease", 65, false, true, "QR3: active promotion count exceeds 64"},
	} {
		t.Run(r.name, func(t *testing.T) {
			data := lines[0] + "\n"
			for i := 0; i < r.count; i++ {
				data += promotion(i, "X-test.1")
			}
			if r.withdraw {
				data += withdrawal
			}
			if r.name == "WithdrawnDuplicate" {
				data += promotion(0, "X-test.1")
			}
			if r.second {
				data += promotion(100, "Y-test.1")
			}
			_, err := Parse([]byte(data))
			if r.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != r.want {
				t.Fatalf("%v want %s", err, r.want)
			}
		})
	}
}
// QR3, QR15: this test checks the clause's behavior.
func TestCorpusIdentity(t *testing.T) {
	b := corpusBytes(t)
	l, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Identity{"1", fmt.Sprintf("%x", sha256.Sum256(b))}
	if l.Identity() != want {
		t.Fatalf("%+v want %+v", l.Identity(), want)
	}
}
// QR4: this test checks the clause's behavior.
func TestBinaryCommitRevision(t *testing.T) {
	for _, r := range []struct{ name, revision, want string }{
		{"Missing", "", "unknown"}, {"Short", "abc", "unknown"}, {"Uppercase", strings.Repeat("A", 40), "unknown"}, {"NonHex", strings.Repeat("g", 40), "unknown"}, {"Long", strings.Repeat("a", 41), "unknown"}, {"Newline", strings.Repeat("a", 40) + "\n", "unknown"}, {"Valid", strings.Repeat("a", 40), strings.Repeat("a", 40)},
	} {
		t.Run(r.name, func(t *testing.T) {
			settings := []debug.BuildSetting{{Key: "vcs.modified", Value: "false"}}
			if r.revision != "" {
				settings = append(settings, debug.BuildSetting{Key: "vcs.revision", Value: r.revision})
			}
			if got := BinaryCommit(debug.BuildInfo{Settings: settings}); got != r.want {
				t.Fatalf("%s want %s", got, r.want)
			}
		})
	}
}
// QE12: this test checks the clause's behavior.
func TestGateCauseVariantPairs(t *testing.T) {
	arm := "arm64"
	codes := []int{65, 71, 0}
	wants := []string{"profile_rejected", "nested_sandbox", "not_applied"}
	for i := range codes {
		for j := i + 1; j < len(codes); j++ {
			for swap := 0; swap < 2; swap++ {
				t.Run(fmt.Sprintf("Pair_%d_%d_Swap_%d", i, j, swap), func(t *testing.T) {
					vs := [2]observe.VariantResult{}
					if codes[i] != 0 {
						vs[0].SandboxExecExit = &codes[i]
					}
					if codes[j] != 0 {
						vs[1].SandboxExecExit = &codes[j]
					}
					if swap == 1 {
						vs[0], vs[1] = vs[1], vs[0]
					}
					got := GateCause(true, "macos", &arm, observe.Controls{SubjectVariant: vs[0], ComputationVariant: vs[1], SelfTestPassed: true})
					if got == nil || *got != wants[i] {
						t.Fatalf("%v want %s", got, wants[i])
					}
				})
			}
		}
	}
}
// QE12: this test checks the clause's behavior.
func TestGatePredicateAgreement(t *testing.T) {
	// Enumerate physically representable probe facts: an applied marker has no sandbox-exec failure.
	for _, kind := range []string{"macos", "other"} {
		for _, arch := range []*string{nil, ptr("arm64"), ptr("x86_64")} {
			for _, s := range []bool{false, true} {
				for _, c := range []bool{false, true} {
					for _, self := range []bool{false, true} {
						for _, subjectExit := range []*int{nil, intptr(0), intptr(12), intptr(65), intptr(71)} {
							for _, computationExit := range []*int{nil, intptr(0), intptr(12), intptr(65), intptr(71)} {
								facts := observe.Controls{SubjectVariant: observe.VariantResult{Applied: s}, ComputationVariant: observe.VariantResult{Applied: c}, SelfTestPassed: self}
								if !s {
									facts.SubjectVariant.SandboxExecExit = subjectExit
								}
								if !c {
									facts.ComputationVariant.SandboxExecExit = computationExit
								}
								cause := GateCause(true, kind, arch, facts)
								want := kind == "macos" && arch != nil && *arch == "arm64" && facts.GatePassed()
								if (cause == nil) != want {
									t.Fatalf("%s %v %+v cause=%v", kind, arch, facts, cause)
								}
							}
						}
					}
				}
			}
		}
	}
}

func ptr(s string) *string { return &s }
func intptr(i int) *int    { return &i }
