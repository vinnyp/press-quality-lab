package unconfined

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestEnvironmentRealUID(t *testing.T) {
	env, err := Environment(Settings{Home: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("__CF_USER_TEXT_ENCODING=0x%X:0x0:0x0", os.Getuid())
	for _, entry := range env {
		if strings.HasPrefix(entry, "__CF_USER_TEXT_ENCODING=") {
			if entry != want {
				t.Fatalf("got %q want %q", entry, want)
			}
			return
		}
	}
	t.Fatal("encoding variable missing")
}
