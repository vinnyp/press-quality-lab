package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestSyncEnumerationBound(t *testing.T) {
	for _, row := range []struct {
		name         string
		pacing, want time.Duration
	}{
		{"unpaced", 0, 130 * time.Second},
		{"paced", time.Minute, 190 * time.Second},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := &liveCommandSource{config: relaywire.Config{Bounds: relaywire.Bounds{ExchangeNanoseconds: int64(120 * time.Second)}, PacingNanoseconds: int64(row.pacing)}}
			if got := s.enumerationBound(); got != row.want {
				t.Fatalf("wait %s want %s", got, row.want)
			}
		})
	}
}

func TestSyncCommandContext(t *testing.T) {
	sub := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}}}}
	pre := plan.Object{"family": "sync", "invocation": nil, "parameters": plan.Object{"command": plan.Array{"sync"}}}
	for _, row := range []struct {
		name string
		key  plan.Object
		want plan.Array
	}{
		{"run", plan.ProbeKey("sync", "run", plan.Array{"sync", "--all"}, 1), plan.Array{"sync"}},
		{"store", plan.ProbeKey("sync", "list", plan.Array{"list", "--local"}, 1), plan.Array{"list"}},
		{"enumeration", plan.EnumerationKey("before", 1), plan.Array{"sync"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := liveInvocationWords(sub, observe.Key(row.key), observe.Spec{Preimage: pre})
			if !reflect.DeepEqual(got, row.want) {
				t.Fatalf("command %v want %v", got, row.want)
			}
		})
	}
}

func TestSyncEnumerationIsNotSubject(t *testing.T) {
	if !liveInvocationSubject(observe.Key(plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1))) {
		t.Fatal("sync is a subject invocation")
	}
	if liveInvocationSubject(observe.Key(plan.EnumerationKey("before", 1))) {
		t.Fatal("engine enumeration would supply subject read proof")
	}
}
