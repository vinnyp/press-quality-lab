package gateway

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

func listener(t *testing.T) *Listener {
	t.Helper()
	l, err := Listen("", Config{Token: "synthetic_current", BuildID: "build_a", Version: 1, FrameBytes: 1024, AcceptTimeout: 40 * time.Millisecond, HelloTimeout: 40 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	return l
}
func helper(t *testing.T, l *Listener, hello *gatewaywire.Hello) net.Conn {
	t.Helper()
	c, err := net.Dial("unix", l.Path())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeConnection(t, c) })
	if hello != nil {
		if err := gatewaywire.WriteHello(c, *hello, 1024); err != nil {
			t.Fatal(err)
		}
	}
	return c
}
func TestLaunchFaults(t *testing.T) {
	for _, name := range []string{"no_connection", "no_hello", "slow_hello", "exit_before_hello", "wrong_token", "wrong_build", "wrong_version", "exit_after_hello", "second_connection", "stale_connection"} {
		t.Run(name, func(t *testing.T) {
			l := listener(t)
			h := gatewaywire.Hello{Token: "synthetic_current", BuildID: "build_a", Version: 1}
			want := ""
			var peer net.Conn
			var delayed <-chan error
			switch name {
			case "no_connection":
				want = "accept"
			case "no_hello":
				helper(t, l, nil)
				want = "hello"
			case "slow_hello":
				peer = helper(t, l, nil)
				done := make(chan error, 1)
				delayed = done
				go func() { time.Sleep(120 * time.Millisecond); done <- gatewaywire.WriteHello(peer, h, 1024) }()
				want = "hello"
			case "exit_before_hello":
				c := helper(t, l, nil)
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
				want = "hello"
			case "wrong_token":
				h.Token = "synthetic_old"
				helper(t, l, &h)
				want = "token"
			case "wrong_build":
				h.BuildID = "build_b"
				helper(t, l, &h)
				want = "build"
			case "wrong_version":
				h.Version = 2
				helper(t, l, &h)
				want = "version"
			default:
				peer = helper(t, l, &h)
			}
			started := time.Now()
			c, err := l.Accept()
			elapsed := time.Since(started)
			if delayed != nil {
				if writeErr := <-delayed; writeErr != nil {
					t.Logf("late hello refused: %v", writeErr)
				}
			}
			if want != "" {
				var launch *LaunchError
				if !errors.As(err, &launch) || launch.Step != want {
					t.Fatalf("want launch %s, got %v", want, err)
				}
				if name == "no_connection" || name == "no_hello" || name == "slow_hello" {
					ceiling := 500 * time.Millisecond
					if raceEnabled {
						ceiling = 2500 * time.Millisecond // 5 times, for -race on slow CI
					}
					if elapsed > ceiling {
						t.Fatalf("launch bound exceeded: %v", elapsed)
					}
				}
				journal := l.Journal()
				if name == "no_connection" {
					if len(journal) != 0 {
						t.Fatalf("unexpected connections: %+v", journal)
					}
				} else {
					if len(journal) != 1 || journal[0].Order != 1 || journal[0].ConnectionID != "connection_1" || journal[0].Outcome != "refused_"+want {
						t.Fatalf("refusal journal: %+v", journal)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer closeConnection(t, c)
			if name == "exit_after_hello" {
				if err := peer.Close(); err != nil {
					t.Fatal(err)
				}
				if err := c.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				var b [1]byte
				if _, err := c.Read(b[:]); !errors.Is(err, io.EOF) {
					t.Fatalf("want EOF, got %v", err)
				}
				return
			}
			if name == "stale_connection" {
				h.Token = "synthetic_old"
			}
			helper(t, l, &h)
			_, err = l.Accept()
			journal := l.Journal()
			if len(journal) != 2 || journal[0].Order != 1 || journal[1].Order != 2 || journal[0].ConnectionID == journal[1].ConnectionID {
				t.Fatalf("journal: %+v", journal)
			}
			if name == "stale_connection" {
				var launch *LaunchError
				if !errors.As(err, &launch) || launch.Step != "token" || journal[1].Outcome != "refused_token" {
					t.Fatalf("stale: %v %+v", err, journal)
				}
				if _, err := peer.Write([]byte("unchanged")); err != nil {
					t.Fatal(err)
				}
				if err := c.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
					t.Fatal(err)
				}
				got := make([]byte, 9)
				if _, err := io.ReadFull(c, got); err != nil || string(got) != "unchanged" {
					t.Fatalf("current trial changed: %q %v", got, err)
				}
			} else {
				var harness *HarnessError
				if !errors.As(err, &harness) || journal[1].Outcome != "reconnect" {
					t.Fatalf("reconnect: %v %+v", err, journal)
				}
			}
		})
	}
}

func TestPrivateDirectory(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	l := listener(t)
	if filepath.Dir(l.Directory()) != "/tmp" {
		t.Fatalf("socket directory parent = %s", filepath.Dir(l.Directory()))
	}
	info, err := os.Stat(l.Directory())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
}

func closeConnection(t *testing.T, c net.Conn) {
	t.Helper()
	if err := c.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Error(err)
	}
}

func TestListenRequiresToken(t *testing.T) {
	control := listener(t).config
	control.Token = ""
	l, err := Listen("", control)
	if l != nil {
		if closeErr := l.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "token required") {
		t.Fatalf("empty token: %v", err)
	}
}

func TestAcceptUntilRefusedHello(t *testing.T) {
	for _, name := range []string{"wrong_token", "other_trial_token", "wrong_build"} {
		t.Run(name, func(t *testing.T) {
			l := listener(t)
			good := gatewaywire.Hello{Token: "synthetic_current", BuildID: "build_a", Version: 1}
			bad := good
			want := "token"
			switch name {
			case "wrong_token":
				bad.Token = "synthetic_unknown"
			case "other_trial_token":
				bad.Token = "synthetic_other_trial"
			case "wrong_build":
				bad.BuildID = "build_b"
				want = "build"
			}
			helper(t, l, &bad)
			peer := helper(t, l, &good)
			var refusals []string
			c, err := l.AcceptUntil(time.Now().Add(time.Second), func(err error) {
				var launch *LaunchError
				if !errors.As(err, &launch) {
					t.Fatalf("refusal: %v", err)
				}
				refusals = append(refusals, launch.Step)
			})
			if err != nil {
				t.Fatalf("real helper not accepted after %s: %v", name, err)
			}
			defer closeConnection(t, c)
			if len(refusals) != 1 || refusals[0] != want {
				t.Fatalf("refusals = %v, want [%s]", refusals, want)
			}
			if err := peer.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := peer.Write([]byte("ok")); err != nil {
				t.Fatal(err)
			}
			b := make([]byte, 2)
			if _, err := io.ReadFull(c, b); err != nil || string(b) != "ok" {
				t.Fatalf("helper stream = %q, %v", b, err)
			}
			files, err := os.ReadDir(l.Directory())
			if err != nil || len(files) != 1 || files[0].Name() != "helper.sock" {
				t.Fatalf("refusal created store file: %v, %v", files, err)
			}
		})
	}
}

func TestAcceptUntilSingleDeadline(t *testing.T) {
	l := listener(t)
	l.config.HelloTimeout = time.Second
	started := time.Now()
	done := make(chan error, 1)
	go func() { _, err := l.AcceptUntil(started.Add(time.Second), nil); done <- err }()
	time.Sleep(700 * time.Millisecond)
	helper(t, l, nil)
	err := <-done
	var launch *LaunchError
	if !errors.As(err, &launch) || launch.Step != "hello" {
		t.Fatalf("hello bound: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 1400*time.Millisecond {
		t.Fatalf("accept and hello bounds stacked: %v", elapsed)
	}
}
