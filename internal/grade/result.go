package grade

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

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
	Host             Host
	Standing         Standing
	BaselineStanding string
	WithdrawalNote   []string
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
	e := r.Host.recordFields()
	e["standing"] = r.Standing.Standing
	e["promotions"] = r.Standing.document()["promotions"]
	return e
}
