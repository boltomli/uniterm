// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package sc

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type insertDoneResponse struct {
}

func NewInsertDoneResp() *insertDoneResponse {
	return &insertDoneResponse{}
}

func (d *insertDoneResponse) DecodeMsg(conn transport.Transport) (*protocol.InsertDoneResponse, error) {
	// 一次性读取所有字段：[sqType(2)] + sid(2) + serialID(8) + refSerialID(8)
	buf, err := conn.ReadN(18)
	if err != nil {
		return nil, util.WrapError("decode_insert_done", util.KindIO, "failed to read insert done response data", err)
	}

	int8val, _ := typeconv.DecodeInt8(buf[0:10])

	resp := &protocol.InsertDoneResponse{
		SqType:      constants.SQ_INSERTDONE,
		SerialID:    int8val, //int8
		RefSerialID: binary.BigEndian.Uint64(buf[10:18]),
	}
	return resp, nil
}
