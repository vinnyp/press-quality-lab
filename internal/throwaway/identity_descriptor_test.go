package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
)

func workspaceIdentityDescriptor(t *testing.T, w *Workspace) *os.File {
	t.Helper()
	f := w.identityDirectory
	if f == nil {
		t.Fatal("workspace has no identity descriptor")
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(w.identity, info) {
		t.Fatalf("identity descriptor: %v", err)
	}
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETFD, 0)
	if errno != 0 || flags&syscall.FD_CLOEXEC == 0 {
		t.Fatalf("identity descriptor close-on-exec: flags %d, error %v", flags, errno)
	}
	return f
}

func closedIdentityDescriptor(t *testing.T, f *os.File) {
	t.Helper()
	if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("identity descriptor remains open: %v", err)
	}
}

func TestWorkspaceIdentityDescriptorLifetime(t *testing.T) {
	for _, kind := range []string{"Create", "Child", "FailedRemove", "MissingChild", "ParentRemove"} {
		t.Run(kind, func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			top := workspaceIdentityDescriptor(t, w)
			if kind == "Create" {
				if err := w.Remove(); err != nil {
					t.Fatal(err)
				}
				closedIdentityDescriptor(t, top)
				return
			}
			child, err := w.Child()
			if err != nil {
				t.Fatal(err)
			}
			held := workspaceIdentityDescriptor(t, child)
			switch kind {
			case "FailedRemove":
				original := child.Path() + "-original"
				if err := os.Rename(child.Path(), original); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(child.Path(), 0700); err != nil {
					t.Fatal(err)
				}
				if err := child.Remove(); !errors.Is(err, errHomeUnreadable) {
					t.Fatalf("replacement removal: %v", err)
				}
				if workspaceIdentityDescriptor(t, child) != held {
					t.Fatal("failed removal replaced identity descriptor")
				}
				if err := os.Remove(child.Path()); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(original, child.Path()); err != nil {
					t.Fatal(err)
				}
			case "MissingChild":
				if err := os.Remove(child.Path()); err != nil {
					t.Fatal(err)
				}
			case "ParentRemove":
				grandchild, err := child.Child()
				if err != nil {
					t.Fatal(err)
				}
				descendant := workspaceIdentityDescriptor(t, grandchild)
				temporary, err := child.temporaryDirectory()
				if err != nil {
					t.Fatal(err)
				}
				var temporaryDescriptor *os.File
				for registered := range child.children {
					if registered.Path() == temporary {
						temporaryDescriptor = workspaceIdentityDescriptor(t, registered)
					}
				}
				if temporaryDescriptor == nil {
					t.Fatal("temporary directory was not registered")
				}
				if err := w.Remove(); err != nil {
					t.Fatal(err)
				}
				closedIdentityDescriptor(t, top)
				closedIdentityDescriptor(t, held)
				closedIdentityDescriptor(t, descendant)
				closedIdentityDescriptor(t, temporaryDescriptor)
				return
			}
			if err := child.Remove(); err != nil {
				t.Fatal(err)
			}
			closedIdentityDescriptor(t, held)
			workspaceIdentityDescriptor(t, w)
			if len(w.children) != 0 {
				t.Fatal("removed child remains registered")
			}
		})
	}
}

func TestConcurrentChildrenReleaseIdentityDescriptors(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	const count = 24
	children := make([]*Workspace, count)
	failures := make([]error, count)
	var pending sync.WaitGroup
	for i := range children {
		pending.Go(func() { children[i], failures[i] = w.Child() })
	}
	pending.Wait()
	held := make([]*os.File, count)
	for i, child := range children {
		if failures[i] != nil {
			t.Fatal(failures[i])
		}
		if filepath.Dir(child.Path()) != w.Path() {
			t.Fatal("child outside workspace")
		}
		held[i] = workspaceIdentityDescriptor(t, child)
	}
	if len(w.children) != count {
		t.Fatalf("registered children: %d", len(w.children))
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, f := range held {
		closedIdentityDescriptor(t, f)
	}
}
