package confine

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestCensusClassification(t *testing.T) {
	unknown := 22
	for _, tc := range []struct {
		name, stdout, stderr string
		end                  observe.End
		attribution          observe.Attribution
		unknown              *int
		want                 CensusAnswer
	}{
		{name: "Allowed", stdout: "attempt_census\ncensus rc=0 errno=0\n", want: CensusAllowed},
		{name: "Refused", stdout: "attempt_census\ncensus rc=1 errno=0\n", want: CensusRefused},
		{name: "AttributedKill", stdout: "attempt_census\n", end: observe.End{Signal: 9}, attribution: observe.ConfinementKill, want: CensusRefused},
		{name: "KillBeforeMarker", end: observe.End{Signal: 9}, attribution: observe.ConfinementKill, want: CensusUnreached},
		{name: "EmptyExit", want: CensusUnreached},
		{name: "Unknown", stdout: "attempt_census\ncensus rc=-1 errno=22\n", unknown: &unknown, want: CensusUnknown},
		{name: "NoUnknownSignal", stdout: "attempt_census\ncensus rc=-1 errno=22\n", want: CensusError},
		{name: "DifferentUnknownSignal", stdout: "attempt_census\ncensus rc=-1 errno=1\n", unknown: &unknown, want: CensusError},
		{name: "Stderr", stdout: "attempt_census\ncensus rc=0 errno=0\n", stderr: "diagnostic", want: CensusError},
		{name: "NonzeroExit", stdout: "attempt_census\ncensus rc=0 errno=0\n", end: observe.End{Code: 1}, want: CensusError},
		{name: "UnattributedKill", stdout: "attempt_census\n", end: observe.End{Signal: 9}, attribution: observe.EngineKill, want: CensusError},
		{name: "ResultThenKill", stdout: "attempt_census\ncensus rc=0 errno=0\n", end: observe.End{Signal: 9}, attribution: observe.ConfinementKill, want: CensusError},
		{name: "NamedSignal", stdout: "attempt_census\ncensus rc=0 errno=0\n", end: observe.End{SignalName: "SIGTERM"}, want: CensusError},
		{name: "KillWithStderr", stdout: "attempt_census\n", stderr: "diagnostic", end: observe.End{Signal: 9}, attribution: observe.ConfinementKill, want: CensusError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := ParseCensus([]byte(tc.stdout), []byte(tc.stderr), tc.end, tc.attribution)
			if got := ClassifyCensus(raw, tc.unknown); got != tc.want {
				t.Fatalf("got %q, want %q; raw=%+v", got, tc.want, raw)
			}
		})
	}
}

func TestCensusExactOutput(t *testing.T) {
	for _, output := range []string{
		"attempt_census\ncensus rc=0 errno=0\n",
		"attempt_census\ncensus rc=+0 errno=0\n",
		"attempt_census\ncensus rc=00 errno=0\n",
		"attempt_census\ncensus rc=-0 errno=0\n",
		"attempt_census\ncensus rc=0 errno=+0\n",
		"attempt_census\ncensus rc=0 errno=00\n",
		"attempt_census\ncensus rc=0 errno=0",
		"attempt_census\ncensus rc=0 errno=0\ncensus rc=0 errno=0\n",
		"attempt_census\ncensus rc= 0 errno=0\n",
		"attempt_census\ncensus rc=0 errno=0\nextra",
		"extra\nattempt_census\ncensus rc=0 errno=0\n",
		"census rc=0 errno=0\nattempt_census\n",
		"attempt_census\nattempt_census\ncensus rc=0 errno=0\n",
		"attempt_census\ncensus rc=999999999999999999999 errno=0\n",
	} {
		t.Run(output, func(t *testing.T) {
			want := CensusError
			if output == "attempt_census\ncensus rc=0 errno=0\n" {
				want = CensusAllowed
			}
			if got := ClassifyCensus(ParseCensus([]byte(output), nil, observe.End{}, observe.Exited), nil); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestCensusRawResult(t *testing.T) {
	end := observe.End{Code: 3}
	raw := ParseCensus([]byte("attempt_census\ncensus rc=-1 errno=22\n"), nil, end, observe.Exited)
	if !raw.MarkerSeen || !raw.ResultSeen || raw.RC != -1 || raw.Errno != 22 || raw.End != end || raw.Attribution != observe.Exited {
		t.Fatalf("raw=%+v", raw)
	}
}

func TestCensusOperation(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"file-read*", true}, {strings.Repeat("a", 128), true}, {" ", true}, {"~", true},
		{"", false}, {strings.Repeat("a", 129), false}, {"\xff", false}, {"file\nread", false}, {"file\x00read", false}, {"\x7f", false}, {"é", false},
	} {
		if got := ValidCensusOperation(tc.name); got != tc.want {
			t.Errorf("name=%q: got %t, want %t", tc.name, got, tc.want)
		}
	}
}
