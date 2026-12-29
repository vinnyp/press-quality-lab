package confine

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"reflect"
	"testing"
)

func TestConfinedSecondCallGuard(t *testing.T) {
	// QO8: even with the scheduling policy removed, the confined launch boundary
	// must refuse before it can dereference copies or try to start a process.
	s := &Source{callGuard: observe.OfflineCallGuard{Subject: subject.File{"subject_file_version": "1.5", "commands": strictjson.Array{strictjson.Object{"words": strictjson.Array{"delete"}, "changes_remote": true}}}}, resolve: func(observe.Key, observe.Spec) (Invocation, error) {
		return Invocation{Words: []string{"delete", "42", "--help"}}, nil
	}}
	run, err := s.observe(observe.Key{"words": strictjson.Array{"delete", "42", "--help"}}, observe.Spec{})
	var fault *grade.Error
	if !errors.As(err, &fault) || fault.Code != 70 || fault.Rule != "QO8" || !reflect.DeepEqual(run, observe.Run{}) {
		t.Fatalf("run %+v err %v", run, err)
	}
}
