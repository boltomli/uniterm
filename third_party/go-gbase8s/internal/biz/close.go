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

type Close struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewClose(conn transport.Transport) *Close {
	return &Close{
		executor: NewPipeline(conn),
		op:       util.Op("close_handle"),
	}
}

func (c *Close) Handle(stmtID uint16) error {
	err := c.executor.ExecuteSimple(
		cs.NewIdMsg(stmtID),
		cs.NewCloseMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return c.op.Wrap(util.KindProtocol, "failed to execute close statement", err)
	}
	return nil
}
