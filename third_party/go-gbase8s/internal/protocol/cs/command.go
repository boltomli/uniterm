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

type commandMessage struct {
	sqType  constants.SQLCommandType
	bindNum uint16
	sql     string
}

func NewCommandMsg(sql string) *commandMessage {
	return &commandMessage{
		sqType:  constants.SQ_COMMAND,
		bindNum: 0,
		sql:     sql,
	}
}

func (c *commandMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_command")
	if err := transport.WriteUShort(&buf, uint16(c.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUShort(&buf, c.bindNum); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write bind number", err)
	}
	if err := transport.WritePad4LenBlkStr(&buf, c.sql); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write sql statement", err)
	}
	return buf.Bytes(), nil
}

func (c *commandMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return c.sqType.String(), []transport.PacketAttribute{
		{Key: "BindNum", Value: c.bindNum},
		{Key: "SQL", Value: util.LogCompactWhitespace(c.sql)},
	}
}
