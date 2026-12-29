package throwaway

import (
	"path/filepath"
	"testing"
)

func TestOfflineHomeSocketPathLength(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	collection, err := w.Child()
	if err != nil {
		t.Fatal(err)
	}
	home, err := collection.Child()
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range []*Workspace{collection, home} {
		if len(filepath.Base(child.Path())) > 14 {
			t.Fatalf("child name too long: %q", filepath.Base(child.Path()))
		}
	}
	// Model the complete offline layout under Linux's usual /tmp, independent
	// of this host's test-directory prefix (which is much longer on macOS).
	socket := filepath.Join("/tmp", filepath.Base(w.Path()), filepath.Base(collection.Path()), filepath.Base(home.Path()), "home", ".pql-tmp", "subject.sock")
	if len(socket) >= 108 {
		t.Fatalf("Unix socket path has %d bytes: %s", len(socket), socket)
	}
}
