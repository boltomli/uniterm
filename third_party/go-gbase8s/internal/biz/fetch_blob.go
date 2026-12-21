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

type FetchBlob struct {
	executor PipeExecutor
	op       util.ErrCtx
}

func NewFetchBlob(conn transport.Transport) *FetchBlob {
	return &FetchBlob{
		executor: NewPipeline(conn),
		op:       util.Op("fetch_blob_handle"),
	}
}

func (f *FetchBlob) Handle(stmtID uint16, blobHeader []byte) ([]byte, error) {
	resp, err := f.executor.Execute(
		cs.NewIdMsg(stmtID),
		cs.NewFetchBlobMsg(blobHeader),
		bidir.NewEof(),
	)
	if err != nil {
		return nil, f.op.Wrap(util.KindProtocol, "failed to execute pipeline", err)
	}

	var blobResp *protocol.BlobResponse
	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.BlobResponse:
			blobResp = r
		default:
			continue
		}
	}
	if blobResp == nil {
		return nil, f.op.New(util.KindTypeMismatch, "no blob response")
	}

	return blobResp.Data, nil
}
