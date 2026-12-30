package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestSafetyOfflineApprovalRequired(t *testing.T) {
	// QE26: a missing hook is an engine fault before source construction.
	o, d, _ := fixture(t)
	if code, err := Run(o, d, io.Discard); code != 4 || err != nil {
		t.Fatalf("approved control %d: %v", code, err)
	}
	d.OfflineApproval = nil
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		t.Fatal("source started without approval")
		return nil, nil, nil
	}
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE26", "offline approval hook missing")
}

func TestSafetyLiveApprovalControls(t *testing.T) {
	// QE16/QL27: subject text in the stated plan cannot control the terminal.
	o, d, _ := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	s, refusal := subject.Parse(raw)
	if refusal != nil {
		t.Fatal(refusal)
	}
	raw, err = os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	sample, refusal := subject.Parse(raw)
	if refusal != nil {
		t.Fatal(refusal)
	}
	command := subjectObject(subjectArray(subjectObject(sample["live"])["commands"])[0])
	words := strictjson.Array{"synthetic\u009b\u202e\u007f"}
	command["words"], command["needs_credential"] = words, false
	subjectObject(subjectArray(s["commands"])[0])["words"] = words
	subjectObject(s["live"])["commands"] = strictjson.Array{command}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	o.JSON = false
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 6 || err != nil {
		t.Fatalf("plan %d: %v", code, err)
	}
	if !strings.Contains(out.String(), `"words":["synthetic`) {
		t.Fatal("command words absent", out.String())
	}
	for _, r := range []rune{'\u009b', '\u202e', '\u007f'} {
		if strings.ContainsRune(out.String(), r) {
			t.Fatalf("unsafe terminal rune %U", r)
		}
	}
}
