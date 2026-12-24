package grade

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestRefusalEnvironmentMasking(t *testing.T) {
	const value = "synthetic-dummy-credential"
	o, d, _ := fixture(t)
	s, e := subject.Parse([]byte(validSubject))
	if e != nil {
		t.Fatal(e)
	}
	s["subject_file_version"] = "1.3"
	s["live"] = subject.Create("bin/subject")["live"]
	command := subjectObject(subjectArray(s["commands"])[0])
	command["class"] = "destructive"
	command["words"] = strictjson.Array{"delete"}
	s["declared_count"] = strictjson.Number("1")
	command["refusal"] = strictjson.Object{"args": strictjson.Array{}, "confirm": strictjson.Object{"args": strictjson.Array{"--yes"}, "position": "end"}, "text": "confirm removal", "env": strictjson.Object{"SYNTHETIC_KEY": value}}
	if _, err := subject.Parse(strictjson.Write(s)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	// A post-judge store error exercises registration in the actual grade path,
	// including both error text and the installed scorecard/log writers.
	d.Write = func(store.Record) error { panic("synthetic storage failure: " + value) }
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 70 || err == nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(err.Error(), "synthetic storage failure:") || !strings.Contains(out.String(), "synthetic storage failure:") {
		t.Fatalf("error surfaces absent: %v output=%s", err, out.String())
	}
	if strings.Contains(err.Error(), value) || strings.Contains(out.String(), value) {
		t.Fatal("refusal value escaped masking")
	}
}

func TestRefusalShortEnvironmentNames(t *testing.T) {
	s := strictjson.Object{"commands": strictjson.Array{strictjson.Object{"refusal": strictjson.Object{"env": strictjson.Object{"Z": "1234567", "A": "12345678", "B": "éééé"}}}}}
	if string(strictjson.Write(shortEnvNames(s))) != "[\"Z\"]\n" {
		t.Fatal("short refusal declaration not listed")
	}
}
