//go:build scripted

package caseassembly

import "testing"

// requireFixtureType fails at the fixture boundary when its decoded shape differs.
func requireFixtureType[T any](t testing.TB, value any) T {
	t.Helper()
	converted, ok := value.(T)
	if !ok {
		t.Fatalf("fixture has type %T; want %T", value, converted)
	}
	return converted
}
