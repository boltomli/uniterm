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

type Release struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewRelease(conn transport.Transport) *Release {
	return &Release{
		executor: NewPipeline(conn),
		op:       util.Op("release_handle"),
	}
}

func (r *Release) Handle(stmtID uint16) error {
	err := r.executor.ExecuteSimple(
		cs.NewIdMsg(stmtID),
		cs.NewReleaseMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return r.op.Wrap(util.KindProtocol, "failed to execute release", err)
	}
	return nil
}
