package throwaway

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// LiveScanOptions bounds the QL47 home scan. Visit receives each regular file's
// bounded bytes and its original mode; it must not retain the bytes.
type LiveScanOptions struct {
	Store    string
	StoreMax int64
	Visit    func(string, []byte, uint32)
	Entry    func(string, os.FileInfo)
}

// ScanLiveHome inspects a used home without changing its permissions.
func ScanLiveHome(home string, o LiveScanOptions) (ScanResult, error) {
	return scanLiveHome(home, o, max(FileScanLimit, o.StoreMax), TotalScanLimit+o.StoreMax)
}
func scanLiveHome(home string, o LiveScanOptions, fileLimit, totalLimit int64) (out ScanResult, err error) {
	return scanLiveHomeWith(home, o, fileLimit, totalLimit, defaultHomeHooks(openHomeFile))
}
func scanLiveHomeWith(home string, o LiveScanOptions, fileLimit, totalLimit int64, hooks homeHooks) (out ScanResult, err error) {
	root, e := os.OpenRoot(home)
	if e != nil {
		out.Unreadable = true
		return out, nil
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, e := homeNamesWith(root, false, hooks)
	if e != nil {
		out.BoundReached = homeBound(e)
		out.Unreadable = !homeBound(e)
	}
	remaining := totalLimit
	deadline := hooks.now().Add(MaxWalkDuration)
	var storeBytes int64
	for _, entry := range entries {
		if !hooks.now().Before(deadline) {
			out.BoundReached = true
			break
		}
		if o.Entry != nil {
			o.Entry(entry.Path, entry.Info)
		}
		switch entry.Kind {
		case "link":
			target, e := root.Readlink(entry.Path)
			if e != nil {
				out.Unreadable = true
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(filepath.Join(home, entry.Path)), target))
			if filepath.IsAbs(target) {
				resolved = filepath.Clean(target)
			}
			relative, e := filepath.Rel(home, resolved)
			if e != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				out.BoundReached = true
			}
			continue
		case "file":
		default:
			continue
		}
		limit := min(fileLimit, remaining)
		if entry.Size > limit {
			out.BoundReached = true
		}
		// Test readability as found, before any home snapshot can repair its mode.
		if entry.Info.Mode().Perm()&0400 == 0 {
			out.Unreadable = true
			continue
		}
		readErr := withParent(root, entry.Path, func(parent *os.Root, name string) error {
			f, e := hooks.open(parent, name)
			if e != nil {
				return e
			}
			info, e := f.Stat()
			if e != nil || !info.Mode().IsRegular() || !os.SameFile(entry.Info, info) {
				return errors.Join(errHomeUnreadable, e, f.Close())
			}
			if info.Size() > limit || info.Size() != entry.Size {
				out.BoundReached = true
			}
			if entry.Path == o.Store || strings.HasPrefix(entry.Path, o.Store+"/") {
				if info.Size() > o.StoreMax-storeBytes {
					out.BoundReached = true
				} else {
					storeBytes += info.Size()
				}
			}
			b, e := io.ReadAll(io.LimitReader(deadlineReader{r: f, deadline: deadline, now: hooks.now}, limit+1))
			if int64(len(b)) > limit {
				out.BoundReached = true
				b = b[:limit]
			}
			after, statErr := f.Stat()
			if statErr != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
				out.Unreadable = true
			}
			if statErr == nil && (after.Size() > limit || after.Size() != entry.Size) {
				out.BoundReached = true
			}
			e = errors.Join(e, statErr, f.Close())
			remaining -= int64(len(b))
			if o.Visit != nil {
				o.Visit(entry.Path, b, uint32(info.Mode().Perm()))
			}
			return e
		})
		if readErr != nil {
			out.Unreadable = true
		}
	}
	return out, nil
}
