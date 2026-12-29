package ruleset

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Document is the rules identity shared by all result surfaces (QR20).
func (r Result) Document() strictjson.Object {
	var approved, reason any
	if r.Name != nil {
		approved = *r.Name
	}
	if r.Reason != nil {
		reason = *r.Reason
	}
	spec := func(s Specification) strictjson.Object {
		return strictjson.Object{"version": s.Version, "digest": s.Digest}
	}
	return strictjson.Object{"approved": approved, "reason": reason, "commit": r.Commit, "judge": spec(r.Judge), "conformance": spec(r.Conformance), "steering": spec(r.Steering)}
}
