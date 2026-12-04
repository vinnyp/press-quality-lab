package store

import (
	"crypto/sha256"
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
			doc, e := readStoredDocument(path)
			if e != nil {
				return nil, e
			}
			mode := doc["mode"]
			live := obj(doc["live"])
			selected := mode == "replay" && selection.Digest != "" && obj(live["summary"])["recording_digest"] == selection.Digest
			if mode == "live" && selection.WithLive {
				selected = selection.matches(live["grade_id"], obj(live["summary"])["recording_digest"])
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
						prepared, e := s.PrepareBaseline(stringField(doc["subject_file_path"]), strictjson.Write(doc))
						if e != nil {
							return nil, e
						}
						if _, e = prepared.Publish(); e != nil {
							return nil, e
						}
					}
				}
				paths = append(paths, path)
				if !selection.DryRun {
					if e = s.io.cleanup(path); e != nil {
						return nil, e
					}
				}
			}
			if !selection.DryRun {
				if e = s.io.sync(dest); e != nil {
					return nil, e
				}
			}
		}
		if !selection.DryRun {
			if e = s.io.sync(dir); e != nil {
				return nil, e
			}
		}
	}
	return paths, nil
}
func (r Removal) matches(grade, digest any) bool {
	if r.GradeID != "" {
		return grade == r.GradeID
	}
	return digest == r.Digest
}
func readStoredDocument(path string) (object, error) {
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
