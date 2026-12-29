package confine

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestRefusalHomeProjection(t *testing.T) {
	detected := true
	before := observe.HomeSnapshot{Entries: []observe.HomeEntry{{Path: "data", Kind: "file", Digest: "before"}, {Path: "blocked", Kind: "directory"}, {Path: "removed", Kind: "file", Digest: "before"}}}
	after := observe.HomeSnapshot{Entries: []observe.HomeEntry{{Path: "data", Kind: "file", Digest: "after"}, {Path: "blocked", Kind: "directory"}, {Path: "log", Kind: "file", Digest: "log"}}, Incomplete: true, Unreadable: true, ListedDirectories: []string{""}}
	spec := observe.Spec{Before: before, StoreControl: &detected}
	for _, role := range []string{"unconfirmed", "confirmed", "read_first", "read_refused", "flag", "read_confirmed", "read_last", "read_repeat"} {
		t.Run(role, func(t *testing.T) {
			got, err := refusalHomeChanges(plan.RefusalKey(plan.Array{"delete"}, plan.Array{"delete"}, role, nil), spec, after)
			if err != nil {
				t.Fatal(err)
			}
			if role == "unconfirmed" || role == "confirmed" {
				var names []string
				for _, c := range got.Changes {
					names = append(names, c.Path)
				}
				// QH25: the unfinished later inspection cannot prove a removal.
				if !reflect.DeepEqual(names, []string{"data", "log"}) || !got.Incomplete || !got.Unreadable || got.ControlDetected == nil || !*got.ControlDetected {
					t.Fatalf("comparison %+v", got)
				}
			} else if role == "flag" {
				// QH25: the complete earlier inspection proves the created path.
				if len(got.Changes) != 2 || got.Changes[0].Path != "data" || got.Changes[1].Path != "log" || got.ControlDetected != nil {
					t.Fatalf("flag facts %+v", got)
				}
			} else if len(got.Changes) != 0 || got.ControlDetected != nil {
				t.Fatalf("control/read_back comparison %+v", got)
			}
		})
	}
}
