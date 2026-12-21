// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package util

type ErrCtx struct{ op string }

func Op(op string) ErrCtx {
	return ErrCtx{op}
}

func (e ErrCtx) Wrap(kind Kind, msg string, cause error) error {
	if cause == nil {
		return nil
	}
	return WrapError(e.op, kind, msg, cause)
}

func (e ErrCtx) New(kind Kind, msg string) error {
	return NewError(e.op, kind, msg)
}

func (e ErrCtx) Newf(kind Kind, format string, args ...interface{}) error {
	return NewErrorf(e.op, kind, format, args...)
}

func (e ErrCtx) NewCodef(kind Kind, code ServerCode, format string, args ...interface{}) error {
	return NewErrorWithCodef(e.op, kind, code, format, args...)
}
