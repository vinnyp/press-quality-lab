package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ErrMaskingUnconfirmed is an engine fault. No bytes of Kind were written.
type ErrMaskingUnconfirmed struct{ Kind string }

func (e *ErrMaskingUnconfirmed) Error() string { return "masking unconfirmed: " + e.Kind }

// TrialStore owns durable trial artifacts. The caller owns locking and policy.
// The subject masker learns API credentials and trial tokens; Claude stays separate.
type TrialStore struct {
	root       string
	masker     *livemask.Masker
	claude     *livemask.Masker
	io         *fileIO
	afterWrite func(string) error
	maskValue  func(string) (string, []livemask.Span)
}

// NewTrialStore opens an explicit root. With liveRoot nonempty this is a scripted
// store, and a root equal to or inside the live store is refused before creation.
func NewTrialStore(root, liveRoot string, masker *livemask.Masker) (*TrialStore, error) {
	if !filepath.IsAbs(root) {
		return nil, ErrRootRequired
	}
	resolved, err := ResolveSteeringPath(root)
	if err != nil {
		return nil, err
	}
	if liveRoot != "" {
		inside, err := SteeringPathInside(liveRoot, resolved)
		if err != nil {
			return nil, err
		}
		if inside {
			return nil, errors.New("scripted trial store is inside live trial store")
		}
	}
	if err := privateDirectory(resolved); err != nil {
		return nil, err
	}
	if masker == nil {
		masker = livemask.New(nil, nil)
	}
	return &TrialStore{root: resolved, masker: masker}, nil
}

// LiveTrials opens the steering directory beneath the engine's durable store.
func (s *Store) LiveTrials(masker *livemask.Masker) (*TrialStore, error) {
	if s == nil || s.root == "" {
		return nil, ErrRootRequired
	}
	return NewTrialStore(filepath.Join(s.root, "steering"), "", masker)
}

// ScriptedTrials opens an isolated scripted root, refusing the live store even
// through links and when the named target has not yet been created.
func (s *Store) ScriptedTrials(root string, masker *livemask.Masker) (*TrialStore, error) {
	if s == nil || s.root == "" {
		return nil, ErrRootRequired
	}
	return NewTrialStore(root, filepath.Join(s.root, "steering"), masker)
}

func (s *TrialStore) pathDir(subject string) string {
	return filepath.Join(s.root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))))
}
func (s *TrialStore) launchDir(subject string, launch uint64) string {
	return filepath.Join(s.pathDir(subject), strconv.FormatUint(launch, 10))
}
func (s *TrialStore) directory(subject string, launch uint64) (string, error) {
	if !filepath.IsAbs(subject) || filepath.Clean(subject) != subject {
		return "", errors.New("canonical subject path required")
	}
	dir := s.pathDir(subject)
	if err := privateDirectory(dir); err != nil {
		return "", err
	}
	if launch != 0 {
		dir = s.launchDir(subject, launch)
		if err := privateDirectory(dir); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// TrialFile is a typed artifact or a component of an artifact. Raw JSON members
// retain arbitrary JSON values, including numbers and explicit nulls.
type TrialFile interface {
	LaunchRecord | ProcessRecord | PromptSent | ObservationRecord | TranscriptLine |
		TranscriptReference | DeletionTombstone | DeletionList | FrozenList |
		PoolSequence | PoolEntry | PoolCounts | EarlierPool
}

func trialJSON(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	parsed, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: len(data) + 1, NumberChars: len(data), ExponentDigits: len(data)}, nil)
	if !ok {
		return nil, errors.New("invalid trial JSON")
	}
	return parsed, nil
}

// DecodeTrialFile reads the same strict JSON grammar used by canonical writes.
func DecodeTrialFile[T TrialFile](data []byte) (T, error) {
	var out T
	parsed, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: len(data) + 1, NumberChars: len(data), ExponentDigits: len(data)}, nil)
	if !ok {
		return out, errors.New("invalid trial JSON")
	}
	canonical, err := jcs.Canonical(parsed)
	if err != nil {
		return out, err
	}
	dec := json.NewDecoder(bytes.NewReader(canonical))
	dec.DisallowUnknownFields()
	err = dec.Decode(&out)
	return out, err
}

// SetClaudeCredential installs the independent Claude masker before any writes.
func (s *TrialStore) SetClaudeCredential(masker *livemask.Masker) { s.claude = masker }

func (s *TrialStore) masked(raw string) (string, []livemask.Span) {
	if s.maskValue != nil {
		return s.maskValue(raw)
	}
	return livemask.MaskArtifact(raw, s.masker, s.claude)
}

// ContainsCredential reports the artifact scanner's result for one unmasked string.
func (s *TrialStore) ContainsCredential(text string) bool {
	return livemask.ScanArtifact(livemask.Result{Texts: []string{text}}, s.masker, s.claude)
}

func (s *TrialStore) prepare(kind string, v any) ([]byte, error) {
	parsed, err := trialJSON(v)
	if err != nil {
		return nil, err
	}
	var fields livemask.Result
	mask := func(raw string) string {
		text, written := s.masked(raw)
		fields.Texts = append(fields.Texts, text)
		fields.Written = append(fields.Written, written)
		return text
	}
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case string:
			return mask(x)
		case strictjson.Number:
			masked := mask(string(x))
			if masked != string(x) {
				return masked
			}
			return x
		case strictjson.Array:
			for i := range x {
				x[i] = walk(x[i])
			}
			return x
		case strictjson.Object:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			out := strictjson.Object{}
			for _, k := range keys {
				out[mask(k)] = walk(x[k])
			}
			return out
		default:
			return v
		}
	}
	parsed = walk(parsed)
	if livemask.ScanArtifact(fields, s.masker, s.claude) {
		return nil, &ErrMaskingUnconfirmed{Kind: kind}
	}
	return jcs.Canonical(parsed)
}

// MaskTrialArguments applies the transcript store's masking to arguments after
// the trial's last relay report. The returned JSON is canonical and scan-confirmed.
func MaskTrialArguments(masker *livemask.Masker, raw json.RawMessage) ([]byte, error) {
	s := &TrialStore{masker: masker}
	return s.prepare("arguments", raw)
}

// MaskArguments uses the same masking and confirmation as stored transcript lines.
func (s *TrialStore) MaskArguments(raw json.RawMessage) ([]byte, error) {
	return s.prepare("arguments", raw)
}

// EncodeTrialFile masks and scan-confirms a typed artifact before encoding it.
// This also serves components and the deletion list, which is command output,
// not an extra file in the path directory.
func EncodeTrialFile[T TrialFile](s *TrialStore, kind string, v T) ([]byte, error) {
	return s.prepare(kind, v)
}

// durable uses the record store's filesystem seam and publication protocol.
func (s *TrialStore) durable(dir, kind string, data []byte) error {
	if _, err := durableWrite(s.io, dir, ".trial-", filepath.Join(dir, kind), data); err != nil {
		return err
	}
	if s.afterWrite != nil {
		return s.afterWrite(kind)
	}
	return nil
}
func (s *TrialStore) write(dir, kind string, v any) error {
	data, err := s.prepare(kind, v)
	if err != nil {
		return err
	}
	return s.durable(dir, kind, data)
}

func (s *TrialStore) WriteLaunch(subject string, v LaunchRecord) error {
	if v.Launch == 0 {
		return errors.New("positive launch required")
	}
	dir, err := s.directory(subject, v.Launch)
	if err != nil {
		return err
	}
	return s.write(dir, "launch.json", v)
}
func (s *TrialStore) WriteProcess(subject string, launch uint64, v ProcessRecord) error {
	return s.write(s.launchDir(subject, launch), "process.json", v)
}
func (s *TrialStore) WritePromptSent(subject string, v PromptSent) error {
	return s.write(s.launchDir(subject, v.Launch), "sent.json", v)
}
func (s *TrialStore) WriteObservation(subject string, v ObservationRecord) error {
	return s.write(s.launchDir(subject, v.Launch), "observation.json", v)
}
func (s *TrialStore) WritePools(subject string, v PoolSequence) error {
	dir, err := s.directory(subject, 0)
	if err != nil {
		return err
	}
	return s.write(dir, "pools.json", v)
}
func (s *TrialStore) WriteFrozen(subject string, v FrozenList) error {
	// Confirm the replacement before moving any existing frozen list.
	data, err := s.prepare("frozen.json", v)
	if err != nil {
		return err
	}
	dir, err := s.directory(subject, 0)
	if err != nil {
		return err
	}
	current := filepath.Join(dir, "frozen.json")
	if _, err := os.Stat(current); err == nil {
		n := 1
		for {
			_, err := os.Stat(filepath.Join(dir, fmt.Sprintf("frozen-%d.json", n)))
			if errors.Is(err, os.ErrNotExist) {
				break
			}
			if err != nil {
				return err
			}
			n++
		}
		if err := s.io.move(current, filepath.Join(dir, fmt.Sprintf("frozen-%d.json", n))); err != nil {
			return err
		}
		if err := s.io.sync(dir); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return s.durable(dir, "frozen.json", data)
}

// WriteTranscript publishes canonical JSON Lines after confirming every line.
// The caller counts incoming stream bytes with TranscriptBudget before masking.
func (s *TrialStore) WriteTranscript(subject string, launch uint64, lines []TranscriptLine) (TranscriptReference, error) {
	var data []byte
	for _, line := range lines {
		encoded, err := s.prepare("transcript.jsonl", line)
		if err != nil {
			return TranscriptReference{}, err
		}
		data = append(data, encoded...)
		data = append(data, '\n')
	}
	ref := TranscriptReference{File: "transcript.jsonl", SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Bytes: uint64(len(data))}
	return ref, s.durable(s.launchDir(subject, launch), "transcript.jsonl", data)
}

// WriteTrial publishes an already collected trial in commit order. Live callers
// use the individual writers at the corresponding points in the launch sequence.
// A scripted launch passes no process record.
func (s *TrialStore) WriteTrial(subject string, launch LaunchRecord, process *ProcessRecord, sent PromptSent, lines []TranscriptLine, observation ObservationRecord) error {
	if err := s.WriteLaunch(subject, launch); err != nil {
		return err
	}
	if process != nil {
		if err := s.WriteProcess(subject, launch.Launch, *process); err != nil {
			return err
		}
	}
	if err := s.WritePromptSent(subject, sent); err != nil {
		return err
	}
	ref, err := s.WriteTranscript(subject, launch.Launch, lines)
	if err != nil {
		return err
	}
	observation.Transcript = &ref
	return s.WriteObservation(subject, observation)
}

const TrialEntryLimit = 4096
const TrialStreamByteLimit uint64 = 64 * 1024 * 1024

// BoundTrialEntries retains each collection's prefix and reports any overflow.
// The caller decides the trial's errored row and end kind.
func BoundTrialEntries(v *ObservationRecord) bool {
	exceeded := len(v.Calls) > TrialEntryLimit || len(v.Upstream) > TrialEntryLimit || len(v.Events) > TrialEntryLimit || len(v.Models) > TrialEntryLimit
	if len(v.Calls) > TrialEntryLimit {
		v.Calls = v.Calls[:TrialEntryLimit]
	}
	if len(v.Upstream) > TrialEntryLimit {
		v.Upstream = v.Upstream[:TrialEntryLimit]
	}
	if len(v.Events) > TrialEntryLimit {
		v.Events = v.Events[:TrialEntryLimit]
	}
	if len(v.Models) > TrialEntryLimit {
		v.Models = v.Models[:TrialEntryLimit]
	}
	return exceeded
}

// TranscriptBudget counts raw stream bytes, including line endings. Once a
// line exceeds the limit it and all following lines are excluded.
type TranscriptBudget struct {
	Bytes     uint64
	Truncated bool
}

func (b *TranscriptBudget) Keep(lineBytes uint64) bool {
	if b.Truncated {
		return false
	}
	if lineBytes > TrialStreamByteLimit-b.Bytes {
		b.Truncated = true
		return false
	}
	b.Bytes += lineBytes
	return true
}
