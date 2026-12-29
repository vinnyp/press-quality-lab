package recording

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// StartedFile belongs to the run, but survives disposable workspace cleanup.
const StartedFile = "started-sets.json"

type Started struct {
	Removed   bool   `json:"removed,omitempty"`
	Directory string `json:"directory"`
	GradeID   string `json:"grade_id"`
	Digest    string `json:"digest,omitempty"`
}

func readRegular(root *os.Root, name string, limit int64) ([]byte, error) {
	return readFile(root, name, limit, true)
}
func readFile(root *os.Root, name string, limit int64, exact bool) (data []byte, err error) {
	if strings.Contains(name, "/") {
		child, err := openDirectory(root, filepath.Dir(name))
		if err != nil {
			return nil, err
		}
		data, err := readFile(child, filepath.Base(name), limit, exact)
		return data, errors.Join(err, child.Close())
	}
	f, err := throwaway.OpenChild(root, name, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || exact && info.Size() > limit {
		return nil, ErrUnusable
	}
	data, err = io.ReadAll(io.LimitReader(f, limit+1))
	if exact && int64(len(data)) > limit {
		return nil, ErrUnusable
	}
	return data, err
}

func openDirectory(parent *os.Root, name string) (root *os.Root, err error) {
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("recording target is not a directory or is a link")
	}
	pinned, err := throwaway.OpenChild(parent, name, os.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, pinned.Close()) }()
	root, err = parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		return nil, errors.Join(err, root.Close(), ErrUnusable)
	}
	return root, nil
}

func readStarted(root *os.Root) ([]Started, error) {
	data, err := readRegular(root, StartedFile, 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Started
	if err = json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Removed && hexID(e.Digest, 64) {
			continue
		}
		if !filepath.IsAbs(e.Directory) || !hexID(e.GradeID, 32) {
			return nil, ErrUnusable
		}
	}
	return entries, nil
}

func writeStarted(root *os.Root, entries []Started) error {
	return writeStartedUsing(root, entries, (*os.File).Write)
}

func writeStartedUsing(root *os.Root, entries []Started, write func(*os.File, []byte) (int, error)) (err error) {
	if len(entries) == 0 {
		err := root.Remove(StartedFile)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	pending := ".started-sets-" + rand.Text()
	f, err := root.OpenFile(pending, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			e := root.Remove(pending)
			if !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}()
	_, err = write(f, data)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return root.Rename(pending, StartedFile)
}

// Track is durable before the first set file is written. The caller creates
// the set only after tracking, so a killed run cannot leave an unlisted set.
func Track(run, directory, gradeID string) (err error) {
	directory, err = ResolveTarget(directory)
	if err != nil {
		return err
	}
	if !hexID(gradeID, 32) {
		return ErrUnusable
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, err := readStarted(root)
	if err != nil {
		return err
	}
	return writeStarted(root, append(entries, Started{Directory: directory, GradeID: gradeID}))
}

func hexID(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// VisitStarted visits only the retained lists under the engine's run parent.
// Updating one list uses atomic publication; other runs' lists are independent.
func VisitStarted(parent string, visit func(Started) (bool, error), dry bool, reports ...io.Writer) (err error) {
	report := io.Writer(os.Stderr)
	if len(reports) > 0 {
		report = reports[0]
	}
	note := func(path string, cause error) {
		if _, e := fmt.Fprintf(report, "Cannot inspect recording list %q: %q\n", path, cause.Error()); e != nil {
			return
		}
	}
	root, err := throwaway.OpenPrivateParent(parent)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		note(parent, err)
		return nil
	}
	defer func() {
		if e := root.Close(); e != nil {
			note(parent, e)
		}
	}()
	dir, err := root.Open(".")
	if err != nil {
		note(parent, err)
		return nil
	}
	names, err := dir.ReadDir(-1)
	err = errors.Join(err, dir.Close())
	if err != nil {
		note(parent, err)
		return nil
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
	for _, name := range names {
		if !strings.HasPrefix(name.Name(), "pql-run-") || !name.IsDir() {
			continue
		}
		active, e := throwaway.ActiveRun(root, name.Name())
		if e != nil {
			note(name.Name(), e)
			continue
		}
		if active {
			continue
		}
		r, e := openDirectory(root, name.Name())
		if e != nil {
			note(name.Name(), e)
			continue
		}
		entries, e := readStarted(r)
		if e != nil {
			note(name.Name(), errors.Join(e, r.Close()))
			continue
		}
		kept := []Started{}
		changed := false
		for _, entry := range entries {
			if entry.Removed {
				_, e := visit(entry)
				if e != nil {
					note(entry.Directory, e)
				}
				kept = append(kept, entry)
				continue
			}
			remove, e := visit(entry)
			if e != nil {
				note(entry.Directory, e)
				kept = append(kept, entry)
				continue
			}
			if remove {
				changed = true
			} else {
				kept = append(kept, entry)
			}
		}
		if changed && !dry {
			e = writeStarted(r, kept)
		}
		e = errors.Join(e, r.Close())
		if e != nil {
			note(name.Name(), e)
		}
	}
	return nil
}

func ownFile(name string) bool {
	name = strings.TrimSuffix(name, ".partial")
	return name == "facts.json" || name == "outcomes.json" || name == "refusals.jsonl" || name == "COMPLETE" || validExchangeName(name)
}

// Deletion holds the validated names and verified provenance of one set.
type Deletion struct {
	Directory, Digest, GradeID string
	Exists                     bool
	Exchanges                  bool
	parent, root               *os.Root
	exchange                   *os.Root
	Files                      []string
}

// InspectDeletion validates names before any mutation. A malformed or missing
// COMPLETE never authorizes digest-based deletion of store data.
func InspectDeletion(directory string) (out Deletion, err error) {
	out.Directory, err = ResolveTarget(directory)
	if err != nil {
		return out, err
	}
	parent, err := os.OpenRoot(filepath.Dir(out.Directory))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer func() {
		if out.parent == nil {
			err = errors.Join(err, parent.Close())
		}
	}()
	root, err := openDirectory(parent, filepath.Base(out.Directory))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, root.Close())
			if out.exchange != nil {
				err = errors.Join(err, out.exchange.Close())
			}
		}
	}()
	out.Exists = true
	var entries []plan.Entry
	var total int64
	hasFacts, hasOutcomes, hasPartial := false, false, false
	usable := true
	var walk func(*os.Root, string) error
	walk = func(r *os.Root, prefix string) error {
		d, e := r.Open(".")
		if e != nil {
			return e
		}
		names, e := d.ReadDir(-1)
		e = errors.Join(e, d.Close())
		if e != nil {
			return e
		}
		sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
		for _, n := range names {
			name := prefix + n.Name()
			if name == "exchanges" && n.IsDir() {
				out.Exchanges = true
				child, e := openDirectory(r, n.Name())
				if e != nil {
					return e
				}
				entries = append(entries, plan.Entry{Path: name, Directory: true})
				out.exchange = child
				e = walk(child, "exchanges/")
				if e != nil {
					return e
				}
				continue
			}
			if !ownFile(name) {
				return errors.New("foreign recording entry")
			}
			// An own-name link makes the set unusable, but deletion unlinks the
			// name itself. Its destination never supplies digest or grade metadata.
			if n.Type()&os.ModeSymlink != 0 {
				out.Files = append(out.Files, name)
				usable = false
				continue
			}
			if !n.Type().IsRegular() {
				return errors.New("recording entry is not a file")
			}
			digest, size, e := deletionHash(r, n.Name(), (1<<30)-65-total)
			if e != nil {
				return e
			}
			if digest == "" {
				usable = false
			}
			out.Files = append(out.Files, name)
			hasFacts = hasFacts || name == "facts.json"
			hasOutcomes = hasOutcomes || name == "outcomes.json"
			hasPartial = hasPartial || strings.HasSuffix(name, ".partial")
			if !strings.HasSuffix(name, ".partial") && name != "COMPLETE" {
				entries = append(entries, plan.Entry{Path: name, Digest: digest})
				if name != "refusals.jsonl" {
					total += size
					if total+65 >= 1<<30 {
						usable = false
					}
				}
			}
			if name == "facts.json" {
				out.GradeID = deletionGradeID(r, n.Name())
			}
		}
		return nil
	}
	if err = walk(root, ""); err != nil {
		return out, err
	}
	marker, e := readRegular(root, "COMPLETE", 65)
	if usable && hasFacts && hasOutcomes && !hasPartial && e == nil && len(marker) == 65 && marker[64] == '\n' && total+65 < 1<<30 {
		digest, e := plan.SeedDigest(entries)
		if e == nil && string(marker[:64]) == digest {
			out.Digest = digest
		}
	}
	out.parent, out.root = parent, root
	return out, nil
}

// Close releases the pinned inspection handles without deleting anything.
func (d *Deletion) Close() error {
	var err error
	if d.exchange != nil {
		err = d.exchange.Close()
	}
	if d.root != nil {
		err = errors.Join(err, d.root.Close())
	}
	if d.parent != nil {
		err = errors.Join(err, d.parent.Close())
	}
	d.exchange, d.root, d.parent = nil, nil, nil
	return err
}

func (d *Deletion) Remove() (err error) {
	if !d.Exists {
		return nil
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	parent, root := d.parent, d.root
	if parent == nil || root == nil {
		return ErrUnusable
	}
	for _, name := range d.Files {
		r, local := root, name
		if strings.HasPrefix(name, "exchanges/") {
			r, local = d.exchange, strings.TrimPrefix(name, "exchanges/")
		}
		if r == nil {
			return ErrUnusable
		}
		if err = r.Remove(local); err != nil {
			return err
		}
	}
	if e := root.Remove("exchanges"); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	expected, e := root.Stat(".")
	if e != nil {
		return e
	}
	actual, e := parent.Lstat(filepath.Base(d.Directory))
	if e != nil {
		return e
	}
	if !os.SameFile(expected, actual) {
		return ErrUnusable
	}
	return parent.Remove(filepath.Base(d.Directory))
}

// Recover removes only QL55 partial names; links and foreign names are never
// opened or traversed. Missing sets remain listed until explicit deletion.
func Recover(parent string, report io.Writer) error {
	return VisitStarted(parent, func(s Started) (removed bool, err error) {
		if s.Removed {
			return false, nil
		}
		p, err := os.OpenRoot(filepath.Dir(s.Directory))
		if errors.Is(err, os.ErrNotExist) {
			return false, reportUnusable(report, s)
		}
		if err != nil {
			return false, err
		}
		defer func() { err = errors.Join(err, p.Close()) }()
		root, err := openDirectory(p, filepath.Base(s.Directory))
		if errors.Is(err, os.ErrNotExist) {
			return false, reportUnusable(report, s)
		}
		if err != nil {
			return false, err
		}
		defer func() { err = errors.Join(err, root.Close()) }()
		if s.Digest != "" {
			marker, e := readRegular(root, "COMPLETE", 65)
			if e == nil && string(marker) == s.Digest+"\n" {
				return false, nil
			}
		}
		var clean func(*os.Root, string) error
		clean = func(r *os.Root, prefix string) error {
			dir, e := r.Open(".")
			if e != nil {
				return e
			}
			names, e := dir.ReadDir(-1)
			e = errors.Join(e, dir.Close())
			if e != nil {
				return e
			}
			for _, n := range names {
				name := prefix + n.Name()
				if name == "exchanges" && n.IsDir() {
					c, e := openDirectory(r, n.Name())
					if e != nil {
						return e
					}
					e = errors.Join(clean(c, "exchanges/"), c.Close())
					if e != nil {
						return e
					}
				} else if strings.HasSuffix(name, ".partial") && ownFile(name) && n.Type().IsRegular() {
					f, e := throwaway.OpenChild(r, n.Name(), os.O_RDONLY)
					if e != nil {
						return e
					}
					if e = f.Close(); e != nil {
						return e
					}
					if e = r.Remove(n.Name()); e != nil {
						return e
					}
				}
			}
			return nil
		}
		if err = clean(root, ""); err != nil {
			return false, err
		}
		if s.Digest != "" {
			return false, reportUnusable(report, s)
		}
		if _, err = root.Lstat("COMPLETE"); errors.Is(err, os.ErrNotExist) {
			return false, reportUnusable(report, s)
		}
		return false, err
	}, true, report)
}
func reportUnusable(w io.Writer, s Started) error {
	_, err := fmt.Fprintf(w, "Unusable recording set %q (grade %s); remove with pql delete-recording %s\n", s.Directory, s.GradeID, shellWord(s.Directory))
	return err
}
func shellWord(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		quoted := fmt.Sprintf("%q", s)
		return "$'" + strings.ReplaceAll(quoted[1:len(quoted)-1], "'", "\\'") + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// RememberDigest keeps digest selection usable even after the directory is gone.
func RememberDigest(run, directory, digest string, workspace ...*throwaway.Workspace) (err error) {
	if !hexID(digest, 64) {
		return ErrUnusable
	}
	directory, err = ResolveTarget(directory)
	if err != nil {
		return err
	}
	var root *os.Root
	if len(workspace) > 0 && workspace[0] != nil {
		root, err = workspace[0].OpenHome(run)
	} else {
		root, err = os.OpenRoot(run)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, err := readStarted(root)
	if err != nil {
		return err
	}
	for i := range entries {
		if entries[i].Directory == directory && !entries[i].Removed {
			entries[i].Digest = digest
		}
	}
	return writeStarted(root, entries)
}

// untrack rolls back pre-registration when exclusive creation was refused.
func untrack(run, directory, id string) (err error) {
	directory, err = ResolveTarget(directory)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, err := readStarted(root)
	if err != nil {
		return err
	}
	kept := []Started{}
	for _, entry := range entries {
		if entry.Removed || entry.Directory != directory || entry.GradeID != id {
			kept = append(kept, entry)
		}
	}
	return writeStarted(root, kept)
}

// deletionHash retains only a digest, including for files too large to verify.
func deletionHash(root *os.Root, name string, limit int64) (digest string, size int64, err error) {
	f, err := throwaway.OpenChild(root, name, os.O_RDONLY)
	if err != nil {
		return "", 0, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, ErrUnusable
	}
	if name == "refusals.jsonl" {
		limit = 64 << 20
	}
	if limit <= 0 {
		return "", 0, nil
	}
	h := sha256.New()
	size, err = io.Copy(h, io.LimitReader(f, limit+1))
	if size > limit {
		return "", size, nil
	}
	return hex.EncodeToString(h.Sum(nil)), size, err
}

// deletionGradeID reads metadata token by token instead of retaining facts.json.
// Invalid JSON supplies no provenance, as an unverified COMPLETE supplies none.
func deletionGradeID(root *os.Root, name string) string {
	f, err := throwaway.OpenChild(root, name, os.O_RDONLY)
	if err != nil {
		return ""
	}
	id, valid := gradeIDTokens(io.LimitReader(f, 1<<30))
	if err := f.Close(); err != nil {
		return ""
	}
	if !valid {
		return ""
	}
	return id
}

func gradeIDTokens(input io.Reader) (string, bool) {
	// Every string in a schema-valid facts document fits well below this quota,
	// including JSON escapes. Count string bytes but not surrounding whitespace:
	// whitespace and a document made of many small tokens have no smaller bound.
	bounded := &deletionTokenReader{input: input}
	d := json.NewDecoder(bounded)
	next := func() (json.Token, error) { bounded.remaining = 64 << 10; return d.Token() }
	d.UseNumber()
	token, err := next()
	if err != nil || token != json.Delim('{') {
		return "", false
	}
	id := ""
	valid := true
	for d.More() {
		token, err = next()
		if err != nil {
			return "", false
		}
		name, ok := token.(string)
		if !ok {
			return "", false
		}
		token, err = next()
		if err != nil {
			return "", false
		}
		if strings.EqualFold(name, "grade_id") {
			value, ok := token.(string)
			if !ok {
				valid = false
			} else if hexID(value, 32) {
				id = value
			} else {
				id = ""
			}
		}
		depth := 0
		if delimiter, ok := token.(json.Delim); ok && (delimiter == '{' || delimiter == '[') {
			depth = 1
		}
		for depth > 0 {
			token, err = next()
			if err != nil {
				return "", false
			}
			if delimiter, ok := token.(json.Delim); ok {
				switch delimiter {
				case '{', '[':
					depth++
				case '}', ']':
					depth--
				}
			}
		}
	}
	if token, err = next(); err != nil || token != json.Delim('}') {
		return "", false
	}
	if _, err = next(); !errors.Is(err, io.EOF) {
		return "", false
	}
	return id, valid
}

// deletionTokenReader bounds the decoder's token allocation, not document size.
// The decoder can buffer ahead, so quote state follows the underlying reader.
type deletionTokenReader struct {
	input           io.Reader
	remaining       int
	quoted, escaped bool
}

func (r *deletionTokenReader) Read(p []byte) (int, error) {
	n, err := r.input.Read(p)
	for i, b := range p[:n] {
		if r.quoted || b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			if r.remaining == 0 {
				return i, ErrUnusable
			}
			r.remaining--
		}
		if r.escaped {
			r.escaped = false
		} else if r.quoted && b == '\\' {
			r.escaped = true
		} else if b == '"' {
			r.quoted = !r.quoted
		}
	}
	return n, err
}

// MarkRemovedDigest retains an explicit digest deletion even if no run started it.
func MarkRemovedDigest(parent, digest string) (err error) {
	if !hexID(digest, 64) {
		return ErrUnusable
	}
	found := false
	if err = VisitStarted(parent, func(s Started) (bool, error) { found = found || s.Digest == digest && s.Removed; return false, nil }, true); err != nil || found {
		return err
	}
	if err = os.Mkdir(parent, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	p, err := throwaway.OpenPrivateParent(parent)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	name := "pql-run-" + rand.Text()
	if err = p.Mkdir(name, 0700); err != nil {
		return err
	}
	root, err := p.OpenRoot(name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return writeStarted(root, []Started{{Digest: digest, Removed: true}})
}
