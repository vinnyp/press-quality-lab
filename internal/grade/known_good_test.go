package grade

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// passingKnownGood keeps anchor tests focused on their publication and comparison
// paths. QS6 permits opting out a command whose ordinary call needs an argument.
func passingKnownGood(t *testing.T, path string) {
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
}
