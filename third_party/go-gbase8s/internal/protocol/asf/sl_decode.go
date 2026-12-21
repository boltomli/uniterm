// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package asf

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

func (s *SL) DecodeResp(conn transport.Transport) (*SLResponse, error) {
	op := util.Op("sl_decode_resp")
	buf, err := conn.ReadN(6)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read message header", err)
	}

	msgType := buf[2]
	if msgType != SLTYPE_CONACC {
		return nil, op.Newf(util.KindProtocol, "unexpected message type: expected CONACC(%d), got (%d)", SLTYPE_CONACC, int(msgType))
	}
	resp := &SLResponse{
		Len:    binary.BigEndian.Uint16(buf[0:2]),
		Type:   msgType,
		Attr:   buf[3],
		Option: binary.BigEndian.Uint16(buf[4:6]),
	}
	return resp, nil
}
