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
	infoDone = iota
	infoRequest
	infoVersion
	infoType
	infoCapability
	infoDB
	infoEnv
)

type infoMessage struct {
	sqType   constants.SQLCommandType
	envPairs map[string]string
}

var envMap = map[string]string{
	"DBTEMP":      "/tmp", // 构建环境变量对，目前如何确定（抓dbaccess）
	"SUBQCACHESZ": "10",
	"NODEFDAC":    "no",
	// "DBPATH":      "",
	// "PATH":        os.Getenv("PATH"),
	// "SHELL":       os.Getenv("SHELL"),
}

func NewInfoMsg() *infoMessage {
	return &infoMessage{
		sqType:   constants.SQ_INFO,
		envPairs: envMap,
	}
}

func (i *infoMessage) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	num := len(i.envPairs)
	if num == 0 {
		return buf.Bytes(), nil
	}

	// 计算对齐后各字段最大长度 + 总长度
	totlen := 4 // 两个 short（lnamelen, lvaluelen）预留开销
	lnamelen, lvaluelen := 0, 0
	for k, v := range i.envPairs {
		nLen := alignLen(len(k))
		vLen := alignLen(len(v))
		totlen += nLen + vLen + 4 // name + value + 4字节对齐开销
		if nLen > lnamelen {
			lnamelen = nLen
		}
		if vLen > lvaluelen {
			lvaluelen = vLen
		}
	}
	totlen += 2 // 0 terminator

	op := util.Op("encode_info")
	if err := transport.WriteUShort(&buf, uint16(i.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUShort(&buf, infoEnv); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write info env", err)
	}
	if err := transport.WriteUShort(&buf, uint16(totlen)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write length", err)
	}
	if err := transport.WriteUShort(&buf, uint16(lnamelen)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write key length", err)
	}
	if err := transport.WriteUShort(&buf, uint16(lvaluelen)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write value length", err)
	}
	for k, v := range i.envPairs {
		if err := transport.WritePadLenBlkStr(&buf, k); err != nil {
			return nil, op.Wrap(util.KindIO, "failed to write key", err)
		}
		if err := transport.WritePadLenBlkStr(&buf, v); err != nil {
			return nil, op.Wrap(util.KindIO, "failed to write value", err)
		}
	}
	// 0 terminator
	if err := transport.WriteUShort(&buf, 0); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write end marker", err)
	}
	if err := transport.WriteUShort(&buf, infoDone); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write final marker2", err)
	}
	return buf.Bytes(), nil
}

func (i *infoMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	return i.sqType.String(), []transport.PacketAttribute{}
}

// alignLen 返回 2 字节对齐后的长度（奇数+1）
func alignLen(n int) int {
	if n&1 != 0 {
		return n + 1
	}
	return n
}
