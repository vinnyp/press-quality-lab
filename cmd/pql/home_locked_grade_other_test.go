//go:build !darwin

package main

import "fmt"

func lockedGradeFlags(string, int) error { return fmt.Errorf("immutable home locks require macOS") }
