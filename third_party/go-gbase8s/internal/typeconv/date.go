// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package typeconv

import (
	"encoding/binary"
	"fmt"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

// 1 1900-01-01 00:00:00
// 0 1899-12-31 00:00:00
// -1 1899-12-30 00:00:00
var gbase8sEpoch = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)

// 儒略日算法 DateEncode 将 time.Time 转换成 gbase8s DATE 的内部整数表示: 距 1899-12-31 的天数(可正可负)。
func DateEncode(t time.Time) int32 {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)

	return int32((t.Unix() - gbase8sEpoch.Unix()) / 86400)
}

func DateDecode(b []byte) (string, error) {
	if len(b) < constants.SIZDATE {
		return "", fmt.Errorf("gbasedate: need 4 bytes, got %d", len(b))
	}

	days := int32(binary.BigEndian.Uint32(b[:constants.SIZDATE]))
	t := gbase8sEpoch.AddDate(0, 0, int(days))

	return t.Format(constants.LayoutDate), nil
}
