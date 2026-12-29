package plan

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QL9, QL12, QS14: version changes and offline-only declarations alter no
// checks, invocations, exclusions, omissions or live approval contents, apart
// from the digest of the subject file itself.
// QS15
// QL8 QL9: offline-only declarations change no live or replay check or invocation.
func TestVersion15LivePlanUnchanged(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			in := liveFixture(t, "case-190")
			in.Mode = mode
			in.Subject["subject_file_version"] = "1.4"
			before := mustLive(t, in)
			oldStatement, _ := statedFixture(t, before)
			delete(obj(oldStatement["digests"]), "subject_file")
			in.Subject["subject_file_version"] = "1.5"
			for _, value := range []any{nil, false, true} {
				for _, v := range arr(in.Subject["commands"]) {
					c := obj(v)
					delete(c, "changes_remote")
					if liveCommand(in.Subject, arr(c["words"]))["remote_effect"] == "writes" {
						c["changes_remote"] = true
					} else if value != nil {
						c["changes_remote"] = value
					}
					c["takes_arguments"] = true
				}
				in.Subject["config_paths"] = Array{"config/offline"}
				in.Subject["comment"] = "offline note"
				if _, err := subject.Parse(strictjson.Write(in.Subject)); err != nil {
					t.Fatal(err)
				}
				after := mustLive(t, in)
				if len(before.Checks) == 0 || !reflect.DeepEqual(before.Checks, after.Checks) || !reflect.DeepEqual(before.Runbooks, after.Runbooks) || !reflect.DeepEqual(before.Omitted, after.Omitted) || !reflect.DeepEqual(before.Exclusions, after.Exclusions) {
					t.Fatal("offline declarations changed the plan")
				}
				statement, _ := statedFixture(t, after)
				delete(obj(statement["digests"]), "subject_file")
				if !same(oldStatement, statement) {
					t.Fatal("offline declarations changed the approval statement")
				}
			}
		})
	}
}

// QL9: a plan cannot bypass the missing-live grade refusal.
func TestVersion15PlanNeedsLive(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			in := liveFixture(t, "case-190")
			in.Mode = mode
			in.Subject["subject_file_version"] = "1.5"
			mustLive(t, in)
			delete(in.Subject, "live")
			_, err := Build(in)
			fault, ok := err.(*Fault)
			if !ok || fault.Rule != "QL9" {
				t.Fatal(err)
			}
		})
	}
}
