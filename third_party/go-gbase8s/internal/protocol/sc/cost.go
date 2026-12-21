// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package sc

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type costResponse struct {
}

func NewCostResp() *costResponse {
	return &costResponse{}
}

func (c *costResponse) DecodeMsg(conn transport.Transport) (*protocol.CostResponse, error) {
	buf, err := conn.ReadN(8)
	if err != nil {
		return nil, util.WrapError("decode_insert_done", util.KindIO, "failed to read insert done response data", err)
	}

	resp := &protocol.CostResponse{
		SqType: constants.SQ_COST,
		Rows:   binary.BigEndian.Uint32(buf[0:4]),
		RowIO:  binary.BigEndian.Uint32(buf[4:8]),
	}
	return resp, nil
}
