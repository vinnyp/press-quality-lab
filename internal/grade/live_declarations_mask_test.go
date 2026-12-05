package grade

import (
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestLiveDeclarationsMasksAllCredentialValues(t *testing.T) {
	for _, row := range []struct {
		name, value string
		secret      bool
	}{
		{"short-secret", "aZ3", true}, {"not-secret", "reader", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Setenv("LIVE_MASK_KEY", row.value)
			s := subject.File{"subject_file_version": "1.1", "binary": "subject", "live": strictjson.Object{
				"base_url": strictjson.Object{"env": "BASE"}, "origin": "https://example.invalid", "base_path": "/",
				"cost_unit": "units", "credentials": strictjson.Array{strictjson.Object{"env": "LIVE_MASK_KEY", "secret": row.secret,
					"form": strictjson.Object{"prefix": "", "length": strictjson.Number("3"), "alphabet": "alnum"}}},
			}}
			masker := record.NewMasker(nil, nil)
			if _, err := liveDeclarations(Options{}, s, masker); err != nil {
				t.Fatal(err)
			}
			got := masker.Mask("value=" + row.value)
			if got != "value="+strings.Repeat("*", len(row.value)) {
				t.Fatalf("masked field: %q", got)
			}
		})
	}
}

func TestLiveDeclarationsMasksEnvironmentThreshold(t *testing.T) {
	for _, row := range []struct{ value, want string }{
		{"envvalue", "********"}, {"seven77", "seven77"},
	} {
		s := subject.File{"subject_file_version": "1.1", "binary": "subject", "live": strictjson.Object{
			"base_url": strictjson.Object{"env": "BASE"}, "origin": "https://example.invalid", "base_path": "/",
			"cost_unit": "units", "credentials": strictjson.Array{}, "env": strictjson.Object{"LIVE_SETTING": row.value},
		}}
		masker := record.NewMasker(nil, nil)
		if _, err := liveDeclarations(Options{}, s, masker); err != nil {
			t.Fatal(err)
		}
		if got := masker.Mask("value=" + row.value); got != "value="+row.want {
			t.Fatalf("masked field: %q", got)
		}
	}
}

func TestLiveDoesNotRegisterOfflineEnvironment(t *testing.T) {
	o, d, _ := frontFixture(t)
	d.Masker = record.NewMasker(nil, nil)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	s, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	const value = "offline-only-environment-value"
	s["offline"] = strictjson.Array{strictjson.Object{"applies_to": strictjson.Array{strictjson.Array{}}, "args": strictjson.Array{}, "env": strictjson.Object{"OFFLINE_SETTING": value}}}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	frontPlan(t, o, d)
	if d.Masker.Live() == nil {
		t.Fatal("live masker missing")
	}
	if got := d.Masker.Mask("setting=" + value); got != "setting="+value {
		t.Fatalf("offline env registered: %q", got)
	}
}
