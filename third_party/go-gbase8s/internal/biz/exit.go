// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type Exits struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewExits(conn transport.Transport) *Exits {
	return &Exits{
		executor: NewPipeline(conn),
		op:       util.Op("exit_handle"),
	}
}

func (e *Exits) Handle() error {
	err := e.executor.ExecuteSimple(
		bidir.NewExit(),
	)
	if err != nil {
		return e.op.Wrap(util.KindProtocol, "failed to execute exit", err)
	}
	return nil
}
