// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/bidir"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/cs"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type Fetch struct {
	executor     PipeExecutor
	fetchBufSize int
	op           util.ErrCtx
}

func NewFetch(conn transport.Transport, fetchBufSize int) *Fetch {
	return &Fetch{
		executor:     NewPipeline(conn),
		fetchBufSize: fetchBufSize,
		op:           util.Op("fetch_handle"),
	}
}

func (f *Fetch) Handle(stmtID uint16, desc *protocol.DescResponse) ([]*protocol.TupleResponse, error) {
	if desc == nil {
		return nil, f.op.New(util.KindInternal, "description response cannot be nil")
	}
	resp, err := f.executor.Execute(
		cs.NewIdMsg(stmtID),
		cs.NewRetTypeMsg(desc.Fields),
		cs.NewNfetchMsg(desc.TupleSize, f.fetchBufSize),
		bidir.NewEof(),
	)
	if err != nil {
		return nil, f.op.Wrap(util.KindProtocol, "failed to execute fetch pipeline", err)
	}

	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.TupleList:
			if r.Tuples == nil {
				return []*protocol.TupleResponse{}, nil
			}
			return r.Tuples, nil
		default:
			continue
		}
	}
	return []*protocol.TupleResponse{}, nil
}
