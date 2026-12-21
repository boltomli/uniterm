// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package biz

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type QueryHandler interface {
	Handle(sql string) ([][]byte, error)
}

type Ping struct {
	Query QueryHandler
	op    util.ErrCtx
}

func NewPing(conn transport.Transport) *Ping {
	return &Ping{
		Query: NewRawQuery(conn),
		op:    util.Op("ping_handle"),
	}
}

func (p *Ping) Handle() error {
	const pingMsg = "SELECT 1 FROM systables WHERE tabid = 1"
	res, err := p.Query.Handle(pingMsg)
	if err != nil {
		return p.op.Wrap(util.KindProtocol, "ping write failed", err)
	}

	if len(res) == 1 && len(res[0]) >= 4 && int(binary.BigEndian.Uint32(res[0])) == 1 {
		return nil
	}
	return p.op.New(util.KindTypeMismatch, "ping get data failed")
}
