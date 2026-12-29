package throwaway

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"syscall"
	"time"
)

// HomeEntry retains content identity only. Unreadable entries remain visible.
type HomeEntry = observe.HomeEntry
type HomeSnapshot = observe.HomeSnapshot
type homeFile interface {
	io.Reader
	Stat() (os.FileInfo, error)
	Close() error
}
type homeOpener func(*os.Root, string) (homeFile, error)
type homeHooks struct {
	root              func(string) (*os.Root, error)
	allowOtherDevices bool
	device            deviceReader
	listed            func(string)
	missingMetadata   func(string)
	entryLimit        int
	open              homeOpener
	chmod             func(*os.Root, string, os.FileMode) error
	now               func() time.Time
	openRoot          func(*os.Root, string) (*os.Root, error)
	openDirectory     func(*os.Root) (*os.File, error)
}

func defaultHomeHooks(open homeOpener) homeHooks {
	return homeHooks{root: func(home string) (*os.Root, error) { return openStandaloneHome(home) }, openRoot: func(r *os.Root, n string) (*os.Root, error) { return openHomeRoot(r, n) }, openDirectory: func(r *os.Root) (*os.File, error) {
		return r.OpenFile(".", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	}, open: open, chmod: func(r *os.Root, n string, m os.FileMode) error { return chmodHomeEntry(r, n, m) }, now: time.Now, entryLimit: MaxWalkEntries}
}

const MaxHomeDepth = 256

var errHomeUnreadable = errors.New("home entry unreadable")
var errHomeDepth = errors.New("home depth bound reached")

func homeBound(err error) bool {
	return errors.Is(err, ErrEntryLimit) || errors.Is(err, ErrTimeLimit) || errors.Is(err, errHomeDepth)
}
func linked(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || st.Nlink > 1
}
func checkedHomeFile(root *os.Root, name string, h homeHooks) (homeFile, error) {
	if err := checkHomeDevice(root, name, h.device); err != nil {
		return nil, err
	}
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errHomeUnreadable
	}
	if !linked(before) {
		if err := h.chmod(root, name, 0600); err != nil {
			return nil, err
		}
	}
	f, err := h.open(root, name)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, errors.Join(errHomeUnreadable, err, f.Close())
	}
	return f, nil
}

// withParent resolves one component at a time, never re-resolving a full path.
func withParent(root *os.Root, name string, fn func(*os.Root, string) error) error {
	return withParentUsing(root, name, fn, openHomeRoot)
}
func withParentUsing(root *os.Root, name string, fn func(*os.Root, string) error, openRoot func(*os.Root, string) (*os.Root, error)) (err error) {
	parts := strings.Split(name, "/")
	parent := root
	for _, part := range parts[:len(parts)-1] {
		next, e := openRoot(parent, part)
		if parent != root {
			e = errors.Join(e, parent.Close())
		}
		if e != nil {
			if next != nil {
				e = errors.Join(e, next.Close())
			}
			return e
		}
		parent = next
	}
	if parent != root {
		defer func() { err = errors.Join(err, parent.Close()) }()
	}
	return fn(parent, parts[len(parts)-1])
}

func openHomeFile(root *os.Root, name string) (homeFile, error) {
	var f homeFile
	err := withParent(root, name, func(parent *os.Root, leaf string) error {
		var err error
		f, err = openHomeChild(parent, leaf, os.O_RDONLY)
		return err
	})
	return f, err
}

func homeNamesWith(root *os.Root, reset bool, h homeHooks) (entries []HomeEntry, err error) {
	b := budget{remaining: h.entryLimit, deadline: h.now().Add(MaxWalkDuration), now: h.now}
	listedDirectories := map[string]bool{}
	var walk func(*os.Root, string, int) error
	walk = func(parent *os.Root, prefix string, depth int) (err error) {
		if depth > MaxHomeDepth {
			return errHomeDepth
		}
		if err := b.check(false); err != nil {
			return err
		}
		if reset {
			if err := h.chmod(parent, ".", 0700); err != nil {
				return errHomeUnreadable
			}
		}
		f, err := h.openDirectory(parent)
		if err != nil {
			return errHomeUnreadable
		}
		names := []string{}
		for {
			if e := b.check(false); e != nil {
				return errors.Join(e, f.Close())
			}
			batch, e := f.Readdirnames(1)
			names = append(names, batch...)
			if len(names) > b.remaining {
				return errors.Join(ErrEntryLimit, f.Close())
			}
			if e == io.EOF {
				break
			}
			if e != nil {
				return errors.Join(errHomeUnreadable, f.Close())
			}
		}
		if err := f.Close(); err != nil {
			return errors.Join(errHomeUnreadable, err)
		}
		listedDirectories[prefix] = true
		if h.listed != nil {
			h.listed(prefix)
		}
		sort.Strings(names)
		var unreadable error
		for nameIndex, name := range names {
			if err := b.check(true); err != nil {
				if h.missingMetadata != nil {
					for _, remaining := range names[nameIndex:] {
						h.missingMetadata(path.Join(prefix, remaining))
					}
				}
				return errors.Join(unreadable, err)
			}
			info, e := parent.Lstat(name)
			if e != nil {
				if h.missingMetadata != nil {
					h.missingMetadata(path.Join(prefix, name))
				}
				unreadable = errHomeUnreadable
				continue
			}
			kind := "special"
			switch {
			case info.Mode().IsRegular():
				kind = "file"
			case info.IsDir():
				kind = "directory"
			case info.Mode()&os.ModeSymlink != 0:
				kind = "link"
			}
			full := path.Join(prefix, name)
			entries = append(entries, HomeEntry{Path: full, Kind: kind, Size: info.Size(), Info: info})
			entryIndex := len(entries) - 1
			if e := checkInspectionDevice(parent, name, h); e != nil {
				entries[len(entries)-1].Unreadable = true
				unreadable = errHomeUnreadable
				continue
			}
			if kind != "directory" {
				continue
			}
			if reset {
				if e := h.chmod(parent, name, 0700); e != nil {
					entries[entryIndex].Unreadable = true
					unreadable = errHomeUnreadable
					continue
				}
			}
			child, e := h.openRoot(parent, name)
			if e != nil {
				entries[entryIndex].Unreadable = true
				unreadable = errHomeUnreadable
				continue
			}
			e = walk(child, full, depth+1)
			// A failed descendant does not make this directory unreadable.
			if e != nil && !homeBound(e) && !listedDirectories[full] {
				entries[entryIndex].Unreadable = true
			}
			e = errors.Join(e, child.Close())
			if homeBound(e) {
				return errors.Join(unreadable, e)
			}
			if e != nil {
				unreadable = errHomeUnreadable
			}
		}
		return unreadable
	}
	err = walk(root, "", 0)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, err
}

// SnapshotHome reads names, kinds and regular-file contents, never link targets.
func SnapshotHome(home string, workspace *Workspace) (HomeSnapshot, error) {
	return snapshotHomeWith(home, temporaryHomeHooks(workspace))
}
func snapshotHome(home string, open homeOpener) (HomeSnapshot, error) {
	return snapshotHomeWith(home, defaultHomeHooks(open))
}

// SnapshotPlanted uses the digest from planting without reading that file again.
func SnapshotPlanted(home, name, digest string, workspace *Workspace) (HomeSnapshot, error) {
	return snapshotHomeKnown(home, temporaryHomeHooks(workspace), name, digest)
}
func snapshotHomeWith(home string, hooks homeHooks) (HomeSnapshot, error) {
	return snapshotHomeKnown(home, hooks, "", "")
}
func snapshotHomeKnown(home string, hooks homeHooks, knownName, knownDigest string) (out HomeSnapshot, err error) {
	root, err := hooks.root(home)
	if err != nil {
		out.Unreadable = true
		out.WalkFailed = true
		return out, nil
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	hooks.listed = func(name string) { out.ListedDirectories = append(out.ListedDirectories, name) }
	hooks.missingMetadata = func(name string) { out.MissingMetadata = append(out.MissingMetadata, name) }
	out.Entries, err = homeNamesWith(root, true, hooks)
	if err != nil {
		out.Unreadable = true
		out.Incomplete = homeBound(err)
		out.WalkFailed = true
		err = nil
	}
	deadline := hooks.now().Add(MaxWalkDuration)
	for i := range out.Entries {
		if !hooks.now().Before(deadline) {
			out.Unreadable = true
			out.Incomplete = true
			for j := i; j < len(out.Entries); j++ {
				if out.Entries[j].Kind == "file" {
					out.Entries[j].Unreadable = true
				}
			}
			break
		}
		e := &out.Entries[i]
		if e.Kind != "file" {
			continue
		}
		if e.Path == knownName {
			e.Digest = knownDigest
			continue
		}
		readErr := withParent(root, e.Path, func(parent *os.Root, name string) error {
			f, err := checkedHomeFile(parent, name, hooks)
			if err != nil {
				return err
			}
			info, statErr := f.Stat()
			if statErr != nil || !os.SameFile(e.Info, info) {
				return errors.Join(errHomeUnreadable, statErr, f.Close())
			}
			h := sha256.New()
			_, readErr := io.Copy(h, io.LimitReader(deadlineReader{r: f, deadline: deadline, now: hooks.now}, e.Size))
			readErr = errors.Join(readErr, f.Close())
			if readErr == nil && !hooks.now().Before(deadline) {
				readErr = ErrTimeLimit
			}
			if readErr == nil {
				e.Digest = hex.EncodeToString(h.Sum(nil))
			}
			return readErr
		})
		if readErr != nil {
			if homeBound(readErr) {
				out.Incomplete = true
			}
			e.Unreadable = true
			out.Unreadable = true
		}
	}
	return out, nil
}

// HomeDelta reports raw changes before the decision's QP7/QP8 exclusions.
type HomeDelta struct{ Path, Kind, Change, Digest string }

// CompareHomes applies the offline QH25 coverage rules.
func CompareHomes(before, after HomeSnapshot) ([]HomeDelta, bool) {
	return compareHomes(before, after, true)
}

// CompareLiveHomes retains the live/replay comparison rules.
func CompareLiveHomes(before, after HomeSnapshot) ([]HomeDelta, bool) {
	return compareHomes(before, after, false)
}

func compareHomes(before, after HomeSnapshot, offline bool) (changes []HomeDelta, unreadable bool) {
	unreadable = before.Unreadable || after.Unreadable || before.Incomplete || after.Incomplete
	old := map[string]HomeEntry{}
	seen := map[string]bool{}
	beforeUnreadable := before.Unreadable || before.Incomplete
	for _, e := range before.Entries {
		beforeUnreadable = beforeUnreadable || e.Unreadable
		unreadable = unreadable || e.Unreadable
		old[e.Path] = e
	}
	for _, e := range after.Entries {
		unreadable = unreadable || e.Unreadable
		seen[e.Path] = true
		b, ok := old[e.Path]
		change := "modified"
		if !ok && beforeUnreadable {
			continue
		}
		if !ok {
			change = "created"
		}
		if !ok || b.Kind != e.Kind || e.Kind == "file" && !e.Unreadable && !b.Unreadable && b.Digest != e.Digest {
			changes = append(changes, HomeDelta{e.Path, e.Kind, change, e.Digest})
		}
	}
	removalVisible := homeRemovalReader(after)
	unfinished := before.Incomplete || after.Incomplete || !offline && (before.WalkFailed || after.WalkFailed)
	for _, e := range before.Entries {
		if !seen[e.Path] && !unfinished {
			if !offline || removalVisible(e.Path) {
				changes = append(changes, HomeDelta{e.Path, e.Kind, "removed", ""})
			} else {
				unreadable = true
			}
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, unreadable
}

// homeRemovalReader requires positive name-list evidence for every removal.
func homeRemovalReader(snapshot HomeSnapshot) func(string) bool {
	listed := map[string]bool{}
	present := map[string]bool{}
	entries := map[string]HomeEntry{}
	for _, directory := range snapshot.ListedDirectories {
		listed[directory] = true
	}
	for _, name := range snapshot.MissingMetadata {
		present[name] = true
	}
	for _, entry := range snapshot.Entries {
		present[entry.Path] = true
		entries[entry.Path] = entry
	}
	var removed func(string) bool
	removed = func(name string) bool {
		if present[name] {
			return false
		}
		parent := path.Dir(name)
		if parent == "." {
			return listed[""]
		}
		if listed[parent] {
			return true
		}
		if entry, ok := entries[parent]; ok {
			return entry.Kind != "directory"
		}
		return removed(parent)
	}
	return removed
}

// CopySeed creates a fresh home and copies only regular-file bytes and directories.
func CopySeed(seed, home string, workspace *Workspace) (err error) {
	src, err := os.OpenRoot(seed)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	names, err := homeNamesWith(src, false, seedHomeHooks())
	if err != nil {
		return err
	}
	dst, err := createHomeRoot(home, false, workspace)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dst.Close()) }()
	// Parents precede children in byte-wise path order.
	for _, e := range names {
		switch e.Kind {
		case "directory":
			if err = dst.Mkdir(e.Path, 0700); err != nil {
				return homeAccessError(err)
			}
		case "file":
			in, openErr := openSeedFile(src, e.Path)
			if openErr != nil {
				return openErr
			}
			out, openErr := dst.OpenFile(e.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if openErr != nil {
				return errors.Join(homeAccessError(openErr), in.Close())
			}
			_, copyErr := io.Copy(out, in)
			if err = errors.Join(copyErr, in.Close(), out.Close()); err != nil {
				return homeAccessError(err)
			}
		default:
			return fmt.Errorf("seed entry %q is not regular", e.Path)
		}
	}
	return nil
}

// PlantCanary replaces a unique token in a fresh home and backdates access time.
func PlantCanary(home, name, token string, workspace *Workspace) (canary string, err error) {
	defer func() { err = homeAccessError(err) }()
	root, err := openTemporaryHome(home, workspace)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	info, err := root.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("canary path is not regular")
	}
	f, err := openHomeFile(root, name)
	if err != nil {
		return "", err
	}
	data, readErr := io.ReadAll(f)
	if err = errors.Join(readErr, f.Close()); err != nil {
		return "", err
	}
	return plantBytes(root, name, token, data)
}
func plantBytes(root *os.Root, name, token string, data []byte) (string, error) {
	// Count is checked before generating or writing a canary.
	if token == "" {
		return "", errors.New("empty token")
	}
	return replaceCanary(root, name, token, data, rand.Reader)
}
func replaceCanary(root *os.Root, name, token string, data []byte, random io.Reader) (string, error) {
	count := 0
	for start := 0; start <= len(data)-len(token); start++ {
		if bytes.HasPrefix(data[start:], []byte(token)) {
			count++
		}
	}
	if count != 1 {
		return "", errors.New("token must occur once")
	}
	canary, err := DrawCanary(random)
	if err != nil {
		return "", err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(bytes.Replace(data, []byte(token), []byte(canary), 1))
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	err = root.Chtimes(name, info.ModTime().Add(-24*time.Hour), info.ModTime())
	return canary, err
}

// deadlineReader checks the inspection budget between bounded reads.
type deadlineReader struct {
	r        io.Reader
	deadline time.Time
	now      func() time.Time
}

func (r deadlineReader) Read(p []byte) (int, error) {
	now := r.now
	if now == nil {
		now = time.Now
	}
	if !now().Before(r.deadline) {
		return 0, ErrTimeLimit
	}
	return r.r.Read(p[:min(len(p), 64<<10)])
}

// DrawCanary draws QP10's 128-bit, lowercase hexadecimal token.
func DrawCanary(random io.Reader) (string, error) {
	var raw [16]byte
	if _, err := io.ReadFull(random, raw[:]); err != nil {
		return "", err
	}
	return "pqlcanary" + hex.EncodeToString(raw[:]), nil
}
