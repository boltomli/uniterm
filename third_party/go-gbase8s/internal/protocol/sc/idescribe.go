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

// MaxFieldCount 最大字段数量限制，防止恶意数据导致内存溢出
const MaxFieldCount = 10000

type idescribeResponse struct {
	sqType constants.SQLCommandType
}

func NewIdescribeResp() *idescribeResponse {
	return &idescribeResponse{
		sqType: constants.SQ_IDESCRIBE,
	}
}

func (d *idescribeResponse) DecodeMsg(conn transport.Transport) (*protocol.IdescResponse, error) {
	op := util.Op("decode_idescribe")
	// 先读取头部信息：[sqType(2)] + fieldCnt(2)
	headerBuf, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read idescribe response header", err)
	}
	fieldCnt := binary.BigEndian.Uint16(headerBuf[0:2])
	if fieldCnt > MaxFieldCount {
		return nil, op.Newf(util.KindProtocol, "field count too large: %d (max allowed: %d)", fieldCnt, MaxFieldCount)
	}
	resp := &protocol.IdescResponse{
		SqType:   constants.SQ_IDESCRIBE,
		FieldCnt: fieldCnt,
	}

	if fieldCnt > 0 {
		resp.Fields = make([]protocol.IdescField, fieldCnt)
		for i := 0; i < int(fieldCnt); i++ {
			if conn.ProtoOut() {
				if _, err := conn.ReadN(1); err != nil {
					return nil, op.Wrap(util.KindIO, "failed to read field leading byte", err)
				}
			}
			fieldsBuf, err := conn.ReadN(2)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read field data", err)
			}
			resp.Fields[i] = protocol.IdescField{
				SqlType: binary.BigEndian.Uint16(fieldsBuf),
			}

			if !typeconv.IsSimpleType(resp.Fields[i].SqlType) {
				ext, err := getTypeExtInfo(conn)
				if err != nil {
					return nil, op.Wrap(util.KindInternal, "failed to get extType info", err)
				}
				resp.Fields[i].ExtInfo = ext
			}

			lenBuf, err := conn.ReadN(4)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read field length", err)
			}
			resp.Fields[i].Length = binary.BigEndian.Uint32(lenBuf)
		}
	}
	return resp, nil
}
