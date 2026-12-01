package confine

import "time"

// Only package test code sets these values. Released engines keep unit scale.
var budgetScale = 1
var budgetKinds map[string]string

func scaled(name string, d time.Duration) time.Duration {
	if budgetKinds[name] == "scaled" {
		return d * time.Duration(budgetScale)
	}
	return d
}
