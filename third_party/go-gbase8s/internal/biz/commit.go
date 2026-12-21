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

type Commit struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewCommit(conn transport.Transport) *Commit {
	return &Commit{
		executor: NewPipeline(conn),
		op:       util.Op("commit_handle"),
	}
}

func (c *Commit) Handle() error {
	err := c.executor.ExecuteSimple(
		cs.NewCmmtworkMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return c.op.Wrap(util.KindProtocol, "failed to execute commit transaction", err)

	}
	return nil
}
