// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package bidir

import (
	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
)

type exits struct {
	protocol.BaseMessage
}

func NewExit() *exits {
	return &exits{BaseMessage: protocol.BaseMessage{SQType: constants.SQ_EXIT}}
}

func (e *exits) DecodeMsg(conn transport.Transport) (*protocol.NilLogField, error) {
	res := &protocol.NilLogField{Name: constants.SQ_EXIT.String()}
	return res, nil
}
