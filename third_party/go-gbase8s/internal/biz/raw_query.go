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

type RawQuery struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewRawQuery(conn transport.Transport) *RawQuery {
	return &RawQuery{
		executor: NewPipeline(conn),
		op:       util.Op("raw_query_handle"),
	}
}

// 仅支持单条数据的查询， 多条走prepare逻辑
func (r *RawQuery) Handle(sql string) ([][]byte, error) {
	resp, err := r.executor.Execute(
		cs.NewCommandMsg(sql),
		cs.NewNdescribeMsg(),
		// cs.NewRetTypeMsg(Fields),
		cs.NewExselectMsg(),
		cs.NewReleaseMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		return nil, r.op.Wrap(util.KindProtocol, "failed to execute query", err)
	}

	var descResp *protocol.DescResponse
	var tupleResp *protocol.TupleList
	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.DescResponse:
			descResp = r
		case *protocol.TupleList:
			tupleResp = r
		default:
			continue
		}
	}
	if descResp == nil || tupleResp == nil || len(tupleResp.Tuples) == 0 {
		return nil, r.op.New(util.KindTypeMismatch, "unexpected response type, expected *DescResponse or *TupleList")
	}

	fieldsData := tupleResp.Tuples[0].FieldsData
	var res [][]byte
	for _, v := range descResp.Fields {
		start, end := int(v.Offset), int(v.Offset)+int(v.Len)
		if start < 0 || end < start || end > len(fieldsData) {
			return nil, r.op.Newf(util.KindTypeMismatch,
				"field data out of range: offset=%d len=%d, tuple data len=%d", v.Offset, v.Len, len(fieldsData))
		}
		res = append(res, fieldsData[start:end])
	}
	return res, nil
}
