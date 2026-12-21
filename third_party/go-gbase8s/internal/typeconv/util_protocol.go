// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

var (
	// 应该是什么值呢 协议交互先固定
	SendProto = []byte{0xff, 0xfe, 0x9f, 0xfe, 0x74, 0xaa, 0x72, 0x93, 0x14}
	// parray := make([]int, 9)  SET_SERVER_PROTOCOLS(parray) [, ] 这个是端返回的支持的情况
	RecvProto = []byte{0xbd, 0xbe, 0x9f, 0xfe, 0x7f, 0xb7, 0xff, 0xef, 0xf0}
)

func ProtocolIndex(protocol constants.ProtocolSupportType) constants.ProtocolSupportType {
	return protocol / 8
}

func ProtocolBit(protocol constants.ProtocolSupportType) constants.ProtocolSupportType {
	return 1 << (7 - (protocol % 8))
}

func SetProtocol(parray []constants.ProtocolSupportType, protocol constants.ProtocolSupportType) {
	index := ProtocolIndex(protocol)
	bit := ProtocolBit(protocol)
	parray[index] |= bit
}

// SET_SERVER_PROTOCOLS 实现设置服务器协议的功能
func SetServerProtocolS(parray []constants.ProtocolSupportType) {
	SetProtocol(parray, constants.PROTOCOL_ASFVER)
	SetProtocol(parray, constants.PROTOCOL_USVER)
	SetProtocol(parray, constants.PROTOCOL_USVER9_02)
	SetProtocol(parray, constants.PROTOCOL_USVER9_03)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0301)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0302)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0303)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0304)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0305)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0306)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0307)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0308)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0310)
	SetProtocol(parray, constants.PROTOCOL_USVER4_10)
	SetProtocol(parray, constants.PROTOCOL_USVER5_00)
	SetProtocol(parray, constants.PROTOCOL_USVER5_01)
	SetProtocol(parray, constants.PROTOCOL_USVER6_00)
	SetProtocol(parray, constants.PROTOCOL_USVER7_00)
	SetProtocol(parray, constants.PROTOCOL_USVER7_01)
	SetProtocol(parray, constants.PROTOCOL_USVER7_10)
	SetProtocol(parray, constants.PROTOCOL_USVER7_21)
	SetProtocol(parray, constants.PROTOCOL_USVER7_31)
	SetProtocol(parray, constants.PROTOCOL_USVER8_00)
	SetProtocol(parray, constants.PROTOCOL_USVER9_00)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0311)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0314)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0315)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0316)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0317)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0318)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0319)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0320)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0321)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0322)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0323)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0325)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0326)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0327)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0328)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0329)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0330)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0331)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0332)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0333)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0334)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0335)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0336)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0337)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0338)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0340)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0341)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0342)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0343)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0344)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0345)
	SetProtocol(parray, constants.PROTOCOL_USVER9_0346)
	SetProtocol(parray, constants.PROTOCOL_USVER12_32k)
}

func ClientSupportsProtocol(protocolID constants.ProtocolSupportType) bool {
	return supportsProtocol(SendProto, protocolID)
}

func ServerSupportsProtocol(protocolID constants.ProtocolSupportType) bool {
	return supportsProtocol(RecvProto, protocolID)
}

func supportsProtocol(data []byte, id constants.ProtocolSupportType) bool {
	bitIndex := id
	byteIndex := bitIndex / 8
	bitOffset := 7 - (bitIndex % 8)

	if byteIndex >= constants.ProtocolSupportType(len(data)) {
		return false
	}
	return (data[byteIndex]>>bitOffset)&1 == 1
}
