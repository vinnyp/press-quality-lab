package throwaway

import (
	"encoding/binary"
	"fmt"
)

func parseRelayACL(buf []byte) error {
	bad := fmt.Errorf("relay extended ACL")
	if len(buf) < 12 {
		return bad
	}
	size := int(binary.LittleEndian.Uint32(buf[:4]))
	if size < 12 || size > len(buf) {
		return bad
	}
	length := int(binary.LittleEndian.Uint32(buf[8:12]))
	if length == 0 {
		return nil
	}
	offset := int(int32(binary.LittleEndian.Uint32(buf[4:8]))) + 4
	if offset < 12 || length < 44 || offset > size || length > size-offset {
		return bad
	}
	sec := buf[offset : offset+length]
	if binary.LittleEndian.Uint32(sec[:4]) != 0x012cc16d {
		return bad
	}
	count := binary.LittleEndian.Uint32(sec[36:40])
	if count == 0xffffffff {
		return nil
	}
	if count > 128 || int(count)*24+44 != len(sec) {
		return bad
	}
	const writeRights = 1<<2 | 1<<4 | 1<<5 | 1<<6 | 1<<12 | 1<<13 | 1<<23 | 1<<21 | 1<<8 | 1<<10
	for i := 0; i < int(count); i++ {
		ace := sec[44+i*24 : 44+(i+1)*24]
		flags := binary.LittleEndian.Uint32(ace[16:20])
		rights := binary.LittleEndian.Uint32(ace[20:24])
		if flags&15 == 1 && rights&writeRights != 0 {
			return bad
		}
	}
	return nil
}
