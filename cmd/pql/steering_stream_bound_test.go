package main

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringStreamPromptBound(t *testing.T) {
	for _, size := range []uint64{67108860, 67108864, 67108865} {
		t.Run(strconv.FormatUint(size, 10), func(t *testing.T) {
			result := `{"type":"result","subtype":"success","is_error":false}`
			prefix := size - uint64(len(result)+1)
			trial := steeringTrial{Arrivals: []steeringArrival{
				{Channel: "stdout", Text: `{"type":"control_response"}`, Bytes: 4096},
				{Channel: "stdin"},
				{Channel: "stdout", Text: `{"type":"system"}`, Bytes: prefix},
				{Channel: "stdout", Text: result, Bytes: uint64(len(result) + 1)},
			}}
			parser := steering.NewStream(nil)
			parser.Line([]byte(`{"type":"system"}`), prefix)
			parser.Line([]byte(result), uint64(len(result)+1))
			out := parser.Finish("no_result")
			lines, err := liveSteeringTranscript(1, trial)
			if err != nil {
				t.Fatal(err)
			}
			wantLines, wantEnd := 4, "result"
			if size > 67108864 {
				wantLines, wantEnd = 3, "harness_stop"
			}
			if len(lines) != wantLines || out.End != wantEnd || slices.Contains(out.Evidence, "transcript_truncated") != (size > 67108864) {
				t.Fatalf("lines=%d end=%s evidence=%v", len(lines), out.End, out.Evidence)
			}
			if size <= 67108864 && string(lines[3].Value) != result {
				t.Fatal("result line lost")
			}
		})
	}
}

func TestSteeringClaudeUnterminatedBound(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, completed := range []bool{false, true} {
		t.Run(strconv.FormatBool(completed), func(t *testing.T) {
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, 20*time.Second)
			// Also exercise an unfinished line individually below the bound after
			// enough completed bytes to overflow the running total.
			stream := strings.Repeat("x", 67108865)
			if completed {
				stream = `{"type":"system","padding":"` + strings.Repeat("x", 4096) + "\"}\n" + strings.Repeat("x", 67108864-4096)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"never"}`), 0600)
			if _, err := f.launch(t); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			started := time.Now()
			out, err := f.agent.Send(ctx, "synthetic")
			if err != nil || out.End != "harness_stop" || !slices.Contains(out.Evidence, "transcript_truncated") || time.Since(started) >= 15*time.Second {
				t.Fatalf("end=%s evidence=%v elapsed=%s error=%v", out.End, out.Evidence, time.Since(started), err)
			}
			f.cleaned(t)
		})
	}

}

func TestSteeringClaudeStoredStreamBound(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, size := range []int{67108860, 67108864, 67108865} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			initialize := strings.TrimSuffix(launchInitialize, "}") + `,"padding":"` + strings.Repeat("c", 4096) + `"}`
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{initialize, launchStatus, launchUsage}, 20*time.Second)
			result := `{"type":"result","subtype":"success","is_error":false}` + "\n"
			head, tail := `{"type":"system","padding":"`, "\"}\n"
			stream := head + strings.Repeat("x", size-len(result)-len(head)-len(tail)) + tail + result
			if len(stream) != size {
				t.Fatalf("fixture size=%d want=%d", len(stream), size)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"never"}`), 0600)
			var trial steeringTrial
			f.agent.streamObserve = func(channel string, raw []byte) {
				trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: channel, Text: strings.TrimSuffix(string(raw), "\n"), Bytes: uint64(len(raw))})
			}
			if _, err := f.launch(t); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			out, err := f.agent.Send(ctx, "synthetic")
			if err != nil {
				t.Fatal(err)
			}
			trial.Observations = out
			lines, err := liveSteeringTranscript(1, trial)
			if err != nil {
				t.Fatal(err)
			}
			wantEnd, wantLines := "result", 6
			if size > 67108864 {
				wantEnd, wantLines = "harness_stop", 5
			}
			if out.End != wantEnd || len(lines) != wantLines || slices.Contains(out.Evidence, "transcript_truncated") != (size > 67108864) {
				var counts []uint64
				for _, arrival := range trial.Arrivals {
					counts = append(counts, arrival.Bytes)
				}
				t.Fatalf("end=%s lines=%d evidence=%v counts=%v resultLen=%d last=%q", out.End, len(lines), out.Evidence, counts, len(result), trial.Arrivals[len(trial.Arrivals)-1].Text)
			}
			if size <= 67108864 && string(lines[5].Value) != strings.TrimSuffix(result, "\n") {
				t.Fatal("stored result lost")
			}
			f.cleaned(t)
		})
	}
}
