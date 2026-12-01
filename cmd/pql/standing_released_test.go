//go:build !scripted

package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"os"
)

func expectedXStanding() string { return "flagged" }
func expectedListIdentity() grade.ListIdentity {
	b, err := os.ReadFile("../../named/list.jsonl")
	if err != nil {
		panic(err)
	}
	return grade.ListIdentity{FormatVersion: "1", SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
}
