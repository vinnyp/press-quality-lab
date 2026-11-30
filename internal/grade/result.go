package grade

// Standing is the grade-time QR3 decision, ready for record publication.
type Standing struct {
	Standing     string         `json:"standing"`
	List         ListIdentity   `json:"list"`
	BinaryCommit string         `json:"binary_commit"`
	Promotions   []PromotionRef `json:"promotions"`
	Cause        *string        `json:"cause"`
}

// Result retains system and gate facts without changing the stored record format.
type Result struct {
	Host     Host
	Standing Standing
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
