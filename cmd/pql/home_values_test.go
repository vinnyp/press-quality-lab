package main

import "testing"

func homeTestValue[T any](t *testing.T, value any) T {
	t.Helper()
	result, ok := value.(T)
	if !ok {
		t.Fatalf("home fixture value has type %T, expected %T", value, result)
	}
	return result
}
