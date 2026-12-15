package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// LaunchState describes files present, without deciding recovery or outcomes.
type LaunchState string

const (
	Committed           LaunchState = "committed"
	MarkedWithoutRecord LaunchState = "marked_without_record"
	LaunchOnly          LaunchState = "launch_only"
)

type StoredLaunch struct {
	Launch      LaunchRecord
	Process     *ProcessRecord
	Sent        *PromptSent
	Observation *ObservationRecord
	State       LaunchState
}

func readTrial[T TrialFile](path string) (T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		var zero T
		return zero, err
	}
	return DecodeTrialFile[T](data)
}
func (s *TrialStore) ReadLaunch(subject string, launch uint64) (LaunchRecord, error) {
	return readTrial[LaunchRecord](filepath.Join(s.launchDir(subject, launch), "launch.json"))
}
func (s *TrialStore) ReadProcess(subject string, launch uint64) (ProcessRecord, error) {
	return readTrial[ProcessRecord](filepath.Join(s.launchDir(subject, launch), "process.json"))
}
func (s *TrialStore) ReadPromptSent(subject string, launch uint64) (PromptSent, error) {
	return readTrial[PromptSent](filepath.Join(s.launchDir(subject, launch), "sent.json"))
}
func (s *TrialStore) ReadObservation(subject string, launch uint64) (ObservationRecord, error) {
	return readTrial[ObservationRecord](filepath.Join(s.launchDir(subject, launch), "observation.json"))
}
func (s *TrialStore) ReadPools(subject string) (PoolSequence, error) {
	return readTrial[PoolSequence](filepath.Join(s.pathDir(subject), "pools.json"))
}

// ReadFrozen reads the current list for earlier=0, or an archived list by ordinal.
func (s *TrialStore) ReadFrozen(subject string, earlier uint64) (FrozenList, error) {
	name := "frozen.json"
	if earlier != 0 {
		name = fmt.Sprintf("frozen-%d.json", earlier)
	}
	return readTrial[FrozenList](filepath.Join(s.pathDir(subject), name))
}
func (s *TrialStore) ReadTombstone(subject string, launch uint64) (DeletionTombstone, error) {
	return readTrial[DeletionTombstone](filepath.Join(s.launchDir(subject, launch), "transcript.deleted.json"))
}
func (s *TrialStore) ReadTranscript(subject string, launch uint64) ([]TranscriptLine, error) {
	data, err := os.ReadFile(filepath.Join(s.launchDir(subject, launch), "transcript.jsonl"))
	if err != nil {
		return nil, err
	}
	lines := []TranscriptLine{}
	if len(data) == 0 {
		return lines, nil
	}
	if data[len(data)-1] != '\n' {
		return nil, errors.New("incomplete transcript line")
	}
	for _, raw := range bytes.Split(data[:len(data)-1], []byte{'\n'}) {
		line, err := DecodeTrialFile[TranscriptLine](raw)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// Launches lists numeric launch directories in counter order. Missing subjects
// have an empty list. Unreadable or syntactically malformed artifacts return errors.
func (s *TrialStore) Launches(subject string) ([]StoredLaunch, error) {
	entries, err := os.ReadDir(s.pathDir(subject))
	if errors.Is(err, os.ErrNotExist) {
		return []StoredLaunch{}, nil
	}
	if err != nil {
		return nil, err
	}
	var counters []uint64
	for _, entry := range entries {
		n, err := strconv.ParseUint(entry.Name(), 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != entry.Name() || !entry.IsDir() {
			continue
		}
		counters = append(counters, n)
	}
	sort.Slice(counters, func(i, j int) bool { return counters[i] < counters[j] })
	out := make([]StoredLaunch, 0, len(counters))
	for _, n := range counters {
		launch, err := s.ReadLaunch(subject, n)
		// A stop before publishing launch.json may leave an empty directory.
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		item := StoredLaunch{Launch: launch, State: LaunchOnly}
		process, err := s.ReadProcess(subject, n)
		if err == nil {
			item.Process = &process
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		sent, err := s.ReadPromptSent(subject, n)
		if err == nil {
			item.Sent = &sent
			item.State = MarkedWithoutRecord
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		observation, err := s.ReadObservation(subject, n)
		if err == nil {
			item.Observation = &observation
			item.State = Committed
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// DeleteTranscripts deletes committed trials' transcripts, optionally before a
// time (strictly), without recovery. The caller holds the subject-file lock.
// The returned list is command output; it is not a new store file.
func (s *TrialStore) DeleteTranscripts(subject string, before *time.Time, now time.Time, dryRun bool) (DeletionList, error) {
	list := DeletionList{DryRun: dryRun, Transcripts: []DeletedTranscript{}}
	launches, err := s.Launches(subject)
	if err != nil {
		return list, err
	}
	for _, launch := range launches {
		if launch.Observation == nil {
			continue
		}
		if before != nil {
			ended, err := time.Parse(time.RFC3339, launch.Observation.Ended)
			if err != nil {
				return list, err
			}
			if !ended.Before(*before) {
				continue
			}
		}
		dir := s.launchDir(subject, launch.Launch.Launch)
		transcript := filepath.Join(dir, "transcript.jsonl")
		data, err := os.ReadFile(transcript)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return list, err
		}
		tombstone, err := s.ReadTombstone(subject, launch.Launch.Launch)
		if errors.Is(err, os.ErrNotExist) {
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			if launch.Observation.Transcript != nil {
				digest = launch.Observation.Transcript.SHA256
			}
			tombstone = DeletionTombstone{SHA256: digest, Deleted: now.UTC().Format("2006-01-02T15:04:05Z")}
		} else if err != nil {
			return list, err
		}
		if !dryRun {
			if err := s.write(dir, "transcript.deleted.json", tombstone); err != nil {
				return list, err
			}
			if err := os.Remove(transcript); err != nil {
				return list, err
			}
			if err := s.io.sync(dir); err != nil {
				return list, err
			}
		}
		list.Transcripts = append(list.Transcripts, DeletedTranscript{Launch: launch.Launch.Launch, SHA256: tombstone.SHA256})
	}
	return list, nil
}
