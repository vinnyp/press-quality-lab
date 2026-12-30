package throwaway

import (
	"encoding/binary"
	"errors"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// cleanupStatAt uses the directory's inventory when the entry denies readattr.
// getattrlistbulk does not open entries or follow their symbolic links.
func cleanupStatAt(parent int, name string, b *budget) (st unix.Stat_t, err error) {
	if err = unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW); !errors.Is(err, os.ErrPermission) {
		return st, err
	}
	fd, err := unix.Openat(parent, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return st, err
	}
	defer func() { err = errors.Join(err, unix.Close(fd)) }()
	// Darwin sys/attr.h: ATTR_DIR_MOUNTSTATUS and DIR_MNTSTATUS_MNTPOINT.
	const mountStatus = 0x00000004
	attrs := unix.Attrlist{Bitmapcount: 5, Dirattr: mountStatus, Commonattr: unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_ERROR | unix.ATTR_CMN_NAME | unix.ATTR_CMN_DEVID | unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_FLAGS | unix.ATTR_CMN_FILEID, Fileattr: unix.ATTR_FILE_LINKCOUNT}
	var buffer [64 << 10]byte
	entries := 0
	for {
		if err := b.check(false); err != nil {
			return st, err
		}
		//lint:ignore SA1019 x/sys has no getattrlistbulk wrapper.
		count, _, errno := syscall.Syscall6(unix.SYS_GETATTRLISTBULK, uintptr(fd), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), unix.FSOPT_PACK_INVAL_ATTRS, 0)
		if errno != 0 {
			return st, errno
		}
		if count == 0 {
			return st, os.ErrNotExist
		}
		offset := 0
		for i := uintptr(0); i < count; i++ {
			entries++
			if entries > MaxWalkEntries {
				return st, ErrEntryLimit
			}
			if offset+52 > len(buffer) {
				return st, syscall.EIO
			}
			row := buffer[offset:]
			size := int(binary.LittleEndian.Uint32(row))
			if size < 52 || size > len(row) {
				return st, syscall.EIO
			}
			row = row[:size]
			offset += size
			value, found, parseErr := cleanupBulkStat(row, name)
			if parseErr != nil {
				return st, parseErr
			}
			if found {
				return value, nil
			}

		}
	}
}

func cleanupBulkStat(row []byte, name string) (st unix.Stat_t, found bool, err error) {
	const mountStatus = 0x00000004
	if len(row) < 52 {
		return st, false, syscall.EIO
	}
	// PACK_INVAL_ATTRS retains common slots; file slots are absent for directories.
	common := binary.LittleEndian.Uint32(row[4:])
	file := binary.LittleEndian.Uint32(row[16:])
	start := 28 + int(int32(binary.LittleEndian.Uint32(row[28:])))
	length := int(binary.LittleEndian.Uint32(row[32:]))
	if start < 52 || length < 1 || start > len(row)-length {
		return st, false, syscall.EIO
	}
	if string(row[start:start+length-1]) != name {
		return st, false, nil
	}
	if e := binary.LittleEndian.Uint32(row[24:]); e != 0 {
		return st, false, syscall.Errno(e)
	}
	required := uint32(unix.ATTR_CMN_NAME | unix.ATTR_CMN_DEVID | unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_FLAGS)
	if common&required != required {
		return st, false, syscall.EACCES
	}
	kind := binary.LittleEndian.Uint32(row[40:])
	types := [...]uint16{0, unix.S_IFREG, unix.S_IFDIR, unix.S_IFBLK, unix.S_IFCHR, unix.S_IFLNK, unix.S_IFSOCK, unix.S_IFIFO}
	if kind == 0 || kind >= uint32(len(types)) {
		return st, false, syscall.EIO
	}
	st.Mode = types[kind]
	st.Dev = int32(binary.LittleEndian.Uint32(row[36:]))
	st.Flags = binary.LittleEndian.Uint32(row[44:])
	extra := 0
	if common&unix.ATTR_CMN_FILEID != 0 {
		if len(row) < 60 {
			return st, false, syscall.EIO
		}
		st.Ino = binary.LittleEndian.Uint64(row[48:])
		extra = 8
	}
	if kind == 2 {
		if binary.LittleEndian.Uint32(row[12:])&mountStatus == 0 {
			return st, false, syscall.EACCES
		}
		if binary.LittleEndian.Uint32(row[48+extra:])&1 != 0 || st.Flags&0x00800000 != 0 {
			return st, false, errOtherDevice
		}
	} else {
		if file&unix.ATTR_FILE_LINKCOUNT == 0 {
			return st, false, syscall.EACCES
		}
		links := binary.LittleEndian.Uint32(row[48+extra:])
		if links == 0 {
			return st, false, syscall.EIO
		}
		st.Nlink = uint16(min(links, 2))
	}
	return st, true, nil
}

// Verify identity before relaxing any metadata on the run directory itself.
func prepareRunCleanup(parent *os.Root, name string, expected os.FileInfo, b *budget) (err error) {
	f, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	st, err := cleanupStatAt(int(f.Fd()), name, b)
	if err != nil {
		return err
	}
	if expected == nil {
		return errHomeUnreadable
	}
	original, ok := expected.Sys().(*syscall.Stat_t)
	if !ok || st.Mode&unix.S_IFMT != unix.S_IFDIR || uint64(st.Dev) != uint64(original.Dev) || st.Ino != original.Ino {
		return errHomeUnreadable
	}
	return prepareCheckedCleanupAt(int(f.Fd()), name, st, b)
}
