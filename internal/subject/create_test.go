package subject

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL19, QS1: create supplies the author guidance and produces a readable file.
func TestCreateVersion15(t *testing.T) {
	s := Create("bin/synthetic")
	if s["subject_file_version"] != "1.5" {
		t.Fatal(s["subject_file_version"])
	}
	comment, ok := s["comment"].(string)
	if !ok {
		t.Fatalf("create root comment=%v present=%v", s["comment"], ok)
	}
	for _, phrase := range []string{"offline grade runs a command only when changes_remote is false", "cannot change remote data", "true says it can change remote data", "without changes_remote leaves the grade not green", "takes_arguments", "arguments rather than subcommands", "group that also acts by itself"} {
		if !strings.Contains(comment, phrase) {
			t.Fatalf("comment lacks %q", phrase)
		}
	}
	if _, present := s["changes_remote"]; present {
		t.Fatal("root remote statement")
	}
	for _, value := range arr(s["commands"]) {
		if _, present := obj(value)["changes_remote"]; present {
			t.Fatal("author statement supplied")
		}
	}
	checkFixture(t, s, "")
	validateVersion15Schema(t, strictjson.Array{File{"document": s, "valid": true}})
}
