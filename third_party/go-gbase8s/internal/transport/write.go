// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

const nullByte byte = 0x00

func WriteUShort(buf *bytes.Buffer, v uint16) error {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], v)
	_, err := buf.Write(b[:])
	return err
}

func WriteUInt(buf *bytes.Buffer, v uint32) error {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	_, err := buf.Write(b[:])
	return err
}

func WriteULong(buf *bytes.Buffer, v uint64) error {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	_, err := buf.Write(b[:])
	return err
}

func WriteShort(buf *bytes.Buffer, v int16) error {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], uint16(v))
	_, err := buf.Write(b[:])
	return err
}

func WriteInt(buf *bytes.Buffer, v int32) error {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	_, err := buf.Write(b[:])
	return err
}

func WriteLong(buf *bytes.Buffer, v int64) error {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	_, err := buf.Write(b[:])
	return err
}

func WriteInt64AsGbInt8(buf *bytes.Buffer, value int64) error {
	var b [10]byte

	var sign int16 = 1
	if value < 0 {
		sign = -1
		value = -value
	}

	u := uint64(value)

	binary.BigEndian.PutUint16(b[0:2], uint16(sign))
	binary.BigEndian.PutUint32(b[2:6], uint32(u))
	binary.BigEndian.PutUint32(b[6:10], uint32(u>>32))

	_, err := buf.Write(b[:])
	return err
}

func WriteByte(buf *bytes.Buffer, v byte) error {
	return buf.WriteByte(v)
}

func WriteBytes(buf *bytes.Buffer, v []byte) (int, error) {
	return buf.Write(v)
}

func WriteFixedStr(buf *bytes.Buffer, s string, fixedLen int) error {
	if fixedLen < 0 {
		return fmt.Errorf("WriteFixedStr: negative fixedLen %d", fixedLen)
	}
	data := make([]byte, fixedLen)
	copy(data, s)
	_, err := buf.Write(data)
	return err
}

func WriteCLenStyleStr(buf *bytes.Buffer, s string) error {
	data := []byte(s)
	data = append(data, nullByte)
	if len(data) > math.MaxUint16 {
		return fmt.Errorf("WriteCLenStyleStr: encoded length %d exceeds uint16 max", len(data))
	}
	if err := WriteUShort(buf, uint16(len(data))); err != nil {
		return err
	}
	_, err := buf.Write(data)
	return err
}

func WritePadLenBlkStr(buf *bytes.Buffer, s string) error {
	return writePadLenAndBlkStr(buf, s, false)
}

func WritePad4LenBlkStr(buf *bytes.Buffer, s string) error {
	return writePadLenAndBlkStr(buf, s, true)
}

func writePadLenAndBlkStr(buf *bytes.Buffer, s string, isBig bool) error {
	data := []byte(s)
	originLen := len(data)
	if isBig {
		if uint64(originLen) > math.MaxUint32 {
			return fmt.Errorf("writePadLenAndBlkStr: length %d exceeds uint32 max", originLen)
		}
		if err := WriteUInt(buf, uint32(originLen)); err != nil {
			return err
		}
	} else {
		if originLen > math.MaxUint16 {
			return fmt.Errorf("writePadLenAndBlkStr: length %d exceeds uint16 max", originLen)
		}
		if err := WriteUShort(buf, uint16(originLen)); err != nil {
			return err
		}
	}
	if originLen%2 == 1 {
		data = append(data, nullByte)
	}
	_, err := buf.Write(data)
	return err
}
