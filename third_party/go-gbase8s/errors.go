// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"errors"

	"gitee.com/GBase8s/go-gbase8s/internal/util"
)

var (
	ErrInvalidConn = errors.New("invalid connection")

	ErrNamedNotSupported = errors.New("gbase8s: named parameters are not supported")

	ErrParameterMismatch = errors.New("gbase8s: parameter count mismatch")

	ErrNilDescriptor = errors.New("gbase8s: statement descriptor is nil")

	ErrNilTupleData = errors.New("gbase8s: raw tuple data is nil")

	ErrColumnCountMismatch = errors.New("gbase8s: column count mismatch")

	ErrUnexpectedEndOfTuple = errors.New("gbase8s: unexpected end of tuple data")

	ErrNilConfig = errors.New("gbase8s: config must not be nil")

	ErrInvalidDSN = errors.New("gbase8s: invalid DSN")

	ErrInvalidDSNParam = errors.New("gbase8s: invalid DSN parameter")

	ErrInvalidSQLHost = errors.New("gbase8s: invalid SQLHOST configuration")
)

// ServerErrorCode 从驱动返回的错误中提取服务端错误码（如 -262）。
func ServerErrorCode(err error) (code int, ok bool) {
	c, found := util.ServerCodeOf(err)
	return int(c), found
}
