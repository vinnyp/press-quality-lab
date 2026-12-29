package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Standing is the grade-time QR3 decision, ready for record publication.
type Standing struct {
	Standing     string         `json:"standing"`
	List         ListIdentity   `json:"list"`
	BinaryCommit string         `json:"binary_commit"`
	Promotions   []PromotionRef `json:"promotions"`
	Cause        *string        `json:"cause"`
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
	WithdrawalNote    []string
}

// ListIdentity identifies the immutable named list used for this result.
type ListIdentity struct {
	FormatVersion string `json:"format_version"`
	SHA256        string `json:"sha256"`
}

// PromotionRef retains the evidence supporting a named release.
type PromotionRef struct {
	EvidenceSHA256 string `json:"evidence_sha256"`
	TestedCommit   string `json:"tested_commit"`
	Build          string `json:"build"`
	Arch           string `json:"arch"`
}

func (s Standing) document() strictjson.Object {
	refs := strictjson.Array{}
	for _, p := range s.Promotions {
		refs = append(refs, strictjson.Object{"evidence_sha256": p.EvidenceSHA256, "tested_commit": p.TestedCommit, "build": p.Build, "arch": p.Arch})
	}
	var cause any
	if s.Cause != nil {
		cause = *s.Cause
	}
	return strictjson.Object{"standing": s.Standing, "list": strictjson.Object{"format_version": s.List.FormatVersion, "sha256": s.List.SHA256}, "binary_commit": s.BinaryCommit, "promotions": refs, "cause": cause}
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
	e["promotions"] = r.Standing.document()["promotions"]
	return e
}
