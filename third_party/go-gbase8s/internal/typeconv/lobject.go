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

type typeID struct {
	tiType  int16 // 从 sqltypes.h 来的类型
	tiSpare int16 // 预留字段
	tixid   int32 // 扩展类型 ID
}

type loUDSpec struct {
	csCreateFlags    int32     // 标志位
	csOpenFlags      int32     // 扩展标志位
	estimatedNbytes  GbsInt8   // 估计的字节数
	sizeLimit        GbsInt8   // 大小限制
	extentSizeKbytes int32     // 扩展大小(KB)
	sbspace          [128]byte // 存储空间名称
}

// loColSpec 列规格
type loColSpec struct {
	fragmentLen    int32     // 片段长度
	fragment       [128]byte // 片段数据
	dbspaceNameLen int32     // 数据库空间名称长度
	dbspaceName    [128]byte // 数据库空间名称
	colNameLen     int32     // 列名长度
	colName        [128]byte // 列名
	colType        typeID    // 列类型
	creatTabid     int32     // 创建表ID
	creatColid     int32     // 创建列ID
	creatFlags     int32     // 创建标志
	creatFlags1    int32     // 扩展创建标志
	openFlags      int32     // 打开标志
	openFlags1     int32     // 扩展打开标志
}

type loCreateSpec struct {
	csMagic uint32    // 魔数，用于验证结构完整性
	csUD    loUDSpec  // 用户定义部分
	csCol   loColSpec // 列定义部分
}

func NewCreateLoSpec() *loCreateSpec {
	return &loCreateSpec{
		// csMagic: 0xdadafeed,
		csMagic: 0xedfedada,
		csUD: loUDSpec{
			csOpenFlags:      0x00000100,      // 创建时候 0x10000
			estimatedNbytes:  gbsInt8Negative, // 未指定估计大小
			sizeLimit:        gbsInt8Negative, // 无大小限制
			extentSizeKbytes: -1,              // 未指定扩展大小
		},
		csCol: loColSpec{
			creatTabid: -1, // 未指定表ID
			creatColid: -1, // 未指定列ID
		},
	}
}

func (s *loCreateSpec) ToBytes() ([]byte, error) {
	size := int(unsafe.Sizeof(*s))
	if size != constants.SIZLOCREATE {
		return nil, fmt.Errorf("struct size is %d, expected %d", size, constants.SIZLOCREATE)
	}

	buf := make([]byte, size)
	offset := s.writeTo(buf, 0)

	if offset != size {
		return nil, fmt.Errorf("serialization wrote %d bytes, expected %d", offset, size)
	}

	return buf, nil
}

func (s *loCreateSpec) writeTo(buf []byte, offset int) int {
	binary.BigEndian.PutUint32(buf[offset:], s.csMagic)
	offset += 4

	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csUD.csCreateFlags))
	offset += 4
	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csUD.csOpenFlags))
	offset += 4

	offset = s.csUD.estimatedNbytes.writeTo(buf, offset)
	offset = s.csUD.sizeLimit.writeTo(buf, offset)

	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csUD.extentSizeKbytes))
	offset += 4

	copy(buf[offset:], s.csUD.sbspace[:])
	offset += 128

	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csCol.fragmentLen))
	offset += 4
	copy(buf[offset:], s.csCol.fragment[:])
	offset += 128

	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csCol.dbspaceNameLen))
	offset += 4
	copy(buf[offset:], s.csCol.dbspaceName[:])
	offset += 128

	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csCol.colNameLen))
	offset += 4
	copy(buf[offset:], s.csCol.colName[:])
	offset += 128

	binary.BigEndian.PutUint16(buf[offset:], uint16(s.csCol.colType.tiType))
	offset += 2
	binary.BigEndian.PutUint16(buf[offset:], uint16(s.csCol.colType.tiSpare))
	offset += 2
	binary.BigEndian.PutUint32(buf[offset:], uint32(s.csCol.colType.tixid))
	offset += 4

	for _, v := range [...]int32{
		s.csCol.creatTabid,
		s.csCol.creatColid,
		s.csCol.creatFlags,
		s.csCol.creatFlags1,
		s.csCol.openFlags,
		s.csCol.openFlags1,
	} {
		binary.BigEndian.PutUint32(buf[offset:], uint32(v))
		offset += 4
	}

	return offset
}
