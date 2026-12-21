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

const (
	rwBufSize = 32000 // 最大读/写缓冲区大小  < math.MaxInt16
)

type lodata struct {
	sqType    constants.SQLCommandType
	opType    int16
	lofd      int16
	totalSize int32
	chunkSize int16
	offset    int64 // gbint8
	whence    int16
	data      []byte
}

func NewLodata(optype, lofd int16, data []byte) *lodata {
	return &lodata{
		sqType:    constants.SQ_LODATA,
		opType:    optype,
		lofd:      lofd,
		totalSize: int32(len(data)),
		chunkSize: rwBufSize,
		offset:    0,
		data:      data,
	}
}

func NewLodataByCn(optype, lofd int16, totalSize int32) *lodata {
	return &lodata{
		sqType:    constants.SQ_LODATA,
		opType:    optype,
		lofd:      lofd,
		totalSize: totalSize,
		chunkSize: rwBufSize,
		offset:    0,
	}
}

func (l *lodata) EncodeMsg() ([]byte, error) {
	var buf bytes.Buffer
	op := util.Op("lodata_encode")
	if err := transport.WriteUShort(&buf, uint16(l.sqType)); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol sqtype", err)
	}
	if err := transport.WriteShort(&buf, l.opType); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol optype", err)
	}
	if err := transport.WriteShort(&buf, l.lofd); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol lofd", err)
	}
	if err := transport.WriteInt(&buf, l.totalSize); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol tsize", err)
	}
	if err := transport.WriteShort(&buf, l.chunkSize); err != nil {
		return nil, op.Wrap(util.KindIO, "failed to write protocol chunksize", err)
	}

	if l.opType == constants.LO_READWITHSEEK || l.opType == constants.LO_WRITEWITHSEEK {
		if err := transport.WriteInt64AsGbInt8(&buf, l.offset); err != nil {
			return nil, op.Wrap(util.KindIO, "failed to write protocol offset", err)
		}
		if err := transport.WriteShort(&buf, l.whence); err != nil {
			return nil, op.Wrap(util.KindIO, "failed to write protocol whence", err)
		}
	}

	switch l.opType {
	case constants.LO_WRITE, constants.LO_WRITEWITHSEEK:
		bufsiz := len(l.data)
		if bufsiz == 0 {
			err := transport.WriteShort(&buf, 0)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to write batch size", err)
			}
		}
		s := l.data
		for bufsiz > 0 {
			size := bufsiz
			if size > rwBufSize {
				size = rwBufSize
			}
			err := transport.WriteShort(&buf, int16(size))
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to write batch size", err)
			}
			n, err := transport.WriteBytes(&buf, s[:size])
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to write batch data", err)
			}
			if n != size {
				return nil, op.Newf(util.KindIO, "short write: expected %d bytes, wrote %d", size, n)
			}
			s = s[size:]
			bufsiz -= size
			if bufsiz == 0 && size%2 != 0 {
				if err := buf.WriteByte(0x00); err != nil {
					return nil, op.Wrap(util.KindIO, "failed to write padding byte", err)
				}
			}
		}
	}

	return buf.Bytes(), nil
}

func (l *lodata) PacketAttributes() (string, []transport.PacketAttribute) {
	attrs := []transport.PacketAttribute{
		{Key: "OpType", Value: l.opType},
		{Key: "Lofd", Value: l.lofd},
		{Key: "TotalSize", Value: l.totalSize},
		{Key: "ChunkSize", Value: l.chunkSize},
	}
	if l.opType == constants.LO_READWITHSEEK || l.opType == constants.LO_WRITEWITHSEEK {
		attrs = append(attrs,
			transport.PacketAttribute{Key: "Offset", Value: l.offset},
			transport.PacketAttribute{Key: "Whence", Value: l.whence},
		)
	}
	return l.sqType.String(), attrs
}

type lodataResponse struct {
}

func NewLodataResp() *lodataResponse {
	return &lodataResponse{}
}

func (l *lodataResponse) DecodeMsg(conn transport.Transport) (*protocol.LodataResponse, error) {
	op := util.Op("lodata_decode")
	resp := &protocol.LodataResponse{
		SqType: constants.SQ_LODATA,
	}
	opTypeByte, err := conn.ReadN(2)
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read handle", err)
	}
	opType := binary.BigEndian.Uint16(opTypeByte)
	resp.OpType = opType

	switch opType {
	case constants.LO_WRITE, constants.LO_WRITEWITHSEEK:
		tsByte, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read amount written", err)
		}
		amountWritten := int32(binary.BigEndian.Uint32(tsByte))
		resp.TotalSize = amountWritten
		if amountWritten < 0 {
			errByte, err := conn.ReadN(4) // amout write err
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read write error info", err)
			}
			errCode := int32(binary.BigEndian.Uint32(errByte))
			return nil, op.Newf(util.KindProtocol, "write error: %d", errCode)
		}

	case constants.LO_READ, constants.LO_READWITHSEEK:
		fsByte, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read total size", err)
		}
		totalSize := int32(binary.BigEndian.Uint32(fsByte))
		resp.TotalSize = totalSize
		if totalSize < 0 {
			errByte, err := conn.ReadN(2)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read read error info", err)
			}
			errCode := int32(binary.BigEndian.Uint16(errByte))
			return nil, op.Newf(util.KindProtocol, "read failed, error code: %d", errCode)
		}

		psByte, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read part size", err)
		}
		partSize := int32(binary.BigEndian.Uint32(psByte))
		resp.PartSize = partSize

		if partSize <= 0 {
			resp.Data = nil
			return resp, nil
		}

		data := make([]byte, 0, totalSize)
		remaining := totalSize

		for {
			readSize := partSize
			if readSize%2 != 0 {
				readSize++ // 多读1字节，跳过写入端补的对齐字节
			}

			chunk, err := conn.ReadN(int(readSize)) // 修正：这里必须用 readSize，不是 partSize
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read chunk data", err)
			}
			data = append(data, chunk[:partSize]...) // 只保留真正的业务数据（前 partSize 字节），丢弃补齐字节

			remaining -= partSize
			if remaining <= 0 {
				break
			}

			psByte, err := conn.ReadN(4)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to read next part size", err)
			}
			partSize = int32(binary.BigEndian.Uint32(psByte))
			// 只在进循环前校验过一次；后续块为 0 会死循环、为负会让 chunk[:partSize] panic
			if partSize <= 0 {
				return nil, op.Newf(util.KindProtocol, "invalid next part size: %d", partSize)
			}
		}

		if int32(len(data)) != totalSize {
			return nil, op.Newf(util.KindProtocol, "data size mismatch: expected %d, got %d", totalSize, len(data))
		}

		resp.Data = data

	default:
		return nil, op.Newf(util.KindProtocol, "unexpected op type: %d", opType)
	}

	return resp, nil
}
