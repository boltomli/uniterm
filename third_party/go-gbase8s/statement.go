// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"context"
	"database/sql/driver"

	"gitee.com/GBase8s/go-gbase8s/internal/biz"
	"gitee.com/GBase8s/go-gbase8s/internal/protocol"
)

var (
	_ driver.Stmt             = (*stmt)(nil)
	_ driver.StmtExecContext  = (*stmt)(nil)
	_ driver.StmtQueryContext = (*stmt)(nil)

	stmtRelease = func(conn *connection, stmtID uint16) error {
		return biz.NewRelease(conn).Handle(stmtID)
	}

	stmtExecute = func(
		conn *connection,
		stmtID uint16,
		idesc *protocol.IdescResponse,
		params []any,
	) (int64, int64, error) {
		return biz.NewExecute(conn, func(str string) ([]byte, error) {
			return biz.NewLargeObject(conn).HandleWriteData(str)
		}).Handle(stmtID, idesc, params)
	}

	stmtQuery = func(
		conn *connection,
		stmtID uint16,
		idesc *protocol.IdescResponse,
		params []any,
	) (*protocol.DescResponse, error) {
		return biz.NewQuery(conn, func(str string) ([]byte, error) {
			return biz.NewLargeObject(conn).HandleWriteData(str)
		}).Handle(stmtID, idesc, params)
	}
)

type stmt struct {
	conn     *connection
	stmtID   uint16
	desc     *protocol.DescResponse
	idesc    *protocol.IdescResponse
	paramNum int
}

func (stmt *stmt) Close() error {
	conn := stmt.conn
	if conn == nil || conn.closed.Load() {
		return nil
	}

	err := stmtRelease(conn, stmt.stmtID)
	stmt.conn = nil
	stmt.desc = nil
	stmt.idesc = nil
	return conn.markBadConn(err)
}

func (stmt *stmt) NumInput() int {
	return stmt.paramNum
}

func (stmt *stmt) CheckNamedValue(nv *driver.NamedValue) (err error) {
	v, err := driver.DefaultParameterConverter.ConvertValue(nv.Value)
	if err != nil {
		return err
	}
	nv.Value = v
	return nil
}

func (stmt *stmt) Exec(args []driver.Value) (driver.Result, error) {
	parseParams, err := stmt.prepareBindArgs(args)
	if err != nil {
		return nil, err
	}

	affectedRow, insertId, err := stmtExecute(stmt.conn, stmt.stmtID, stmt.idesc, parseParams)
	if err != nil {
		return nil, stmt.conn.markBadConnNoReplay(err)
	}

	result := result{
		affectedRow: affectedRow,
		insertId:    insertId,
	}
	return &result, nil
}

func (stmt *stmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if stmt.conn == nil || stmt.conn.closed.Load() {
		return nil, driver.ErrBadConn
	}

	dargs, err := namedValueToValue(args)
	if err != nil {
		return nil, err
	}

	if err := stmt.conn.watchContext(ctx); err != nil {
		return nil, err
	}
	defer stmt.conn.stopWatching()

	return stmt.Exec(dargs)
}

func (stmt *stmt) Query(args []driver.Value) (driver.Rows, error) {
	return stmt.query(args)
}

func (stmt *stmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if stmt.conn == nil || stmt.conn.closed.Load() {
		return nil, driver.ErrBadConn
	}

	dargs, err := namedValueToValue(args)
	if err != nil {
		return nil, err
	}

	if err := stmt.conn.watchContext(ctx); err != nil {
		return nil, err
	}

	rows, err := stmt.query(dargs)
	if err != nil {
		stmt.conn.stopWatching()
		return nil, err
	}

	rows.stopWatching = stmt.conn.stopWatching
	return rows, err
}

func (stmt *stmt) query(args []driver.Value) (*rows, error) {
	parseParams, err := stmt.prepareBindArgs(args)
	if err != nil {
		return nil, err
	}

	desc, err := stmtQuery(stmt.conn, stmt.stmtID, stmt.idesc, parseParams)
	if err != nil {
		return nil, stmt.conn.markBadConnNoReplay(err)
	}

	descToUse := stmt.desc
	if desc != nil {
		descToUse = desc
	}

	rows := &rows{
		conn: stmt.conn,
		desc: descToUse,
		sid:  stmt.stmtID,
	}
	return rows, nil
}

func (stmt *stmt) prepareBindArgs(args []driver.Value) (parseParams []any, err error) {
	if stmt.conn == nil || stmt.conn.closed.Load() {
		return nil, driver.ErrBadConn
	}
	if stmt.paramNum != len(args) {
		return nil, ErrParameterMismatch
	}
	if len(args) == 0 {
		return nil, nil
	}

	parseParams = make([]any, len(args))
	for i := 0; i < len(args); i++ {
		parseParams[i] = args[i]
	}
	return parseParams, nil
}

func namedValueToValue(named []driver.NamedValue) ([]driver.Value, error) {
	dargs := make([]driver.Value, len(named))
	for n, param := range named {
		if len(param.Name) > 0 {
			return nil, ErrNamedNotSupported
		}
		dargs[n] = param.Value
	}
	return dargs, nil
}
