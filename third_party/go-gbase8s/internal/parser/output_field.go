// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package parser

import (
	"database/sql/driver"
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

// UDT 协议头构成：1 字节 Indicator/Flag + 4 字节 Length (uint32)
const (
	udtFlagLen   = 1                        // 1 字节 UDT 状态标志位
	udtLenField  = 4                        // 4 字节 Payload 长度字段
	udtHeaderLen = udtFlagLen + udtLenField // 5 字节 协议头总长度

	headerLength = 2
)

func ParseField(rawData []byte, field protocol.DescFieldInfo, offset int, callbackFunc LoDecodeFunc,
	parseTime bool, loc *time.Location) (newOffset int, val driver.Value, textHeader []byte, err error) {
	sqtype := typeconv.MaskNoNull(field.Type)

	switch sqtype {
	case constants.SQLTINYINT:
		// 实测：TINYINT 线上宽度 1 字节，NULL 哨兵 0x80；曾套用 SMINT 的 2 字节
		// 读取，导致本列及后续列全部错位。
		if err := checkTruncated(rawData, offset, constants.SIZTINYINT, "tinyint", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u8 := rawData[offset]
		offset += constants.SIZTINYINT
		if u8 == constants.TINYINT_NULL {
			val = nil
		} else {
			val = int64(int8(u8))
		}

	case constants.SQLSMINT:
		if err := checkTruncated(rawData, offset, constants.SIZSMINT, "smint", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u := binary.BigEndian.Uint16(rawData[offset:])
		offset += constants.SIZSMINT
		if u == constants.SMALLINT_NULL {
			val = nil
		} else {
			val = int64(int16(u))
		}

	case constants.SQLMDINT:
		// 实测：MEDIUMINT 线上宽度 3 字节，NULL 哨兵 0x800000；曾套用 INT 的
		// 4 字节读取导致错位。
		if err := checkTruncated(rawData, offset, constants.SIZMDINT, "mediumint", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u24 := uint32(rawData[offset])<<16 | uint32(rawData[offset+1])<<8 | uint32(rawData[offset+2])
		offset += constants.SIZMDINT
		if u24 == constants.MDINT_NULL {
			val = nil
		} else {
			val = int64(int32(u24<<8) >> 8) // 24 位符号扩展
		}

	case constants.SQLINT, constants.SQLSERIAL:
		if err := checkTruncated(rawData, offset, constants.SIZINT, "integer", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u := binary.BigEndian.Uint32(rawData[offset:])
		offset += constants.SIZINT
		if u == constants.INTEGER_NULL {
			val = nil
		} else {
			val = int64(int32(u))
		}

	case constants.SQLBIGINT, constants.SQLBIGSERIAL:
		if err := checkTruncated(rawData, offset, constants.SIZBIGINT, "bigint", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u := binary.BigEndian.Uint64(rawData[offset:])
		offset += constants.SIZBIGINT
		if u == constants.BIGINT_NULL {
			val = nil
		} else {
			val = int64(u)
		}

	case constants.SQLBIGINTUNS:
		if err := checkTruncated(rawData, offset, constants.SIZBIGINT, "bigint unsigned", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u := binary.BigEndian.Uint64(rawData[offset:])
		offset += constants.SIZBIGINT
		// 实测服务端无符号列的 NULL 位模式为全 F（MaxUint64 输入被拒、为其预留），
		// 而 0x8000...（即 2^63）是合法存储值；不能沿用有符号分支的 NULL 哨兵，
		// 否则大值被误判为 NULL、真 NULL 反而以 -1 返回。
		switch {
		case u == ^uint64(0):
			val = nil
		case u <= math.MaxInt64:
			val = int64(u)
		default:
			// 超出 int64 域：uint64 不在 driver.Value 约定内但没有更忠实的表示，
			// database/sql 的 Scan 对 uint64 有完整支持（与 go-sql-driver/mysql 同法）。
			val = uint64(u)
		}

	case constants.SQLBIT:
		// 实测（sqlmode=mysql）：DESCRIBE 返回的 field.Len 将两段信息打包在低 16 位——
		// 高字节为位宽（BIT(8)=8、BIT(64)=64），低字节为该列线上总字节数
		// （= 2 字节头 + ceil(位宽/8) 位图，如 BIT(8)=3、BIT(64)=10）。
		// 行数据 = [complex 1B][nuls 1B][bitmap]，nuls 非零表示 NULL。
		bitCount := int(field.Len>>8) & 0xFF
		if bitCount <= 0 {
			bitCount = 1
		}
		bitmapLen := (bitCount + 7) / 8
		totalWidth := int(field.Len & 0xFF)
		if totalWidth < 2+bitmapLen {
			totalWidth = 2 + bitmapLen
		}
		if err := checkTruncated(rawData, offset, totalWidth, "bit", field.Name); err != nil {
			return offset, nil, nil, err
		}
		nuls := rawData[offset+1]
		bitmap := rawData[offset+2 : offset+2+bitmapLen]
		offset += totalWidth
		if nuls != 0 {
			val = nil
		} else {
			var acc uint64
			for _, b := range bitmap {
				acc = acc<<8 | uint64(b)
			}
			if bitCount < 64 {
				acc &= (uint64(1) << bitCount) - 1
			}
			if acc <= math.MaxInt64 {
				val = int64(acc)
			} else {
				val = acc
			}
		}

	case constants.SQLINT8, constants.SQLSERIAL8:
		if err := checkTruncated(rawData, offset, constants.SIZINT8, "int8", field.Name); err != nil {
			return offset, nil, nil, err
		}
		u8, isNull := typeconv.DecodeInt8(rawData[offset : offset+constants.SIZINT8])
		if isNull {
			val = nil
		} else {
			val = u8
		}
		offset += constants.SIZINT8

	case constants.SQLSMFLOAT:
		if err := checkTruncated(rawData, offset, constants.SIZSMFLOAT, "smfloat", field.Name); err != nil {
			return offset, nil, nil, err
		}
		d1Bits := binary.BigEndian.Uint32(rawData[offset:])
		offset += constants.SIZSMFLOAT
		if d1Bits == constants.FLOAT32_NULL {
			val = nil
		} else {
			// 返回 float64 与 ColumnTypeScanType 的声明一致；最短表示回转去掉
			// float32 的二进制噪声（float64(float32(0.1)) 是 0.10000000149011612）。
			f := math.Float32frombits(d1Bits)
			val, _ = strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
		}

	case constants.SQLFLOAT:
		if err := checkTruncated(rawData, offset, constants.SIZFLOAT, "float", field.Name); err != nil {
			return offset, nil, nil, err
		}
		d1Bits := binary.BigEndian.Uint64(rawData[offset:])
		offset += constants.SIZFLOAT
		if d1Bits == constants.FLOAT64_NULL {
			val = nil
		} else {
			val = math.Float64frombits(d1Bits)
		}

	case constants.SQLMONEY, constants.SQLDECIMAL:
		decLen := typeconv.DecimalByteLen(int(field.Len))
		if err := checkTruncated(rawData, offset, decLen, "decimal/money", field.Name); err != nil {
			return offset, nil, nil, err
		}
		valDec, decErr := typeconv.DecimalDecode(rawData[offset : offset+decLen])
		if decErr != nil {
			return offset, nil, nil, util.WrapError("parse_decimal", util.KindProtocol,
				"failed to decode decimal/money value for column "+field.Name, decErr)
		}
		if len(valDec) == 0 {
			val = nil
		} else {
			val = valDec
		}
		offset += decLen

	case constants.SQLDATE:
		if err := checkTruncated(rawData, offset, constants.SIZDATE, "date", field.Name); err != nil {
			return offset, nil, nil, err
		}
		if binary.BigEndian.Uint32(rawData[offset:]) == constants.INTEGER_NULL {
			val = nil
		} else {
			valStr, dErr := typeconv.DateDecode(rawData[offset : offset+constants.SIZDATE])
			if dErr != nil {
				return offset, nil, nil, util.WrapError("parse_date", util.KindProtocol,
					"failed to decode date value for column "+field.Name, dErr)
			}
			val = valStr
			if parseTime {
				// 解析不动时静默保留字符串；诊断信息不写进程标准 logger。
				if valDt, perr := typeconv.ParseDateTime(valStr, loc); perr == nil {
					val = valDt
				}
			}
		}
		offset += constants.SIZDATE

	case constants.SQLDTIME, constants.SQLINTERVAL, constants.SQLDTIMETZ:
		dtLen := typeconv.CalcDtiFieldLength(int16(field.Len))
		if err := checkTruncated(rawData, offset, dtLen, "datetime", field.Name); err != nil {
			return offset, nil, nil, err
		}
		raw := rawData[offset : offset+dtLen]
		if isAllZero(raw) { // 全零字节 = NULL，这是 Informix/GBase 系时间类型的惯例编码
			val = nil
		} else {
			valStr, dtErr := typeconv.DTimeDecode(raw, int16(field.Len))
			if dtErr != nil {
				return offset, nil, nil, util.WrapError("parse_dtime", util.KindProtocol,
					"failed to decode datetime value for column "+field.Name, dtErr)
			}
			//val = trimLeadingZeros(valStr) // 是否移除前面的0
			val = valStr
			// INTERVAL 的文本不是 datetime 布局，不得送进 datetime 解析器。
			if parseTime && sqtype != constants.SQLINTERVAL {
				if valDt, perr := typeconv.ParseDateTime(valStr, loc); perr == nil {
					val = valDt
				}
			}
		}
		offset += dtLen

	case constants.SQLCHAR, constants.SQLNCHAR:
		length := int(field.Len)
		if err := checkTruncated(rawData, offset, length, "char", field.Name); err != nil {
			return offset, nil, nil, err
		}
		// 零内存分配 NULL 判定
		if length > 0 && rawData[offset] == constants.CHAR_NULL_BYTE {
			val = nil
		} else {
			originVal := string(rawData[offset : offset+length])
			val = strings.TrimRight(originVal, " \x00") // 裁剪尾部空格与 ASCII 0
		}
		offset += length

	case constants.SQLVCHAR, constants.SQLVCHAR2, constants.SQLNVCHAR, constants.SQLNVCHAR2:
		if err := checkTruncated(rawData, offset, headerLength, "varchar length", field.Name); err != nil {
			return offset, nil, nil, err
		}
		length := int(binary.BigEndian.Uint16(rawData[offset:]))
		offset += headerLength

		if err := checkTruncated(rawData, offset, length, "varchar data", field.Name); err != nil {
			return offset, nil, nil, err
		}
		strVal := string(rawData[offset : offset+length])
		if strVal == constants.CHAR_NULL {
			val = nil
		} else {
			val = strVal
		}
		offset += length

	case constants.SQLTEXT, constants.SQLBYTES:
		if err := checkTruncated(rawData, offset, constants.SIZTEXT, "text/bytes", field.Name); err != nil {
			return offset, nil, nil, err
		}
		textStruct, bErr := typeconv.DecodeText(rawData[offset : offset+constants.SIZTEXT])
		if bErr != nil {
			return offset, nil, nil, util.WrapError("parse_text", util.KindInternal,
				"failed to parse text/bytes header for column "+field.Name, bErr)
		}
		if textStruct.IsNull() {
			val = nil
		} else {
			textHeader = typeconv.EncodeText(textStruct)
		}
		offset += constants.SIZTEXT

	case constants.SQLUDTVAR, constants.SQLUDTFIXED, constants.SQLSENDRECV:
		switch field.ExtInfo.ExtID {
		case constants.XID_LVARCHAR, constants.XID_JSON, constants.XID_CLOB2:
			payload, nextOff, isNull, err := parseUDTData(rawData, offset, field.Name, "lvarchar")
			if err != nil {
				return offset, nil, nil, err
			}
			offset = nextOff
			if !isNull {
				val = string(payload)
			}

		case constants.XID_BSON, constants.XID_RAW, constants.XID_VARBINARY:
			// 二进制内容交 []byte（与 ScanType 声明一致）；payload 指向行
			// 缓冲，必须克隆后才能离开本次解析。
			payload, nextOff, isNull, err := parseUDTData(rawData, offset, field.Name, "binary")
			if err != nil {
				return offset, nil, nil, err
			}
			offset = nextOff
			if !isNull {
				cp := make([]byte, len(payload))
				copy(cp, payload)
				val = cp
			}

		case constants.XID_BOOLEAN:
			payload, nextOff, isNull, err := parseUDTData(rawData, offset, field.Name, "bool")
			if err != nil {
				return offset, nil, nil, err
			}
			offset = nextOff
			if !isNull {
				if len(payload) == 0 {
					return offset, nil, nil, util.NewErrorf("parse_bool", util.KindProtocol,
						"empty payload for boolean column %s", field.Name)
				}
				val = payload[0] != 0 // 非 0 即为 true
			}

		case constants.XID_BLOB, constants.XID_CLOB:
			payload, nextOff, isNull, err := parseUDTData(rawData, offset, field.Name, "blob/clob")
			if err != nil {
				return offset, nil, nil, err
			}
			offset = nextOff
			if !isNull {
				val, err = callbackFunc(payload)
				if err != nil {
					return offset, nil, nil, util.WrapError("parse_bclob", util.KindProtocol,
						"blob/clob decode callback failed for column "+field.Name, err)
				}
			}

		default:
			return offset, nil, nil, util.NewErrorf("bind_udt_var", util.KindInvalidArg, "unsupported UDT type %v", field.ExtInfo.ExtID)
		}

	default:
		return offset, nil, nil, util.NewErrorf("parse_field", util.KindInternal,
			"unsupported column type %d (raw=%d, ext_id=%d) for field %s", sqtype, field.Type, field.ExtInfo.ExtID, field.Name)
	}

	return offset, val, textHeader, nil
}

func checkTruncated(rawData []byte, offset, need int, typeName, colName string) error {
	if need < 0 {
		return util.NewErrorf("parse_"+typeName, util.KindProtocol,
			"invalid length %d for column %s", need, colName)
	}
	got := len(rawData) - offset
	if got < need {
		if got < 0 {
			got = 0
		}
		return util.NewErrorf("parse_"+typeName, util.KindProtocol,
			"truncated %s data for column %s (need %d bytes, got %d)", typeName, colName, need, got)
	}
	return nil
}

func parseUDTData(rawData []byte, offset int, colName, typeName string) (payload []byte, nextOffset int, isNull bool, err error) {
	if err := checkTruncated(rawData, offset, udtHeaderLen, typeName+" header", colName); err != nil {
		return nil, offset, false, err
	}

	if rawData[offset] == constants.UDT_NULL_FLAG {
		return nil, offset + udtHeaderLen, true, nil
	}

	length := int(binary.BigEndian.Uint32(rawData[offset+udtFlagLen:]))
	payloadOffset := offset + udtHeaderLen

	if err := checkTruncated(rawData, payloadOffset, length, typeName+" data", colName); err != nil {
		return nil, offset, false, err
	}

	return rawData[payloadOffset : payloadOffset+length], payloadOffset + length, false, nil
}

func isAllZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

func trimLeadingZeros(s string) string {
	if s == "" {
		return ""
	}

	isNeg := false
	if s[0] == '-' {
		isNeg = true
		s = s[1:]
	}

	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}

	if isNeg {
		return "-" + s
	}
	return s
}
