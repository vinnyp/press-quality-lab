//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

func TestSteeringWalkingControls(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("process controls run with the full corpus")
	}
	t.Setenv("PQL_STEERING_CORPUS_COPIES", "")
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(steeringKit)); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "cases", "case-001")
	if err := steeringWalkCase(t, engine, binary, source); err != nil {
		t.Fatal("clean case must pass before planting mismatch:", err)
	}
	if err := ratchet(true, nil); err == nil || !strings.Contains(err.Error(), "pending case passed") {
		t.Fatal("passing pending case accepted", err)
	}
	path := filepath.Join(source, "case.json")
	c := u19Read(t, path)
	object(object(list(c["steps"])[0])["expect"])["exit_code"] = json.Number("3")
	steeringWrite(t, path, c)
	err := steeringWalkCase(t, engine, binary, source)
	if err == nil || !strings.Contains(err.Error(), "step 1 exit_code differs: expected 3; got 2") {
		t.Fatal("planted expect mismatch was not named:", err)
	}
	t.Log(err)
	if err := ratchet(false, err); err == nil || !strings.Contains(err.Error(), "required case failed") {
		t.Fatal("unlisted failure accepted", err)
	}
	if err := ratchet(true, err); err != nil {
		t.Fatal("pending failure refused", err)
	}
}

func TestSteeringApprovalPreservesRecovery(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("process controls run with the full corpus")
	}
	t.Setenv("PQL_STEERING_CORPUS_COPIES", "")
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	source := filepath.Join(steeringKit, "cases", "case-078")
	c := u19Read(t, filepath.Join(source, "case.json"))
	results := steeringExecute(t, engine, binary, source, c, true)
	expected := object(object(object(list(c["steps"])[0])["expect"])["report"])["steering"]
	actual := object(results[0]["report"])["steering"]
	if err := steeringDifference("report.steering", expected, actual); err != nil {
		t.Fatal("approval consumed recovery inputs:", err)
	}
}

func TestSteeringCollectorClock(t *testing.T) {
	if os.Getenv("PQL_LIVE_CORPUS") != "1" {
		t.Skip("process controls run with the full corpus")
	}
	t.Setenv("PQL_STEERING_CORPUS_COPIES", "")
	engine := steeringBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	for _, id := range []string{"case-013", "case-018", "case-078"} {
		t.Run(id, func(t *testing.T) {
			source := filepath.Join(steeringKit, "cases", id)
			c := u19Read(t, filepath.Join(source, "case.json"))
			steps := steeringExecute(t, engine, binary, source, c, true)
			found := false
			for path, value := range object(steps[0]["store"]) {
				doc := object(value)
				if id == "case-013" && strings.HasSuffix(path, "/frozen.json") {
					found = true
					if doc["recorded"] != steeringClock {
						t.Fatalf("collector frozen clock: got %v want %s", doc["recorded"], steeringClock)
					}
				}
				if id == "case-078" && strings.HasSuffix(path, "/1/observation.json") {
					found = true
					if doc["ended"] != steeringClock {
						t.Fatalf("collector recovery clock: got %v want %s", doc["ended"], steeringClock)
					}
				}
				if id == "case-018" && strings.HasSuffix(path, "/16/observation.json") {
					found = true
					if doc["started"] != steeringClock || doc["ended"] != steeringClock {
						t.Fatalf("collector trial clock: got %v, %v want %s", doc["started"], doc["ended"], steeringClock)
					}
				}
			}
			if !found {
				t.Fatal("collector clock artifact absent")
			}
		})
	}
}

func TestSteeringChildIdentity(t *testing.T) {
	for _, row := range []struct {
		name, current string
		lookupError   error
		called        bool
	}{
		{"same", "owned", nil, true},
		{"reused", "other", nil, false},
		{"gone", "", os.ErrNotExist, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			called := false
			err := steeringStopChild(steeringChild{pid: 7, start: "owned"}, func(pid int) (string, error) {
				if pid != 7 {
					t.Fatal("wrong identity lookup", pid)
				}
				return row.current, row.lookupError
			}, func(pid int) error {
				called = true
				if pid != 7 {
					t.Fatal("wrong process signaled", pid)
				}
				return nil
			})
			if err != nil || called != row.called {
				t.Fatalf("child cleanup: called=%t error=%v want called=%t", called, err, row.called)
			}
		})
	}
}
