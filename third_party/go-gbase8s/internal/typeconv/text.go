// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

// 定义结构体
type TBlob struct {
	TbFlags     int16 // stint - 2 bytes
	TbFd        int16 // stint - 2 bytes
	TbSockid    int16 // stint - 2 bytes
	TbPadding   int16 // stint - 2 bytes
	TbColoff    int32 // stlong - 4 bytes
	TbTblspace  int32 // stlong - 4 bytes
	TbStart     int32 // stlong - 4 bytes
	TbEnd       int32 // stlong - 4 bytes
	TbSize      int32 // stlong - 4 bytes
	TbAddr      int32 // stlong - 4 bytes
	TbFamily    int32 // stlong - 4 bytes
	TbVolume    int32 // stlong - 4 bytes
	TbMedium    int16 // stint - 2 bytes
	TbBstamp    int16 // stint - 2 bytes
	TbReserved1 int32 // stlong - 4 bytes
	TbReserved2 int32 // stlong - 4 bytes
	TbReserved3 int32 // stlong - 4 bytes
	TbReserved4 int32 // stlong - 4 bytes
	TbReserved5 int32 // stlong - 4 bytes
	// 总计: 8 + 32 + 4 + 20 = 64 bytes
}

// textWriter / textReader：按顺序写入/读取大端字段，自动维护偏移量。
type textWriter struct {
	buf []byte
	pos int
}

func (w *textWriter) putInt16(v int16) {
	binary.BigEndian.PutUint16(w.buf[w.pos:], uint16(v))
	w.pos += 2
}

func (w *textWriter) putInt32(v int32) {
	binary.BigEndian.PutUint32(w.buf[w.pos:], uint32(v))
	w.pos += 4
}

type textReader struct {
	buf []byte
	pos int
}

func (r *textReader) getInt16() int16 {
	v := int16(binary.BigEndian.Uint16(r.buf[r.pos:]))
	r.pos += 2
	return v
}

func (r *textReader) getInt32() int32 {
	v := int32(binary.BigEndian.Uint32(r.buf[r.pos:]))
	r.pos += 4
	return v
}

func EncodeText(t *TBlob) []byte {
	w := &textWriter{buf: make([]byte, constants.SIZTEXT)}

	w.putInt16(t.TbFd)        // offset 0
	w.putInt16(t.TbPadding)   // offset 2
	w.putInt32(t.TbColoff)    // offset 4
	w.putInt32(t.TbTblspace)  // offset 8
	w.putInt32(t.TbStart)     // offset 12
	w.putInt32(t.TbEnd)       // offset 16
	w.putInt32(t.TbSize)      // offset 20
	w.putInt32(t.TbAddr)      // offset 24
	w.putInt32(t.TbFamily)    // offset 28
	w.putInt32(t.TbVolume)    // offset 32
	w.putInt16(t.TbMedium)    // offset 36
	w.putInt16(t.TbBstamp)    // offset 38
	w.putInt16(t.TbSockid)    // offset 40
	w.putInt16(t.TbFlags)     // offset 42
	w.putInt32(t.TbReserved1) // offset 44
	w.putInt32(t.TbReserved2) // offset 48
	w.putInt32(t.TbReserved3) // offset 52
	w.putInt32(t.TbReserved4) // offset 56
	w.putInt32(t.TbReserved5) // offset 60

	return w.buf // 总计: 64 bytes
}

// DecodeBlob 从字节数组解析出 TBlob，字段顺序与 EncodeBlob 一致。
func DecodeText(data []byte) (*TBlob, error) {
	if len(data) < constants.SIZTEXT {
		return nil, util.NewErrorf("read_text", util.KindProtocol, "data too short: need %d bytes, got %d", constants.SIZTEXT, len(data))
	}

	r := &textReader{buf: data}
	text := &TBlob{
		TbFd:        r.getInt16(),
		TbPadding:   r.getInt16(),
		TbColoff:    r.getInt32(),
		TbTblspace:  r.getInt32(),
		TbStart:     r.getInt32(),
		TbEnd:       r.getInt32(),
		TbSize:      r.getInt32(),
		TbAddr:      r.getInt32(),
		TbFamily:    r.getInt32(),
		TbVolume:    r.getInt32(),
		TbMedium:    r.getInt16(),
		TbBstamp:    r.getInt16(),
		TbSockid:    r.getInt16(),
		TbFlags:     r.getInt16(),
		TbReserved1: r.getInt32(),
		TbReserved2: r.getInt32(),
		TbReserved3: r.getInt32(),
		TbReserved4: r.getInt32(),
		TbReserved5: r.getInt32(),
	}

	return text, nil
}

// IsNull 检查BLOB是否为NULL
func (t *TBlob) IsNull() bool {
	return (t.TbFlags & constants.TEXT_NULL) != 0
}
