package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func machineClaudePolicy() (bool, error) {
	username := ""
	if runtime.GOOS == "darwin" {
		output, err := boundedClaudeCommand("/usr/bin/id", []string{"-un"})
		if err != nil {
			return false, err
		}
		username = strings.TrimSpace(string(output))
	}
	present, _, err := throwaway.ClaudeManagedPolicy(runtime.GOOS, "/", username)
	return present, err
}

// checkClaudeCode applies the machine-dependent LS37 conditions in order.
func checkClaudeCode(path string, policy func() (bool, error)) (plan.Object, error) {
	present, err := policy()
	if err != nil {
		return nil, err
	}
	if present {
		return nil, &grade.Error{Code: 2, Rule: "LS37", Cause: "agent_policy_managed"}
	}
	unavailable := func() (plan.Object, error) {
		return nil, &grade.Error{Code: 2, Rule: "LS37", Cause: "agent_unavailable"}
	}
	executable, err := throwaway.FindClaude(path)
	if err != nil {
		return unavailable()
	}
	sum, err := throwaway.DigestClaude(executable)
	if err != nil {
		return unavailable()
	}
	output, err := boundedClaudeCommand(executable, []string{"--version"})
	if err != nil {
		return unavailable()
	}
	line := strings.TrimSpace(strings.SplitN(string(output), "\n", 2)[0])
	if line == "" || !utf8.ValidString(line) || utf8.RuneCountInString(line) > 256 {
		return unavailable()
	}
	return plan.Object{"path": executable, "digest": fmt.Sprintf("%x", sum), "version": line}, nil
}

// Both streams count toward LS15's 4 KiB bound; only stdout supplies the version.
func boundedClaudeCommand(path string, arguments []string) (output []byte, err error) {
	directory, err := os.MkdirTemp("", "pql-version-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	environment, err := steering.VersionEnvironment(directory)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var stdout bytes.Buffer
	total := 0
	overflow := make(chan struct{}, 1)
	process, err := unconfined.StartClaude(unconfined.ClaudeOptions{
		Path: path, Directory: directory, Args: arguments, Environment: environment,
		ScanOverlap: 1, LineLimit: 4096, StderrLimit: 0,
		Chunk: func(channel string, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			total += len(data)
			if total > 4096 {
				select {
				case overflow <- struct{}{}:
				default:
				}
				return
			}
			if channel == "stdout" {
				stdout.Write(data)
			}
		},
	})
	if err != nil {
		return nil, err
	}
	closeErr := process.CloseInput()
	done := make(chan unconfined.ClaudeResult, 1)
	go func() { done <- process.Wait() }()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	var result unconfined.ClaudeResult
	select {
	case result = <-done:
	case <-overflow:
		process.Stop()
		result = <-done
	case <-timer.C:
		process.Stop()
		result = <-done
	}
	mu.Lock()
	defer mu.Unlock()
	if closeErr != nil || result.Err != nil || result.State == nil || !result.State.Success() || result.StopRequested || total > 4096 {
		return nil, fmt.Errorf("bounded command failed")
	}
	return append([]byte(nil), stdout.Bytes()...), nil
}
