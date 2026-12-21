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

type StmtInputHandler interface {
	Handle(stmtID uint16) (*protocol.IdescResponse, error)
}
type Prepare struct {
	executor  PipeExecutor
	op        util.ErrCtx
	StmtInput StmtInputHandler
}

func NewPrepare(conn transport.Transport) *Prepare {
	return &Prepare{
		executor:  NewPipeline(conn),
		StmtInput: NewStmtInput(conn),
		op:        util.Op("prepare_handle"),
	}
}

func (p *Prepare) Handle(sql string) (desc *protocol.DescResponse, idesc *protocol.IdescResponse, err error) {
	bnum := countSQLPlaceholders(sql)
	resp, err := p.executor.Execute(
		cs.NewPrepareMsg(bnum, sql),
		cs.NewNdescribeMsg(),
		cs.NewWantdoneMsg(),
		bidir.NewEof(),
	)
	if err != nil {
		err = p.op.Wrap(util.KindProtocol, "failed to execute pipeline", err)
		return
	}

	for _, response := range resp {
		switch r := response.(type) {
		case *protocol.DescResponse:
			desc = r
		default:
			continue
		}
	}
	if desc == nil {
		err = p.op.New(util.KindTypeMismatch, "get desc response error")
		return
	}

	desc.BindNum = bnum
	if bnum > 0 {
		idesc, err = p.StmtInput.Handle(desc.StmtID)
		if err != nil {
			err = p.op.Wrap(util.KindProtocol, "get stmt input result response error", err)
			return
		}
	}
	return
}

func countSQLPlaceholders(sql string) uint16 {
	var (
		inSingleQuote bool
		inDoubleQuote bool
		cnt           uint16
	)
	n := len(sql)
	for i := 0; i < n; i++ {
		c := sql[i]
		switch {
		case c == '\'' && !inDoubleQuote:
			// 连续两个单引号：'' 转义，不退出字符串
			if inSingleQuote && i+1 < n && sql[i+1] == '\'' {
				i++
			} else {
				inSingleQuote = !inSingleQuote
			}
		case c == '"' && !inSingleQuote:
			inDoubleQuote = !inDoubleQuote
		case c == '?' && !inSingleQuote && !inDoubleQuote:
			cnt++
		}
	}
	return cnt
}
