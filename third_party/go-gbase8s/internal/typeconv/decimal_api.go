// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"errors"
	"fmt"
	"strings"
)

const (
	signPositive = 1  // 正数
	signNegative = 0  // 负数
	signNull     = -1 // 表示 NULL

	maxDigits  = 16
	decSignBit = 0x80 // 1000 0000
	decExpMask = 0x7F // 0111 1111
	decExpBias = 64   // exponent bias
	expMin     = -64  // 指数最小值
	expMax     = 63   // 指数最大值
)

var errInvalidDecimal = errors.New("invalid decimal")

type decimal struct {
	exp    int    // 指数 (Base 100)
	pos    int    // 符号: 1=正, 0=负, -1=NULL
	ndgts  int    // 有效数字个数
	digits []byte // 数字数组 (存 0-99 的值) base-100 digits
}

// 解析 binary → Decimal
func newDecimal(src []byte) (*decimal, error) {
	if len(src) < 2 || (src[0] == 0 && src[1] == 0) {
		return &decimal{pos: signNull}, nil
	}

	n := min(len(src), maxDigits+2) // 多留1字节,专门给舍入判断位用
	expByte := src[0]

	digits := make([]byte, n-1)
	copy(digits, src[1:n])

	var pos int
	isPositive := (expByte & decSignBit) != 0
	if isPositive {
		pos = signPositive
	} else { // 负数：补码还原  100 补码反转
		pos = signNegative
		expByte ^= decExpMask
		digits = handleNegativeDigits(digits)
	}
	exp := int(expByte&decExpMask) - decExpBias

	// 去前导0,同步调整指数
	lead := 0
	for lead < len(digits) && digits[lead] == 0 {
		lead++
	}
	exp -= lead

	// 去尾部0
	tail := len(digits)
	for tail > lead && digits[tail-1] == 0 {
		tail--
	}
	ndgts := tail - lead

	// 归一化:数值为0时统一表示
	if ndgts == 0 {
		return &decimal{pos: signPositive, exp: expMin, ndgts: 0, digits: nil}, nil
	}

	var err error
	// 四舍五入 (是否？)
	digits, lead, tail, exp, err = roundDigits(digits, lead, tail, exp)
	if err != nil {
		return nil, err
	}
	ndgts = tail - lead

	// 溢出/下溢检查(此时已经排除了"数值为0"的特殊情况)
	if exp < expMin {
		return nil, fmt.Errorf("decimal: exponent underflow, exp=%d", exp)
	}
	if exp > expMax {
		return nil, fmt.Errorf("decimal: exponent overflow, exp=%d", exp)
	}

	d := &decimal{pos: pos, exp: exp, ndgts: ndgts}
	d.digits = make([]byte, ndgts)
	copy(d.digits, digits[lead:tail])
	return d, nil
}

func newDecimalByStr(src string) (*decimal, error) {
	src = strings.TrimSpace(src)
	if src == "" || strings.ToLower(src) == "null" {
		return &decimal{pos: signNull}, nil
	}

	sign := signPositive // 解析符号
	switch src[0] {
	case '-':
		sign = signNegative
		src = src[1:]
	case '+':
		src = src[1:]
	}
	if src == "" {
		return nil, errInvalidDecimal
	}

	intPart, fracPart := src, ""
	if dot := strings.IndexByte(src, '.'); dot >= 0 {
		intPart = src[:dot]
		fracPart = src[dot+1:]
	}

	if !allDigits(intPart) {
		return nil, fmt.Errorf("%w: integer part", errInvalidDecimal)
	}
	if !allDigits(fracPart) {
		return nil, fmt.Errorf("%w: fraction part", errInvalidDecimal)
	}

	intPart = strings.TrimLeft(intPart, "0")
	fracPart = strings.TrimRight(fracPart, "0")
	if intPart == "" && fracPart == "" {
		return &decimal{pos: signPositive, exp: expMin}, nil
	}

	var digits []byte
	intPairs := 0
	// 补零对齐
	if intPart != "" {
		if len(intPart)%2 != 0 {
			intPart = "0" + intPart
		}
		for i := 0; i < len(intPart); i += 2 {
			digits = append(digits, pairToBase100(intPart[i], intPart[i+1]))
			intPairs++
		}
	}
	if fracPart != "" {
		if len(fracPart)%2 != 0 {
			fracPart += "0"
		}
		for i := 0; i < len(fracPart); i += 2 {
			digits = append(digits, pairToBase100(fracPart[i], fracPart[i+1]))
		}
	}
	exp := intPairs

	// 归一化: 裁剪前导零 pair (例如 "0.005" -> digits=[0,50] 需裁成 [50])
	lead := 0
	for lead < len(digits)-1 && digits[lead] == 0 {
		lead++
	}
	digits = digits[lead:]
	exp -= lead

	if exp < expMin {
		return nil, fmt.Errorf("decimal: exponent underflow, exp=%d", exp)
	}
	if exp > expMax {
		return nil, fmt.Errorf("decimal: exponent overflow, exp=%d", exp)
	}
	ndgts := len(digits)
	// 不考虑四舍五入

	return &decimal{
		pos:    sign,
		exp:    exp,
		ndgts:  ndgts,
		digits: digits,
	}, nil
}

func (d *decimal) splitParts() (intPart, fracPart string) {
	if d.ndgts == 0 {
		return "0", ""
	}

	var sb strings.Builder
	for _, v := range d.digits {
		fmt.Fprintf(&sb, "%02d", v)
	}
	s := sb.String()

	dotPos := 2 * d.exp

	switch {
	case dotPos <= 0:
		intPart = "0"
		fracPart = strings.Repeat("0", -dotPos) + s
	case dotPos >= len(s):
		intPart = s + strings.Repeat("0", dotPos-len(s))
		fracPart = ""
	default:
		intPart = s[:dotPos]
		fracPart = s[dotPos:]
	}

	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	fracPart = strings.TrimRight(fracPart, "0")

	return intPart, fracPart
}

func (d *decimal) toBytes() (int16, []byte, error) {
	if d == nil || d.pos == signNull {
		return 2, []byte{0x00, 0x00}, nil
	}

	if d.ndgts == 0 {
		expByte := byte(expMin+decExpBias) | decSignBit
		return 2, []byte{expByte, 0x00}, nil
	}

	if d.exp < expMin || d.exp > expMax {
		return 0, nil, fmt.Errorf("decimal: exp %d out of range [%d,%d]", d.exp, expMin, expMax)
	}

	digits := make([]byte, d.ndgts)
	copy(digits, d.digits)
	exp := d.exp

	if len(digits) > maxDigits {
		rounded, _, tail, newExp, err := roundDigits(digits, 0, len(digits), exp)
		if err != nil {
			return 0, nil, err
		}
		digits = rounded[:tail]
		exp = newExp
	}

	expByte := byte(exp + decExpBias)
	if d.pos == signNegative {
		digits = handleNegativeDigits(digits)
		expByte ^= decExpMask
	} else {
		expByte |= decSignBit
	}

	raw := make([]byte, 1+len(digits))
	raw[0] = expByte
	copy(raw[1:], digits)

	byteLen := int16(len(raw))
	out := raw
	if len(raw)%2 != 0 {
		out = append(raw, 0x00)
	}

	return byteLen, out, nil
}

func (d *decimal) isNegative() bool {
	return d.pos == signNegative
}

// func utils
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func pairToBase100(hi, lo byte) byte {
	return (hi-'0')*10 + (lo - '0')
}

// 处理负数的补码转换
func handleNegativeDigits(digits []byte) []byte {
	out := make([]byte, len(digits))
	carry := 100
	for i := len(digits) - 1; i >= 0; i-- {
		if carry == 100 && digits[i] == 0 {
			continue
		}
		out[i] = byte(carry - int(digits[i]))
		carry = 99
	}
	return out
}

// roundDigits 把 digits[lead:tail] 四舍五入到最多 maxDigits 位有效数字。
// 如果 tail-lead 本来就不超过 maxDigits,直接原样返回,不做任何改动。
// 返回值:处理后的 digits、新的 lead、新的 tail、（可能因进位溢出而调整过的）exp。
func roundDigits(digits []byte, lead, tail, exp int) ([]byte, int, int, int, error) {
	if tail-lead <= maxDigits {
		return digits, lead, tail, exp, nil
	}

	roundIdx := lead + maxDigits
	if digits[roundIdx] >= 50 {
		i := roundIdx - 1
		carry := true
		for carry && i >= lead {
			digits[i]++
			if digits[i] >= 100 {
				digits[i] = 0
				i--
			} else {
				carry = false
			}
		}
		if carry {
			if lead == 0 {
				return nil, 0, 0, 0, errors.New("decimal: carry overflow with no room to grow, malformed data")
			}
			lead--
			digits[lead] = 1
			exp++
		}
	}
	tail = lead + maxDigits
	for tail > lead && digits[tail-1] == 0 {
		tail--
	}

	return digits, lead, tail, exp, nil
}
