// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package cs

import (
	"bytes"
	"fmt"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type bbindMessage struct {
	sqType   constants.SQLCommandType
	idesc    *protocol.IdescResponse
	bbindCnt uint16
	args     []any
	blobIdx  []int
}

func NewBBindMsg(args []any, idesc *protocol.IdescResponse) *bbindMessage {
	return &bbindMessage{
		sqType: constants.SQ_BBIND,
		idesc:  idesc,
		args:   args,
	}
}

func (b *bbindMessage) EncodeMsg() ([]byte, error) {
	var blobdata []string
	op := util.Op("encode_bbind")
	// 无占位符的 SQL 在 Prepare 阶段不会取 IdescResponse，此时 idesc 为 nil；
	// Pipeline.Send 对每个消息都会调用 EncodeMsg，这里必须能安全跳过。
	if b.idesc == nil || len(b.args) < len(b.idesc.Fields) {
		return nil, nil
	}
	for i, field := range b.idesc.Fields {
		sqtype := typeconv.MaskNoNull(field.SqlType)
		if (sqtype == constants.SQLBYTES || sqtype == constants.SQLTEXT) && !util.IsNilValue(b.args[i]) {
			b.bbindCnt++
			str, err := util.ToString(b.args[i])
			if err != nil {
				return nil, op.Wrap(util.KindInternal, "failed to convert parameter value to string", err)
			}
			blobdata = append(blobdata, str)
			b.blobIdx = append(b.blobIdx, i)
		}
	}

	if b.bbindCnt == 0 {
		return nil, nil
	}

	var buf bytes.Buffer
	if err := transport.WriteUShort(&buf, uint16(b.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write message type", err)
	}
	if err := transport.WriteUShort(&buf, uint16(b.bbindCnt)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write parameter len", err)
	}

	if b.bbindCnt > 0 {
		for _, bdata := range blobdata {
			res, err := NewBlobMsg(bdata).EncodeMsg()
			if err != nil {
				return nil, op.Wrap(util.KindInternal, "failed to encode parameter values", err)
			}
			transport.WriteBytes(&buf, res)
		}
	}
	return buf.Bytes(), nil
}

func (b *bbindMessage) PacketAttributes() (string, []transport.PacketAttribute) {
	if b.bbindCnt != 0 {
		var fieldAttrs []transport.PacketAttribute
		for i, v := range b.blobIdx {
			val, _ := util.ToString(b.args[v])
			x, _ := util.ToString(val)
			fieldAttrs = append(fieldAttrs, transport.PacketAttribute{
				Key:   fmt.Sprintf("%d) Field DataStat", i),
				Value: fmt.Sprintf("<%d bytes of BLOB DATA> %d batch", len(x), len(x)/BLOB_BUF_SIZE+1),
			})
		}
		return b.sqType.String(), []transport.PacketAttribute{
			{Key: "BlobFieldCnt", Value: b.bbindCnt},
			{Key: "# SQ_BLOB", Value: fieldAttrs},
		}
	}
	return b.sqType.String(), []transport.PacketAttribute{
		{Key: "IsSend", Value: "NO"},
	}
}
