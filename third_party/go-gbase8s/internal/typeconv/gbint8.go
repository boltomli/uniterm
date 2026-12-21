// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"encoding/binary"
	"fmt"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

type GbsInt8 struct {
	dataLow  uint32 // 低32位
	dataHigh uint32 // 高32位
	Sign     int16  // 符号：0 = NULL，1 = 正数，-1 = 负数 （65535）
}

var gbsInt8Negative = GbsInt8{dataLow: 1, dataHigh: 0, Sign: -1}

// writeTo 把 GbsInt8 按协议规则写入  Low(4,小端) + High(4,小端) + Sign(2,小端)。
func (v GbsInt8) writeTo(buf []byte, offset int) int {
	binary.LittleEndian.PutUint32(buf[offset:], v.dataLow)
	offset += 4
	binary.LittleEndian.PutUint32(buf[offset:], v.dataHigh)
	offset += 4
	binary.LittleEndian.PutUint16(buf[offset:], uint16(v.Sign))
	offset += 2
	binary.LittleEndian.PutUint16(buf[offset:], 0) // padding，恒为0
	offset += 2
	return offset
}

// ParseGbsInt8Bytes 解析 10 字节的 GbsInt8: Low(4,小端) + High(4,小端) + Sign(2,小端)。
func ParseGbsInt8Bytes(data [10]byte) (int64, error) {
	dataLow := binary.LittleEndian.Uint32(data[0:4])
	dataHigh := binary.LittleEndian.Uint32(data[4:8])
	sign := int16(binary.LittleEndian.Uint16(data[8:10]))

	switch sign {
	case 0:
		return 0, nil // NULL，视业务需要也可以返回错误
	case 1, -1:
		result := int64(dataLow) | int64(dataHigh)<<32
		if sign == -1 {
			result = -result
		}
		return result, nil
	default:
		return 0, fmt.Errorf("gbsint8: invalid sign value %d", sign)
	}
}

// DecodeInt8 解析 SQLINT8/SQLSERIAL8 的 10 字节大整数: Sign(2B) + Low(4B) + High(4B)，均为大端。
func DecodeInt8(raw []byte) (val int64, isNull bool) {
	// 结构拆分：2(sign) + 4(low) + 4(high)，均为大端
	sign := binary.BigEndian.Uint16(raw[0:2])
	low := binary.BigEndian.Uint32(raw[2:6])
	high := binary.BigEndian.Uint32(raw[6:10])

	value := (uint64(high) << 32) | uint64(low)
	switch sign {
	case constants.INT8_SIGN_NULL:
		return 0, true
	case constants.INT8_SIGN_NEG: // 通常等于 uint16(int16(-1)) = 0xFFFF
		return -int64(value), false
	default:
		return int64(value), false
	}
}

// EncodeInt8 将 int64 编码为 SQLINT8/SQLSERIAL8 的 10 字节大整数: Sign(2B) + Low(4B) + High(4B)，均为大端。
func EncodeInt8(value int64) []byte {
	var sign int16 = 1
	unsignedVal := uint64(value)

	if value < 0 {
		sign = -1
		unsignedVal = ^uint64(value) + 1
	}

	low := uint32(unsignedVal & 0xFFFFFFFF)
	high := uint32(unsignedVal >> 32)

	buf := make([]byte, 10)
	binary.BigEndian.PutUint16(buf[0:2], uint16(sign))
	binary.BigEndian.PutUint32(buf[2:6], low)
	binary.BigEndian.PutUint32(buf[6:10], high)

	return buf
}
