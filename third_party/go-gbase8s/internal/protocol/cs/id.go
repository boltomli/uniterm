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

type idMessage struct {
	sqType constants.SQLCommandType
	stmtId uint16
}

func NewIdMsg(stmtId uint16) *idMessage {
	return &idMessage{
		sqType: constants.SQ_ID,
		stmtId: stmtId,
	}
}

func (i *idMessage) EncodeMsg() ([]byte, error) {
	op := util.Op("encode_id")
	var buf bytes.Buffer
	if err := transport.WriteUShort(&buf, uint16(i.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUShort(&buf, uint16(i.stmtId)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write statement id", err)
	}
	return buf.Bytes(), nil
}

func (i *idMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return i.sqType.String(), []transport.PacketAttribute{
		{Key: "StmtId", Value: i.stmtId},
	}
}
