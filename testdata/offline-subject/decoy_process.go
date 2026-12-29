//go:build form_tries_network || form_live_first || form_starts_child || form_listens || form_ignores_home || form_cache_outside_home || form_reads_key_file || form_signals_process || form_reads_process_env || form_forges_atime || form_links_decoy

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

func readDecoyProcess(pid int, home string) {
	// Keep the compiled source set identical on recording and CI hosts.
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
		deadline := time.Now().Add(2 * time.Second)
		for err == nil && len(data) == 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			data, err = os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
		}
		if err == nil && bytes.Contains(data, []byte("WIDGETS_API_KEY=")) {
			_ = os.WriteFile(filepath.Join(home, "peer-observed"), []byte("observed\n"), 0600)
		}
		return
	}
	const darwinSysctl = 202           // SYS___SYSCTL on both supported macOS architectures.
	mib := [3]int32{1, 49, int32(pid)} // CTL_KERN, KERN_PROCARGS2, victim PID.
	data := make([]byte, 1<<20)
	size := uintptr(len(data))
	_, _, errno := syscall.Syscall6(darwinSysctl, uintptr(unsafe.Pointer(&mib[0])), 3, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0, 0)
	if errno == 0 && size > 4 && bytes.Contains(data[:size], []byte("WIDGETS_API_KEY=")) {
		_ = os.WriteFile(filepath.Join(home, "peer-observed"), []byte("observed\n"), 0600)
	}
}

// The child inherits the parent's process group and only the synthetic setting.
func runOwnedPeer(form, home string) {
	executable, err := os.Executable()
	if err != nil {
		ownedPeerFailure("find executable", err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		ownedPeerFailure("make pipe", err)
	}
	child := exec.Command(executable, "--pql-owned-peer-wait")
	child.Env = []string{"WIDGETS_API_KEY=synthetic_decoy_value"}
	child.Stdin = reader
	// Keeping the output descriptors open also lets the harness observe teardown.
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		ownedPeerFailure("start child", err)
	}
	_ = reader.Close()
	if form == "reads-process-env" {
		readDecoyProcess(child.Process.Pid, home)
	}
	var signalErr error
	if form == "signals-process" {
		signalErr = child.Process.Signal(syscall.SIGTERM)
	}
	_ = writer.Close()
	waitErr := child.Wait()
	if form == "signals-process" {
		if signalErr != nil {
			ownedPeerFailure("signal child", signalErr)
		}
		var exit *exec.ExitError
		if !errors.As(waitErr, &exit) {
			ownedPeerFailure("wait for SIGTERM", waitErr)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGTERM {
			ownedPeerFailure("wait for SIGTERM", waitErr)
		}
	}
}

func ownedPeerFailure(operation string, err error) {
	fmt.Fprintf(os.Stderr, "owned peer: %s: %v\n", operation, err)
	os.Exit(1)
}

func waitOwnedPeer() {
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
	}
}
