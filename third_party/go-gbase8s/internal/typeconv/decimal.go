// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"strings"
)

// DecodePrecisionCode extracts decimal precision and scale.
//
// Encoding:
//
//	high byte -> precision(total digits)
//	low byte  -> scale(fraction digits)
//
// Example:
//
//	0x0A02 => DECIMAL(10,2)
func DecodePrecisionCode(code uint16) (precision int, scale int) {
	precision = int(code >> 8)
	scale = int(code & 0xff)
	return
}

// DecimalStorageLength calculates the storage bytes
// required by decimal digits.
//
// Decimal uses base-100 encoding:
// two decimal digits are stored in one byte.
//
// Example:
//
//	DECIMAL(10,2)
//
//	precision=10
//	scale=2
//
//	return 6 bytes
func DecimalStorageLength(precision int, scale int) int {
	return (precision + (scale & 1) + 3) / 2
}

func DecimalByteLen(collength int) (len int) {
	precision, scale := DecodePrecisionCode(uint16(collength))
	return DecimalStorageLength(precision, scale)
}

func DecimalEncode(s string) (int16, []byte, error) {
	dec, err := newDecimalByStr(s)
	if err != nil {
		return 0, nil, errInvalidDecimal
	}
	return dec.toBytes()
}

func DecimalDecode(raw []byte) (string, error) {
	d, err := newDecimal(raw)
	if err != nil {
		return "", errInvalidDecimal
	}
	if d.pos == signNull {
		return "", nil
	}

	intPart, fracPart := d.splitParts()
	var result strings.Builder
	isZero := intPart == "0" && fracPart == ""
	if d.pos == signNegative && !isZero {
		result.WriteByte('-')
	}
	result.WriteString(intPart)
	if fracPart != "" {
		result.WriteByte('.')
		result.WriteString(fracPart)
	}
	return result.String(), nil
}
