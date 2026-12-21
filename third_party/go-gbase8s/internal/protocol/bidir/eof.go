// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package bidir

import (
	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
)

type eof struct {
	protocol.BaseMessage
}

func NewEof() *eof {
	return &eof{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_EOT}}
}

func (e *eof) DecodeMsg(conn transport.Transport) (*protocol.NilLogField, error) {
	res := &protocol.NilLogField{Name: constants.SQ_EOT.String()}
	return res, nil
}
