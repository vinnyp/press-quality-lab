package subject

import (
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QS14 QS15: the implicit bare binary is local; an explicit entry follows
// the same three states as every other command, including older files.
func TestCurrentBareStatement(t *testing.T) {
	for _, row := range []struct {
		name        string
		declaration any
		explicit    bool
		want        Statement
	}{
		{"implicit", nil, false, Local}, {"explicit_absent", nil, true, Unstated}, {"explicit_local", false, true, Local}, {"explicit_remote", true, true, Remote},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version15Fixture(t)
			delete(s, "live")
			s["commands"] = strictjson.Array{}
			if row.explicit {
				c := v13Read(version15Fixture(t))
				c["words"] = strictjson.Array{}
				if row.declaration != nil {
					c["changes_remote"] = row.declaration
				}
				s["commands"] = strictjson.Array{c}
			}
			checkFixture(t, s, "")
			got := StatementForCall(s, strictjson.Array{}, nil)
			if got.Statement != row.want {
				t.Fatal(got)
			}
		})
	}
}

// QS15: only the first exact probe word is set aside, even if help names it.
func TestCurrentProbeWordPosition(t *testing.T) {
	for _, probe := range []string{"--pql-no-such-flag-7b3e", strings.Repeat("a", 4096)} {
		s := version15Fixture(t)
		delete(s, "live")
		c := v13Read(s)
		c["changes_remote"] = false
		help := HelpStatements{HelpStatementKey(arr(c["words"])): {State: "read", Names: []string{probe}}}
		for _, first := range []bool{true, false} {
			call := append(strictjson.Array{}, arr(c["words"])...)
			if !first {
				call = append(call, "--json")
			}
			call = append(call, probe)
			got := StatementForCall(s, call, help)
			want := Unstated
			if first {
				want = Local
			}
			if got.Statement != want {
				t.Fatalf("first=%v length=%d: %+v", first, len(probe), got)
			}
		}
	}
}

// QS1: version 1.5 retains root steering with or without the optional live part.
func TestCurrentVersion15Steering(t *testing.T) {
	raw, err := os.ReadFile("../../docs/specs/conformance/examples/subject-file-80.json")
	if err != nil {
		t.Fatal(err)
	}
	s, fault := Parse(raw)
	if fault != nil {
		t.Fatal(fault)
	}
	s["subject_file_version"] = "1.5"
	checkFixture(t, s, "")
	delete(s, "live")
	checkFixture(t, s, "")
}
