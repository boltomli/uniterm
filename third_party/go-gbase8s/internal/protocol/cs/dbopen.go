// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package cs

import (
	"bytes"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

const (
	notExclusive = iota // 非排他 / 共享
	exclusive           // 独占
)

type dbOpenMessage struct {
	sqType    constants.SQLCommandType
	dbname    string
	exclusive int
}

func NewDBOpenMsg(dbname string) *dbOpenMessage {
	return &dbOpenMessage{
		sqType:    constants.SQ_DBOPEN,
		dbname:    dbname,
		exclusive: notExclusive, // 是否独占模式打开
	}
}

func (d *dbOpenMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("encode_dbopen")
	if err := transport.WriteUShort(&buf, uint16(d.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WritePadLenBlkStr(&buf, d.dbname); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write database name", err)
	}
	if err := transport.WriteUShort(&buf, uint16(d.exclusive)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write exclusive flag", err)
	}
	return buf.Bytes(), nil
}

func (d *dbOpenMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return d.sqType.String(), []transport.PacketAttribute{
		{Key: "DBname", Value: d.dbname},
		{Key: "Exclusive", Value: d.exclusive},
	}
}
