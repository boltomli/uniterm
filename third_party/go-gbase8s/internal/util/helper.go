// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package util

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

func ToString(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case []byte:
		return string(x), nil
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%d", x), nil
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", x), nil
	case float32, float64:
		return fmt.Sprintf("%f", x), nil
	case bool:
		return fmt.Sprintf("%t", x), nil
	default:
		return "", fmt.Errorf("gbase8s: unsupported type %T for text/bytes bind, expected string/[]byte (did the value implement driver.Valuer?)", v)
	}
}

func FormatValue(v any) string {
	if v == nil {
		return "<nil>"
	}

	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func BoolToUInt16(b bool) uint16 {
	if b {
		return 1
	}
	return 0
}

func LogCompactWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func LogTruncateValue(v any, maxLen int) string {
	s := FormatValue(v)
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}

	var count, byteIdx int
	for byteIdx = range s {
		if count == maxLen {
			return s[:byteIdx] + "..."
		}
		count++
	}
	return s
}

// isNilValue 判断 driver 参数在语义上是否等价于 NULL：
// 真正的 nil，或解引用后的 nil 指针/nil slice/nil map/nil chan/nil func。
func IsNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return true
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.Interface:
		return rv.IsNil()
	}
	return false
}
