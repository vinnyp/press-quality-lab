package throwaway

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"time"
)

// SnapshotSeed reads an owner's seed without resetting modes or timestamps.
// Unlike a throwaway home, an unreadable entry must stay unreadable.
func SnapshotSeed(home string) (out HomeSnapshot, err error) {
	root, err := os.OpenRoot(home)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	out.Entries, err = homeNamesWith(root, false, seedHomeHooks())
	if err != nil {
		return out, err
	}
	deadline := time.Now().Add(MaxWalkDuration)
	for i := range out.Entries {
		e := &out.Entries[i]
		if !time.Now().Before(deadline) {
			return out, ErrTimeLimit
		}
		if e.Kind == "directory" {
			continue
		}
		if e.Kind != "file" {
			return out, errHomeUnreadable
		}
		err = withParentUsing(root, e.Path, func(parent *os.Root, name string) error {
			f, err := openSeedFile(parent, name)
			if err != nil {
				return err
			}
			info, statErr := f.Stat()
			if statErr != nil || !info.Mode().IsRegular() || !os.SameFile(e.Info, info) {
				return errors.Join(errHomeUnreadable, statErr, f.Close())
			}
			h := sha256.New()
			n, readErr := io.Copy(h, io.LimitReader(deadlineReader{r: f, deadline: deadline, now: time.Now}, e.Size+1))
			after, afterErr := f.Stat()
			readErr = errors.Join(readErr, afterErr, f.Close())
			if readErr != nil {
				return readErr
			}
			if n != e.Size || after.Size() != e.Size || !after.ModTime().Equal(e.Info.ModTime()) {
				return errHomeUnreadable
			}
			e.Digest = hex.EncodeToString(h.Sum(nil))
			return nil
		}, openSeedRoot)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
