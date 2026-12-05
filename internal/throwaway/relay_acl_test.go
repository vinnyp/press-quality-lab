package throwaway

import (
	"encoding/binary"
	"testing"
)

func TestRelayACLParse(t *testing.T) {
	for _, size := range []uint32{0, 8, 11, 4097} {
		buf := make([]byte, 4096)
		binary.LittleEndian.PutUint32(buf, size)
		if err := parseRelayACL(buf); err == nil {
			t.Fatalf("short ACL accepted: %d", size)
		}
	}
}

func TestRelayACLEntries(t *testing.T) {
	for _, row := range []struct {
		name         string
		kind, rights uint32
		allowed      bool
	}{
		{"writeattributes", 1, 1 << 8, false},
		{"writeextattributes", 1, 1 << 10, false},
		{"genericwrite", 1, 1 << 23, false},
		{"genericall", 1, 1 << 21, false},
		{"permitread", 1, 1 << 1, true},
		{"unknownright", 1, 1 << 31, false},
		{"unknownkind", 3, 0, false},
		{"denywrite", 2, 1 << 2, true},
		{"permitwrite", 1, 1 << 2, false},
		{"permitappend", 1, 1 << 5, false},
		{"permitdeletechild", 1, 1 << 6, false},
		{"permitdelete", 1, 1 << 4, false},
		{"permitsecurity", 1, 1 << 12, false},
		{"permitownerchange", 1, 1 << 13, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			buf := make([]byte, 80)
			binary.LittleEndian.PutUint32(buf, 80)
			binary.LittleEndian.PutUint32(buf[4:], 8)
			binary.LittleEndian.PutUint32(buf[8:], 68)
			binary.LittleEndian.PutUint32(buf[12:], 0x012cc16d)
			buf[16] = 1 // owner GUID
			binary.LittleEndian.PutUint32(buf[48:], 1)
			buf[56] = 2 // another principal's GUID
			binary.LittleEndian.PutUint32(buf[72:], 1)
			// Positive control: the entry grants no write right.
			if err := parseRelayACL(buf); err != nil {
				t.Fatal("nonwrite control", err)
			}
			binary.LittleEndian.PutUint32(buf[72:], row.kind)
			binary.LittleEndian.PutUint32(buf[76:], row.rights)
			if err := parseRelayACL(buf); (err == nil) != row.allowed {
				t.Fatalf("ACL rights %#x: %v", row.rights, err)
			}
		})
	}
}

func TestRelayACLStructure(t *testing.T) {
	valid := func() []byte {
		buf := make([]byte, 80)
		binary.LittleEndian.PutUint32(buf, 80)
		binary.LittleEndian.PutUint32(buf[4:], 8)
		binary.LittleEndian.PutUint32(buf[8:], 68)
		binary.LittleEndian.PutUint32(buf[12:], 0x012cc16d)
		binary.LittleEndian.PutUint32(buf[48:], 1)
		binary.LittleEndian.PutUint32(buf[72:], 1)
		return buf
	}
	for _, row := range []struct {
		name    string
		offset  int
		value   uint32
		allowed bool
	}{
		{"magic", 12, 0, false}, {"countlength", 48, 2, false}, {"shortsecurity", 8, 43, false}, {"many", 48, 129, false}, {"noacl", 48, 0xffffffff, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			buf := valid()
			if err := parseRelayACL(buf); err != nil {
				t.Fatal("positive control", err)
			}
			binary.LittleEndian.PutUint32(buf[row.offset:], row.value)
			if err := parseRelayACL(buf); (err == nil) != row.allowed {
				t.Fatalf("ACL structure: %v", err)
			}
		})
	}
}

func TestRelayACLCountBound(t *testing.T) {
	for _, count := range []uint32{128, 129} {
		size := 12 + 44 + 24*int(count)
		buf := make([]byte, size)
		binary.LittleEndian.PutUint32(buf, uint32(size))
		binary.LittleEndian.PutUint32(buf[4:], 8)
		binary.LittleEndian.PutUint32(buf[8:], uint32(size-12))
		binary.LittleEndian.PutUint32(buf[12:], 0x012cc16d)
		binary.LittleEndian.PutUint32(buf[48:], count)
		for i := 0; i < int(count); i++ {
			binary.LittleEndian.PutUint32(buf[72+24*i:], 1)
		}
		if err := parseRelayACL(buf); (err == nil) != (count == 128) {
			t.Fatalf("ACL count bound %d: %v", count, err)
		}
	}
}
