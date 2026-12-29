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

// clearCleanupACL opens directories only, so cleanup never opens a special
// file. A descriptor can inspect a directory even when its ACL denies stat.
func clearCleanupACL(fd int, name string, read deviceReader) (err error) {
	child, err := unix.Openat(fd, name, unix.O_EVTONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrPermission) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		// Mode-only locks still permit the no-follow stat and mode reset.
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unix.Close(child)) }()
	var st, parent unix.Stat_t
	if err := errors.Join(unix.Fstat(child, &st), unix.Fstat(fd, &parent)); err != nil {
		return err
	}
	if !sameDevice(uint64(st.Dev), uint64(parent.Dev)) {
		return errOtherDevice
	}
	if read != nil {
		expected, e := cleanupDevice(fd, ".", read)
		actual, a := cleanupDevice(child, name, read)
		if e != nil || a != nil || !sameDevice(expected, actual) {
			return errors.Join(errOtherDevice, e, a)
		}
	}

	flags := st.Flags &^ uint32(unix.UF_IMMUTABLE|unix.UF_APPEND)
	if err := setCleanupAttribute(child, unix.ATTR_CMN_FLAGS, unsafe.Pointer(&flags), unsafe.Sizeof(flags)); err != nil {
		return err
	}
	return clearCleanupSecurity(func(data unsafe.Pointer, size uintptr) error {
		return setCleanupAttribute(child, unix.ATTR_CMN_EXTENDED_SECURITY, data, size)
	})
}

func cleanupDevice(fd int, name string, read deviceReader) (device uint64, err error) {
	duplicate, err := unix.Dup(fd)
	if err != nil {
		return 0, err
	}
	file := os.NewFile(uintptr(duplicate), name)
	defer func() { err = errors.Join(err, file.Close()) }()
	return read(file)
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
	var st unix.Stat_t
	if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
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
	flags := st.Flags &^ uint32(unix.UF_IMMUTABLE|unix.UF_APPEND)
	if err := setattrAt(fd, name, unix.ATTR_CMN_FLAGS, unsafe.Pointer(&flags), unsafe.Sizeof(flags)); err != nil {
		return err
	}
	if err := clearCleanupSecurity(func(data unsafe.Pointer, size uintptr) error {
		return setattrAt(fd, name, unix.ATTR_CMN_EXTENDED_SECURITY, data, size)
	}); err != nil {
		return err
	}
	return unix.Fchmodat(fd, name, 0700, unix.AT_SYMLINK_NOFOLLOW)
}

func removeWalkEntry(parent *os.Root, name string, b *budget) (err error) {
	dir, err := parent.OpenFile(".", os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	return removeAt(int(dir.Fd()), name, b)
}
func removeAt(parent int, name string, b *budget) (err error) {
	if err := b.check(true); err != nil {
		return err
	}
	// Unlink leaves without inspecting or opening them. This also handles an
	// ACL that denies metadata; directories proceed through the guarded walk.
	if err := unix.Unlinkat(parent, name, 0); err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := clearCleanupACL(parent, name, b.device); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	root, err := os.OpenRoot(homeDescriptorPath(uintptr(parent)))
	if err != nil {
		return err
	}
	deviceErr := checkHomeDevice(root, name, b.device)
	if err := errors.Join(deviceErr, root.Close()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := prepareAt(parent, name); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var st unix.Stat_t
	if err := unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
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
	var failures error
	for {
		if err := b.check(false); err != nil {
			return err
		}
		names, readErr := dir.Readdirnames(1)
		for _, name := range names {
			if err := removeAt(int(dir.Fd()), name, b); err != nil {
				if !errors.Is(err, errOtherDevice) {
					return errors.Join(failures, err)
				}
				failures = errors.Join(failures, fmt.Errorf("%s: %w", name, err))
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
