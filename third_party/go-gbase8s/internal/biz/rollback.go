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

type Rollback struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewRollback(conn transport.Transport) *Rollback {
	return &Rollback{
		executor: NewPipeline(conn),
		op:       util.Op("rollback_handle"),
	}
}

func (r *Rollback) Handle() error {
	err := r.executor.ExecuteSimple(
		cs.NewRbworkMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return r.op.Wrap(util.KindProtocol, "failed to execute rollback", err)
	}
	return nil
}
