package unconfined

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func claudeHelper(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "process")
	suitebuild.Build(t, "internal/unconfined/testdata/claude-process", "", path)
	return path
}
func claudeStart(t *testing.T, path string, args ...string) (*ClaudeProcess, chan string, chan string) {
	t.Helper()
	lines := make(chan string, 256)
	found := make(chan string, 256)
	p, err := StartClaude(ClaudeOptions{ScanOverlap: 20, LineLimit: 65536, Path: path, Directory: t.TempDir(), Args: args, Environment: []string{}, StderrLimit: 8,
		Line: func(b []byte, n int) {
			if len(b) != n {
				panic("incorrect byte count")
			}
			lines <- string(b)
		},
		Scan: func(b []byte) bool { return bytes.Contains(b, []byte("synthetic-credential")) }, Found: func(c string) { found <- c }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		p.Stop()
		r := p.Wait()
		if r.Err != nil || r.GroupMayBeRunning {
			t.Errorf("cleanup: %+v", r)
		}
	})
	return p, lines, found
}
func claudeLine(t *testing.T, ch <-chan string, want string) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("line %q want %q", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing line")
	}
}
func claudeWrite(t *testing.T, p *ClaudeProcess, s string) {
	t.Helper()
	if _, err := fmt.Fprintln(p.Input, s); err != nil {
		t.Fatal(err)
	}
}
func claudeDrain(t *testing.T, p *ClaudeProcess) {
	t.Helper()
	start := time.Now()
	if err := p.Drain(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > raceScale(100*time.Millisecond) {
		t.Fatal("drain exceeded 100 ms")
	}
}
func TestClaudeLinesAndExit(t *testing.T) {
	p, lines, _ := claudeStart(t, claudeHelper(t), "exit", "7")
	r := p.Wait()
	if r.State == nil || r.State.ExitCode() != 7 {
		t.Fatalf("exit %+v", r)
	}
	for _, s := range []string{"first\r\n", "second\n", "last"} {
		claudeLine(t, lines, s)
	}
	if len(lines) != 0 {
		t.Fatal("extra lines")
	}
}
func TestClaudeSplitAndDrain(t *testing.T) {
	p, lines, found := claudeStart(t, claudeHelper(t), "interactive")
	claudeLine(t, lines, "ready\n")
	claudeDrain(t, p)
	claudeWrite(t, p, "split")
	// stderr witnesses that the partial stdout write has completed.
	claudeLine(t, found, "stderr")
	claudeDrain(t, p)
	if len(lines) != 0 {
		t.Fatal("partial line delivered")
	}
	claudeLine(t, lines, "partial\n")
	claudeDrain(t, p)
	if len(lines) != 0 {
		t.Fatal("line delivered twice")
	}
	claudeWrite(t, p, "line")
	time.Sleep(20 * time.Millisecond)
	claudeDrain(t, p)
	claudeLine(t, lines, "line\n")
}
func TestClaudeCredentialAndStderrBound(t *testing.T) {
	path := claudeHelper(t)
	for _, mode := range []string{"out", "err", "overflow"} {
		t.Run(mode, func(t *testing.T) {
			p, lines, found := claudeStart(t, path, "interactive")
			claudeLine(t, lines, "ready\n")
			claudeWrite(t, p, mode)
			channel := "stderr"
			if mode == "out" {
				channel = "stdout"
			}
			claudeLine(t, found, channel)
			claudeWrite(t, p, "quit")
			r := p.Wait()
			if mode == "overflow" && !reflect.DeepEqual(r.Stderr, []byte("xxxxxxxx")) {
				t.Fatalf("stderr %q", r.Stderr)
			}
		})
	}
}
func TestClaudeConcurrentStop(t *testing.T) {
	p, lines, _ := claudeStart(t, claudeHelper(t), "ignore")
	claudeLine(t, lines, "ready\n")
	start := time.Now()
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(p.Stop)
	}
	wg.Wait()
	if time.Since(start) > raceScale(100*time.Millisecond) {
		t.Fatal("Stop waited for process cleanup")
	}
	r := p.Wait()
	elapsed := time.Since(start)
	if elapsed < 1900*time.Millisecond || elapsed > raceScale(4*time.Second) {
		t.Fatalf("TERM grace %s", elapsed)
	}
	if !r.StopRequested || r.GroupMayBeRunning || r.State == nil || r.State.ExitCode() != -1 {
		t.Fatalf("stop %+v", r)
	}
}
func TestClaudeHeldPipe(t *testing.T) {
	path := claudeHelper(t)
	p, lines, _ := claudeStart(t, path, "child")
	select {
	case line := <-lines:
		var pid int
		if _, err := fmt.Sscanf(line, "%d", &pid); err != nil || pid <= 0 {
			t.Fatal("invalid held child pid")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing held child pid")
	}
	start := time.Now()
	r := p.Wait()
	if time.Since(start) > raceScale(500*time.Millisecond) {
		t.Fatal("held pipe exceeded drain bound")
	}
	if r.Err != nil || r.State.ExitCode() != 0 {
		t.Fatalf("exit %+v", r)
	}
	// The escaped helper has a fixed lifetime; leave none running on return.
	time.Sleep(2100 * time.Millisecond)
}

func TestClaudeLaunchContract(t *testing.T) {
	t.Setenv("PQL_PROCESS_FOREIGN", "foreign")
	directory := t.TempDir()
	p, err := StartClaude(ClaudeOptions{ScanOverlap: 20, LineLimit: 65536, Path: claudeHelper(t), Directory: directory, Args: []string{"contract", "exact", directory}, Environment: []string{"PQL_PROCESS_EXACT=given"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Stop(); p.Wait() })
	r := p.Wait()
	if r.Err != nil || r.State.ExitCode() != 0 {
		t.Fatalf("launch contract %+v", r)
	}
}

func TestClaudeFloodStop(t *testing.T) {
	path := claudeHelper(t)
	for _, mode := range []string{"flood_out", "flood_err"} {
		t.Run(mode, func(t *testing.T) {
			ready := make(chan struct{})
			var once sync.Once
			p, err := StartClaude(ClaudeOptions{ScanOverlap: 20, LineLimit: 65536, Path: path, Directory: t.TempDir(), Args: []string{mode}, StderrLimit: 8, Scan: func([]byte) bool { once.Do(func() { close(ready) }); return false }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { p.Stop(); p.Wait() })
			select {
			case <-ready:
			case <-time.After(3 * time.Second):
				t.Fatal("no flood output")
			}
			claudeDrain(t, p)
			p.Stop()
			r := p.Wait()
			if r.Err != nil || r.GroupMayBeRunning {
				t.Fatalf("flood cleanup %+v", r)
			}
			if mode == "flood_err" && string(r.Stderr) != "xxxxxxxx" {
				t.Fatalf("stderr %q", r.Stderr)
			}
		})
	}
}

func TestClaudeScansAfterStop(t *testing.T) {
	p, lines, found := claudeStart(t, claudeHelper(t), "term")
	claudeLine(t, lines, "ready\n")
	p.Stop()
	r := p.Wait()
	if r.Err != nil || !r.StopRequested || r.State.ExitCode() != 0 {
		t.Fatalf("TERM output %+v", r)
	}
	seen := map[string]bool{}
	for len(found) > 0 {
		seen[<-found] = true
	}
	if !reflect.DeepEqual(seen, map[string]bool{"stdout": true, "stderr": true}) {
		t.Fatalf("scanned channels %v", seen)
	}
	claudeLine(t, lines, "synthetic-credential\n")
}

func TestClaudeReaderBounds(t *testing.T) {
	for _, channel := range []string{"stdout", "stderr"} {
		t.Run(channel, func(t *testing.T) {
			var scanned, largest, matches int
			var lines []string
			var counts []int
			r := newClaudeReader(nil, channel, ClaudeOptions{ScanOverlap: 20, LineLimit: 24, StderrLimit: 8,
				Scan: func(b []byte) bool {
					scanned += len(b)
					largest = max(largest, len(b))
					return bytes.Contains(b, []byte("synthetic-credential"))
				},
				Found: func(string) { matches++ },
				Line:  func(b []byte, n int) { lines = append(lines, string(b)); counts = append(counts, n) },
			})
			chunk := bytes.Repeat([]byte("x"), 32768)
			for range 128 {
				r.consume(chunk)
				if len(r.pending) > 20 || cap(r.pending) > 20 || len(r.kept) > 8 {
					t.Fatalf("held pending=%d capacity=%d kept=%d", len(r.pending), cap(r.pending), len(r.kept))
				}
			}
			r.consume([]byte("synthetic-"))
			r.consume([]byte("credential"))
			if matches != 1 || largest > 32768+20 || scanned > 128*(32768+20)+100 {
				t.Fatalf("matches=%d largest=%d scanned=%d", matches, largest, scanned)
			}
			r.consume([]byte("\nnext\n"))
			if channel == "stdout" && (!reflect.DeepEqual(lines, []string{string(bytes.Repeat([]byte("x"), 24)), "next\n"}) || !reflect.DeepEqual(counts, []int{4194325, 5})) {
				t.Fatalf("lines=%q counts=%v", lines, counts)
			}
			if channel == "stderr" && len(lines) != 0 {
				t.Fatal("stderr delivered lines")
			}
		})
	}
}

func TestClaudeReaderOptionValidation(t *testing.T) {
	path := claudeHelper(t)
	base := ClaudeOptions{Path: path, Directory: t.TempDir(), Args: []string{"exit", "0"}, ScanOverlap: 20, LineLimit: 24}
	p, err := StartClaude(base)
	if err != nil {
		t.Fatal(err)
	}
	if r := p.Wait(); r.Err != nil || r.State.ExitCode() != 0 {
		t.Fatalf("control %+v", r)
	}
	for _, row := range []struct {
		name           string
		overlap, limit int
		want           string
	}{
		{"ZeroOverlap", 0, 24, "scan overlap must be positive"},
		{"NegativeOverlap", -1, 24, "scan overlap must be positive"},
		{"ZeroLimit", 20, 0, "line limit must be positive"},
		{"NegativeLimit", 20, -1, "line limit must be positive"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := base
			o.ScanOverlap, o.LineLimit = row.overlap, row.limit
			p, err := StartClaude(o)
			if p != nil {
				p.Stop()
				p.Wait()
			}
			if err == nil || err.Error() != row.want {
				t.Fatalf("error %v want %q", err, row.want)
			}
		})
	}
}

func TestClaudeBoundedProcess(t *testing.T) {
	var mu sync.Mutex
	var lines []string
	var counts []int
	var scanned, largest int
	seen := map[string]bool{}
	prefixes := make(chan struct{}, 2)
	p, err := StartClaude(ClaudeOptions{Path: claudeHelper(t), Directory: t.TempDir(), Args: []string{"bounded"}, ScanOverlap: 20, LineLimit: 24, StderrLimit: 8,
		Scan: func(b []byte) bool {
			mu.Lock()
			defer mu.Unlock()
			scanned += len(b)
			largest = max(largest, len(b))
			if bytes.HasSuffix(b, []byte("synthetic-")) {
				prefixes <- struct{}{}
			}
			return bytes.Contains(b, []byte("synthetic-credential"))
		},
		Found: func(c string) { mu.Lock(); defer mu.Unlock(); seen[c] = true },
		Line:  func(b []byte, n int) { lines = append(lines, string(b)); counts = append(counts, n) },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Stop(); p.Wait() })
	for range 2 {
		select {
		case <-prefixes:
			if _, err := p.Input.Write([]byte("a")); err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing split prefix")
		}
	}
	r := p.Wait()
	if r.Err != nil || r.State.ExitCode() != 0 {
		t.Fatalf("process %+v", r)
	}
	if !reflect.DeepEqual(seen, map[string]bool{"stdout": true, "stderr": true}) || largest > 32788 || scanned > 2*4194304+100000 {
		t.Fatalf("seen=%v largest=%d scanned=%d", seen, largest, scanned)
	}
	if string(r.Stderr) != "xxxxxxxx" || len(p.stderr.pending) > 20 || cap(p.stderr.pending) > 20 || len(p.stderr.line) != 0 {
		t.Fatalf("stderr held=%d capacity=%d line=%d kept=%q", len(p.stderr.pending), cap(p.stderr.pending), len(p.stderr.line), r.Stderr)
	}
	if !reflect.DeepEqual(lines, []string{string(bytes.Repeat([]byte("x"), 24)), "next\n", string(bytes.Repeat([]byte("z"), 24))}) || !reflect.DeepEqual(counts, []int{4194325, 5, 100}) {
		t.Fatalf("lines=%q counts=%v", lines, counts)
	}
}

func TestClaudeCompleteLineScanning(t *testing.T) {
	var scans []string
	r := newClaudeReader(nil, "stdout", ClaudeOptions{ScanOverlap: 3, LineLimit: 100,
		Scan: func(b []byte) bool { scans = append(scans, string(b)); return false },
	})
	r.consume([]byte("abcdef"))
	r.consume([]byte("ghi\nsecond\nlast"))
	if !reflect.DeepEqual(scans, []string{"abcdef", "abcdefghi\n", "second\n", "last"}) {
		t.Fatalf("scans %q", scans)
	}
}

func TestClaudeRawChunks(t *testing.T) {
	for _, channel := range []string{"stdout", "stderr"} {
		t.Run(channel, func(t *testing.T) {
			read, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			var chunks [][]byte
			scanned := 0
			r := newClaudeReader(read, channel, ClaudeOptions{ScanOverlap: 20, LineLimit: 24, StderrLimit: 8,
				Chunk: func(c string, b []byte) {
					if c != channel {
						t.Errorf("channel %q", c)
					}
					chunks = append(chunks, b)
				},
				Scan: func([]byte) bool {
					if len(chunks) == 0 {
						t.Error("scan before chunk")
					}
					scanned++
					return false
				},
			})
			go r.run()
			want := strings.Repeat("x", 65536) + "\nlast"
			if _, err = io.WriteString(write, want); err != nil {
				t.Fatal(err)
			}
			if err = write.Close(); err != nil {
				t.Fatal(err)
			}
			<-r.done
			if r.err != nil || string(bytes.Join(chunks, nil)) != want || scanned == 0 {
				t.Fatalf("raw chunks lost bytes or reordered: error=%v chunks=%d", r.err, len(chunks))
			}
			if channel == "stderr" && string(r.kept) != "xxxxxxxx" {
				t.Fatal("stderr bound changed")
			}
		})
	}
}

func TestClaudeRawChunkOwnership(t *testing.T) {
	for _, channel := range []string{"stdout", "stderr"} {
		t.Run(channel, func(t *testing.T) {
			raw := []byte("original\n")
			var kept []byte
			var scanned []byte
			r := newClaudeReader(nil, channel, ClaudeOptions{ScanOverlap: 4, LineLimit: 100, StderrLimit: 100,
				Chunk: func(_ string, b []byte) { kept = b; b[0] = 'X' },
				Scan:  func(b []byte) bool { scanned = append(scanned, b...); return false },
			})
			r.consume(raw)
			raw[1] = 'Y'
			if string(kept) != "Xriginal\n" || string(scanned) != "original\n" {
				t.Fatal("chunk aliases the reader bytes")
			}
		})
	}
}

func TestClaudeOwnerUnendedGroup(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "Live"
		if failed {
			name = "Unknown"
		}
		t.Run(name, func(t *testing.T) {
			input, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := input.Close(); err != nil {
					t.Error(err)
				}
			}()
			p := &ClaudeProcess{Input: writer, stop: make(chan struct{}), done: make(chan struct{})}
			p.Stop()
			for _, channel := range []string{"stdout", "stderr"} {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := w.Close(); err != nil {
						t.Error(err)
					}
				}()
				reader := newClaudeReader(r, channel, ClaudeOptions{ScanOverlap: 1, LineLimit: 1})
				if channel == "stdout" {
					p.stdout = reader
				} else {
					p.stderr = reader
				}
				go reader.run()
			}
			release := make(chan struct{})
			defer close(release)
			waited := make(chan struct{}, 1)
			ops := claudeProcessOps{
				exited: func(int) (bool, error) { return false, nil },
				end:    func(int) (bool, error) { return true, nil },
				ended: func(int) (bool, error) {
					if failed {
						return true, errors.New("synthetic group query failure")
					}
					return false, nil
				},
				wait: func() (*os.ProcessState, error) { waited <- struct{}{}; <-release; return nil, nil },
			}
			go p.ownWith(&os.Process{Pid: 123}, nil, ops)
			select {
			case <-p.done:
				if !p.Wait().GroupMayBeRunning {
					t.Fatal("unconfirmed group reported ended")
				}
			case <-waited:
				t.Fatal("owner waited on an unconfirmed leader")
			case <-time.After(time.Second):
				t.Fatal("owner exceeded bound")
			}
		})
	}
}

func TestClaudeReaderFault(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	reader := newClaudeReader(r, "stdout", ClaudeOptions{ScanOverlap: 1, LineLimit: 1})
	reader.run()
	if !errors.Is(reader.err, os.ErrClosed) {
		t.Fatalf("reader fault lost: %v", reader.err)
	}
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := input.Close(); err != nil {
			t.Error(err)
		}
	}()
	stderrRead, stderrWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := stderrWrite.Close(); err != nil {
		t.Fatal(err)
	}
	stderr := newClaudeReader(stderrRead, "stderr", ClaudeOptions{ScanOverlap: 1, LineLimit: 1})
	go stderr.run()
	p := &ClaudeProcess{Input: writer, stdout: reader, stderr: stderr, stop: make(chan struct{}), done: make(chan struct{})}
	p.ownWith(&os.Process{Pid: 123}, nil, claudeProcessOps{
		exited: func(int) (bool, error) { return true, nil },
		end:    func(int) (bool, error) { return false, nil },
		ended:  func(int) (bool, error) { return true, nil },
		wait:   func() (*os.ProcessState, error) { return nil, nil },
	})
	if result := p.Wait(); !errors.Is(result.Err, os.ErrClosed) {
		t.Fatalf("owner lost reader fault: %+v", result)
	}
}

func TestClaudeIdentityBeforeReap(t *testing.T) {
	p, err := startClaude(ClaudeOptions{Path: claudeHelper(t), Directory: t.TempDir(), Args: []string{"exit", "0"}, ScanOverlap: 1, LineLimit: 100}, func(pid int) (string, error) {
		// Wait for an exit rather than assuming a process startup duration.
		deadline := time.Now().Add(3 * time.Second)
		for {
			exited, err := throwaway.ProcessExited(pid)
			if err != nil {
				return "", err
			}
			if exited {
				break
			}
			if time.Now().After(deadline) {
				return "", errors.New("synthetic leader did not exit")
			}
			time.Sleep(time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		return throwaway.ProcessStart(pid)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Stop(); p.Wait() })
	if p.StartErr != nil || p.StartTime == "" {
		t.Fatalf("identity lost before owner started: %q %v", p.StartTime, p.StartErr)
	}
	if r := p.Wait(); r.Err != nil || r.State.ExitCode() != 0 {
		t.Fatalf("exit %+v", r)
	}
}

// raceScale widens an upper-bound latency check five times under the race
// detector, which slows these tests on shared CI machines. Without -race it
// returns d unchanged.
func raceScale(d time.Duration) time.Duration {
	if raceEnabled {
		return 5 * d
	}
	return d
}
