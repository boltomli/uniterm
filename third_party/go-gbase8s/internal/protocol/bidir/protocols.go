// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package bidir

import (
	"bytes"
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

var (
	// 应该是什么值呢 协议交互先固定
	sendProto = []byte{0xff, 0xfe, 0x9f, 0xfe, 0x74, 0xaa, 0x72, 0x93, 0x14}
	//recvProto = []byte{0xbd, 0xbe, 0x9f, 0xfe, 0x7f, 0xb7, 0xff, 0xef, 0xf0}
)

type protocols struct {
	sqType    constants.SQLCommandType
	sendProto []byte
}

func NewProtocols() *protocols {
	return &protocols{
		sqType:    constants.SQ_PROTOCOLS,
		sendProto: sendProto,
	}
}

func (p *protocols) EncodeMsg() ([]byte, error) {
	op := util.Op("encode_protocols")
	var buf bytes.Buffer
	if err := transport.WriteUShort(&buf, uint16(p.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol type", err)
	}
	if err := transport.WritePadLenBlkStr(&buf, string(p.sendProto)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol data", err)
	}
	return buf.Bytes(), nil
}

func (p *protocols) DecodeMsg(conn transport.Transport) (*protocol.ProtocolsResponse, error) {
	op := util.Op("decode_protocols_response")
	header, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read header (sqType + len)", err)
	}
	strLen := binary.BigEndian.Uint16(header[0:2])

	const maxRespLen = 10 * 1024 * 1024 // 10MB
	if int(strLen) > maxRespLen {
		return nil, op.Newf(util.KindProtocol, "response length too large: %d", strLen)
	}

	data, err := conn.ReadN(int(strLen) + 1) // 先转 int 再 +1，避免 uint16 在 0xFFFF 时回绕为 0
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read response data", err)
	}
	resp := &protocol.ProtocolsResponse{
		SqType: constants.SQ_PROTOCOLS,
		Len:    strLen,
		Data:   data,
	}
	if len(data) > 2 {
		// 输出标志是每连接协商结果，记录到本条连接而非进程级全局，
		// 避免连接池中异构服务端/重连场景沿用首个连接的陈旧值。
		conn.SetProtoOut(data[len(data)-2]&0x04 != 0) // 根据实际协议偏移，output flag
	}
	return resp, nil
}

func (p *protocols) PacketAttributes() (string, []transport.PacketAttribute) {
	return p.sqType.String(), []transport.PacketAttribute{
		{
			Key:   "SendProtocol",
			Value: p.sendProto,
		},
	}
}
