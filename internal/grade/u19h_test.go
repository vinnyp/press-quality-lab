package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"testing"
)

func TestU19hFileRejectionRefusal(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			o, d, r := frontFixture(t)
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			doc, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 1024, ExponentDigits: 6}, nil)
			if !ok {
				t.Fatal("fixture")
			}
			subjectObject(subjectObject(doc)["live"])["origin"] = "invalid"
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(doc), 0600); err != nil {
				t.Fatal(err)
			}
			if mode == "replay" {
				o.Mode = "replay"
				o.PlanOnly = false
				o.ReplayFrom = "missing"
			}
			code, err := Run(o, d, &bytes.Buffer{})
			assertFailure(t, code, err, 2, "QL10", "invalid subject file")
			report := r.Report()
			refusal, present := report["refusal"]
			if !present || refusal != nil {
				t.Fatalf("file rejection populated refusal: %v", refusal)
			}
		})
	}
}
