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
func ScanLiveHome(home string, o LiveScanOptions, workspace ...*Workspace) (ScanResult, error) {
	return scanLiveHomeWith(home, o, max(FileScanLimit, o.StoreMax), TotalScanLimit+o.StoreMax, temporaryHomeHooks(workspace...))
}
func scanLiveHome(home string, o LiveScanOptions, fileLimit, totalLimit int64) (out ScanResult, err error) {
	return scanLiveHomeWith(home, o, fileLimit, totalLimit, defaultHomeHooks(openHomeFile))
}
func scanLiveHomeWith(home string, o LiveScanOptions, fileLimit, totalLimit int64, hooks homeHooks) (out ScanResult, err error) {
	detail := func(text string) {
		for _, old := range out.LiveDetails {
			if old == text {
				return
			}
		}
		out.LiveDetails = append(out.LiveDetails, text)
	}
	root, e := hooks.root(home)
	if e != nil {
		out.Unreadable = true
		detail("home could not be opened")
		return out, nil
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, e := homeNamesWith(root, false, hooks)
	if e != nil {
		out.BoundReached = homeBound(e)
		out.Unreadable = !homeBound(e)
		switch {
		case errors.Is(e, ErrEntryLimit):
			detail("home entry count bound reached")
		case errors.Is(e, ErrTimeLimit):
			detail("home walk time bound reached")
		case errors.Is(e, errHomeDepth):
			detail("home depth bound reached")
		default:
			detail("home entry could not be read")
		}
	}
	remaining := totalLimit
	deadline := hooks.now().Add(MaxWalkDuration)
	var storeBytes int64
	for _, entry := range entries {
		if !hooks.now().Before(deadline) {
			out.BoundReached = true
			detail("home scan time bound reached")
			break
		}
		if entry.Unreadable {
			out.Unreadable = true
			detail("home/" + entry.Path + ": entry could not be read")
			continue
		}
		if o.Entry != nil {
			o.Entry(entry.Path, entry.Info)
		}
		switch entry.Kind {
		case "link":
			target, e := root.Readlink(entry.Path)
			if e != nil {
				out.Unreadable = true
				detail("home/" + entry.Path + ": link target could not be read")
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(filepath.Join(home, entry.Path)), target))
			if filepath.IsAbs(target) {
				resolved = filepath.Clean(target)
			}
			relative, e := filepath.Rel(home, resolved)
			if e != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				out.BoundReached = true
				detail("home/" + entry.Path + ": link target is outside the home")
			}
			continue
		case "file":
		default:
			continue
		}
		limit := min(fileLimit, remaining)
		if entry.Size > limit {
			out.BoundReached = true
			if entry.Size > fileLimit {
				detail("home/" + entry.Path + ": per-file scan byte bound reached")
			}
			if entry.Size > remaining {
				detail("home total scan byte bound reached")
			}
		}
		// Test readability as found, before any home snapshot can repair its mode.
		if entry.Info.Mode().Perm()&0400 == 0 {
			out.Unreadable = true
			detail("home/" + entry.Path + ": entry could not be read")
			continue
		}
		readErr := withParentUsing(root, entry.Path, func(parent *os.Root, name string) error {
			if err := checkInspectionDevice(parent, name, hooks); err != nil {
				return err
			}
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
				detail("home/" + entry.Path + ": file changed or exceeded its read bound")
			}
			if entry.Path == o.Store || strings.HasPrefix(entry.Path, o.Store+"/") {
				if info.Size() > o.StoreMax-storeBytes {
					out.BoundReached = true
					detail("store_max_bytes bound reached")
				} else {
					storeBytes += info.Size()
				}
			}
			b, e := io.ReadAll(io.LimitReader(deadlineReader{r: f, deadline: deadline, now: hooks.now}, limit+1))
			if int64(len(b)) > limit {
				out.BoundReached = true
				detail("home/" + entry.Path + ": file read byte bound reached")
				b = b[:limit]
			}
			after, statErr := f.Stat()
			if statErr != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
				out.Unreadable = true
				detail("home/" + entry.Path + ": entry changed during the scan")
			}
			if statErr == nil && (after.Size() > limit || after.Size() != entry.Size) {
				out.BoundReached = true
				detail("home/" + entry.Path + ": file changed or exceeded its read bound")
			}
			e = errors.Join(e, statErr, f.Close())
			remaining -= int64(len(b))
			if o.Visit != nil {
				o.Visit(entry.Path, b, uint32(info.Mode().Perm()))
			}
			return e
		}, hooks.openRoot)
		if readErr != nil {
			out.Unreadable = true
			if errors.Is(readErr, ErrTimeLimit) {
				detail("home scan time bound reached")
			} else {
				detail("home/" + entry.Path + ": entry could not be read")
			}
		}
	}
	return out, nil
}

// ScanLiveSeed retains seed mounts while keeping no-follow entry traversal.
func ScanLiveSeed(home string, o LiveScanOptions) (ScanResult, error) {
	return scanLiveHomeWith(home, o, max(FileScanLimit, o.StoreMax), TotalScanLimit+o.StoreMax, seedHomeHooks())
}
