package collect

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QD2: a declared remote command is still asked for help during discovery.
func TestRemoteDiscoveryHelp(t *testing.T) {
	ch := discoveryCheck("erase")
	discoveryObject(discoveryArray(ch.Subject["commands"])[0])["changes_remote"] = true
	var requested []plan.Array
	source := &helpSource{controls: goodControls(), serve: func(words plan.Array) observe.Run {
		requested = append(requested, words)
		if len(words) == 0 {
			return help("Commands:\n  erase  remove data\n")
		}
		return help("Usage: erase\n")
	}}
	discovered, _, err := walk(ch, source.controls, source, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(requested, []plan.Array{{}, {"erase"}}) {
		t.Fatalf("discovered=%v help requests=%v", discovered.Names, requested)
	}
}
