// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"database/sql/driver"
	"fmt"
	"io"
	"reflect"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/biz"
	"gitee.com/GBase8s/go-gbase8s/internal/parser"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
	"gitee.com/GBase8s/go-gbase8s/internal/typeconv"
)

var (
	_ driver.Rows                           = (*rows)(nil)
	_ driver.RowsColumnTypeScanType         = (*rows)(nil)
	_ driver.RowsColumnTypeDatabaseTypeName = (*rows)(nil)
	_ driver.RowsColumnTypeLength           = (*rows)(nil)
	_ driver.RowsColumnTypeNullable         = (*rows)(nil)
	_ driver.RowsColumnTypePrecisionScale   = (*rows)(nil)
	_ driver.RowsNextResultSet              = (*rows)(nil)

	rowsClose = func(conn *connection, sid uint16) error {
		return biz.NewClose(conn).Handle(sid)
	}

	rowsFetch = func(conn *connection, sid uint16, desc *protocol.DescResponse) ([]*protocol.TupleResponse, error) {
		return biz.NewFetch(conn, conn.cfg.FetchBufSize).Handle(sid, desc)
	}

	rowsFetchBlob = func(conn *connection, sid uint16, header []byte) ([]byte, error) {
		return biz.NewFetchBlob(conn).Handle(sid, header)
	}

	rowsParseField = parser.ParseField

	rowsLargeObject = func(conn *connection, b []byte) ([]byte, error) {
		return biz.NewLargeObject(conn).HandleReadData(b)
	}
)

type rows struct {
	conn         *connection
	desc         *protocol.DescResponse
	buffer       []*protocol.TupleResponse // 缓存 fetch 到的多行数据
	sid          uint16
	index        int // 当前行在 buffer 中的索引
	done         bool
	stopWatching func()
}

func (r *rows) Columns() []string {
	if r.desc == nil {
		return nil
	}

	fields := r.desc.Fields
	cols := make([]string, len(fields))
	for i, f := range fields {
		cols[i] = f.Name
	}
	return cols
}

func (r *rows) Close() error {
	if f := r.stopWatching; f != nil {
		f()
		r.stopWatching = nil
	}

	conn := r.conn
	if conn == nil {
		return nil
	}

	if err := conn.closedErr(); err != nil {
		return err
	}

	err := rowsClose(conn, r.sid)
	r.conn = nil
	r.desc = nil
	r.buffer = nil
	return conn.markBadConn(err)
}

func (r *rows) Next(dest []driver.Value) error {
	conn := r.conn
	if conn == nil {
		return io.EOF
	}

	if err := conn.closedErr(); err != nil {
		return err
	}

	for (len(r.buffer) == 0 || r.index >= len(r.buffer)) && !r.done {
		data, err := rowsFetch(r.conn, r.sid, r.desc)
		if err != nil {
			return r.conn.markBadConnNoReplay(err)
		}
		if len(data) == 0 { // 没有更多数据
			r.done = true
			return io.EOF
		}
		// 更新缓冲区
		r.buffer = data
		r.index = 0
	}

	if r.done || r.index >= len(r.buffer) {
		return io.EOF
	}

	tuple := r.buffer[r.index]
	r.index++
	if tuple == nil {
		return io.ErrUnexpectedEOF
	}

	return r.parseTuple(tuple.FieldsData, dest)
}

func (r *rows) parseTuple(rawData []byte, dest []driver.Value) (err error) {
	if r.desc == nil {
		return ErrNilDescriptor
	}

	fields := r.desc.Fields
	if len(dest) != len(fields) {
		return fmt.Errorf("%w: expected %d, got %d", ErrColumnCountMismatch, len(fields), len(dest))
	}

	if rawData == nil {
		return ErrNilTupleData
	}

	type blobStruct struct {
		index  int
		header []byte
	}
	var textReqList []blobStruct
	var val driver.Value
	var blobHeader []byte
	offset := 0
	parseTime := r.conn.cfg.ParseTime
	loc := r.conn.cfg.Loc
	if loc == nil {
		loc = time.UTC
	}
	callbackFunc := func(b []byte) ([]byte, error) {
		return rowsLargeObject(r.conn, b)
	}
	for i, field := range fields {
		if offset >= len(rawData) {
			return fmt.Errorf("%w at column %d (offset:%d, len:%d)", ErrUnexpectedEndOfTuple, i, offset, len(rawData))
		}
		offset, val, blobHeader, err = rowsParseField(rawData, field, offset, callbackFunc, parseTime, loc)
		if err != nil {
			return r.conn.markBadConnNoReplay(err)
		}
		if len(blobHeader) > 0 {
			textReqList = append(textReqList, blobStruct{index: i, header: blobHeader})
		}
		dest[i] = val
	}

	for _, blobx := range textReqList {
		data, err := rowsFetchBlob(r.conn, r.sid, blobx.header)
		if err != nil {
			return r.conn.markBadConnNoReplay(err)
		}
		dest[blobx.index] = data
	}
	return nil
}

func (r *rows) field(i int) (*protocol.DescFieldInfo, bool) {
	if r.desc == nil || i < 0 || i >= len(r.desc.Fields) {
		return nil, false
	}
	return &r.desc.Fields[i], true
}

func (r *rows) typeName(i int) (name string, ok bool) {
	f, exists := r.field(i)
	if !exists {
		return "", false
	}
	name, _ = typeconv.ResolveTypeName(f.Type, f.ExtInfo.ExtID, f.ExtInfo.ExtTypeName)
	return name, true
}

func (r *rows) ColumnTypeDatabaseTypeName(i int) string {
	name, _ := r.typeName(i)
	return name
}

func (r *rows) ColumnTypeLength(i int) (length int64, ok bool) {
	f, exists := r.field(i)
	if !exists {
		return 0, false
	}
	if !typeconv.IsLengthType(f.Type) {
		return 0, false
	}
	return int64(f.Len), true
}

func (r *rows) ColumnTypeNullable(i int) (nullable, ok bool) {
	f, exists := r.field(i)
	if !exists {
		return false, false
	}
	_, nullable = typeconv.DescribeType(f.Type)
	return nullable, true
}

func (r *rows) ColumnTypePrecisionScale(i int) (precision, scale int64, ok bool) {
	f, exists := r.field(i)
	if !exists {
		return 0, 0, false
	}
	return typeconv.DecodeDecimalPrecisionScale(f.Type, uint16(f.Len))
}

func (r *rows) ColumnTypeScanType(i int) reflect.Type {
	f, exists := r.field(i)
	if !exists {
		return reflect.TypeOf(nil)
	}

	var parseTime bool
	if r.conn != nil && r.conn.cfg != nil {
		parseTime = r.conn.cfg.ParseTime
	}

	return typeconv.ResolveScanType(f.Type, f.ExtInfo.ExtID, parseTime)
}

func (r *rows) HasNextResultSet() (b bool) {
	return false
}

func (r *rows) NextResultSet() error {
	return nil
}
