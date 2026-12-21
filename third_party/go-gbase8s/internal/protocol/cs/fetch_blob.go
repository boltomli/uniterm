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

type fetchBlobMessage struct {
	sqType       constants.SQLCommandType
	headerBuffer []byte
}

func NewFetchBlobMsg(blobHeader []byte) *fetchBlobMessage {
	return &fetchBlobMessage{
		sqType:       constants.SQ_FETCHBLOB,
		headerBuffer: blobHeader,
	}
}

func (f *fetchBlobMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_fetch_blob")
	if err := transport.WriteUShort(&buf, uint16(f.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if _, err := transport.WriteBytes(&buf, f.headerBuffer); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write padding", err)
	}
	return buf.Bytes(), nil
}

func (f *fetchBlobMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return f.sqType.String(), []transport.PacketAttribute{}
}
