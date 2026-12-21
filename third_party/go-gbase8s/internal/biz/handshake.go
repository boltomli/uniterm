// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/cs"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type Handshake struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewHandshake(conn transport.Transport) *Handshake {
	return &Handshake{
		executor: NewPipeline(conn),
		op:       util.Op("handshake_handle"),
	}
}

func (h *Handshake) Handle() error {
	err := h.executor.ExecuteSimple(
		bidir.NewProtocols(),
		bidir.NewEof(),
	)
	if err != nil {
		return h.op.Wrap(util.KindProtocol, "failed to execute protocols handshake", err)
	}

	err = h.executor.ExecuteSimple(
		cs.NewInfoMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return h.op.Wrap(util.KindProtocol, "failed to execute info handshake", err)
	}
	return nil
}
