// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package asf

import (
	"encoding/binary"
)

type SL struct{}

func (s *SL) EncodeReq(len uint16) []byte {
	msg := make([]byte, SlDataLen)
	binary.BigEndian.PutUint16(msg[0:2], len+SlDataLen)
	msg[2] = SLTYPE_CONREQ
	msg[3] = slRestore
	binary.BigEndian.PutUint16(msg[4:6], zeroVal)
	return msg
}
