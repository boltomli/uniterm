// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

func ReadLenPrefixedStringBy2(conn Transport) (string, error) {
	res, err := readLengthPrefixedByte(conn, false)
	return string(res), err
}
func ReadLenPrefixedByteBy4(conn Transport) ([]byte, error) {
	return readLengthPrefixedByte(conn, true)
}

func readLengthPrefixedByte(conn Transport, isBig bool) ([]byte, error) {
	var length int
	const maxLenPrefixedSize = 64 * 1024 * 1024
	op := util.Op("read_length_prefixed_string")
	if isBig {
		lenBuf, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read length", err)
		}
		length = int(binary.BigEndian.Uint32(lenBuf))
	} else {
		lenBuf, err := conn.ReadN(2)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read length", err)
		}
		length = int(binary.BigEndian.Uint16(lenBuf))
	}

	if length < 0 || length > maxLenPrefixedSize {
		return nil, op.Newf(util.KindProtocol, "invalid length prefix: %d (max %d)", length, maxLenPrefixedSize)
	}

	// 如果长度为奇数，需要补齐到偶数（协议要求）
	alignedLength := length
	if length%2 != 0 {
		alignedLength++
	}

	strBuf, err := conn.ReadN(alignedLength)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read string content", err)
	}
	return strBuf[0:length], nil
}
