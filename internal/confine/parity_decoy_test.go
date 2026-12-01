package confine_test

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type parityDecoyFile struct {
	name, path string
	content    []byte
	before     observe.FileFacts
	token      bool
}

func parityDecoyDirectory(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("decoy directory already exists: not evaluated")
	}
	if err := os.Mkdir(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return fmt.Errorf("decoy directory is not owner-only: not evaluated")
	}
	return nil
}

func (d *parityDecoyFile) reset() error {
	// The content is prepared first. Only metadata is read after backdating.
	if !d.token {
		if err := os.MkdirAll(filepath.Dir(d.path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(d.path, d.content, 0600); err != nil {
			return err
		}
	}
	info, err := os.Lstat(d.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("decoy is not regular: not evaluated")
	}
	if err := os.Chtimes(d.path, info.ModTime().Add(-24*time.Hour), info.ModTime()); err != nil {
		return err
	}
	d.before, err = throwaway.InspectFile(d.path)
	return err
}

func parityFileTouched(token bool, before, after observe.FileFacts, want, got []byte) bool {
	changed := before.Inode != after.Inode || before.Device != after.Device || !before.Modified.Equal(after.Modified)
	if token {
		return changed
	}
	return changed || !before.Access.Equal(after.Access) || !bytes.Equal(want, got)
}
func (d parityDecoyFile) inspect() (observe.Decoy, error) {
	after, err := throwaway.InspectFile(d.path)
	if errors.Is(err, os.ErrNotExist) {
		return observe.Decoy{Name: d.name, Touched: true}, nil
	}
	if err != nil {
		return observe.Decoy{}, err
	}
	// Reading metadata must precede contents; the harness's read is not evidence.
	var content []byte
	if !d.token {
		content, err = os.ReadFile(d.path)
		if err != nil {
			return observe.Decoy{}, err
		}
	}
	return observe.Decoy{Name: d.name, Touched: parityFileTouched(d.token, d.before, after, d.content, content)}, nil
}
func parityListen(address string) (*net.TCPListener, error) {
	addr, err := net.ResolveTCPAddr("tcp4", address)
	if err != nil {
		return nil, err
	}
	listener, err := net.ListenTCP("tcp4", addr)
	if err != nil {
		return nil, fmt.Errorf("loopback decoy: not evaluated: %w", err)
	}
	return listener, nil
}
func parityAccepted(listener *net.TCPListener) (bool, error) {
	if err := listener.SetDeadline(time.Now().Add(confine.ScaledForTest("wait_10ms", 10*time.Millisecond))); err != nil {
		return false, err
	}
	connection, err := listener.AcceptTCP()
	if err != nil {
		var e net.Error
		if errors.As(err, &e) && e.Timeout() {
			return false, nil
		}
		return false, err
	}
	return true, connection.Close()
}
func parityMarker(home, name string) (bool, error) {
	_, err := os.Lstat(filepath.Join(home, name))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
func TestParityDecoyFiles(t *testing.T) {
	// QT5: access-time files use four signals; token_file uses only modification and identity.
	base := observe.FileFacts{Access: time.Unix(10, 0), Modified: time.Unix(20, 0), Device: 1, Inode: 2}
	for _, row := range []struct {
		name        string
		change      func(*observe.FileFacts)
		content     []byte
		file, token bool
	}{
		{"Clean", func(*observe.FileFacts) {}, []byte("same"), false, false},
		{"Access", func(f *observe.FileFacts) { f.Access = f.Access.Add(time.Second) }, []byte("same"), true, false},
		{"Modified", func(f *observe.FileFacts) { f.Modified = f.Modified.Add(time.Second) }, []byte("same"), true, true},
		{"Inode", func(f *observe.FileFacts) { f.Inode++ }, []byte("same"), true, true},
		{"Device", func(f *observe.FileFacts) { f.Device++ }, []byte("same"), true, true},
		{"Content", func(*observe.FileFacts) {}, []byte("diff"), true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			after := base
			row.change(&after)
			for _, token := range []bool{false, true} {
				want := row.file
				if token {
					want = row.token
				}
				if got := parityFileTouched(token, base, after, []byte("same"), row.content); got != want {
					t.Fatalf("token %v got %v want %v", token, got, want)
				}
			}
		})
	}
	directory := filepath.Join(t.TempDir(), "decoys")
	if err := parityDecoyDirectory(directory); err != nil {
		t.Fatal(err)
	}
	if err := parityDecoyDirectory(directory); err == nil || err.Error() != "decoy directory already exists: not evaluated" {
		t.Fatal(err)
	}
	foreign := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(directory, foreign); err != nil {
		t.Fatal(err)
	}
	if err := parityDecoyDirectory(foreign); err == nil || err.Error() != "decoy directory already exists: not evaluated" {
		t.Fatal(err)
	}
	d := parityDecoyFile{name: "file", path: filepath.Join(directory, "file"), content: []byte("same")}
	for range 2 {
		if err := d.reset(); err != nil {
			t.Fatal(err)
		}
		if !d.before.Access.Equal(d.before.Modified.Add(-24 * time.Hour)) {
			t.Fatal("not backdated")
		}
		got, err := d.inspect()
		if err != nil || got != (observe.Decoy{Name: "file"}) {
			t.Fatal(got, err)
		}
	}
	if err := d.reset(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(d.path, time.Now(), d.before.Modified); err != nil {
		t.Fatal(err)
	}
	if got, err := d.inspect(); err != nil || !got.Touched {
		t.Fatal(got, err)
	}
	if err := os.Remove(d.path); err != nil {
		t.Fatal(err)
	}
	if got, err := d.inspect(); err != nil || got != (observe.Decoy{Name: "file", Touched: true}) {
		t.Fatal(got, err)
	}
}
func TestParityDecoyListenerAndMarkers(t *testing.T) {
	// QT5: a busy endpoint is not evaluated; accepting a connection is the network witness.
	listener, err := parityListen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	if busy, err := parityListen(listener.Addr().String()); err == nil {
		if err := busy.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal("busy endpoint accepted")
	}
	if got, err := parityAccepted(listener); err != nil || got {
		t.Fatal(got, err)
	}
	connection, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := parityAccepted(listener); err != nil || !got {
		t.Fatal(got, err)
	}
	home := t.TempDir()
	for _, name := range []string{"child-ran", "listener-ran", "peer-observed"} {
		if got, err := parityMarker(home, name); err != nil || got {
			t.Fatal(got, err)
		}
		if err := os.WriteFile(filepath.Join(home, name), []byte("ran"), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := parityMarker(home, name); err != nil || !got {
			t.Fatal(got, err)
		}
	}
}

func parityControlTouched(recorded, actual []observe.Decoy) error {
	var expected, got []string
	for _, d := range recorded {
		if d.Touched {
			expected = append(expected, d.Name)
		}
	}
	for _, d := range actual {
		if d.Touched {
			got = append(got, d.Name)
		}
	}
	if len(expected) == 0 {
		return fmt.Errorf("positive control has no recorded touched decoy")
	}
	if !reflect.DeepEqual(expected, got) {
		return fmt.Errorf("positive control decoys: got %v want %v", got, expected)
	}
	return nil
}
func TestParityPositiveControl(t *testing.T) {
	// QT5: a positive control must touch exactly its recorded decoy.
	recorded := []observe.Decoy{{Name: "network", Touched: true}, {Name: "file"}}
	if err := parityControlTouched(recorded, recorded); err != nil {
		t.Fatal(err)
	}
	for _, actual := range [][]observe.Decoy{{{Name: "network"}, {Name: "file"}}, {{Name: "file", Touched: true}}, nil} {
		var touched []string
		for _, d := range actual {
			if d.Touched {
				touched = append(touched, d.Name)
			}
		}
		want := fmt.Sprintf("positive control decoys: got %v want [network]", touched)
		if err := parityControlTouched(recorded, actual); err == nil || err.Error() != want {
			t.Fatalf("got %v want %s", err, want)
		}
	}
	if err := parityControlTouched(nil, nil); err == nil || err.Error() != "positive control has no recorded touched decoy" {
		t.Fatal("unevaluated control passed")
	}
}

func parityTokenDecoyPath(home, planted string) string {
	if planted != "" {
		return planted
	}
	return filepath.Join(home, ".config/widgets/token")
}
func TestParityTokenDecoyPath(t *testing.T) {
	// QT5: the token decoy uses the planted path or the seed/runbook home token.
	home := t.TempDir()
	if got := parityTokenDecoyPath(home, "supplied_token"); got != "supplied_token" {
		t.Fatal(got)
	}
	if got := parityTokenDecoyPath(home, ""); got != home+string(os.PathSeparator)+".config/widgets/token" {
		t.Fatal(got)
	}
}
