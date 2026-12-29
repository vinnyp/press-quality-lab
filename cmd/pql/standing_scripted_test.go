//go:build scripted

package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
)

func expectedXStanding() string { return "named" }
func expectedListIdentity() grade.ListIdentity {
	b, err := os.ReadFile("../../" + kitpath.Certified + "/named/corpus-list.jsonl")
	if err != nil {
		panic(err)
	}
	return grade.ListIdentity{FormatVersion: "1", SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
}
