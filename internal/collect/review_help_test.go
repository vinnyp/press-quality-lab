package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QS15, QD5: stdout's newline selects an unreadable root command listing;
// neither launch guard may treat an unstated positional word as a leaf argument.
func TestBareHelpMissingCommandSection(t *testing.T) {
	for _, declaredChild := range []bool{false, true} {
		for _, takes := range []bool{false, true} {
			ch := discoveryCheck("")
			if declaredChild {
				ch = discoveryCheck("", "read")
			}
			discoveryObject(discoveryArray(ch.Subject["commands"])[0])["takes_arguments"] = takes
			run := help("\n")
			run.Stderr = []byte("Commands:\n  purge  remove remote data\n")
			run.StderrSeen = int64(len(run.Stderr))
			source := &helpSource{controls: goodControls(), serve: func(plan.Array) observe.Run { return run }}
			d, _, err := walk(ch, source.controls, source, nil)
			if err != nil {
				t.Fatal(err)
			}
			call := plan.Array{"purge"}
			got := subject.StatementForCall(ch.Subject, call, d.Help)
			if (got.Statement == subject.Unstated) != declaredChild {
				t.Fatalf("child=%v takes=%v: %+v", declaredChild, takes, got)
			}
			guard := observe.OfflineCallGuard{Subject: ch.Subject}
			key := plan.DiscoveryKey(plan.Array{})
			guard.Remember(key, observe.Spec{Preimage: ch.Preimage}, plan.Array{"--help"}, run)
			if err := guard.Check(observe.Key{}, observe.Spec{}, call); (err != nil) != declaredChild {
				t.Fatalf("second guard child=%v takes=%v: %v", declaredChild, takes, err)
			}
			if declaredChild && !d.Unreadable {
				t.Fatal("QD5 did not identify the unreadable listing")
			}
		}
	}
}
