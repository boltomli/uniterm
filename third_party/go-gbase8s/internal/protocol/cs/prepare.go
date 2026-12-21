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

type prepareMessage struct {
	sqType  constants.SQLCommandType
	bindNum uint16
	sql     string
}

func NewPrepareMsg(bnum uint16, sql string) *prepareMessage {
	return &prepareMessage{
		sqType:  constants.SQ_PREPARE,
		bindNum: bnum,
		sql:     sql,
	}
}

func (p *prepareMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_prepare")
	if err := transport.WriteUShort(&buf, uint16(p.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUShort(&buf, p.bindNum); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write bind number", err)
	}
	if err := transport.WritePad4LenBlkStr(&buf, p.sql); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write sql statement", err)
	}
	return buf.Bytes(), nil
}

func (p *prepareMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return p.sqType.String(), []transport.PacketAttribute{
		{Key: "BindNum", Value: p.bindNum},
		{Key: "SQL", Value: util.LogCompactWhitespace(p.sql)},
	}
}
