// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import "time"

type Transport interface {
	WriteMessage(msg []byte) error
	ReadN(n int) ([]byte, error)
	Close() error
	Unread(b []byte) error
	Location() *time.Location
	IsClosed() bool
	// SetProtoOut 记录本次 SQ_PROTOCOLS 握手协商出的输出标志（0x04 位），
	// 供同一条连接后续的 SQ_IDESCRIBE 解码判断字段前是否存在前导跳过字节。
	SetProtoOut(v bool)
	ProtoOut() bool
}
