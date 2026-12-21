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

type fproutineResponse struct {
}

func NewFproutineResp() *fproutineResponse {
	return &fproutineResponse{}
}

func (d *fproutineResponse) DecodeMsg(conn transport.Transport) (*protocol.FproutineResponse, error) {
	op := util.Op("decode_fproutine")
	buf, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read fproutine response data", err)
	}
	fieldCnt := binary.BigEndian.Uint16(buf)

	var pvs []protocol.PrintValue
	for i := 0; i < int(fieldCnt); i++ {
		fieldsBuf, err := conn.ReadN(2)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read field data", err)
		}
		otype := binary.BigEndian.Uint16(fieldsBuf)
		pv := protocol.PrintValue{
			SqType: otype,
		}
		if !typeconv.IsSimpleType(otype) {
			pv.OwnerName, err = transport.ReadLenPrefixedStringBy2(conn)
			if err != nil {
				err = op.Wrap(util.KindIO, "failed to read ownerName", err)
				return nil, err
			}
			pv.ExtTypeName, err = transport.ReadLenPrefixedStringBy2(conn)
			if err != nil {
				err = op.Wrap(util.KindIO, "failed to read ownerName", err)
				return nil, err
			}
		}

		attrBuf, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read field length", err)
		}
		pv.Indicator = binary.BigEndian.Uint16(attrBuf[0:2])
		pv.Precision = binary.BigEndian.Uint16(attrBuf[2:4])

		switch otype {
		case constants.SQLINT, constants.SQLSERIAL:
			valByte, err := conn.ReadN(4)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read int field value", err)
			}
			pv.Value = int(binary.BigEndian.Uint32(valByte))
		case constants.SQLINT8, constants.SQLSERIAL8:
			valByte, err := conn.ReadN(8)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read int8 field value", err)
			}
			pv.Value = int(binary.BigEndian.Uint64(valByte))
		case constants.SQLBOOL, constants.SQLLVARCHAR, constants.SQLSENDRECV, constants.SQLUDTVAR, constants.SQLUDTFIXED:
			pv.Value, err = transport.ReadLenPrefixedByteBy4(conn)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read field value", err)
			}
		default:
			err = op.Newf(util.KindInternal, "unsupported SQL type %d for field", otype)
			return nil, err
		}
		pvs = append(pvs, pv)
	}

	resp := &protocol.FproutineResponse{
		SqType:  constants.SQ_FPROUTINE,
		Valuser: pvs,
	}
	return resp, err
}
