package grade

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QE23: rejected and completed offline runs print no standing notes.
func TestStandingSentenceContract(t *testing.T) {
	for _, mode := range []string{"", "offline"} {
		for _, status := range []string{"", "named", "flagged"} {
			r := Result{Mode: mode, Standing: Standing{Standing: status}, BaselineStanding: "named", WithdrawalNote: []string{"synthetic"}}
			if len(r.standingNotes()) != 0 || len(r.rejectionNotes()) != 0 {
				t.Fatal(r.standingNotes(), r.rejectionNotes())
			}
		}
	}
}

func mapObject(version, build, arch string) record.Object {
	return record.Object{"kind": "macos", "os_version": version, "os_build": build, "arch": arch, "binary_commit": "unknown"}
}

// QE12: this test checks the clause's behavior.
// QE13: a released offline context never offers a network next action.
func TestInvocationCauseActions(t *testing.T) {
	defer func() {
		f, ok := recover().(*record.Fault)
		if !ok || f.Rule != "QE13" {
			t.Fatalf("got %v", f)
		}
	}()
	context := actionContext(Result{Mode: "offline"}, nil, observe.Controls{})
	record.Interim(nil, record.Object{"checks": record.Array{record.Object{"id": "check", "reason": "network_unverifiable"}}}, record.NewMasker(nil, nil), context)
}

func TestOfflineStatementsMaskedAndEscaped(t *testing.T) {
	// QE18/QE27: statements pass through the ordinary masking and escaping path.
	o, d, _ := fixture(t)
	d.Masker = record.NewMasker(nil, []string{"synthetic_value"})
	d.Host = func() (Host, error) { return HostFromSystem(mapObject("synthetic_value\x1b", "TEST", "arm64")), nil }
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return statementHomeSource{refusingTestSource{}}, func() error { return nil }, nil
	}
	var out bytes.Buffer
	if code, err := Run(o, d, &out); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	text := out.String()
	if !strings.Contains(text, `Compared in your real home: ***************\u{001b}.`) {
		t.Fatal("statement not masked and escaped", text)
	}
	if strings.Contains(text, "synthetic_value") || strings.Contains(text, "\x1b") {
		t.Fatal("unsafe statement", text)
	}
}

type statementHomeSource struct{ observe.Source }

func (statementHomeSource) OfflineHomeChanges() ([]string, OfflineHomeFacts, error) {
	return nil, OfflineHomeFacts{Compared: []string{"synthetic_value\x1b"}}, nil
}
