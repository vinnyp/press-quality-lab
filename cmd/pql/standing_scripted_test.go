//go:build scripted

package main

import "github.com/vinnyp/press-quality-lab/internal/grade"

func expectedXStanding() string { return "named" }
func expectedListIdentity() grade.ListIdentity {
	return grade.ListIdentity{FormatVersion: "1", SHA256: "0bed6d81973f248586341762f105f4a2604aaee9f7ca9db6d4031b26a3538f16"}
}
