package throwaway

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"time"
)

// LiveMetadata holds exactly QL22's metadata, never file contents or access time.
type LiveMetadata struct {
	Type               os.FileMode
	Inode              uint64
	Size               int64
	Modified, Changed  time.Time
	Absent, Unreadable bool
}
type LiveMetadataSet map[string]LiveMetadata

func liveMetadata(info os.FileInfo) LiveMetadata {
	m := LiveMetadata{Type: info.Mode().Type(), Size: info.Size(), Modified: info.ModTime()}
	st := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if st.Kind() != reflect.Struct {
		m.Unreadable = true
		return m
	}
	var ok bool
	m.Inode, ok = unsignedStatField(st.FieldByName("Ino"))
	if !ok {
		m.Unreadable = true
	}
	ct := st.FieldByName("Ctim")
	if !ct.IsValid() {
		ct = st.FieldByName("Ctimespec")
	}
	if ct.Kind() != reflect.Struct || !ct.FieldByName("Sec").CanInt() || !ct.FieldByName("Nsec").CanInt() {
		m.Unreadable = true
		return m
	}
	m.Changed = time.Unix(ct.FieldByName("Sec").Int(), ct.FieldByName("Nsec").Int())
	return m
}

// RealHomeMetadata walks component by component and never traverses a symlink.
// A directory handle is checked against the lstat before it is used.
func RealHomeMetadata(home, store string, configs []string) (out LiveMetadataSet, err error) {
	return realHomeMetadata(home, store, configs, false, metadataHooks{now: time.Now, entries: MaxWalkEntries})
}

type metadataHooks struct {
	metadata func(os.FileInfo) LiveMetadata
	now      func() time.Time
	entries  int
}

// OfflineHomeMetadata applies QH34: parent links are followed and each listed
// path has its own walk budget. Leaf links and their targets stay distinct.
func OfflineHomeMetadata(home, store string, configs []string) (LiveMetadataSet, error) {
	return realHomeMetadata(home, store, configs, true, metadataHooks{now: time.Now, entries: MaxWalkEntries})
}

func realHomeMetadata(home, store string, configs []string, offline bool, hooks metadataHooks) (out LiveMetadataSet, err error) {
	out = LiveMetadataSet{}
	var root *os.Root
	if offline {
		// No listed place means no metadata can be unreadable (QH34).
		if store == "" && len(configs) == 0 {
			return out, nil
		}
		if home == "" {
			out["."] = LiveMetadata{Unreadable: true}
			return out, nil
		}
	} else {
		root, err = os.OpenRoot(home)
		if err != nil {
			out["."] = LiveMetadata{Unreadable: true}
			return out, nil
		}
		defer func() { err = errors.Join(err, root.Close()) }()
	}
	b := budget{remaining: hooks.entries, deadline: hooks.now().Add(MaxWalkDuration), now: hooks.now}
	var visit func(*os.Root, string, string, bool) error
	visit = func(parent *os.Root, name, relative string, recursive bool) error {
		if err := b.check(true); err != nil {
			out[relative] = LiveMetadata{Unreadable: true}
			return nil
		}
		var info os.FileInfo
		var e error
		if parent == nil {
			info, e = os.Lstat(name)
		} else {
			info, e = parent.Lstat(name)
		}
		if offline && b.check(false) != nil {
			out[relative] = LiveMetadata{Unreadable: true}
			return nil
		}
		if errors.Is(e, fs.ErrNotExist) || offline && errors.Is(e, syscall.ENOTDIR) {
			out[relative] = LiveMetadata{Absent: true}
			return nil
		}
		if e != nil {
			out[relative] = LiveMetadata{Unreadable: true}
			return nil
		}
		out[relative] = liveMetadata(info)
		if offline && hooks.metadata != nil {
			out[relative] = hooks.metadata(info)
		}
		if !recursive || !info.IsDir() {
			return nil
		}
		var child *os.Root
		if parent == nil {
			child, e = os.OpenRoot(name)
		} else {
			child, e = parent.OpenRoot(name)
		}
		if e != nil {
			m := out[relative]
			m.Unreadable = true
			out[relative] = m
			return nil
		}
		after, e := child.Stat(".")
		if e != nil || !os.SameFile(info, after) {
			m := out[relative]
			m.Unreadable = true
			out[relative] = m
			return child.Close()
		}
		f, e := child.Open(".")
		if e != nil {
			m := out[relative]
			m.Unreadable = true
			out[relative] = m
			return child.Close()
		}
		names, e := f.Readdirnames(b.remaining + 1)
		if errors.Is(e, io.EOF) {
			e = nil
		}
		e = errors.Join(e, f.Close())
		if e != nil || len(names) > b.remaining || offline && b.check(false) != nil {
			m := out[relative]
			m.Unreadable = true
			out[relative] = m
			return child.Close()
		}
		sort.Strings(names)
		for _, n := range names {
			if e := visit(child, n, filepath.Join(relative, n), true); e != nil {
				return errors.Join(e, child.Close())
			}
		}
		return child.Close()
	}
	read := func(name string, recursive bool) (err error) {
		if offline {
			b = budget{remaining: hooks.entries, deadline: hooks.now().Add(MaxWalkDuration), now: hooks.now}
			// Lstat follows parent links, never the leaf. Known parent names need
			// execute permission only; opening a parent for listing would demand
			// read permission even when its child's metadata is readable.
			if !filepath.IsLocal(name) {
				out[name] = LiveMetadata{Unreadable: true}
				return nil
			}
			return visit(nil, filepath.Join(home, name), name, recursive)
		}
		if !filepath.IsLocal(name) {
			out[name] = LiveMetadata{Unreadable: true}
			return nil
		}
		parts := strings.Split(filepath.Clean(name), string(filepath.Separator))
		parent := root
		defer func() {
			if parent != root {
				err = errors.Join(err, parent.Close())
			}
		}()
		for i, p := range parts[:len(parts)-1] {
			prefix := filepath.Join(parts[:i+1]...)
			info, e := parent.Lstat(p)
			if errors.Is(e, fs.ErrNotExist) {
				out[name] = LiveMetadata{Absent: true}
				return nil
			}
			if e != nil {
				out[prefix] = LiveMetadata{Unreadable: true}
				return nil
			}
			if !info.IsDir() {
				out[prefix] = liveMetadata(info)
				return nil
			}
			next, e := parent.OpenRoot(p)
			if e != nil {
				out[prefix] = LiveMetadata{Unreadable: true}
				return nil
			}
			after, e := next.Stat(".")
			if e != nil || !os.SameFile(info, after) {
				out[prefix] = LiveMetadata{Unreadable: true}
				return next.Close()
			}
			if parent != root {
				if e := parent.Close(); e != nil {
					return errors.Join(e, next.Close())
				}
			}
			parent = next
		}
		return visit(parent, parts[len(parts)-1], name, recursive)
	}
	if store != "" {
		for _, n := range []string{store, store + "-wal", store + "-journal"} {
			if err := read(n, false); err != nil {
				return out, err
			}
		}
	}
	for _, n := range configs {
		if err := read(n, true); err != nil {
			return out, err
		}
	}
	return out, nil
}
