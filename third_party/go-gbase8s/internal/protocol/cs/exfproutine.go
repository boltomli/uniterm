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

type exfproutineMessage struct {
	sqType     constants.SQLCommandType
	handler    uint32
	numBind    uint16
	sendFparam bool
}

func NewExfproutineMsg(handler uint32, numBind uint16, sendFparam bool) *exfproutineMessage {
	return &exfproutineMessage{
		sqType:     constants.SQ_EXFPROUTINE,
		handler:    handler,
		numBind:    numBind,
		sendFparam: sendFparam,
	}
}

func (e *exfproutineMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_exfroutine_type")
	if err := transport.WriteUShort(&buf, uint16(e.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUInt(&buf, e.handler); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write handler", err)
	}
	if err := transport.WriteUShort(&buf, e.numBind); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write numBind", err)
	}
	if err := transport.WriteUShort(&buf, util.BoolToUInt16(e.sendFparam)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write sendFparam", err)
	}
	return buf.Bytes(), nil
}

func (e *exfproutineMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return e.sqType.String(), []transport.PacketAttribute{
		{Key: "Handler", Value: e.handler},
		{Key: "NumBind", Value: e.numBind},
		{Key: "SendFparam", Value: e.sendFparam},
	}
}
