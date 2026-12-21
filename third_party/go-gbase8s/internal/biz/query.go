// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/parser"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/cs"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type Query struct {
	executor    PipeExecutor
	loc         *time.Location
	op          util.ErrCtx
	LargeWriter parser.LoEncodeFunc
}

func NewQuery(conn transport.Transport, loWriter parser.LoEncodeFunc) *Query {
	return &Query{
		executor:    NewPipeline(conn),
		loc:         conn.Location(),
		LargeWriter: loWriter,
		op:          util.Op("query_handle"),
	}
}

func (q *Query) Handle(stmtID uint16, idesc *protocol.IdescResponse, args []any) (desc *protocol.DescResponse, err error) {
	cbackFunc := func(str string) ([]byte, error) {
		return q.LargeWriter(str)
	}
	resp, err := q.executor.Execute(
		cs.NewIdMsg(stmtID),
		cs.NewCurnameMsg(stmtID),
		cs.NewBindMsg(args, idesc, q.loc, cbackFunc),
		cs.NewOpenMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return nil, q.op.Wrap(util.KindInternal, "failed to execute query", err)
	}
	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.DescResponse:
			desc = r
		default:
			continue
		}
	}
	return
}
