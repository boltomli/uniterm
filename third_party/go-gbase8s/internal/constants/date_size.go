// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package constants

const (
	SIZBOOL      = 1
	SIZCHAR      = 1
	SIZSMINT     = 2
	SIZINT       = 4
	SIZFLOAT     = 8
	SIZSMFLOAT   = 4
	SIZDECIMAL   = 17 // decimal(32)
	SIZSERIAL    = 4
	SIZDATE      = 4
	SIZMONEY     = 17 // decimal(32)
	SIZDTIME     = 7  // decimal(12,0)
	SIZDTIMESYS  = 8  // datetime year to second
	SIZINTVLDS   = 8  // Interval day(7) to second
	SIZDTIMEYF5  = 11 // datetime y to f5, decimal(19,0)
	SIZVARCHAR   = 1
	SIZINT8      = 10 //unsafe.Sizeof(int16(0)) + unsafe.Sizeof(uint32(0))*2
	SIZSERIAL8   = SIZINT8
	SIZBIGINT    = 8
	SIZBIGSERIAL = 8
	SIZTINYINT   = 1 // sqlmode=mysql 兼容类型，线上宽度实测 1 字节
	SIZMDINT     = 3 // sqlmode=mysql 兼容类型，线上宽度实测 3 字节
	SIZTEXT      = 64
	SIZBLOB      = 72
	SIZLOSTAT    = 644
	SIZLOCREATE  = 596
)

const (
	// INT8 内部结构体 (gb_int8_t) 符号位常量
	INT8_SIGN_NEG  uint16 = 0xFFFF // 65535 (-1) 负数标识
	INT8_SIGN_NULL uint16 = 0      // NULL 标识

	// 数值类型 NULL 占位符
	SMALLINT_NULL uint16 = 0x8000
	INTEGER_NULL  uint32 = 0x80000000
	TINYINT_NULL  uint8  = 0x80
	MDINT_NULL    uint32 = 0x800000           // 24 位有符号最小值位模式，与 SMINT/INT 哨兵同一模式
	BIGINT_NULL   uint64 = 0x8000000000000000 // math.MinInt64

	FLOAT32_NULL uint32 = 0xFFFFFFFF
	FLOAT64_NULL uint64 = 0xFFFFFFFFFFFFFFFF

	// 字符与大对象 NULL 标识
	CHAR_NULL_BYTE byte   = 0x00
	CHAR_NULL      string = "\x00"
	TEXT_NULL             = 0x0001

	UDT_NULL_FLAG byte = 1 // 1 表示 NULL, 0 表示有有效 Payload
)
