// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"gitee.com/GBase8s/go-gbase8s/internal/protocol/asf"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type ASF struct {
	conn transport.Transport
	pf   asf.PF
	sl   *asf.SL
	op   util.ErrCtx
}

func NewASF(c transport.Transport, pf asf.PF) *ASF {
	return &ASF{
		conn: c,
		sl:   &asf.SL{},
		pf:   pf,
		op:   util.Op("asf_handle"),
	}
}

func (a *ASF) Handle() error {
	msgPF, err := a.pf.EncodeReq()
	if err != nil {
		return a.op.Wrap(util.KindProtocol, "failed to encode PF request", err)
	}

	msgSL := a.sl.EncodeReq(uint16(len(msgPF)))

	msg := append(msgSL, msgPF...)
	err = a.conn.WriteMessage(msg)
	if err != nil {
		return a.op.Wrap(util.KindIO, "failed to write message", err)
	}

	_, err = a.sl.DecodeResp(a.conn)
	if err != nil {
		return a.op.Wrap(util.KindProtocol, "failed to decode SL response", err)
	}

	_, err = a.pf.DecodeResp(a.conn)
	if err != nil {
		return a.op.Wrap(util.KindProtocol, "failed to decode PF response", err)
	}
	return nil
}
