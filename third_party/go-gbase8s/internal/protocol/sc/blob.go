// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package sc

import (
	"encoding/binary"

	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type blobResponse struct {
}

func NewBlobResp() *blobResponse {
	return &blobResponse{}
}

func (c *blobResponse) DecodeMsg(conn transport.Transport) ([]byte, error) {
	op := util.Op("decode_blob_data")
	// 读取数据长度
	buf, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read blob data length", err)
	}

	// 用 int 参与补齐计算，避免 0xFFFF 时 uint16 加 1 回绕成 0
	dataLen := int(binary.BigEndian.Uint16(buf[0:2]))
	if dataLen <= 0 {
		return []byte{}, nil // 返回空切片而不是 nil 更安全
	}

	originLen := dataLen
	if dataLen%2 != 0 {
		dataLen++
	}
	data, err := conn.ReadN(dataLen)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read blob data", err)
	}

	return data[:originLen], nil
}
