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

type doneResponse struct {
}

func NewDoneResp() *doneResponse {
	return &doneResponse{}
}

func (d *doneResponse) DecodeMsg(conn transport.Transport) (*protocol.DoneResponse, error) {
	// 一次性读取所有字段：[sqType(2)] + warningCode(2) + rows(4) + rowid(4) + serial(4)
	buf, err := conn.ReadN(14)
	if err != nil {
		return nil, util.WrapError("decode_done", util.KindIO, "failed to read done response data", err)
	}
	resp := &protocol.DoneResponse{
		SqType:      constants.SQ_DONE,
		WarningCode: binary.BigEndian.Uint16(buf[0:2]),
		Rows:        binary.BigEndian.Uint32(buf[2:6]),
		RowID:       binary.BigEndian.Uint32(buf[6:10]),
		SerialID:    int32(binary.BigEndian.Uint32(buf[10:14])),
	}
	return resp, nil
}
