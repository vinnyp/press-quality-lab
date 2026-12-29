package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func (s *liveCommandSource) invokeComputation(key observe.Key, spec observe.Spec, in observe.LiveInput) (run observe.Run, err error) {
	argv := liveStrings(liveArray(key["computation"]))
	if len(argv) == 0 {
		return run, &plan.Fault{Rule: "QA6", Cause: "missing computation executable"}
	}
	path := argv[0]
	if executable, ok := s.p.Executables[path]; ok {
		path = executable.Path
	}
	copy, ok := s.p.LiveCopies[path]
	system := ""
	if filepath.IsAbs(argv[0]) && (strings.HasPrefix(argv[0], "/bin/") || strings.HasPrefix(argv[0], "/usr/bin/")) {
		system = argv[0]
	}
	if !ok && system == "" {
		return run, &plan.Fault{Rule: "KTD8", Cause: "missing staged computation"}
	}
	argv = decide.Substitute(argv, s.p.SeedDirectory, s.p.SubjectDirectory, map[string]string{})
	for i, arg := range argv {
		if i == 0 && system != "" {
			continue
		}
		path := s.p.DeclaredFiles[arg]
		if path == "" {
			path = arg
		}
		if staged, ok := s.p.LiveCopies[path]; ok {
			if i == 0 {
				changed, e := staged.Changed()
				if changed || e != nil {
					return observe.Run{CopyChanged: true}, nil
				}
			}
			argv[i] = staged.Path
		}
	}
	l := liveObject(s.p.Subject["live"])
	declared := map[string]string{}
	excluded := map[string]bool{liveString(liveObject(l["base_url"])["env"]): true, liveString(l["store_env"]): true}
	for _, v := range liveArray(l["credentials"]) {
		excluded[liveString(liveObject(v)["env"])] = true
	}
	for name, v := range liveObject(l["env"]) {
		if !excluded[name] {
			declared[name] = liveString(v)
		}
	}
	home, err := s.process.Workspace.ResolveHome(spec.HomePath)
	if errors.Is(err, throwaway.ErrWorkspaceUnavailable) {
		return unreadableHomeRun(spec), nil
	}
	if err != nil {
		return run, err
	}
	var input *os.File
	if len(spec.ExchangeReads) > 0 {
		feed, e := s.computationFeed(spec.ExchangeReads)
		if e != nil {
			return run, e
		}
		reader, writer, e := os.Pipe()
		if e != nil {
			return run, e
		}
		input = reader
		done := make(chan error, 1)
		go func() {
			_, e := writer.Write(feed)
			closeErr := writer.Close()
			if errors.Is(e, syscall.EPIPE) || errors.Is(e, os.ErrClosed) {
				e = nil
			}
			if errors.Is(closeErr, os.ErrClosed) {
				closeErr = nil
			}
			done <- errors.Join(e, closeErr)
		}()
		defer func() {
			// Closing both ends also releases a writer when launch fails or the child
			// exits without consuming its bounded feed.
			if e := reader.Close(); !errors.Is(e, os.ErrClosed) {
				err = errors.Join(err, e)
			}
			if e := writer.Close(); !errors.Is(e, os.ErrClosed) {
				err = errors.Join(err, e)
			}
			err = errors.Join(err, <-done)
		}()
	}
	run, err = observeLive(&s.process, unconfined.Invocation{Copy: copy, SystemExecutable: system, Args: argv[1:], Settings: unconfined.Settings{Home: home, AccountHome: s.accountHome, Declared: declared}, Input: input, CloseInputAfterStart: input != nil, Budget: unconfined.Budget{Duration: time.Duration(spec.BudgetSeconds) * time.Second}}, nil, "")
	if value, ok := observe.ParseComputed(run.Stdout, run.StdoutCut, run.StdoutSeen); ok {
		run.Details.Printed = &observe.PrintedValue{Value: value}
	}
	return run, err
}

func (s *liveCommandSource) computationFeed(reads []observe.Invocation) ([]byte, error) {
	masker := s.streamMasker.Live()
	if masker != nil {
		masker.Finalize()
	}
	l := liveObject(s.p.Subject["live"])
	excluded := map[string]bool{}
	for _, v := range liveArray(l["credentials"]) {
		if name, ok := liveObject(liveObject(v)["location"])["query"].(string); ok {
			excluded[name] = true
		}
	}
	var values []string
	for _, value := range s.cliValues {
		values = append(values, value)
	}
	for _, value := range s.mcpValues {
		values = append(values, value)
	}
	for _, value := range s.replayValues {
		values = append(values, value)
	}
	if s.replaySet != nil {
		for _, v := range liveArray(s.replaySet.Facts["per_grade"]) {
			if value := liveString(liveObject(v)["value"]); value != "" {
				values = append(values, value)
			}
		}
	}
	sort.Strings(values)
	transform := func(text string) string {
		text = livemask.ReplacePerGrade(text, values)
		if masker != nil {
			return masker.ComputationText(text)
		}
		return text
	}
	body := func(raw []byte, response bool) any {
		if len(raw) == 0 || !utf8.Valid(raw) {
			return nil
		}
		if response {
			var parts []string
			for _, v := range liveArray(l["response_credentials"]) {
				if p, ok := v.(string); ok {
					parts = append(parts, p)
				}
			}
			raw = decide.RemoveLiveCredentialParts(raw, parts)
		}
		return transform(string(raw))
	}
	var out []byte
	for _, inv := range reads {
		if inv.Run.Live == nil {
			continue
		}
		step := liveString(inv.Key["step"])
		if inv.Key["kind"] == "tool_call" {
			_, name := decide.LiveInvocationStep(plan.Check{Subject: plan.Object(s.p.Subject)}, inv.Key)
			step = liveString(name)
		}
		for _, x := range inv.Run.Live.Exchanges {
			if x.Refusal != "" {
				continue
			}
			query := make([][2]string, 0, len(x.Query))
			for _, q := range x.Query {
				if !excluded[q[0]] {
					query = append(query, [2]string{transform(q[0]), transform(q[1])})
				}
			}
			var response any
			if x.Status != 0 {
				response = map[string]any{"status": x.Status, "body": body(x.ResponseBody, true)}
			}
			var closed any
			if x.Closed != "" {
				closed = x.Closed
			}
			line, err := json.Marshal(map[string]any{"step": step, "position": x.Position, "request": map[string]any{"method": transform(x.Method), "path": transform(strings.TrimPrefix(x.Path, "/")), "query": query, "body": body(x.RequestBody, false)}, "response": response, "class": x.Class, "closed": closed})
			if err != nil {
				return nil, err
			}
			out = append(out, line...)
			out = append(out, '\n')
		}
	}
	return out, nil
}
