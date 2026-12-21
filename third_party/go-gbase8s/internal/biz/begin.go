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

type Begin struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewBegin(conn transport.Transport) *Begin {
	return &Begin{
		executor: NewPipeline(conn),
		op:       util.Op("stmt_input_handle"),
	}
}

func (b *Begin) Handle() error {
	err := b.executor.ExecuteSimple(
		cs.NewBeginMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return b.op.Wrap(util.KindProtocol, "failed to execute begin transaction", err)
	}
	return nil
}
