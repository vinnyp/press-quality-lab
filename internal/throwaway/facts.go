package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

// InspectFile reads identity and timestamps without opening the contents.
// The native stat layout differs between the supported test and grade hosts;
// inspect its exported metadata fields here so this derivation stays untagged.
// An unknown layout is an engine error, never a zero-valued observation.
func InspectFile(name string) (FileFacts, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return FileFacts{}, err
	}
	return nativeFileFacts(info.Sys(), info.ModTime())
}

func nativeFileFacts(metadata any, modified time.Time) (FileFacts, error) {
	stat := reflect.ValueOf(metadata)
	if stat.Kind() == reflect.Pointer && !stat.IsNil() {
		stat = stat.Elem()
	}
	if stat.Kind() != reflect.Struct {
		return FileFacts{}, fmt.Errorf("unsupported file metadata")
	}
	device, okDevice := unsignedStatField(stat.FieldByName("Dev"))
	inode, okInode := unsignedStatField(stat.FieldByName("Ino"))
	access := stat.FieldByName("Atim")
	if !access.IsValid() {
		access = stat.FieldByName("Atimespec")
	}
	if !okDevice || !okInode || access.Kind() != reflect.Struct {
		return FileFacts{}, fmt.Errorf("unsupported file identity or access time")
	}
	sec, nsec := access.FieldByName("Sec"), access.FieldByName("Nsec")
	if !sec.CanInt() || !nsec.CanInt() {
		return FileFacts{}, fmt.Errorf("unsupported access time precision")
	}
	return FileFacts{Access: time.Unix(sec.Int(), nsec.Int()), Modified: modified, Device: device, Inode: inode}, nil
}
func unsignedStatField(field reflect.Value) (uint64, bool) {
	if field.CanUint() {
		return field.Uint(), true
	}
	if field.CanInt() {
		return uint64(field.Int()), true
	}
	return 0, false
}

// InspectHomeFile reads a temporary home's metadata through its pinned ancestors.
func InspectHomeFile(home, name string, workspace ...*Workspace) (facts FileFacts, err error) {
	root, err := openTemporaryHome(home, workspace...)
	if err != nil {
		return facts, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	err = withParent(root, filepath.ToSlash(name), func(parent *os.Root, leaf string) error {
		if err := checkHomeDevice(parent, leaf, nil); err != nil {
			return err
		}
		info, e := parent.Lstat(leaf)
		if e != nil {
			return e
		}
		facts, e = nativeFileFacts(info.Sys(), info.ModTime())
		return e
	})
	return facts, err
}
