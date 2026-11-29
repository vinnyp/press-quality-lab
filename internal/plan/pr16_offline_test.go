package plan

import (
	"reflect"
	"testing"
)

func TestPR16OfflineBareScope(t *testing.T) {
	// QS7: the bare command setting does not apply to account.
	s := Object{"commands": Array{Object{"words": Array{}}, Object{"words": Array{"account"}}}, "offline": Array{Object{"applies_to": Array{Array{}}, "args": Array{"--bare"}, "env": Object{"BARE": "value"}}, Object{"applies_to": Array{Array{"account"}}, "args": Array{"--account"}, "env": Object{"ACCOUNT": "value"}}}}
	args, values, names := Offline(s, Array{"account"})
	if !reflect.DeepEqual(args, Array{"--account"}) || !reflect.DeepEqual(values, Object{"ACCOUNT": "value"}) || !reflect.DeepEqual(names, Array{"ACCOUNT"}) {
		t.Fatalf("%v %v %v", args, values, names)
	}
}
