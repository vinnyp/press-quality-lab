package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16SyncMarkers(t *testing.T) {
	for _, row := range []struct {
		name               string
		different, counter bool
	}{{"equal", false, false}, {"different", true, false}, {"command_counter", false, true}} {
		t.Run(row.name, func(t *testing.T) {
			s := liveExample(t, "cases/case-190/subject.json")
			live := obj(s["live"])
			sync := obj(live["sync"])
			c := liveCommand(live, arr(sync["command"]))
			marker := File{"pointer": "/done", "value": true}
			sync["end_marker"] = marker
			c["end_marker"] = marker
			checkFixture(t, s, "")
			if row.different {
				c["end_marker"] = File{"pointer": "/done", "value": false}
				checkFixture(t, s, "QL52")
			} else if row.counter {
				sync["end_marker"] = nil
				seq := obj(sync["requests"])
				seq["paging"] = File{"kind": "counter", "param": "page", "step": strictjson.Number("1"), "part": nil, "limit": nil, "limit_arg": nil}
				obj(arr(seq["requests"])[len(arr(seq["requests"]))-1])["query"] = strictjson.Array{strictjson.Array{"page", "1"}}
				checkFixture(t, s, "")
				c["end_marker"] = nil
				checkFixture(t, s, "QL52")
			}
		})
	}
}
