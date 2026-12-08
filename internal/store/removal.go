package store

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Removal selects derived store data, never recording-set files. Digest selects
// the replay lane by default; WithLive additionally selects measured live data.
// GradeID selects live data only and requires WithLive (QL25).
type Removal struct {
	Digest, GradeID  string
	WithLive, DryRun bool
}

// RemoveRecording removes only records and baseline entries tied to the given
// recording or live grade. The returned paths are in directory traversal order.
// An error may accompany the removals already made.
func (s *Store) RemoveRecording(selection Removal) ([]string, error) {
	if s == nil {
		return nil, ErrRootRequired
	}
	if selection.Digest != "" && !hashPattern.MatchString(selection.Digest) || selection.GradeID != "" && !noncePattern.MatchString(selection.GradeID) || (selection.Digest == "") == (selection.GradeID == "") || selection.GradeID != "" && !selection.WithLive {
		return nil, errors.New("invalid recording selection")
	}
	dirs, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	var recordErrors error
	for _, entry := range dirs {
		if !hashPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(s.root, entry.Name())
		if err = readDirectory(dir); err != nil {
			return nil, err
		}
		records, e := os.ReadDir(dir)
		if e != nil {
			return nil, e
		}
		for _, r := range records {
			if !hashFile.MatchString(r.Name()) {
				continue
			}
			path := filepath.Join(dir, r.Name())
			doc, e := readRemovalRecord(path)
			if e != nil {
				recordErrors = errors.Join(recordErrors, fmt.Errorf("record %s: %w", path, e))
				continue
			}
			selected := doc.Mode == "replay" && selection.Digest != "" && doc.Live.Summary.RecordingDigest == selection.Digest
			if doc.Mode == "live" && selection.WithLive {
				selected = selection.matches(doc.Live.GradeID, doc.Live.Summary.RecordingDigest)
			}
			if selected {
				paths = append(paths, path)
				if !selection.DryRun {
					if e = s.io.cleanup(path); e != nil {
						return nil, e
					}
				}
			}
		}
		lanes := []string{}
		if selection.Digest != "" {
			lanes = append(lanes, "replay/"+selection.Digest)
		}
		if selection.WithLive {
			lanes = append(lanes, "live")
		}
		for _, lane := range lanes {
			dest := laneDirectory(dir, lane)
			if e = readLaneDirectory(dir, lane); errors.Is(e, os.ErrNotExist) {
				continue
			} else if e != nil {
				return nil, e
			}
			files, e := os.ReadDir(dest)
			if e != nil {
				return nil, e
			}
			for _, f := range files {
				if !hashFile.MatchString(f.Name()) {
					continue
				}
				path := filepath.Join(dest, f.Name())
				doc, e := readStoredDocument(path)
				if e != nil {
					return nil, e
				}
				if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" || BaselineLane(doc) != lane {
					return nil, errors.New("invalid removal baseline")
				}
				if lane == "live" {
					kept := array{}
					removed := false
					entries, ok := obj(doc["baseline"])["entries"].(array)
					if !ok {
						return nil, errors.New("baseline entries missing")
					}
					for _, v := range entries {
						id := stringField(obj(v)["check_id"])
						standing := obj(obj(doc["standings"])[id])
						if selection.matches(standing["grade_id"], standing["recording_digest"]) {
							removed = true
							delete(obj(doc["standings"]), id)
							delete(obj(doc["live_preimages"]), id)
						} else {
							kept = append(kept, v)
						}
					}
					if !removed {
						continue
					}
					obj(doc["baseline"])["entries"] = kept
					if !selection.DryRun {
						// Stage kept entries before removing the original so a failed
						// preparation leaves them selectable.
						var prepared *PreparedBaseline
						if len(kept) > 0 {
							prepared, e = s.PrepareBaseline(stringField(doc["subject_file_path"]), strictjson.Write(doc))
							if e != nil {
								return nil, e
							}
						}
						if e = s.io.cleanup(path); e != nil {
							return nil, e
						}
						if e = s.io.sync(dest); e != nil {
							return nil, e
						}
						if prepared == nil {
							paths = append(paths, path)
							continue
						}
						if _, e = prepared.Publish(); e != nil {
							return nil, e
						}
					}
				}
				paths = append(paths, path)
				if !selection.DryRun && lane != "live" {
					if e = s.io.cleanup(path); e != nil {
						return nil, e
					}
				}
			}
			if lane != "live" {
				paths = append(paths, dest)
			}
			if !selection.DryRun {
				if e = s.io.sync(dest); e != nil {
					return nil, e
				}
				if lane != "live" {
					if e = s.io.cleanup(dest); e != nil {
						return nil, e
					}
					if e = s.io.sync(filepath.Dir(dest)); e != nil {
						return nil, e
					}
				}
			}
		}
		if !selection.DryRun {
			if e = s.io.sync(dir); e != nil {
				return nil, e
			}
		}
	}
	return paths, recordErrors
}
func (r Removal) matches(grade, digest any) bool {
	if r.GradeID != "" {
		return grade == r.GradeID
	}
	return digest == r.Digest
}

// removalRecord deliberately decodes only selection metadata. The JSON decoder
// skips judge_input without imposing the baseline parser's depth-64 bound; the
// writer wraps judge input (whose own bound is 64) in the record envelope.
type removalRecord struct {
	Mode string `json:"mode"`
	Live struct {
		GradeID string `json:"grade_id"`
		Summary struct {
			RecordingDigest string `json:"recording_digest"`
		} `json:"summary"`
	} `json:"live"`
}

func readRemovalRecord(path string) (removalRecord, error) {
	var doc removalRecord
	data, err := readStoredBytes(path)
	if err == nil {
		err = json.Unmarshal(data, &doc)
	}
	return doc, err
}
func readStoredBytes(path string) ([]byte, error) {
	f, err := openStoredPrivate(path)
	if err != nil {
		return nil, err
	}
	data, err := readBounded(f)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x.json", sha256.Sum256(data)) != filepath.Base(path) {
		return nil, errors.New("stored content digest differs")
	}
	return data, nil
}
func readStoredDocument(path string) (object, error) {
	data, err := readStoredBytes(path)
	if err != nil {
		return nil, err
	}
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: BaselineByteLimit, Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil)
	doc, isObject := v.(object)
	if !ok || !isObject {
		return nil, errors.New("invalid stored document")
	}
	return doc, nil
}

func readBounded(f *os.File) ([]byte, error) {
	data, readErr := io.ReadAll(io.LimitReader(f, BaselineByteLimit+1))
	err := errors.Join(readErr, f.Close())
	if err != nil {
		return nil, err
	}
	if len(data) > BaselineByteLimit {
		return nil, errors.New("stored document too large")
	}
	return data, nil
}

// RemoveRecordingAt opens an existing store without creating directories or
// sweeping approvals. In particular a dry run has no startup side effects.
func RemoveRecordingAt(root string, selection Removal) ([]string, error) {
	if !filepath.IsAbs(root) {
		return nil, ErrRootRequired
	}
	if err := readDirectory(root); errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	} else if err != nil {
		return nil, err
	}
	return (&Store{root: root}).RemoveRecording(selection)
}
