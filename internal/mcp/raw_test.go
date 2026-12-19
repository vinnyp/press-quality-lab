package mcp

import "testing"

// A truncated prefix that ends on a backslash inside a string never reports an
// end past the data, so slicing an exact-capacity prefix cannot read beyond it
// or panic.
func TestRawEndNeverExceedsData(t *testing.T) {
	text := "\"abcde\\"
	data := make([]byte, len(text))
	copy(data, text)
	data = data[:len(data):len(data)]
	if end := rawEnd(data, 0); end > len(data) {
		t.Fatalf("rawEnd = %d past len %d", end, len(data))
	}
	prefix := make([]byte, len(`{"a":"x\`))
	copy(prefix, `{"a":"x\`)
	if got := rawLeadingMembers(prefix); len(got) != 0 {
		t.Fatalf("members of a cut value = %v", got)
	}
}
