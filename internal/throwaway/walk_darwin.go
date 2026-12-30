package throwaway

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

type budget struct {
	device deviceReader
	// beforeDirectoryOpen is a deterministic test seam, scoped to one walk.
	beforeDirectoryOpen func(int, string)
	beforeCleanupChange func(int, string)
	beforeCleanupOpen   func(int, string)
	remaining           int
	deadline            time.Time
	now                 func() time.Time
}

// setattrAt is the raw no-follow metadata operation x/sys does not wrap.
func setattrAt(fd int, name string, attribute uint32, data unsafe.Pointer, size uintptr) error {
	path, err := unix.BytePtrFromString(name)
	if err != nil {
		return err
	}
	attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: attribute}
	//lint:ignore SA1019 x/sys has no setattrlistat wrapper.
	_, _, errno := syscall.Syscall6(unix.SYS_SETATTRLISTAT, uintptr(fd), uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&attrs)), uintptr(data), size, unix.FSOPT_NOFOLLOW)
	if errno != 0 {
		return errno
	}
	return nil
}

func clearCleanupSecurity(set func(unsafe.Pointer, uintptr) error) error {
	// ATTR_CMN_EXTENDED_SECURITY takes an attrreference followed by filesec.
	// KAUTH_FILESEC_NOACL is the uint32 all-ones ACL entry count; the magic
	// and count are from Darwin kauth.h, not a descriptor ACL operation.
	acl := struct {
		Offset int32
		Length uint32
		Magic  uint32
		Owner  [16]byte
		Group  [16]byte
		Count  uint32
		Flags  uint32
	}{Offset: 8, Length: 44, Magic: 0x012cc16d, Count: 0xffffffff}
	return set(unsafe.Pointer(&acl), unsafe.Sizeof(acl))
}

func setCleanupAttribute(fd int, attribute uint32, data unsafe.Pointer, size uintptr) error {
	attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: attribute}
	//lint:ignore SA1019 x/sys has no fsetattrlist wrapper.
	_, _, errno := syscall.Syscall6(unix.SYS_FSETATTRLIST, uintptr(fd), uintptr(unsafe.Pointer(&attrs)), uintptr(data), size, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func prepareAt(fd int, name string) error {
	return prepareCleanupAt(fd, name, &budget{remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now})
}
func prepareCleanupAt(fd int, name string, b *budget) error {
	st, err := cleanupStatAt(fd, name, b)
	if err != nil {
		return err
	}
	// Subjects run unconfined and can create hard links to outside inodes.
	// Preserve the metadata of multiply-linked leaves.
	if st.Mode&unix.S_IFMT != unix.S_IFDIR && st.Nlink > 1 {
		return nil
	}
	var parentStat unix.Stat_t
	if err := unix.Fstat(fd, &parentStat); err != nil {
		return err
	}
	if !sameDevice(uint64(st.Dev), uint64(parentStat.Dev)) {
		return errOtherDevice
	}
	return prepareCheckedCleanupAt(fd, name, st, b)
}

// Prefer a checked descriptor: a renamed replacement never receives metadata
// changes. A denied open requires a fresh no-follow identity check immediately
// before each name-based operation needed to unlock the entry.
func prepareCheckedCleanupAt(parent int, name string, st unix.Stat_t, b *budget) (err error) {
	if b.beforeCleanupOpen != nil {
		b.beforeCleanupOpen(parent, name)
	}
	fd, openErr := -1, error(unix.EACCES)
	// Leaves are never opened: they may be special files.
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		fd, openErr = unix.Openat(parent, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	}
	if openErr != nil && !errors.Is(openErr, os.ErrPermission) {
		return openErr
	}
	if openErr == nil {
		defer func() { err = errors.Join(err, unix.Close(fd)) }()
		var actual unix.Stat_t
		if err := unix.Fstat(fd, &actual); err != nil {
			return err
		}
		if actual.Dev != st.Dev || actual.Ino != st.Ino || actual.Mode&unix.S_IFMT != st.Mode&unix.S_IFMT {
			return errHomeUnreadable
		}
	}
	if b.beforeCleanupChange != nil {
		b.beforeCleanupChange(parent, name)
	}
	check := func() error {
		actual, err := cleanupStatAt(parent, name, b)
		if err != nil {
			return err
		}
		if actual.Dev != st.Dev || actual.Ino != st.Ino || actual.Mode&unix.S_IFMT != st.Mode&unix.S_IFMT {
			return errHomeUnreadable
		}
		return nil
	}
	set := func(attribute uint32, data unsafe.Pointer, size uintptr) error {
		if openErr == nil {
			return setCleanupAttribute(fd, attribute, data, size)
		}
		if err := check(); err != nil {
			return err
		}
		return setattrAt(parent, name, attribute, data, size)
	}
	flags := st.Flags &^ uint32(unix.UF_IMMUTABLE|unix.UF_APPEND)
	if err := set(unix.ATTR_CMN_FLAGS, unsafe.Pointer(&flags), unsafe.Sizeof(flags)); err != nil {
		return err
	}
	if err := clearCleanupSecurity(func(data unsafe.Pointer, size uintptr) error {
		return set(unix.ATTR_CMN_EXTENDED_SECURITY, data, size)
	}); err != nil {
		return err
	}
	if openErr == nil {
		return unix.Fchmod(fd, 0700)
	}
	if err := check(); err != nil {
		return err
	}
	return unix.Fchmodat(parent, name, 0700, unix.AT_SYMLINK_NOFOLLOW)
}

func removeWalkEntry(parent *os.Root, name string, b *budget, expected ...os.FileInfo) (err error) {
	dir, err := parent.OpenFile(".", os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	if len(expected) > 0 && expected[0] != nil {
		actual, e := parent.Lstat(name)
		if e != nil || !os.SameFile(expected[0], actual) {
			return errors.Join(errHomeUnreadable, e)
		}
	}
	return removeAt(int(dir.Fd()), name, b, expected...)
}
func removeAt(parent int, name string, b *budget, expected ...os.FileInfo) (err error) {
	if err := b.check(true); err != nil {
		return err
	}
	// Unlink leaves without inspecting or opening them. This also handles an
	// ACL that denies metadata; directories proceed through the guarded walk.
	if err := unix.Unlinkat(parent, name, 0); err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if b.device != nil {
		root, e := os.OpenRoot(homeDescriptorPath(uintptr(parent)))
		if e != nil {
			return e
		}
		deviceErr := checkHomeDevice(root, name, b.device)
		e = errors.Join(deviceErr, root.Close())
		if e != nil && !errors.Is(e, os.ErrPermission) {
			return e
		}
	}
	st, statErr := cleanupStatAt(parent, name, b)
	if errors.Is(statErr, os.ErrNotExist) {
		return nil
	}
	if statErr != nil {
		return statErr
	}
	if len(expected) > 0 && expected[0] != nil {
		original, ok := expected[0].Sys().(*syscall.Stat_t)
		if !ok || uint64(original.Dev) != uint64(st.Dev) || original.Ino != st.Ino {
			return errHomeUnreadable
		}
	}
	var parentStat unix.Stat_t
	if err := unix.Fstat(parent, &parentStat); err != nil {
		return err
	}
	if !sameDevice(uint64(st.Dev), uint64(parentStat.Dev)) {
		return errOtherDevice
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR && st.Nlink > 1 {
		return unix.Unlinkat(parent, name, 0)
	}
	if err := prepareCheckedCleanupAt(parent, name, st, b); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	flags := 0
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		if b.beforeDirectoryOpen != nil {
			b.beforeDirectoryOpen(parent, name)
		}
		fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		dir := os.NewFile(uintptr(fd), name)
		var parentStat, childStat unix.Stat_t
		statErr := errors.Join(unix.Fstat(parent, &parentStat), unix.Fstat(fd, &childStat))
		if statErr != nil || !sameDevice(uint64(parentStat.Dev), uint64(childStat.Dev)) {
			return errors.Join(errOtherDevice, statErr, dir.Close())
		}
		if childStat.Dev != st.Dev || childStat.Ino != st.Ino {
			return errors.Join(errHomeUnreadable, dir.Close())
		}
		childErr := removeChildrenAt(dir, b)
		if err := errors.Join(childErr, dir.Close()); err != nil {
			return err
		}
		flags = unix.AT_REMOVEDIR
	}
	if err := b.check(false); err != nil {
		return err
	}
	err = unix.Unlinkat(parent, name, flags)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
func removeChildrenAt(dir *os.File, b *budget) error {
	if err := clearOwnedCleanupDirectory(dir); err != nil {
		return err
	}
	var failures error
	for {
		if err := b.check(false); err != nil {
			return err
		}
		names, readErr := dir.Readdirnames(1)
		for _, name := range names {
			if err := removeAt(int(dir.Fd()), name, b); err != nil {
				failures = errors.Join(failures, fmt.Errorf("%s: %w", name, err))
				if errors.Is(err, ErrEntryLimit) || errors.Is(err, ErrTimeLimit) {
					return failures
				}
			}
		}
		if readErr == io.EOF {
			return failures
		}
		if readErr != nil {
			return readErr
		}
	}
}

// The caller has pinned this directory inside the cleanup boundary.
func clearOwnedCleanupDirectory(dir *os.File) error {
	if err := clearCleanupSecurity(func(data unsafe.Pointer, size uintptr) error {
		return setCleanupAttribute(int(dir.Fd()), unix.ATTR_CMN_EXTENDED_SECURITY, data, size)
	}); err != nil {
		return err
	}
	return dir.Chmod(0700)
}
