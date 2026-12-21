// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"fmt"
	"strings"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

const (
	tuYear   = 0
	tuMonth  = 2
	tuDay    = 4
	tuHour   = 6
	tuMinute = 8
	tuSecond = 10
	tuFrac   = 12
	tuF1     = 11
	tuF2     = 12
	tuF3     = 13
	tuF4     = 14
	tuF5     = 15

	fieldWidthYear = 4
	fieldWidthNorm = 2 // 月/日/时/分/秒标准宽度
)

func dtiStart(qual int16) int { return (int(qual) >> 4) & 0xf }
func dtiEnd(qual int16) int   { return int(qual) & 0xf }
func dtiLen(qual int16) int   { return (int(qual) >> 8) & 0xff }

// TU_FLEN: 反推出"起始字段"的实际位宽(对interval的自定义精度尤其重要)
func dtiFirstLen(qual int16) int {
	return dtiLen(qual) - (dtiEnd(qual) - dtiStart(qual))
}

func CalcDtiFieldLength(qual int16) int {
	precision := dtiLen(qual)
	scale := 0
	if dtiEnd(qual) > tuSecond {
		scale = dtiEnd(qual) - tuSecond
	}
	return DecimalStorageLength(precision, scale)
}

func DTimeEncode(t time.Time) (int16, []byte, error) {
	dec, err := newDecimalByStr(t.Format(constants.LayoutDt5))
	if err != nil {
		return 0, nil, fmt.Errorf("datetime: encode decimal failed: %w", err)
	}

	return dec.toBytes()
}

func DTimeDecode(raw []byte, qual int16) (string, error) {
	dec, err := newDecimal(raw)
	if err != nil {
		return "", fmt.Errorf("datetime: decode dec_t failed: %w", err)
	}

	intPart, fracPart := dec.splitParts()

	start := dtiStart(qual)
	end := dtiEnd(qual)
	leadWidth := dtiFirstLen(qual)

	// 关键：只有当最高位字段本身在"秒"以内（即包含年/月/日/时/分/秒中的某一部分）时，
	// 才存在需要输出的整数部分。如果 start 已经进入小数秒范围（FRACTION 类型），
	// 说明这个 datetime 根本不含整数字段。
	hasIntPart := start <= tuSecond

	intWidth := 0
	if hasIntPart {
		intWidth = leadWidth
		if fieldWidthNorm > 0 && tuSecond > start {
			steps := (tuSecond - start) / fieldWidthNorm
			intWidth += steps * fieldWidthNorm
		}
	}

	fracWidth := 0
	if end > tuSecond {
		fracWidth = end - tuSecond
	}

	if hasIntPart && len(intPart) < intWidth {
		intPart = strings.Repeat("0", intWidth-len(intPart)) + intPart
	}

	if fracWidth > 0 {
		switch {
		case len(fracPart) < fracWidth:
			fracPart += strings.Repeat("0", fracWidth-len(fracPart))
		case len(fracPart) > fracWidth:
			fracPart = fracPart[:fracWidth]
		}
	}

	var sb strings.Builder
	if dec.isNegative() {
		sb.WriteByte('-')
	}

	if hasIntPart {
		pos := 0
		sb.WriteString(intPart[pos : pos+leadWidth])
		pos += leadWidth

		for u := start + fieldWidthNorm; u <= end && u <= tuSecond; u += fieldWidthNorm {
			switch u {
			case tuMonth, tuDay:
				sb.WriteByte('-')
			case tuHour:
				sb.WriteByte(' ')
			case tuMinute, tuSecond:
				sb.WriteByte(':')
			}
			sb.WriteString(intPart[pos : pos+fieldWidthNorm])
			pos += fieldWidthNorm
		}
	}

	if fracWidth > 0 {
		sb.WriteByte('.')
		sb.WriteString(fracPart)
	}

	return sb.String(), nil
}

func ParseDateTime(s string, loc *time.Location) (time.Time, error) {
	var normalized string // 处理 YY-MM-DD / YYYY-MM-DD 年份标准化
	switch {
	case len(s) >= 10 && s[4] == '-' && s[7] == '-': // YYYY-MM-DD 起始格式
		normalized = s
	case len(s) >= 8 && s[2] == '-' && s[5] == '-': // YY-MM-DD 起始格式，补 00 前缀
		normalized = "00" + s
	default:
		return time.Time{}, fmt.Errorf("invalid date format: %s", s)
	}

	s = normalized
	var layout string
	switch {
	case len(s) == 10:
		layout = constants.LayoutDate
	case len(s) == 13:
		layout = constants.LayoutYearToHour
	case len(s) == 16:
		layout = constants.LayoutYearToMinute
	case len(s) == 19:
		layout = constants.LayoutYearToSecond
	case len(s) > 19 && s[19] == '.' && len(s)-20 <= 9:
		layout = constants.LayoutYearToFraction9
	default:
		return time.Time{}, fmt.Errorf("invalid datetime length: %s", s)
	}
	return time.ParseInLocation(layout, s, loc)
}
