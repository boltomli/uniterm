// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"fmt"
	"reflect"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

var sqlTypeNames = map[uint16]string{
	constants.SQLCHAR:       "CHAR",
	constants.SQLSMINT:      "SMALLINT",
	constants.SQLINT:        "INT",
	constants.SQLFLOAT:      "FLOAT",
	constants.SQLSMFLOAT:    "SMALLFLOAT",
	constants.SQLDECIMAL:    "DECIMAL",
	constants.SQLSERIAL:     "SERIAL",
	constants.SQLDATE:       "DATE",
	constants.SQLMONEY:      "MONEY",
	constants.SQLNULL:       "NULL",
	constants.SQLDTIME:      "DATETIME",
	constants.SQLBYTES:      "BYTES",
	constants.SQLTEXT:       "TEXT",
	constants.SQLVCHAR:      "VARCHAR",
	constants.SQLINTERVAL:   "INTERVAL",
	constants.SQLNCHAR:      "NCHAR",
	constants.SQLNVCHAR:     "NVARCHAR",
	constants.SQLINT8:       "INT8",
	constants.SQLSERIAL8:    "SERIAL8",
	constants.SQLSET:        "SET",
	constants.SQLMULTISET:   "MULTISET",
	constants.SQLLIST:       "LIST",
	constants.SQLROW:        "ROW",
	constants.SQLCOLLECTION: "COLLECTION",
	constants.SQLROWREF:     "ROWREF",
	constants.SQLUDTVAR:     "UDTVAR",
	constants.SQLUDTFIXED:   "UDTFIXED",
	constants.SQLREFSER8:    "REFSER8",
	constants.SQLLVARCHAR:   "LVARCHAR",
	constants.SQLSENDRECV:   "SENDRECV",
	constants.SQLBOOL:       "BOOL",
	constants.SQLIMPEXP:     "IMPEXP",
	constants.SQLIMPEXPBIN:  "IMPEXPBIN",
	constants.SQLUDRDEFAULT: "UDRDEFAULT",
	constants.SQLUNKNOWN:    "UNKNOWN",
	constants.SQLBIGINT:     "BIGINT",
	constants.SQLBIGSERIAL:  "BIGSERIAL",
	constants.SQLBIGINTUNS:  "BIGINT UNSIGNED",
	constants.SQLTINYINT:    "TINYINT",
	constants.SQLMDINT:      "MEDIUMINT",
	constants.SQLBIT:        "BIT",
	constants.SQL_ORA_IT:    "ORA_IT",
	constants.SQL_ORA_AA:    "ORA_AA",
	constants.SQL_ORA_VA:    "ORA_VA",
	constants.SQLVCHAR2:     "VARCHAR2",
	constants.SQLNVCHAR2:    "NVARCHAR2",
	constants.SQLDTIMETZ:    "DTIMETZ",
}

var SqlTypeNamesExt = map[uint16]uint16{
	constants.XID_LVARCHAR:  constants.SQLLVARCHAR,
	constants.XID_BOOLEAN:   constants.SQLBOOL,
	constants.XID_BLOB:      constants.SQLSENDRECV,
	constants.XID_CLOB:      constants.SQLSENDRECV,
	constants.XID_JSON:      constants.SQLLVARCHAR,
	constants.XID_BSON:      constants.SQLLVARCHAR,
	constants.XID_CLOB2:     constants.SQLLVARCHAR,
	constants.XID_RAW:       constants.SQLLVARCHAR,
	constants.XID_VARBINARY: constants.SQLLVARCHAR,
}

// xidTypeNames 是 UDT 列（UDTVAR/UDTFIXED/SENDRECV）按 ExtID 识别出的真实
// 类型名。基类类型无法区分 JSON/BSON/CLOB2/BOOLEAN/BLOB 等，直报基类名会
// 误导 ORM/代码生成。
var xidTypeNames = map[uint32]string{
	constants.XID_LVARCHAR:  "LVARCHAR",
	constants.XID_BOOLEAN:   "BOOLEAN",
	constants.XID_BLOB:      "BLOB",
	constants.XID_CLOB:      "CLOB",
	constants.XID_JSON:      "JSON",
	constants.XID_BSON:      "BSON",
	constants.XID_CLOB2:     "CLOB2",
	constants.XID_RAW:       "RAW",
	constants.XID_VARBINARY: "VARBINARY",
}

// 核心解码函数
func MaskNoNull(t uint16) uint16 { return t & constants.SQLTYPEMASK }
func IsUDTType(t uint16) bool    { return MaskNoNull(t)>>1 == 20 }
func ISSQLTYPE(t uint16) bool {
	return MaskNoNull(t) >= constants.SQLCHAR && MaskNoNull(t) < constants.SQLMAXTYPES
}

func IsSimpleType(t uint16) bool {
	base := MaskNoNull(t)
	simple := base <= constants.SQLSERIAL8 ||
		base == constants.SQLREFSER8 ||
		base == constants.SQLBIGINT ||
		base == constants.SQLBIGSERIAL ||
		base == constants.SQLVCHAR2 ||
		base == constants.SQLNVCHAR2 ||
		base == constants.SQLDTIMETZ ||
		base == constants.SQLBIGINTUNS ||
		base == constants.SQLTINYINT ||
		base == constants.SQLMDINT ||
		base == constants.SQLBIT ||
		base == constants.SQLUNKNOWN

	distinct := (t & constants.SQLDISTINCT) != 0
	return simple && !distinct
}

func FormatTypeNullable(i uint16) string {
	t, b := DescribeType(i)
	n := "NOTNULL"
	if b {
		n = "NULLABLE"
	}
	return fmt.Sprintf("%s, %s", t, n)
}

func DescribeType(t uint16) (string, bool) {
	baseType := MaskNoNull(t)
	typeName, ok := sqlTypeNames[baseType]
	if !ok {
		typeName = fmt.Sprintf("UNKNOWN(%d)", baseType)
	}
	nullable := (t & constants.SQLNONULL) == 0
	return typeName, nullable
}

// ResolveTypeName 在 DescribeType 基础上用 ExtID 区分 UDT 列的真实类型。
// 未知 ExtID 时回退服务端回包的类型名（可为用户自定义类型），再回退基类名。
func ResolveTypeName(t uint16, extID uint32, extTypeName string) (name string, nullable bool) {
	name, nullable = DescribeType(t)
	if !isUDTFamily(MaskNoNull(t)) {
		return name, nullable
	}
	if real, ok := xidTypeNames[extID]; ok {
		return real, nullable
	}
	if extTypeName != "" {
		return extTypeName, nullable
	}
	return name, nullable
}

func isUDTFamily(base uint16) bool {
	return base == constants.SQLUDTVAR || base == constants.SQLUDTFIXED || base == constants.SQLSENDRECV
}

// IsLengthType 判定 ColumnTypeLength 是否对用户有意义：仅字符类型返回的
// f.Len 是列宽；其余类型（DECIMAL 精度码、DATETIME qualifier、BIT 打包宽度、
// TEXT/BYTES 内部结构长度等）的 f.Len 是编码参数，不得作为列长暴露。
func IsLengthType(t uint16) bool {
	switch MaskNoNull(t) {
	case constants.SQLCHAR, constants.SQLNCHAR, constants.SQLVCHAR, constants.SQLNVCHAR,
		constants.SQLVCHAR2, constants.SQLNVCHAR2:
		return true
	default:
		return false
	}
}

// ResolveScanType 声明的反射类型必须与 ParseField 实际交回的 driver.Value 同型；
// UDT 列需要 extID 才能判定（LVARCHAR/JSON/CLOB2 → string，BOOLEAN → bool，
// BLOB/CLOB/BSON/RAW/VARBINARY → []byte）。
func ResolveScanType(t uint16, extID uint32, parseTime bool) reflect.Type {
	t = MaskNoNull(t)
	switch t {
	case constants.SQLCHAR, constants.SQLNCHAR, constants.SQLVCHAR, constants.SQLNVCHAR,
		constants.SQLNVCHAR2, constants.SQLVCHAR2, constants.SQLLVARCHAR:
		return reflect.TypeOf("")

	case constants.SQLTEXT:
		// TEXT 行内只带回取数据头，最终由 rows 取回完整内容（[]byte）。
		return reflect.TypeOf([]byte{})

	case constants.SQLSMINT, constants.SQLINT, constants.SQLINT8, constants.SQLBIGINT,
		constants.SQLSERIAL, constants.SQLSERIAL8, constants.SQLBIGSERIAL,
		constants.SQLTINYINT, constants.SQLMDINT, constants.SQLBIT:
		return reflect.TypeOf(int64(0))

	case constants.SQLBIGINTUNS:
		// 值域覆盖到 2^64-2：小值实际返回 int64，uint64 代表完整值域
		return reflect.TypeOf(uint64(0))

	case constants.SQLSMFLOAT, constants.SQLFLOAT:
		return reflect.TypeOf(float64(0))

	case constants.SQLDECIMAL, constants.SQLMONEY:
		return reflect.TypeOf("")

	case constants.SQLDATE, constants.SQLDTIME, constants.SQLDTIMETZ:
		if parseTime {
			return reflect.TypeOf(time.Time{})
		}
		return reflect.TypeOf("")

	case constants.SQLINTERVAL:
		return reflect.TypeOf("")

	case constants.SQLBOOL:
		return reflect.TypeOf(false)

	case constants.SQLBYTES:
		return reflect.TypeOf([]byte{})

	case constants.SQLUDTVAR, constants.SQLUDTFIXED, constants.SQLSENDRECV:
		switch extID {
		case constants.XID_LVARCHAR, constants.XID_JSON, constants.XID_CLOB2:
			return reflect.TypeOf("")
		case constants.XID_BOOLEAN:
			return reflect.TypeOf(false)
		default: // BLOB/CLOB/BSON/RAW/VARBINARY 及未知 UDT
			return reflect.TypeOf([]byte{})
		}

	default:
		return reflect.TypeOf([]byte{})
	}
}

func DecodeDecimalPrecisionScale(t, declen uint16) (precision, scale int64, ok bool) {
	t = MaskNoNull(t)
	switch t {
	case constants.SQLDECIMAL, constants.SQLMONEY:
		p, s := DecodePrecisionCode(declen)
		return int64(p), int64(s), true
	default:
		return 0, 0, false
	}
}
