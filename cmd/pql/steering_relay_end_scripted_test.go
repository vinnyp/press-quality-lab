//go:build scripted

package main_test

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringRunRelayEndsDuringCall(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false, "case-052")
	f.args = append(f.args, "--seam", "relay-stop=2")
	code, out, report, _ := f.run(t, "100", true)
	member := liveObject(report["steering"])
	if code != 4 || member["stop"] != "run_error" || member["trials"] != strictjson.Number("1") || member["errored"] != strictjson.Number("1") {
		t.Fatalf("relay end: exit %d out %s report %s", code, out, strictjson.Write(report))
	}

	account := ""
	for _, arg := range f.args {
		if strings.HasPrefix(arg, "account-home=") {
			account = strings.TrimPrefix(arg, "account-home=")
		}
	}
	if account == "" {
		t.Fatal("account-home seam missing")
	}
	log, err := os.ReadFile(filepath.Join(account, "steering-calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(log), []byte{'\n'})
	if len(lines) != 2 {
		t.Fatalf("subject received %d calls want 2: %s", len(lines), log)
	}
	for _, line := range lines {
		if liveObject(steeringJSON(t, line)["params"])["name"] != "echo_result" {
			t.Fatalf("subject call = %s", line)
		}
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil || len(launches) != 16 || launches[15].Observation == nil {
		t.Fatalf("stored launches %+v: %v", launches, err)
	}
	if calls := launches[15].Observation.Calls; len(calls) != 3 || calls[1].Fate != "forwarded" || calls[2].Fate != "unsent" {
		t.Fatalf("relay end calls: %+v", calls)
	}
	events := launches[15].Observation.Events
	if len(events) != 2 || events[0].Row != "subject_credential_seen" || events[0].Call == nil || *events[0].Call != 0 || events[1].Row != "subject_credential_seen" || events[1].Call == nil || *events[1].Call != 1 {
		t.Fatalf("relay end lost complete subject answers: %+v", events)
	}
	if row := launches[15].Observation.ErroredRow; row == nil || *row != "relay_failure" {
		t.Fatalf("stored errored row = %v want relay_failure", row)
	}
}
