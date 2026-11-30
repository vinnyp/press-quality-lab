package observe

import (
	"testing"
	"time"
)

func TestPlantedFacts(t *testing.T) {
	// QH27: identity includes both device and inode, independently of access time.
	before := FileFacts{Access: time.Unix(1, 0), Device: 1, Inode: 2}
	for _, row := range []struct {
		name  string
		after FileFacts
		want  Planted
	}{
		{"Unchanged", before, Planted{SameFile: true}},
		{"Read", FileFacts{Access: time.Unix(2, 0), Device: 1, Inode: 2}, Planted{AtimeMoved: true, SameFile: true}},
		{"Device", FileFacts{Access: time.Unix(2, 0), Device: 3, Inode: 2}, Planted{AtimeMoved: true}},
		{"Inode", FileFacts{Access: time.Unix(2, 0), Device: 1, Inode: 3}, Planted{AtimeMoved: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := PlantedFacts(before, row.after); got != row.want {
				t.Fatalf("%+v", got)
			}
		})
	}
}
