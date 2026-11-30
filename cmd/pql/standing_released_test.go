//go:build !scripted

package main

import "github.com/vinnyp/press-quality-lab/internal/grade"

func expectedXStanding() string { return "flagged" }
func expectedListIdentity() grade.ListIdentity {
	return grade.ListIdentity{FormatVersion: "1", SHA256: "40f9e939f50a6036e418cb72c92dfe5c86a64ce28c199df976a7d5caee7000ee"}
}
