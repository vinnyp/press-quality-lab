package store

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

var hashFile = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

func keyDirectory(root, subject string) string {
	return filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))))
}
func readDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return errors.New("store directory must have mode 0700 and not be a link")
	}
	return nil
}

// ReadBaseline has no creation path. Every considered file is checked before
// selecting the latest timestamp and then greatest content hash.
func ReadBaseline(root, subject string) (strictjson.Object, error) {
	return ReadBaselineLane(root, subject, "offline")
}

// ReadBaselineLane selects only within the mode and recording set requested.
func ReadBaselineLane(root, subject, lane string) (strictjson.Object, error) {
	if !lanePattern.MatchString(lane) {
		return nil, errors.New("invalid baseline lane")
	}
	if root == "" || !filepath.IsAbs(root) {
		return nil, ErrRootRequired
	}
	dir := keyDirectory(root, subject)
	for _, path := range append(append([]string{root, dir}, laneParents(dir, lane)...), laneDirectory(dir, lane)) {
		if err := readDirectory(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, nil
			}
			return nil, err
		}
	}
	files, err := os.ReadDir(laneDirectory(dir, lane))
	if err != nil {
		return nil, err
	}
	var chosen strictjson.Object
	var chosenTime time.Time
	var chosenName string
	for _, entry := range files {
		name := entry.Name()
		if !hashFile.MatchString(name) {
			continue
		}
		path := filepath.Join(laneDirectory(dir, lane), name)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return nil, errors.New("baseline must be a regular file with mode 0600")
		}
		f, err := openBaselineWith(path, os.OpenFile)
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(f, BaselineByteLimit+1))
		err = errors.Join(readErr, f.Close())
		if err != nil {
			return nil, err
		}
		if len(data) > BaselineByteLimit {
			return nil, errors.New("invalid stored baseline: QE4")
		}
		if fmt.Sprintf("%x.json", sha256.Sum256(data)) != name {
			return nil, errors.New("baseline hash does not match filename")
		}
		doc, rule := ParseBaseline(data)
		if rule != "" {
			return nil, fmt.Errorf("invalid stored baseline: %s", rule)
		}
		if BaselineLane(doc) != lane {
			return nil, errors.New("invalid stored baseline: QE4: baseline lane differs")
		}
		if doc["subject_file_path"] != subject {
			return nil, errors.New("baseline subject path differs")
		}
		stamp, ok := doc["created_at"].(string)
		if !ok {
			return nil, errors.New("baseline created_at missing")
		}
		timestamp, err := time.Parse("2006-01-02T15:04:05Z", stamp)
		if err != nil {
			return nil, errors.New("baseline created_at is not a UTC calendar time")
		}
		if !StoredEntriesValid(doc) {
			return nil, errors.New("stored baseline violates X11")
		}
		if chosen == nil || timestamp.After(chosenTime) || timestamp.Equal(chosenTime) && name > chosenName {
			chosen, chosenTime, chosenName = doc, timestamp, name
		}
	}
	return chosen, nil
}
func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
func (s *Store) subjectDirectory(subject string) (string, error) {
	if s == nil || s.root == "" {
		return "", ErrRootRequired
	}
	if err := privateDirectory(s.root); err != nil {
		return "", err
	}
	dir := keyDirectory(s.root, subject)
	if err := privateDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}
func temporary(fs *fileIO, dir string, data []byte) (string, error) {
	return temporaryPrefix(fs, dir, ".baseline-", data)
}

func temporaryPrefix(fs *fileIO, dir, prefix string, data []byte) (string, error) {
	f, err := fs.temporary(dir, prefix)
	if err != nil {
		return "", err
	}
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	return f.Name(), err
}

// WriteMissing publishes the sorted list supplied by the engine.
func (s *Store) WriteMissing(subject string, ids strictjson.Array) (string, error) {
	dir, err := s.subjectDirectory(subject)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "missing")
	if err = privateDirectory(dest); err != nil {
		return "", err
	}
	data := strictjson.Write(ids)
	tmp, err := temporary(s.io, dir, data)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dest, fmt.Sprintf("%x.json", sha256.Sum256(data)))
	if err = s.io.move(tmp, path); err != nil {
		return "", err
	}
	return path, s.io.sync(dest)
}

// PreparedBaseline remains invisible to readers until after the record commits.
type PreparedBaseline struct {
	temporary, path, directory string
	data                       []byte
	io                         *fileIO
}

func (s *Store) PrepareBaseline(subject string, data []byte) (*PreparedBaseline, error) {
	dir, err := s.subjectDirectory(subject)
	if err != nil {
		return nil, err
	}
	lane := "offline"
	if v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: BaselineByteLimit, Depth: 64, NumberChars: 4096, ExponentDigits: 4}, nil); ok {
		if doc, ok := v.(strictjson.Object); ok {
			lane = BaselineLane(doc)
		}
	}
	if !lanePattern.MatchString(lane) {
		return nil, errors.New("invalid baseline lane")
	}
	dest := laneDirectory(dir, lane)
	for _, parent := range laneParents(dir, lane) {
		if err = privateDirectory(parent); err != nil {
			return nil, err
		}
	}
	if err = privateDirectory(dest); err != nil {
		return nil, err
	}
	tmp, err := temporary(s.io, dir, data)
	if err != nil {
		return nil, err
	}
	return &PreparedBaseline{tmp, filepath.Join(dest, fmt.Sprintf("%x.json", sha256.Sum256(data))), dest, data, s.io}, nil
}

// Publish returns whether the baseline is in use even when cleanup fails.
func (b *PreparedBaseline) Publish() (inUse bool, err error) {
	defer func() {
		if err != nil && !inUse {
			err = fmt.Errorf("baseline unpublished at %s (bytes retained at %s): %w", b.path, b.temporary, err)
		}
	}()
	if err := b.io.publish(b.temporary, b.path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return false, err
		}
		info, statErr := os.Lstat(b.path)
		if statErr != nil {
			return false, statErr
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return false, errors.New("existing baseline is not a private regular file")
		}
		data, readErr := os.ReadFile(b.path)
		if readErr != nil {
			return false, readErr
		}
		if !bytes.Equal(data, b.data) {
			return false, errors.New("existing baseline has different bytes")
		}
	}
	if err := b.io.cleanup(b.temporary); err != nil {
		return true, err
	}
	return true, b.io.sync(b.directory)
}

func (f *fileIO) cleanup(path string) error {
	if f != nil && f.remove != nil {
		return f.remove(path)
	}
	return os.Remove(path)
}

// openBaselineWith refuses links at open and checks the opened descriptor again.
func openBaselineWith(path string, open func(string, int, os.FileMode) (*os.File, error)) (*os.File, error) {
	f, err := open(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return nil, errors.Join(errStoredMode, f.Close())
	}
	return f, nil
}

// errStoredMode refuses a stored file that is not a regular file with mode 0600.
var errStoredMode = errors.New("baseline must be a regular file with mode 0600")

var lanePattern = regexp.MustCompile(`^(offline|live|replay/[0-9a-f]{64})$`)

// BaselineLane maps the older formats to the original offline lane.
func BaselineLane(doc strictjson.Object) string {
	if doc["baseline_version"] != "1.2" && doc["baseline_version"] != "1.3" && doc["baseline_version"] != "1.4" && doc["baseline_version"] != "1.5" && doc["baseline_version"] != "2.0" {
		return "offline"
	}
	lane := stringField(doc["lane"])
	return lane
}
func laneDirectory(dir, lane string) string {
	if lane == "offline" {
		return filepath.Join(dir, "baselines")
	}
	return filepath.Join(dir, "baselines", filepath.FromSlash(lane))
}
func laneParents(dir, lane string) []string {
	paths := []string{filepath.Join(dir, "baselines")}
	if len(lane) > len("replay/") && lane[:len("replay/")] == "replay/" {
		paths = append(paths, filepath.Join(dir, "baselines", "replay"))
	}
	return paths
}

// BaselineRefusal describes a pre-collection rejection of a replay baseline.
type BaselineRefusal struct{ Rule, Cause string }

func (e *BaselineRefusal) Error() string { return e.Rule + ": " + e.Cause }

// ValidateReplayBaseline leaves cross-mode comparisons to the judge. A replay
// lane must belong to the requested set. removed records explicit deletion
// of the baseline's set, checked before the other-set refusal (QL25, QL4).
func ValidateReplayBaseline(doc strictjson.Object, digest string, removed bool) error {
	lane := BaselineLane(doc)
	if len(lane) < len("replay/") || lane[:len("replay/")] != "replay/" {
		return nil
	}
	if lane != "replay/"+digest && removed {
		return &BaselineRefusal{"QL25", "baseline_set_gone"}
	}
	if lane != "replay/"+digest {
		return &BaselineRefusal{"QL4", "baseline_other_set"}
	}
	return nil
}

// openStoredPrivate shares the store's no-follow, nonblocking descriptor checks.
func openStoredPrivate(path string) (*os.File, error) { return openBaselineWith(path, os.OpenFile) }

func readLaneDirectory(dir, lane string) error {
	for _, path := range append(laneParents(dir, lane), laneDirectory(dir, lane)) {
		if err := readDirectory(path); err != nil {
			return err
		}
	}
	return nil
}
