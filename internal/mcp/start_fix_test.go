package mcp

import (
	"bufio"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type clockLauncher struct {
	launch   time.Time
	launches []time.Time
}

func (l *clockLauncher) StartInDirectory(path, directory string, args, env []string, files []*os.File) (*os.Process, error) {
	l.launch = time.Now()
	l.launches = append(l.launches, l.launch)
	return (unconfined.Launcher{}).StartInDirectory(path, directory, args, env, files)
}

func TestStartClock(t *testing.T) {
	for _, row := range []struct{ name, revision string }{{"Current", "2026-07-28"}, {"Legacy", "2025-11-25"}, {"Fallback", ""}, {"Restart", ""}} {
		t.Run(row.name, func(t *testing.T) {
			form := "known_good"
			if row.name == "Restart" {
				form = "mcp_exits_on_discover"
			}
			o := options(t, form)
			o.Revision = row.revision
			launcher := &clockLauncher{}
			o.Launcher = launcher
			if row.name == "Fallback" {
				o.Args = append(o.Args, "--mcp-revision", "legacy")
			}
			c := start(t, o)
			origin := c.activeStart
			if origin.After(launcher.launch) {
				t.Fatal("opening reset launch clock")
			}
			if row.name == "Restart" && (len(launcher.launches) != 2 || !origin.After(launcher.launches[0])) {
				t.Fatal("relaunch reused earlier start clock")
			}
			requireNames(t, c)
			if c.activeStart != origin {
				t.Fatal("listing reset start clock")
			}
		})
	}
}

func shellOptions(t *testing.T, script string) Options {
	t.Helper()
	o := options(t, "known_good")
	path := filepath.Join(t.TempDir(), "server")
	if err := testexecfile.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	copy, err := o.Workspace.StageLive(path, true, filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	o.Copy, o.Args, o.Revision = copy, nil, "2026-07-28"
	return o
}

func TestReadTimeoutEndsStart(t *testing.T) {
	for _, row := range []struct {
		name             string
		timeout, ceiling bool
	}{
		{"Timeout", true, false}, {"Ceiling", false, true}, {"Both", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
printf x
read teardown
`)
			c := start(t, o)
			samples := 0
			b := func(time.Duration) (Timing, error) {
				samples++
				if samples == 2 {
					// This byte proves the server read the call and is withholding its answer.
					if err := c.output.SetReadDeadline(time.Time{}); err != nil {
						return Timing{}, err
					}
					var ack [1]byte
					if _, err := io.ReadFull(c.output, ack[:]); err != nil {
						return Timing{}, err
					}
					if ack[0] != 'x' {
						t.Fatal("missing call acknowledgement")
					}
					return Timing{OverBudget: row.timeout, AtCeiling: row.ceiling}, nil
				}
				return Timing{}, nil
			}
			a, err := c.Call("hold", json.RawMessage(`{}`), b, nil)
			if err != nil || !a.Timeout || !c.ended {
				t.Fatalf("answer %+v ended %v err %v", a, c.ended, err)
			}
			if ended, err := throwaway.GroupEnded(c.proc.Pid); err != nil || !ended {
				t.Fatalf("group ended %v err %v", ended, err)
			}
			if a.EndReason.Timeout != row.timeout || a.EndReason.Ceiling != row.ceiling || a.EndReason.Crash || a.EndReason.Teardown {
				t.Fatalf("end observations %+v", a.EndReason)
			}
			if next := call(t, c, "hold", `{}`); !next.ServerEnded || next.EndReason != a.EndReason {
				t.Fatal(next)
			}
			tools, later, err := c.List()
			if err != nil || len(tools) != 0 || !later.ServerEnded || later.EndReason != a.EndReason {
				t.Fatalf("later listing %+v tools %v err %v", later, tools, err)
			}
		})
	}
}

func TestServerDirectory(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "Home"
		if explicit {
			name = "InvocationDirectory"
		}
		t.Run(name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "directory")
			o := shellOptions(t, `pwd > "$1"
read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read teardown
`)
			o.Args = []string{marker}
			var want string
			for _, entry := range o.Environment {
				if strings.HasPrefix(entry, "HOME=") {
					want = strings.TrimPrefix(entry, "HOME=")
				}
			}
			if explicit {
				o.Directory = filepath.Join(want, "invocation")
				if err := os.Mkdir(o.Directory, 0700); err != nil {
					t.Fatal(err)
				}
				want = o.Directory
			}
			start(t, o)
			want, err := filepath.EvalSymlinks(want)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(marker)
			if err != nil || strings.TrimSpace(string(got)) != want {
				t.Fatalf("server directory differs from invocation directory: %q err %v", got, err)
			}
		})
	}
}

func TestOpeningPinnedError(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{{"server/discover", "2026-07-28", `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"unsupported"}}`}})
	a, err := c.open()
	if err != nil || a.Kind != "rpc_error" || c.id != 1 {
		t.Fatalf("answer %+v id %d err %v", a, c.id, err)
	}
}

func TestOpeningUnknownFallback(t *testing.T) {
	c := wire(t, "", []wireStep{{"server/discover", "2026-07-28", `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"unsupported"}}`}, {"initialize", "2025-11-25", `{"jsonrpc":"2.0","id":2,"result":{"protocolVersion":"2099-01-01"}}`}})
	a, err := c.open()
	if err != nil || !a.Faulted {
		t.Fatalf("answer %+v err %v", a, err)
	}
}

func TestOpeningFaultNoFallback(t *testing.T) {
	for _, row := range []struct{ name, reply string }{
		{"Fault", "noise\n" + `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-11-25"}}`},
		{"Cut", `{"jsonrpc":"2.0","id":1,"result":{"content":"` + strings.Repeat("x", 1048576) + `"}}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "", []wireStep{{"server/discover", "2026-07-28", row.reply}})
			a, err := c.open()
			if err != nil || (!a.Faulted && !a.Cut) || c.id != 1 {
				t.Fatalf("answer %+v id %d err %v", a, c.id, err)
			}
		})
	}
}

func TestStartRefusals(t *testing.T) {
	// Every refusal changes only its named guard from this successful fixture.
	o := options(t, "known_good")
	positive := start(t, o)
	if err := positive.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Revision", "Environment", "Launcher", "Budget", "ChangedCopy"} {
		t.Run(name, func(t *testing.T) {
			bad := o
			want := "MCP launcher, environment and budget required"
			switch name {
			case "Revision":
				bad.Revision = "2099-01-01"
				want = "unsupported declared MCP revision"
			case "Environment":
				bad.Environment = nil
			case "Launcher":
				bad.Launcher = nil
			case "Budget":
				bad.Budget = nil
			case "ChangedCopy":
				if err := os.WriteFile(bad.Copy.Path, []byte("changed"), 0700); err != nil {
					t.Fatal(err)
				}
				want = "MCP executable copy changed"
			}
			c, a, err := Start(bad)
			if c != nil {
				if closeErr := c.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			}
			if name == "ChangedCopy" {
				if err != nil || !a.CopyChanged || a.Kind != "" {
					t.Fatalf("copy change observation %+v %v", a, err)
				}
				return
			}
			if err == nil || err.Error() != want || c != nil || a.Kind != "" {
				t.Fatalf("answer %+v client %v err %v want %s", a, c != nil, err, want)
			}
		})
	}
}

func TestOpeningLateDiscover(t *testing.T) {
	c := wire(t, "", []wireStep{
		{"server/discover", "2026-07-28", ""},
		{"initialize", "2025-11-25", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}` + "\n" + `{"jsonrpc":"2.0","id":2,"result":{"protocolVersion":"2025-11-25"}}`},
		{"notifications/initialized", "", ""},
	})
	initial := time.Now()
	c.startClock = initial
	samples := 0
	normal := budget(unconfined.Budget{Duration: 30 * time.Second}, nil)
	c.options.Budget = func(elapsed time.Duration) (Timing, error) {
		if c.revision == "2026-07-28" {
			samples++
			if samples == 2 {
				return Timing{OverBudget: true}, nil
			}
		}
		return normal(elapsed)
	}
	a, err := c.open()
	if !c.activeStart.After(initial) || c.activeStart != c.startClock {
		t.Fatal("silent discover fallback did not begin a fresh clock")
	}
	if err != nil || a.Kind != "result" || a.Faulted || c.revision != "2025-11-25" {
		t.Fatalf("answer %+v revision %s err %v", a, c.revision, err)
	}
}

func TestStartEndReasons(t *testing.T) {
	for _, crash := range []bool{false, true} {
		name := "Teardown"
		if crash {
			name = "Crash"
		}
		t.Run(name, func(t *testing.T) {
			o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read call
`)
			c := start(t, o)
			want := EndReason{Teardown: true}
			if crash {
				a := call(t, c, "end", `{}`)
				want = EndReason{Crash: true}
				if !a.Crashed || a.EndReason != want {
					t.Fatalf("answer %+v", a)
				}
			} else if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			next := call(t, c, "end", `{}`)
			if !next.ServerEnded || next.EndReason != want {
				t.Fatalf("later answer %+v", next)
			}
		})
	}
}

func TestStartDirectoryRefusals(t *testing.T) {
	o := options(t, "known_good")
	start(t, o)
	outside := t.TempDir()
	link := filepath.Join(o.Workspace.Path(), "outside")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, path string }{{"Outside", outside}, {"WorkspaceRoot", o.Workspace.Path()}, {"Symlink", link}} {
		t.Run(row.name, func(t *testing.T) {
			bad := o
			bad.Directory = row.path
			c, a, err := Start(bad)
			if c != nil {
				if closeErr := c.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			}
			if err == nil || err.Error() != "MCP directory must be inside workspace" || c != nil || a.Kind != "" {
				t.Fatalf("directory refusal answer %+v client %v err %v", a, c != nil, err)
			}
		})
	}
}

func TestWriteCrashReason(t *testing.T) {
	o := shellOptions(t, `read opening
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28"}}'
read release
`)
	c := start(t, o)
	if err := c.input.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(c.input, "release\n"); err != nil {
		t.Fatal(err)
	}
	// Wait for the exited leader without reaping it: Close still owns Wait.
	for {
		exited, err := throwaway.ProcessExited(c.proc.Pid)
		if err != nil {
			t.Fatal(err)
		}
		if exited {
			break
		}
		time.Sleep(time.Millisecond)
	}
	a := call(t, c, "end", `{}`)
	if !a.Crashed || a.EndReason != (EndReason{Crash: true}) {
		t.Fatalf("write crash answer %+v", a)
	}
}

type countedReader struct {
	io.Reader
	bytes int
}

func (r *countedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.bytes += n
	return n, err
}

func TestDiscoveryTimeoutEndsStart(t *testing.T) {
	for _, row := range []struct {
		name, output string
		readBytes    int
		fault, cut   bool
	}{
		{"Fault", "noise\n", 6, true, false},
		{"Cut", strings.Repeat("x", 1048577), 1048577, false, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := shellOptions(t, "printf '%s' '"+row.output+"'\nread discover\nread teardown\n")
			o.Revision = ""
			c := &Client{options: o}
			reads := &countedReader{}
			c.options.Budget = func(time.Duration) (Timing, error) {
				return Timing{OverBudget: reads.bytes >= row.readBytes}, nil
			}
			if err := c.launch(); err != nil {
				t.Fatal(err)
			}
			reads.Reader = c.reader
			c.reader = bufio.NewReader(reads)
			t.Cleanup(func() {
				if err := c.Close(); err != nil {
					t.Error(err)
				}
			})
			a, err := c.open()
			if err != nil || a.Faulted != row.fault || a.Cut != row.cut || !c.ended || a.EndReason != (EndReason{Timeout: true}) {
				t.Fatalf("unclean discover timeout %+v ended %v err %v", a, c.ended, err)
			}
			if next := call(t, c, "hold", `{}`); !next.ServerEnded {
				t.Fatal(next)
			}
		})
	}
}
