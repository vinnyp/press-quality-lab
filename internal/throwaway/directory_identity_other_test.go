//go:build !darwin

package throwaway

import (
	"os"
	"reflect"
	"testing"
)

func protectReplacement(t *testing.T, path string) func() {
	t.Helper()
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		after, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before.Sys(), after.Sys()) {
			t.Errorf("replacement metadata changed: before %+v after %+v", before.Sys(), after.Sys())
		}
	}
}
