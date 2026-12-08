package credentialtext

import "testing"

func TestQueryValues(t *testing.T) {
	raw := "a=1;key=once%252B&key=literal+plus&key=%broken"
	got := QueryValues(raw)
	if len(got) != 4 {
		t.Fatalf("pairs=%+v", got)
	}
	for i, want := range []struct {
		name, value, raw string
		valid            bool
	}{
		{"a", "1", "1", true}, {"key", "once%2B", "once%252B", true}, {"key", "literal+plus", "literal+plus", true}, {"key", "%broken", "%broken", false},
	} {
		v := got[i]
		if v.Name != want.name || v.Value != want.value || raw[v.Start:v.End] != want.raw || v.Valid != want.valid {
			t.Fatalf("pair %d=%+v", i, v)
		}
	}
}
