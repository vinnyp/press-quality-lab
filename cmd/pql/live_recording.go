package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func liveSyntheticEligible(s subject.File, bindings map[string]string) bool {
	l := liveObject(s["live"])
	if !strings.HasPrefix(liveString(l["origin"]), "http:") {
		return false
	}
	return liveSyntheticCredentials(s, bindings)
}

func liveSyntheticCredentials(s subject.File, bindings map[string]string) bool {
	for _, v := range liveArray(liveObject(s["live"])["credentials"]) {
		if !strings.HasPrefix(bindings[liveString(liveObject(v)["env"])], "pql-synthetic-") {
			return false
		}
	}
	return true
}

func (s *liveCommandSource) GradeID() string { return s.gradeID }

func (s *liveCommandSource) recordingFacts() []byte {
	l := liveObject(s.p.Subject["live"])
	var mcp any
	if s.p.MCPExecutable != nil {
		mcp = s.p.MCPExecutable.Digest
	}
	perGrade := strictjson.Array{}
	for _, v := range liveArray(l["commands"]) {
		command := liveObject(v)
		if value := s.cliValues[string(strictjson.Write(command["words"]))]; value != "" {
			perGrade = append(perGrade, strictjson.Object{"invocation": strictjson.Object{"words": command["words"]}, "value": value})
		}
	}
	for _, v := range liveArray(liveObject(l["mcp"])["tools"]) {
		tool := liveObject(v)
		if value := s.mcpValues[liveString(tool["name"])]; value != "" {
			perGrade = append(perGrade, strictjson.Object{"invocation": strictjson.Object{"tool": tool["name"]}, "value": value})
		}
	}
	return strictjson.Write(strictjson.Object{
		"part": "facts", "recording_version": "1", "spec_version": "1.2",
		"origin": l["origin"], "base_path": l["base_path"],
		"subject_file_digest": s.p.SubjectFileDigest, "binary_digest": s.p.Binary.Digest,
		"mcp_executable_digest": mcp, "date": time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"grade_id": s.gradeID, "per_grade": perGrade,
		"synthetic": strictjson.Object{"loopback_identity": strings.HasPrefix(s.config.Origin, "http:"), "synthetic_credentials": liveSyntheticCredentials(s.p.Subject, s.p.LiveBindings)},
	})
}

func (s *liveCommandSource) writeRecordingTraffic() {
	if s.writer == nil || s.recordingError != nil {
		return
	}
	if s.final.Scan() {
		s.recordingError = errors.New("recording masking unconfirmed")
		return
	}
	grouped := map[string][]byte{}
	for _, line := range s.final.Exchanges {
		var doc struct {
			Key json.RawMessage `json:"key"`
		}
		if err := json.Unmarshal(line, &doc); err != nil {
			s.recordingError = err
			return
		}
		value, ok := strictjson.Read(doc.Key, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			s.recordingError = fmt.Errorf("invalid recording invocation key")
			return
		}
		key, err := jcs.Canonical(value)
		if err != nil {
			s.recordingError = err
			return
		}
		name := fmt.Sprintf("exchanges/%x.jsonl", sha256.Sum256(key))
		grouped[name] = append(grouped[name], line...)
	}
	s.final.Exchanges = nil
	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		data := grouped[name]
		if err := s.writer.Write(name, data, recording.NoTraffic); err != nil {
			s.recordingError = err
			return
		}
	}
	if len(s.final.Refusals) > 0 {
		data := bytes.Join(s.final.Refusals, nil)
		s.recordingError = s.writer.Write("refusals.jsonl", data, recording.NoTraffic)
	}
}

// FinishRecording is called after the judge, before the live record and baseline
// are stored. Its outcomes are the record's evidence outcomes, never a rejudge.
func (s *liveCommandSource) FinishRecording(input, live strictjson.Object, complete bool) {
	if s.writer == nil {
		return
	}
	outcomes := strictjson.Array{}
	for _, v := range liveArray(input["evidence"]) {
		e := liveObject(v)
		outcomes = append(outcomes, strictjson.Object{"check_id": e["check_id"], "outcome": e["outcome"], "reason": e["reason"], "failure_kind": e["failure_kind"]})
	}
	data := strictjson.Write(strictjson.Object{"part": "outcomes", "outcomes": outcomes})
	if s.recordingError == nil {
		s.recordingError = s.writer.Write("outcomes.json", data, recording.NoTraffic)
	}
	summary := liveObject(live["summary"])
	if s.recordingError == nil && complete && !s.final.Unusable {
		var digest string
		var err error
		if s.final.Scan() {
			err = errors.New("recording masking unconfirmed")
		} else {
			digest, err = s.writer.Complete()
		}
		s.recordingError = err
		if err == nil {
			summary["recording_digest"] = digest
		}
	}
	if err := s.CloseRecording(); s.recordingError == nil {
		s.recordingError = err
	}
	if s.recordingError != nil || s.final.Unusable || !complete {
		summary["complete"] = false
		reason := "grade incomplete"
		if s.final.MaskingUnconfirmed {
			reason = "masking unconfirmed"
		}
		if s.final.Inputs.RecordingBound {
			reason = "recording_bound"
		}
		if s.recordingError != nil {
			reason = s.recordingError.Error()
			if s.streamMasker != nil {
				reason = s.streamMasker.Mask(reason)
			}
		}
		live["statements"] = append(liveArray(live["statements"]), "Recording set unusable: "+reason+".")
	}
}

// CloseRecording also covers exits before the judge, leaving no completion marker.
func (s *liveCommandSource) CloseRecording() error {
	if s.writer == nil {
		return nil
	}
	err := s.writer.Close()
	s.writer = nil
	return err
}
