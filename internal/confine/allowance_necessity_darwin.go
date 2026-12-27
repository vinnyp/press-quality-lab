//go:build darwin && arm64 && necessity_test

package confine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func allowanceProbe(name, target, pidText string) (bool, int) {
	if name == "u16_allowance" {
		return true, u16Allowance(target, pidText)
	}
	return false, 0
}

func u16Allowance(op, path string) int {
	if err := selfTestOutput("attempt_" + op + "\n"); err != nil {
		return LauncherFailed
	}
	var err error
	result := ""
	switch op {
	case "read", "random", "zero":
		fd, e := unix.Open(path, unix.O_RDONLY, 0)
		err = e
		if e == nil {
			var b [1]byte
			n, e := unix.Read(fd, b[:])
			err = errors.Join(e, unix.Close(fd))
			if op == "zero" || op == "read" {
				result = fmt.Sprintf("n=%d byte=%d error=%v", n, b[0], err)
			} else {
				result = fmt.Sprintf("n=%d error=%v", n, err)
			}
		}
	case "null":
		fd, e := unix.Open(path, unix.O_RDWR, 0)
		err = e
		if e == nil {
			n, e := unix.Write(fd, []byte("x"))
			var b [1]byte
			nr, re := unix.Read(fd, b[:])
			err = errors.Join(e, re, unix.Close(fd))
			result = fmt.Sprintf("written=%d read=%d error=%v", n, nr, err)
		}
	case "stream":
		fd, e := unix.Open(path, unix.O_WRONLY, 0)
		err = e
		// Opening O_WRONLY exercises file-write-data without changing captured
		// stream contents, so the literal attempt/result transcript is preserved.
		if e == nil {
			_, e = unix.Write(fd, nil)
			err = errors.Join(e, unix.Close(fd))
		}
	case "tty":
		fd, e := unix.Open(path, unix.O_RDWR, 0)
		err = e
		if e == nil {
			err = unix.Close(fd)
		}
	case "write":
		fd, e := unix.Open(path, unix.O_WRONLY|unix.O_TRUNC, 0)
		err = e
		if e == nil {
			n, e := unix.Write(fd, []byte("clean_value\n"))
			err = errors.Join(e, unix.Close(fd))
			if n != 12 && err == nil {
				err = unix.EIO
			}
		}
	case "lock":
		fd, e := unix.Open(path+"/value", unix.O_RDWR, 0)
		err = e
		if e == nil {
			err = errors.Join(unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB), unix.Close(fd))
		}
	case "child_signal":
		child, e := syscall.ForkExec("/bin/sleep", []string{"/bin/sleep", "0.1"}, &syscall.ProcAttr{Env: []string{}, Files: []uintptr{0, 1, 2}})
		err = e
		if e == nil {
			err = unix.Kill(child, unix.SIGCONT)
			var status syscall.WaitStatus
			for {
				_, e = syscall.Wait4(child, &status, 0, nil)
				if e != syscall.EINTR {
					break
				}
			}
			err = errors.Join(err, e)
			if err == nil && (!status.Exited() || status.ExitStatus() != 0) {
				err = fmt.Errorf("child status=%d", status)
			}
		}
	case "resolve":
		var resolved string
		resolved, err = allowanceRealpath(path)
		if err == nil {
			result = "resolved=" + filepath.Base(resolved)
		}
	case "follow":
		p, e := unix.BytePtrFromString(path)
		err = e
		if e == nil {
			attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: unix.ATTR_CMN_NAME | unix.ATTR_CMN_DEVID | unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_OBJID}
			var buf [4096]byte
			// Options 0 makes the kernel follow the final link.
			_, _, e := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
			if e != 0 {
				err = e
			}
		}
	case "volume_uuid", "volume_name":
		p, e := unix.BytePtrFromString(path)
		err = e
		if e == nil {
			attrs := unix.Attrlist{Bitmapcount: 5, Volattr: unix.ATTR_VOL_INFO | unix.ATTR_VOL_NAME}
			if op == "volume_uuid" {
				attrs.Volattr = unix.ATTR_VOL_INFO | unix.ATTR_VOL_UUID
			}
			var buf [4096]byte
			_, _, e := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
			if e != 0 {
				err = e
			}
		}
	case "list":
		fd, e := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		err = e
		if e == nil {
			var buf [4096]byte
			n, e := unix.ReadDirent(fd, buf[:])
			err = errors.Join(e, unix.Close(fd))
			if err == nil {
				result = fmt.Sprintf("listed=%t", n > 0)
			}
		}
	case "mounts":
		// A nonempty buffer asks for mount information, not only its count.
		var mounts [64]unix.Statfs_t
		n, _, e := syscall.Syscall(syscall.SYS_GETFSSTAT64, uintptr(unsafe.Pointer(&mounts[0])), unsafe.Sizeof(mounts), unix.MNT_NOWAIT)
		if e != 0 {
			err = e
		} else {
			result = fmt.Sprintf("mounts=%t", n > 0)
		}
	case "volume":
		err = allowanceStatfs(path)
	case "service":
		err = selfTestService(path)
	case "system_info":
		var stat unix.Statfs_t
		err = unix.Statfs(path, &stat)
		result = fmt.Sprintf("error=%v bsize=%d type=%s", err, stat.Bsize, unix.ByteSliceToString(stat.Fstypename[:]))
	case "sqlite":
		err = syscall.Exec("/usr/bin/sqlite3", []string{"sqlite3", "-batch", "-bail", path, "PRAGMA journal_mode=WAL; CREATE TABLE probe(value); INSERT INTO probe VALUES(1); SELECT 'returned value=' || value FROM probe;"}, []string{"HOME=" + filepath.Dir(path), "LC_ALL=C"})
	case "groups":
		err = selfTestSysctl([]int32{1, 18})
	case "memory":
		err = selfTestSysctl([]int32{6, 24})
	case "pagesize":
		err = selfTestSysctlByName("hw.pagesize")
	case "pipeline":
		out, e := u16Pipeline()
		err = e
		if e != nil {
			if writeErr := selfTestOutput("returned " + e.Error() + "\n"); writeErr != nil {
				return LauncherFailed
			}
			return 1
		}
		if e == nil {
			if len(out) == 0 || out[len(out)-1] != '\n' {
				err = unix.EIO
			} else {
				uid, e := strconv.Atoi(string(out[:len(out)-1]))
				err = e
				if e == nil && uid != unix.Getuid() {
					err = unix.EIO
				}
				if err == nil {
					result = "pipeline uid_ok=true"
				}
			}
		}
	case "system_tools":
		fd, e := unix.Open("/usr/bin/true", unix.O_RDONLY, 0)
		err = e
		if e == nil {
			var b [1]byte
			n, e := unix.Read(fd, b[:])
			err = errors.Join(e, unix.Close(fd))
			if n != 1 && err == nil {
				err = unix.EIO
			}
			if err == nil {
				out, e := u16Tool("/usr/bin/true", []string{"true"})
				err = e
				if e == nil && len(out) == 0 {
					result = "read=1 exec=0"
				} else if e == nil {
					err = unix.EIO
				}
			}
		}
	case "shm":
		p, e := unix.BytePtrFromString(path)
		err = e
		if e == nil {
			fd, _, e := syscall.Syscall(syscall.SYS_SHM_OPEN, uintptr(unsafe.Pointer(p)), uintptr(unix.O_RDONLY), 0)
			if e != 0 {
				err = e
			} else {
				err = unix.Close(int(fd))
			}
		}
	default:
		return 64
	}
	if result == "" {
		result = fmt.Sprint(err)
	}
	if err := selfTestOutput("returned " + result + "\n"); err != nil {
		return LauncherFailed
	}
	return 0
}

func u16Pipeline() ([]byte, error) {
	var input, output [2]int
	if err := unix.Pipe(input[:]); err != nil {
		return nil, err
	}
	if err := unix.Pipe(output[:]); err != nil {
		return nil, errors.Join(err, unix.Close(input[0]), unix.Close(input[1]))
	}
	for _, fd := range []int{input[0], input[1], output[0], output[1]} {
		unix.CloseOnExec(fd)
	}
	id, idErr := syscall.ForkExec("/usr/bin/id", []string{"id", "-u"}, &syscall.ProcAttr{Env: []string{"LC_ALL=C"}, Files: []uintptr{0, uintptr(input[1]), 2}})
	sort, sortErr := syscall.ForkExec("/usr/bin/sort", []string{"sort", "-n"}, &syscall.ProcAttr{Env: []string{"LC_ALL=C"}, Files: []uintptr{uintptr(input[0]), uintptr(output[1]), 2}})
	// Keep a reader until id is reaped: a killed sort must not race id into SIGPIPE.
	err := errors.Join(idErr, sortErr, unix.Close(input[1]), unix.Close(output[1]))
	var out []byte
	var b [256]byte
	for {
		n, e := unix.Read(output[0], b[:])
		if n > 0 {
			out = append(out, b[:n]...)
		}
		if e == unix.EINTR {
			continue
		}
		if e != nil {
			err = errors.Join(err, e)
			break
		}
		if n == 0 {
			break
		}
	}
	err = errors.Join(err, unix.Close(output[0]))
	var statuses [2]syscall.WaitStatus
	for i, pid := range []int{id, sort} {
		if pid <= 0 {
			continue
		}
		var e error
		for {
			_, e = syscall.Wait4(pid, &statuses[i], 0, nil)
			if e != syscall.EINTR {
				break
			}
		}
		err = errors.Join(err, e)
	}
	err = errors.Join(err, unix.Close(input[0]))
	if err != nil {
		return out, err
	}
	if statuses[0] != 0 || statuses[1] != 0 {
		return out, fmt.Errorf("pipeline id_status=%d sort_status=%d", statuses[0], statuses[1])
	}
	return out, nil
}

func u16Tool(path string, args []string) ([]byte, error) {
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		return nil, err
	}
	unix.CloseOnExec(pipe[0])
	unix.CloseOnExec(pipe[1])
	pid, err := syscall.ForkExec(path, args, &syscall.ProcAttr{Env: []string{"LC_ALL=C"}, Files: []uintptr{0, uintptr(pipe[1]), 2}})
	closeErr := unix.Close(pipe[1])
	if err != nil {
		return nil, errors.Join(err, closeErr, unix.Close(pipe[0]))
	}
	var out []byte
	var b [256]byte
	for {
		n, e := unix.Read(pipe[0], b[:])
		if n > 0 {
			out = append(out, b[:n]...)
		}
		if e == unix.EINTR {
			continue
		}
		if e != nil {
			err = e
			break
		}
		if n == 0 {
			break
		}
	}
	err = errors.Join(err, closeErr, unix.Close(pipe[0]))
	var status syscall.WaitStatus
	var waitErr error
	for {
		_, waitErr = syscall.Wait4(pid, &status, 0, nil)
		if waitErr != syscall.EINTR {
			break
		}
	}
	err = errors.Join(err, waitErr)
	if waitErr == nil && (!status.Exited() || status.ExitStatus() != 0) {
		err = errors.Join(err, fmt.Errorf("tool status=%d", status))
	}
	return out, err
}

// allowanceStatfs asks about the mount, unlike getattrlist's per-vnode query.
func allowanceStatfs(path string) error {
	p, err := unix.BytePtrFromString(path)
	if err != nil {
		return err
	}
	var stat unix.Statfs_t
	_, _, e := syscall.Syscall(syscall.SYS_STATFS64, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&stat)), 0)
	if e != 0 {
		return e
	}
	return nil
}

// allowanceRealpath walks components with the common attributes realpath(3)
// requests: NAME, DEVID, OBJTYPE and OBJID, without following the final link.
// That getattrlist request asks fs-info about each vnode, including /private;
// statfs alone asks about the mount and cannot witness the ancestor allowance.
func allowanceRealpath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", unix.EINVAL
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
		p, err := unix.BytePtrFromString(candidate)
		if err != nil {
			return "", err
		}
		attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: unix.ATTR_CMN_NAME | unix.ATTR_CMN_DEVID | unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_OBJID}
		var buf [4096]byte
		_, _, e := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), unix.FSOPT_NOFOLLOW, 0)
		if e != 0 {
			return "", e
		}
		// Darwin packs attrreference, dev_t, fsobj_type_t and fsobj_id_t
		// after the four-byte length, with four-byte alignment.
		length := int(binary.LittleEndian.Uint32(buf[:4]))
		if length < 28 || length > len(buf) {
			return "", unix.EIO
		}
		offset := 4 + int(int32(binary.LittleEndian.Uint32(buf[4:8])))
		size := int(binary.LittleEndian.Uint32(buf[8:12]))
		if offset < 28 || size < 1 || offset > length-size || buf[offset+size-1] != 0 {
			return "", unix.EIO
		}
		const vnodeSymlink = 5
		if binary.LittleEndian.Uint32(buf[16:20]) == vnodeSymlink {
			links++
			if links > 40 {
				return "", unix.ELOOP
			}
			var target [4096]byte
			n, err := unix.Readlink(candidate, target[:])
			if err != nil {
				return "", err
			}
			if n == 0 || n == len(target) {
				return "", unix.ENAMETOOLONG
			}
			link := string(target[:n])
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
