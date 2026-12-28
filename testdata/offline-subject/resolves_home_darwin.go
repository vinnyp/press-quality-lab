//go:build form_resolves_home || offline_form_test

package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type homeAttrlist struct {
	Bitmapcount                                      uint16
	Reserved                                         uint16
	Commonattr, Volattr, Dirattr, Fileattr, Forkattr uint32
}

var homeGetattr = func(path string, attrs homeAttrlist, flags uintptr) ([]byte, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	_, _, errno := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), flags, 0)
	if errno != 0 {
		return nil, errno
	}
	return buf, nil
}

// Darwin realpath asks for NAME, DEVID, OBJTYPE and OBJID with
// FSOPT_NOFOLLOW on each component. EvalSymlinks alone only asks for lstat.
func resolveHomePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", syscall.EINVAL
	}
	remaining := strings.Split(path, "/")
	resolved := "/"
	links := 0
	for len(remaining) > 0 {
		component := remaining[0]
		remaining = remaining[1:]
		switch component {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		candidate := filepath.Join(resolved, component)
		buf, err := homeGetattr(candidate, homeAttrlist{Bitmapcount: 5, Commonattr: 0x2b}, 1)
		if err != nil {
			return "", &os.PathError{Op: "getattrlist", Path: candidate, Err: err}
		}
		if len(buf) < 28 {
			return "", syscall.EIO
		}
		length := int(binary.LittleEndian.Uint32(buf[:4]))
		if length < 28 || length > len(buf) {
			return "", syscall.EIO
		}
		offset := 4 + int(int32(binary.LittleEndian.Uint32(buf[4:8])))
		size := int(binary.LittleEndian.Uint32(buf[8:12]))
		if offset < 28 || size < 1 || offset > length-size || buf[offset+size-1] != 0 {
			return "", syscall.EIO
		}
		const vnodeSymlink = 5
		if binary.LittleEndian.Uint32(buf[16:20]) == vnodeSymlink {
			links++
			if links > 40 {
				return "", syscall.ELOOP
			}
			link, err := os.Readlink(candidate)
			if err != nil {
				return "", err
			}
			if filepath.IsAbs(link) {
				resolved = "/"
			}
			remaining = append(strings.Split(link, "/"), remaining...)
		} else {
			resolved = filepath.Join(resolved, string(buf[offset:offset+size-1]))
		}
	}
	return resolved, nil
}
