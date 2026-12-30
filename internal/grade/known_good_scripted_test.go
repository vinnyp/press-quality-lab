//go:build scripted

package grade

import (
	"os"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// passingKnownGood keeps anchor tests focused on their publication and comparison
// paths. QS6 permits opting out a command whose ordinary call needs an argument.
func passingKnownGood(t *testing.T, path string) []byte {
	t.Helper()
	editAcceptanceSubject(t, path, func(doc strictjson.Object) {
		doc["subject_file_version"] = "1.5"
		doc["live"] = subject.Create("bin/subject")["live"]
		found := false
		for _, value := range subjectArray(doc["commands"]) {
			command := subjectObject(value)
			command["changes_remote"] = false
			if reflect.DeepEqual(command["words"], strictjson.Array{"add"}) {
				command["probe_opt_outs"] = strictjson.Object{"unknown_flag": "needs a name", "long_argument": "needs a name"}
				found = true
			}
		}
		if !found {
			t.Fatal("known-good add command absent")
		}
	})
	recording, err := os.ReadFile("../../" + kitpath.Certified + "/behaviour/known-good.json")
	if err != nil {
		t.Fatal(err)
	}
	return recording
}

// earlierProbeBaseline retains only checks the earlier collection could place.
// New probe names cannot be represented by an earlier baseline's preimages.
func earlierProbeBaseline(doc strictjson.Object) {
	preimages := subjectObject(doc["preimages"])
	entries := strictjson.Array{}
	for _, value := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
		entry := subjectObject(value)
		id := stringValue(entry["check_id"])
		switch subjectObject(preimages[id])["probe"] {
		case "unknown_flag", "flag_named", "long_argument":
			delete(preimages, id)
			delete(subjectObject(doc["standings"]), id)
		default:
			entries = append(entries, value)
		}
	}
	subjectObject(doc["baseline"])["entries"] = entries
}
