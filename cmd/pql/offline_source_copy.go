package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// offlineCopySnapshot adds QH8's metadata and directory checks to StageLive's
// content check. Native stat timestamps have different names on the two hosts.
func offlineCopySnapshot(name string) (_ observe.CopySnapshot, err error) {
	info, err := os.Lstat(name)
	if err != nil {
		return observe.CopySnapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return observe.CopySnapshot{}, fmt.Errorf("private copy is not regular")
	}
	stat := reflect.ValueOf(info.Sys())
	if stat.Kind() != reflect.Pointer || stat.IsNil() {
		return observe.CopySnapshot{}, fmt.Errorf("unsupported copy metadata")
	}
	stat = stat.Elem()
	inode, mode, size := stat.FieldByName("Ino"), stat.FieldByName("Mode"), stat.FieldByName("Size")
	mt, ct := stat.FieldByName("Mtim"), stat.FieldByName("Ctim")
	if !mt.IsValid() {
		mt = stat.FieldByName("Mtimespec")
		ct = stat.FieldByName("Ctimespec")
	}
	if !inode.CanUint() || !mode.CanUint() || !size.CanInt() || mt.Kind() != reflect.Struct || ct.Kind() != reflect.Struct {
		return observe.CopySnapshot{}, fmt.Errorf("unsupported copy metadata")
	}
	ms, mn, cs, cn := mt.FieldByName("Sec"), mt.FieldByName("Nsec"), ct.FieldByName("Sec"), ct.FieldByName("Nsec")
	if !ms.CanInt() || !mn.CanInt() || !cs.CanInt() || !cn.CanInt() {
		return observe.CopySnapshot{}, fmt.Errorf("unsupported copy timestamps")
	}
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return observe.CopySnapshot{}, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return observe.CopySnapshot{}, err
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	entries, err := os.ReadDir(filepath.Dir(name))
	if err != nil {
		return observe.CopySnapshot{}, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return observe.CopySnapshot{Entries: names, Inode: inode.Uint(), Mode: uint32(mode.Uint()), Size: size.Int(), MtimeSeconds: ms.Int(), MtimeNanos: mn.Int(), CtimeSeconds: cs.Int(), CtimeNanos: cn.Int(), Digest: digest}, nil
}
