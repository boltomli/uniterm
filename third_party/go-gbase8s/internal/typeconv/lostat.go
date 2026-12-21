// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"encoding/binary"
	"fmt"
	"unsafe"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

type loStat struct {
	lsMagic      int32 // SBLO_STAT_MAGIC - for validation
	lsSize       GbsInt8
	lsUid        int32
	lsAtime      int32
	lsMtime      int32
	lsMtimeusec  int32
	lsCtime      int32
	lsRefcnt     int32
	lsCreateSpec loCreateSpec
	lsType       typeID
}

// newLoStat 初始化 loStat 结构体的所有字段为零值
func NewLoStat() *loStat {
	ls := &loStat{
		lsMagic:     0,
		lsSize:      gbsInt8Negative,
		lsUid:       0,
		lsAtime:     0,
		lsMtime:     0,
		lsMtimeusec: 0,
		lsCtime:     0,
		lsRefcnt:    0,
	}
	return ls
}

func (ls *loStat) ToBytes() ([]byte, error) {
	size := int(unsafe.Sizeof(*ls))
	if size != constants.SIZLOSTAT {
		return nil, fmt.Errorf("st struct size is %d, expected %d", size, constants.SIZLOSTAT)
	}

	buf := make([]byte, size)
	offset := 0

	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsMagic))
	offset += 4

	offset = ls.lsSize.writeTo(buf, offset)

	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsUid))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsAtime))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsMtime))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsMtimeusec))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsCtime))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(ls.lsRefcnt))
	offset += 4

	offset = ls.lsCreateSpec.writeTo(buf, offset)
	offset = ls.lsType.writeTo(buf, offset)

	if offset != size {
		return nil, fmt.Errorf("stat serialization wrote %d bytes, expected %d", offset, size)
	}
	return buf, nil
}

func (t typeID) writeTo(buf []byte, offset int) int {
	binary.BigEndian.PutUint16(buf[offset:], uint16(t.tiType))
	offset += 2
	binary.BigEndian.PutUint16(buf[offset:], uint16(t.tiSpare))
	offset += 2
	binary.BigEndian.PutUint32(buf[offset:], uint32(t.tixid))
	offset += 4
	return offset
}
