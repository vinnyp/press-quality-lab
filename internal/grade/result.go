package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Standing retains the no-standing value and an unfinished collection's cause.
type Standing struct {
	Standing string  `json:"standing"`
	Cause    *string `json:"cause"`
}

// Result retains the immutable grade-time facts and compared baseline metadata.
type Result struct {
	Rules             *ruleset.Result
	Offline           strictjson.Object
	ForeignBaseline   string
	Listed            strictjson.Object
	recovery          store.Recovery
	Steering          strictjson.Object
	SteeringRequested bool
	statedPlan        strictjson.Object
	Live              strictjson.Object
	Mode              string
	Refusal           strictjson.Object
	GradeID           *string
	RecordingDigest   *string
	BaselineLane      string
	Host              Host
	Standing          Standing
	BaselineStanding  string
}

func (s Standing) document() strictjson.Object {
	var cause any
	if s.Cause != nil {
		cause = *s.Cause
	}
	return strictjson.Object{"standing": s.Standing, "cause": cause}
}
func (r Result) entryStanding() strictjson.Object {
	if r.Mode == "live" || r.Mode == "replay" {
		var gradeID, digest any
		if r.Mode == "live" {
			if r.GradeID != nil {
				gradeID = *r.GradeID
			}
			if r.RecordingDigest != nil {
				digest = *r.RecordingDigest
			}
		}
		return strictjson.Object{"standing": "none", "grade_id": gradeID, "recording_digest": digest}
	}
	e := r.Host.recordFields()
	e["standing"] = r.Standing.Standing
	e["promotions"] = strictjson.Array{}
	return e
}
