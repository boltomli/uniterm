// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package cs

import (
	"bytes"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

const (
	minNfetchBufferSize = 1024 * 4
	maxNfetchBufferSize = 1024 * 102400
)

type nfetchMessage struct {
	sqType       constants.SQLCommandType
	BufferSize   uint32
	FetchArrSize uint32
}

func NewNfetchMsg(tsize uint32, fetchBufSize int) *nfetchMessage {
	size := tsize
	if fetchBufSize > 0 {
		if fetchBufSize > maxNfetchBufferSize {
			size = maxNfetchBufferSize
		} else if uint64(tsize) < uint64(fetchBufSize) {
			size = uint32(fetchBufSize)
		}
	}
	bufSize := size
	if bufSize > maxNfetchBufferSize {
		bufSize = maxNfetchBufferSize
	} else if bufSize < minNfetchBufferSize {
		bufSize = minNfetchBufferSize
	}

	return &nfetchMessage{
		sqType:       constants.SQ_NFETCH,
		BufferSize:   bufSize,
		FetchArrSize: 0, // 单条非批量
	}
}

func (n *nfetchMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_nfetch")
	if err := transport.WriteUShort(&buf, uint16(n.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUInt(&buf, n.BufferSize); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write buffer size", err)
	}
	if err := transport.WriteUShort(&buf, 0); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write padding", err)
	}
	return buf.Bytes(), nil
}

func (n *nfetchMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return n.sqType.String(), []transport.PacketAttribute{
		{
			Key:   "TupleBufferSize",
			Value: n.BufferSize,
		},
		{
			Key:   "FetchArraySize",
			Value: n.FetchArrSize,
		},
	}
}
