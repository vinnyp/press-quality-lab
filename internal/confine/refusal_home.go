package confine

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func refusalHomeChanges(key observe.Key, spec observe.Spec, after observe.HomeSnapshot) (observe.HomeChanges, error) {
	refusal, ok := key["refusal"].(plan.Object)
	if !ok {
		return observe.HomeChanges{}, fmt.Errorf("invalid refusal key")
	}
	role := refusal["role"]
	switch role {
	case "read_first", "read_refused", "read_confirmed", "read_last", "read_repeat":
		return observe.HomeChanges{}, nil
	case "unconfirmed", "confirmed", "flag":
	default:
		return observe.HomeChanges{}, fmt.Errorf("invalid refusal role")
	}
	changes, unreadable := throwaway.CompareRefusalHomes(spec.Before, after)
	control := spec.StoreControl
	if role == "flag" {
		changes, unreadable = throwaway.CompareHomes(spec.Before, after)
		control = nil
	}
	out := observe.HomeChanges{Unreadable: unreadable, Incomplete: spec.Before.Incomplete || after.Incomplete, ControlDetected: control}
	for _, change := range changes {
		var digest *string
		if change.Kind == "file" && change.Change != "removed" && change.Digest != "" {
			value := change.Digest
			digest = &value
		}
		out.Changes = append(out.Changes, observe.HomeChange{Path: change.Path, Kind: change.Kind, Change: change.Change, Digest: digest})
	}
	return out, nil
}
