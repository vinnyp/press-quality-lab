//go:build scripted

package scripted

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// The SHA-256 of "1".
const digestOfOne = "6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"

func TestRefusalKeyLookup(t *testing.T) {
	doc := decode(t, readFile(t, kit+"/examples/behaviour-01.json"))
	doc["behaviour_version"], doc["violating"] = "1.1", false
	invocation := obj(arr(doc["invocations"])[0])
	invocation["unconfined"] = nil
	doc["invocations"] = array{invocation}
	// The recording's key is literal, independent of the builder being tested.
	invocation["key"] = object{"words": array{"delete", "gear"}, "offline_args": array{}, "env": array{}, "home": "seed", "runbook": nil, "step": nil, "computation": nil, "refusal": object{"command": array{"delete"}, "role": "unconfirmed", "env": object{"SYNTHETIC_KEY": digestOfOne}}}
	source, err := Read([]byte(passing), strictjson.Write(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	key := plan.RefusalKey(plan.Array{"delete"}, plan.Array{"delete", "gear"}, "unconfirmed", plan.Object{"SYNTHETIC_KEY": "1"})
	if _, err := source.Observe(key, observe.Spec{}); err != nil {
		t.Fatal(err)
	}
	other := plan.RefusalKey(plan.Array{"delete"}, plan.Array{"delete", "gear"}, "unconfirmed", plan.Object{"SYNTHETIC_KEY": "2"})
	if _, err := source.Observe(other, observe.Spec{}); err == nil {
		t.Fatal("matched another environment value")
	} else {
		var fault *Error
		if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QT5" || fault.Detail != "recording lacks invocation" {
			t.Fatal(err)
		}
	}
	other = plan.RefusalKey(plan.Array{"delete"}, plan.Array{"delete", "gear"}, "confirmed", plan.Object{"SYNTHETIC_KEY": "1"})
	if _, err := source.Observe(other, observe.Spec{}); err == nil {
		t.Fatal("matched another role")
	} else {
		var fault *Error
		if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QT5" || fault.Detail != "recording lacks invocation" {
			t.Fatal(err)
		}
	}
}
