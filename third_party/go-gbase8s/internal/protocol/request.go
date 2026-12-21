// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package protocol

import (
	"bytes"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type BaseMessage struct {
	SQType constants.SQLCommandType
}

func (b *BaseMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	if err := transport.WriteUShort(&buf, uint16(b.SQType)); err != nil {
		return nil, util.WrapError("encode_base_message", util.KindIO, "failed to write message type", err)
	}
	return buf.Bytes(), nil
}

func (b *BaseMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return b.SQType.String(), []transport.PacketAttribute{}
}
