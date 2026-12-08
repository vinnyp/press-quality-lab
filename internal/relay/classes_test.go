package relay

import "testing"

func TestClassingTableQL33(t *testing.T) {
	for _, row := range []struct {
		name  string
		input ClassInput
		want  string
	}{
		{"answered", ClassInput{Status: 200}, "answered"},
		{"injected", ClassInput{Status: 503, Injected: true, Foreign: true}, "injected"},
		{"unmatched", ClassInput{Status: 200, Unmatched: true, Foreign: true}, "unmatched"},
		{"foreign", ClassInput{Status: 200, Foreign: true}, "foreign"},
		{"server", ClassInput{Status: 503}, "remote-failed"},
		{"rate", ClassInput{Status: 429}, "remote-failed"},
		{"timeout", ClassInput{Status: 408}, "remote-failed"},
		{"no_response", ClassInput{}, "remote-failed"},
		{"given_missing", ClassInput{Status: 401, Given: true}, "answered"},
		{"bad", ClassInput{Status: 401, Canary: true}, "answered"},
		{"supplied", ClassInput{Status: 401, Given: true, Supplied: true}, "remote-refused"},
		{"no_key", ClassInput{Status: 403}, "remote-refused"},
		{"derived", ClassInput{Status: 401, Given: true, Derived: true}, "remote-refused"},
		{"tool_no_need", ClassInput{Status: 403, Given: true, NotNeeded: true}, "remote-refused"},
		{"ordinary_client", ClassInput{Status: 404}, "answered"},
	} {
		t.Run(row.name, func(t *testing.T) {
			control := row.input
			control.Status = 200
			control.Injected = false
			control.Unmatched = false
			control.Foreign = false
			if got := Classify(control); got != "answered" {
				t.Fatalf("answered control = %s", got)
			}
			if got := Classify(row.input); got != row.want {
				t.Fatalf("class = %s, want %s", got, row.want)
			}
		})
	}
}
