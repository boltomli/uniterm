// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package sc

import (
	"encoding/binary"
	"strings"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/transport"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

type describeResponse struct {
	sqType constants.SQLCommandType
}

func NewDescribeResp() *describeResponse {
	return &describeResponse{
		sqType: constants.SQ_DESCRIBE,
	}
}

func (d *describeResponse) DecodeMsg(conn transport.Transport) (*protocol.DescResponse, error) {
	// tupleSize 文档上不对吧 应该也是4猜对吧  32k
	// 一次性读取固定头部字段: [sqType(2)]+ stmtType(2) + stmtID(2) + eCost(4) + tupleSize(4) + output(2) + tableSize(4) = 18字节
	headerBuf, err := conn.ReadN(18)
	op := util.Op("decode_describe")
	if err != nil {
		return nil, op.Wrap(util.KindIO, "failed to read describe response header", err)
	}

	resp := &protocol.DescResponse{
		SqType:    constants.SQ_DESCRIBE,
		StmtType:  binary.BigEndian.Uint16(headerBuf[0:2]),
		StmtID:    binary.BigEndian.Uint16(headerBuf[2:4]),
		ECost:     binary.BigEndian.Uint32(headerBuf[4:8]),
		TupleSize: binary.BigEndian.Uint32(headerBuf[8:12]),
		Output:    binary.BigEndian.Uint16(headerBuf[12:14]),
		TableSize: binary.BigEndian.Uint32(headerBuf[14:18]),
	}

	if resp.Output > 0 {
		data, err := getPrintFields(conn, resp.Output, resp.TableSize)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to get print fields", err)
		}
		resp.Fields = data
	}
	return resp, nil
}

// nameTotal 由服务端 TableSize 控制，上限防护
const maxPrintFieldsNameTotal = 1 << 20

func getPrintFields(conn transport.Transport, fieldCnt uint16, nameTotal uint32) ([]protocol.DescFieldInfo, error) {
	if fieldCnt == 0 {
		return []protocol.DescFieldInfo{}, nil
	}
	op := util.Op("get_print_fields")
	if nameTotal > maxPrintFieldsNameTotal {
		return nil, op.Newf(util.KindProtocol,
			"field name total length %d exceeds max %d", nameTotal, maxPrintFieldsNameTotal)
	}

	resField := make([]protocol.DescFieldInfo, fieldCnt)
	for i := 0; i < int(fieldCnt); i++ {
		// 计算字段描述数据总长度: 每个字段包含 fieldIdx(4) + fieldOffset(4) + fieldType(2) + (extended) + fieldLen(4)
		fieldsDescBuf, err := conn.ReadN(10)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read fields description", err)
		}
		resField[i] = protocol.DescFieldInfo{
			Idx:    binary.BigEndian.Uint32(fieldsDescBuf[0:4]),
			Offset: binary.BigEndian.Uint32(fieldsDescBuf[4:8]),
			Type:   binary.BigEndian.Uint16(fieldsDescBuf[8:10]),
		}

		if !typeconv.IsSimpleType(resField[i].Type) {
			ext, err := getTypeExtInfo(conn)
			if err != nil {
				return nil, op.Wrap(util.KindIO, "failed to get extType info", err)
			}
			resField[i].ExtInfo = ext
		}

		lenBuf, err := conn.ReadN(4)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read field length", err)
		}
		resField[i].Len = binary.BigEndian.Uint32(lenBuf)

	}

	offsetArr := make([]uint32, fieldCnt)
	if fieldCnt > 0 {
		var prvOffset uint32 = 0
		for i := 1; i < int(fieldCnt); i++ {
			currentOffset := resField[i].Idx
			// uint32 相减会下溢成接近 4G 的值，随后 ReadN 会尝试分配数 GB 内存
			if currentOffset < prvOffset {
				return nil, op.Newf(util.KindProtocol,
					"invalid field name offset: %d < %d", currentOffset, prvOffset)
			}
			offsetArr[i-1] = currentOffset - prvOffset
			prvOffset = currentOffset
		}
		if nameTotal < prvOffset {
			return nil, op.Newf(util.KindProtocol,
				"invalid field name total length: %d < %d", nameTotal, prvOffset)
		}
		offsetArr[fieldCnt-1] = nameTotal - prvOffset
	}
	for k, v := range offsetArr {
		fieldName, err := conn.ReadN(int(v))
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read field name", err)
		}
		resField[k].Name = strings.TrimRight(string(fieldName), "\x00")
	}

	if nameTotal%2 != 0 {
		_, err := conn.ReadN(1)
		if err != nil {
			return nil, op.Wrap(util.KindIO, "failed to read padding byte", err)
		}
	}
	return resField, nil
}

func getTypeExtInfo(conn transport.Transport) (protocol.DescExtInfo, error) {
	op := util.Op("get_type_ext_info")
	var result protocol.DescExtInfo
	// 复杂类型，举例：扩展ID(4) + ownerNameLen(2) + ownerName + extTypeNameLen(2) + extTypeName + ... + Len(4)
	extIDBuf, err := conn.ReadN(4) // 扩展ID
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read extID", err)
	}
	extID := binary.BigEndian.Uint32(extIDBuf)

	ownerName, err := transport.ReadLenPrefixedStringBy2(conn)
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read ownerName", err)
	}

	extTypeName, err := transport.ReadLenPrefixedStringBy2(conn)
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read extTypeName", err)
	}

	passByRefFlagBuf, err := conn.ReadN(2) // Pass By Reference Flag
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read Pass By Reference Flag", err)
	}
	passByRefFlag := binary.BigEndian.Uint16(passByRefFlagBuf)

	alignmentBuf, err := conn.ReadN(2) // Alignment
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read Alignment", err)
	}
	alignment := binary.BigEndian.Uint16(alignmentBuf)

	sourceTypeBuf, err := conn.ReadN(4) // Source Type for Distinct Type
	if err != nil {
		return result, op.Wrap(util.KindIO, "failed to read Source Type for Distinct Type", err)
	}
	sourceType := binary.BigEndian.Uint32(sourceTypeBuf)

	result = protocol.DescExtInfo{
		ExtID:         extID,
		OwnerName:     ownerName,
		ExtTypeName:   extTypeName,
		PassByRefFlag: passByRefFlag,
		Alignment:     alignment,
		SourceType:    sourceType,
	}
	return result, nil
}
