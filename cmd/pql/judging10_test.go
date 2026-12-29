//go:build !judge_1_1

package main

import "testing"

func TestJudgeSelectedVersion(t *testing.T) { checkJudgeVersion(t, "1.0") }
