package recording

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// setLimit is QL32's bound, including COMPLETE and excluding refusals.jsonl.
// Tests lower it without allocating a gigabyte.
var setLimit uint64 = 1 << 30

var ErrBound = errors.New("recording_bound")
var ErrUnusable = errors.New("recording set unusable")

func validExchangeName(name string) bool {
	if len(name) != len("exchanges/")+64+len(".jsonl") || !strings.HasPrefix(name, "exchanges/") || !strings.HasSuffix(name, ".jsonl") {
		return false
	}
	for _, c := range name[len("exchanges/") : len("exchanges/")+64] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Scan confirms the already-masked traffic texts in a file. The caller owns
// their decoding and replacement spans; JSON syntax and engine-written fields
// are excluded (QL55's two scan-scope decisions). It is called before writing
// and again on the bytes read from disk before COMPLETE.
type Scan func([]byte) error

type keptFile struct {
	data []byte
	scan Scan
}

// Writer publishes a write-once recording set. A failed operation permanently
// prevents completion. Close leaves incomplete sets in place for recovery.
// It is used by the grade owner, after synchronizing relay callbacks.
type Writer struct {
	run       string
	directory string
	root      *os.Root
	files     map[string]keptFile
	size      uint64
	unusable  bool
	complete  bool
	// Tests inject a short write, changed bytes, or a stop before publication.
	write         func(*os.File, []byte) (int, error)
	beforeCompare func(*os.Root, string) error
	beforeRename  func() error
}

// CheckLocation performs QL24's free checks without creating the set. Supplied
// credentials and the loopback origin determine synthetic eligibility before
// identity is checked; Create requires the actual pair of synthetic facts.
func CheckLocation(path string, synthetic bool) (err error) {
	parent, name, err := location(path, synthetic)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	if _, err = parent.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			return errors.New("recording location exists")
		}
		return err
	}
	// A private disposable file probes writability without occupying the target.
	probe := ".pql-recording-probe-" + rand.Text()
	f, err := parent.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, writeErr := f.Write([]byte{0})
	if writeErr == nil && n != 1 {
		writeErr = io.ErrShortWrite
	}
	return errors.Join(writeErr, f.Close(), parent.Remove(probe))
}

func location(path string, synthetic bool) (*os.Root, string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, "", err
	}
	// Resolve the parent, never the final component: a dangling final symlink
	// also counts as an existing target.
	resolved, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return nil, "", err
	}
	if !synthetic {
		for p := resolved; ; p = filepath.Dir(p) {
			if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
				return nil, "", errors.New("recording location inside git working tree")
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, "", err
			}
			if filepath.Dir(p) == p {
				break
			}
		}
	}
	parent, err := os.OpenRoot(resolved)
	return parent, filepath.Base(absolute), err
}

// Create exclusively creates the target after identity verification. Neither
// synthetic fact alone grants the git-working-tree exception.
func Create(path string, loopbackIdentity, syntheticCredentials bool) (w *Writer, err error) {
	parent, name, err := location(path, loopbackIdentity && syntheticCredentials)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	if err = parent.Mkdir(name, 0700); err != nil {
		return nil, err
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return &Writer{directory: path, root: root, files: map[string]keptFile{}, write: (*os.File).Write}, nil
}

// Write keeps one complete file; callers group exchange lines by canonical-key
// digest before calling. Facts must be first and outcomes follow exchanges.
// scan must be explicit, including for an engine-only file whose scan is empty.
func (w *Writer) Write(name string, data []byte, scan Scan) (err error) {
	if w.unusable || w.complete {
		return ErrUnusable
	}
	defer func() {
		if err != nil {
			w.unusable = true
		}
	}()
	if scan == nil {
		return errors.New("recording scan required")
	}
	if name != "facts.json" && name != "outcomes.json" && name != "refusals.jsonl" && !validExchangeName(name) {
		return errors.New("invalid recording file name")
	}
	if _, exists := w.files[name]; exists {
		return errors.New("recording file already written")
	}
	if len(w.files) == 0 && name != "facts.json" {
		return errors.New("recording facts must be first")
	}
	if _, exists := w.files["outcomes.json"]; exists {
		return errors.New("recording outcomes must be last")
	}
	if name != "refusals.jsonl" {
		// Reaching the limit triggers QL32, as in RelayStore's accounting.
		if uint64(len(data)) >= setLimit || w.size >= setLimit-uint64(len(data)) {
			return ErrBound
		}
	}
	if err = scan(data); err != nil {
		return err
	}
	if validExchangeName(name) {
		if err = w.root.Mkdir("exchanges", 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	if err = w.publish(name, data); err != nil {
		return err
	}
	w.files[name] = keptFile{bytes.Clone(data), scan}
	if name != "refusals.jsonl" {
		w.size += uint64(len(data))
	}
	return nil
}

func (w *Writer) publish(name string, data []byte) (err error) {
	partial := name + ".partial"
	f, err := w.root.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			removeErr := w.root.Remove(partial)
			if !errors.Is(removeErr, os.ErrNotExist) {
				err = errors.Join(err, removeErr)
			}
		}
	}()
	n, writeErr := w.write(f, data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr == nil {
		writeErr = f.Sync()
	}
	err = errors.Join(writeErr, f.Close())
	if err != nil {
		return err
	}
	if w.beforeCompare != nil {
		if err = w.beforeCompare(w.root, partial); err != nil {
			return err
		}
	}
	got, err := w.read(partial, len(data))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return errors.New("recording read-back mismatch")
	}
	if w.beforeRename != nil {
		if err = w.beforeRename(); err != nil {
			return err
		}
	}
	return w.root.Rename(partial, name)
}

// Complete is called only after the judge and outcomes publication. It compares
// and scans the disk files again, then publishes the content digest last.
func (w *Writer) Complete() (digest string, err error) {
	if w.unusable || w.complete {
		return "", ErrUnusable
	}
	defer func() {
		if err != nil {
			w.unusable = true
		}
	}()
	if _, ok := w.files["outcomes.json"]; !ok {
		return "", errors.New("recording outcomes missing")
	}
	var entries []plan.Entry
	names := make([]string, 0, len(w.files))
	for name := range w.files {
		names = append(names, name)
	}
	sort.Strings(names)
	hasExchanges := false
	for _, name := range names {
		kept := w.files[name]
		info, e := w.root.Lstat(name)
		if e != nil {
			return "", e
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("recording file not regular")
		}
		data, e := w.read(name, len(kept.data))
		if e != nil {
			return "", e
		}
		if !bytes.Equal(data, kept.data) {
			return "", errors.New("recording changed before completion")
		}
		if e = kept.scan(data); e != nil {
			return "", e
		}
		entries = append(entries, plan.Entry{Path: name, Data: data})
		hasExchanges = hasExchanges || validExchangeName(name)
	}
	if hasExchanges {
		entries = append(entries, plan.Entry{Path: "exchanges", Directory: true})
	}
	// Reject unlisted names, including partials and links, before publication.
	err = fs.WalkDir(w.root.FS(), ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == "." || path == "exchanges" && d.IsDir() && hasExchanges {
			return nil
		}
		if _, ok := w.files[path]; !ok {
			return errors.New("foreign recording entry")
		}
		if !d.Type().IsRegular() {
			return errors.New("recording entry not regular")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	digest, err = plan.SeedDigest(entries)
	if err != nil {
		return "", err
	}
	if setLimit <= 65 || w.size >= setLimit-65 {
		return "", ErrBound
	}
	if w.run != "" {
		if err = RememberDigest(w.run, w.directory, digest); err != nil {
			return "", err
		}
	}
	if err = w.publish("COMPLETE", []byte(digest+"\n")); err != nil {
		return "", err
	}
	w.complete = true
	return digest, nil
}

func (w *Writer) Close() error { return w.root.Close() }

func (w *Writer) Unusable() bool { return w.unusable }

// NoTraffic is the scan policy for files containing only declared or computed
// engine fields. The explicit name prevents accidental whole-JSON scans.
func NoTraffic([]byte) error { return nil }

// Confirmed binds a live scan to the exact masked bytes it certified. A caller
// retains the masked texts and replacement spans in confirm, never raw traffic.
func Confirmed(data []byte, confirm func() bool) Scan {
	expected := bytes.Clone(data)
	return func(got []byte) error {
		if !bytes.Equal(expected, got) {
			return errors.New("recording scan bytes changed")
		}
		if confirm() {
			return errors.New("recording masking unconfirmed")
		}
		return nil
	}
}

// read never allocates beyond the expected file length plus one byte, even
// when another process changes the file after publication.
func (w *Writer) read(name string, expected int) (data []byte, err error) {
	return readFile(w.root, name, int64(expected), false)
}

// CreateStarted records ownership durably before creating the set.
func CreateStarted(run, gradeID, path string, loopbackIdentity, syntheticCredentials bool) (*Writer, error) {
	if err := Track(run, path, gradeID); err != nil {
		return nil, err
	}
	w, err := Create(path, loopbackIdentity, syntheticCredentials)
	if err != nil {
		return nil, errors.Join(err, untrack(run, path, gradeID))
	}
	w.run = run
	return w, nil
}
