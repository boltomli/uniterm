// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package sc

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type tupleResponse struct {
	sqType constants.SQLCommandType
}

func NewTupleResp() *tupleResponse {
	return &tupleResponse{
		sqType: constants.SQ_TUPLE,
	}
}

func (t *tupleResponse) DecodeMsg(conn transport.Transport) (*protocol.TupleResponse, error) {
	// 读取 header
	op := util.Op("decode_tuple")
	headerBuf, err := readFully(conn, 6)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read tuple header", err)
	}

	resp := &protocol.TupleResponse{
		SqType:   constants.SQ_TUPLE,
		WarnCode: binary.BigEndian.Uint16(headerBuf[0:2]),
		TupleLen: binary.BigEndian.Uint32(headerBuf[2:6]),
	}

	// 检查长度是否合理，防止内存爆炸
	const maxTupleLen = 100 * 1024 * 1024 // 100MB 上限
	if resp.TupleLen > maxTupleLen {
		return nil, op.Newf(util.KindInternal, "tuple length %d exceeds max %d", resp.TupleLen, maxTupleLen)
	}

	paddedLen := resp.TupleLen
	if resp.TupleLen%2 != 0 {
		paddedLen++
	}

	// 关键：确保完整读取
	fieldsData, err := readFully(conn, int(paddedLen))
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read fields data", err)
	}
	resp.FieldsData = fieldsData[:resp.TupleLen]
	return resp, nil
}

// 辅助函数：保证读满 n 字节
func readFully(conn transport.Transport, n int) ([]byte, error) {
	op := util.Op("read_fully")
	if n == 0 {
		return []byte{}, nil
	}

	buf := make([]byte, n)
	read := 0
	for read < n {
		// 假设你的 Transport 有底层 Reader
		chunk, err := conn.ReadN(n - read)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read data chunk", err)
		}
		if len(chunk) == 0 {
			return nil, op.Newf(util.KindIO, "unexpected EOF: read %d/%d bytes", read, n)
		}
		copy(buf[read:], chunk)
		read += len(chunk)
	}
	return buf, nil
}
