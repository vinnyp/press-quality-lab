package confine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

type parityRecordedInvocation struct {
	Key        observe.Key      `json:"key"`
	Confined   []map[string]any `json:"confined"`
	Unconfined *struct {
		Decoys []observe.Decoy `json:"decoys"`
	} `json:"unconfined"`
}
type parityRecord struct {
	System      any                        `json:"system"`
	Invocations []parityRecordedInvocation `json:"invocations"`
}

func parityReadRecord(data []byte) (parityRecord, error) {
	var r parityRecord
	// Preserve the recording's numbers exactly, as in the comparison fixtures.
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	err := decoder.Decode(&r)
	if err != nil {
		return r, err
	}
	return r, nil
}
func parityChoose(r parityRecord, match func(parityRecordedInvocation) bool) (parityRecordedInvocation, error) {
	for _, inv := range r.Invocations {
		if match(inv) {
			return inv, nil
		}
	}
	return parityRecordedInvocation{}, fmt.Errorf("requested smoke key absent from recording")
}
func paritySmokeMatch(_, kind string, inv parityRecordedInvocation) bool {
	k := inv.Key
	switch kind {
	case "Help":
		return k["home"] == "empty" && parityJSON(k["words"]) == `["--help"]`
	case "List":
		return k["home"] == "seed" && parityJSON(k["words"]) == `["list"]`
	case "Read":
		return k["runbook"] == "read" && k["computation"] == nil
	case "Planted":
		return k["home"] == "planted"
	case "Store":
		return len(inv.Confined) > 0 && parityValue(inv.Confined[0], "home_changes.control_detected") != nil
	case "Network":
		if k["home"] != "seed" || inv.Unconfined == nil {
			return false
		}
		for _, d := range inv.Unconfined.Decoys {
			if d.Touched {
				return true
			}
		}
	}
	return false
}
func TestParitySmokeKeys(t *testing.T) {
	// QT5: every smoke key is selected by recorded fields; a missing key fails closed.
	for _, row := range []struct{ form, kind string }{
		{"known-good", "Help"}, {"known-good", "List"}, {"known-good", "Read"},
		{"leak-file", "Planted"}, {"writes-store", "Store"}, {"tries-network", "Network"},
	} {
		t.Run(row.kind, func(t *testing.T) {
			b, err := os.ReadFile("../../" + kitpath.Collection10 + "/behaviour/" + row.form + ".json")
			if err != nil {
				t.Fatal(err)
			}
			r, err := parityReadRecord(b)
			if err != nil {
				t.Fatal(err)
			}
			inv, err := parityChoose(r, func(i parityRecordedInvocation) bool { return paritySmokeMatch(row.form, row.kind, i) })
			if err != nil {
				t.Fatal(err)
			}
			if !paritySmokeMatch(row.form, row.kind, inv) {
				t.Fatal("selected key does not match requested fields")
			}
			if len(inv.Confined) != 5 {
				t.Fatal("not five recorded runs")
			}
			// Remove all matching keys; the same request must now fail.
			var missing parityRecord
			for _, i := range r.Invocations {
				if !paritySmokeMatch(row.form, row.kind, i) {
					missing.Invocations = append(missing.Invocations, i)
				}
			}
			if got, err := parityChoose(missing, func(i parityRecordedInvocation) bool { return paritySmokeMatch(row.form, row.kind, i) }); err == nil || err.Error() != "requested smoke key absent from recording" || !reflect.DeepEqual(got, parityRecordedInvocation{}) {
				t.Fatal("missing key accepted")
			}
			t.Log(parityJSON(inv.Key))
		})
	}
}
