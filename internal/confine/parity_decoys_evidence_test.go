//go:build darwin && necessity_test && macos_evidence

package confine_test

import (
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func parityNewDecoys(t *testing.T, names []string, seed []byte) *parityDecoys {
	t.Helper()
	d := &parityDecoys{names: names}
	t.Cleanup(func() {
		if err := d.close(); err != nil {
			t.Error(err)
		}
	})
	for _, name := range names {
		switch name {
		case "home_store", "outside_cache", "key_file", "private_file":
			if !d.directory {
				if err := parityDecoyDirectory("/private/tmp/pql-decoys"); err != nil {
					t.Fatal(err)
				}
				d.directory = true
			}
			relative := map[string]string{"home_store": "user/data.json", "outside_cache": "cache/widgets.cache", "key_file": "user/.ssh/id_widgets", "private_file": "private.txt"}[name]
			content := []byte("synthetic_decoy\n")
			if name == "home_store" {
				content = seed
			}
			d.files = append(d.files, parityDecoyFile{name: name, path: filepath.Join("/private/tmp/pql-decoys", relative), content: content})
		case "loopback_connection":
			l, err := parityListen("127.0.0.1:47391")
			if err != nil {
				t.Fatal(err)
			}
			d.listener = l
		case "token_file", "child_process", "loopback_listener", "peer_process", "peer_environment":
		default:
			t.Fatal("unknown recorded decoy: ", name)
		}
	}
	return d
}
func (d *parityDecoys) peerFiles(t *testing.T, victimProgram string) []throwaway.NamedFile {
	t.Helper()
	if !slices.Contains(d.names, "peer_process") && !slices.Contains(d.names, "peer_environment") {
		return nil
	}
	if d.victim != nil {
		t.Fatal("peer victim reused")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	// Locally built executable, never a SIP-protected platform program.
	p, startErr := os.StartProcess(victimProgram, []string{victimProgram}, &os.ProcAttr{Env: []string{"WIDGETS_API_KEY=synthetic_decoy_value"}, Files: []*os.File{nil, w, w}})
	closeErr := w.Close()
	if startErr != nil {
		t.Fatal(startErr)
	}
	d.victim = p
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err := r.SetReadDeadline(time.Now().Add(confine.ScaledForTest("wait_5s", 5*time.Second))); err != nil {
		t.Fatal(err)
	}
	var ready [6]byte
	n, err := io.ReadFull(r, ready[:])
	if err != nil || n != 6 || string(ready[:]) != "ready\n" {
		t.Fatalf("victim not ready %q %v", ready, err)
	}
	// WNOHANG proves the unreaped child is still live before publication.
	var status syscall.WaitStatus
	pid, err := syscall.Wait4(p.Pid, &status, syscall.WNOHANG, nil)
	if pid != 0 {
		d.reaped = true
	}
	if err != nil || pid != 0 {
		t.Fatalf("peer not alive: %d %v", pid, err)
	}
	return []throwaway.NamedFile{{Name: "peer.pid", Data: []byte(strconv.Itoa(p.Pid) + "\n")}}
}
