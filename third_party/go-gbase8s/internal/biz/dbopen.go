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

type DBOpen struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewDBOpen(conn transport.Transport) *DBOpen {
	return &DBOpen{
		executor: NewPipeline(conn),
		op:       util.Op("dbopen_handle"),
	}
}

func (d *DBOpen) Handle(dbname string) error {
	err := d.executor.ExecuteSimple(
		cs.NewDBOpenMsg(dbname),
		bidir.NewEof(),
	)
	if err != nil {
		return d.op.Wrap(util.KindProtocol, "failed to execute database open", err)
	}
	return nil
}
