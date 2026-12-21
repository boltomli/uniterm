// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"database/sql/driver"

	"gitee.com/GBase8s/go-gbase8s/internal/biz"
)

var (
	_ driver.Tx = (*tx)(nil)

	commitHandle = func(conn *connection) error {
		return biz.NewCommit(conn).Handle()
	}

	rollbackHandle = func(conn *connection) error {
		return biz.NewRollback(conn).Handle()
	}
)

type tx struct {
	conn *connection
}

func (tx *tx) Commit() (err error) {
	conn := tx.conn
	if conn == nil {
		return ErrInvalidConn
	}

	if conn.closed.Load() {
		err = conn.closedErr()
		if err == nil {
			err = ErrInvalidConn
		}
		return
	}

	err = commitHandle(conn)
	tx.conn = nil
	if err != nil {
		conn.discard()
	}
	return conn.markBadConn(err)
}

func (tx *tx) Rollback() (err error) {
	conn := tx.conn
	if conn == nil {
		return ErrInvalidConn
	}

	if conn.closed.Load() {
		err = conn.closedErr()
		if err == nil {
			err = ErrInvalidConn
		}
		return
	}

	err = rollbackHandle(conn)
	tx.conn = nil
	if err != nil {
		conn.discard()
	}
	return conn.markBadConn(err)
}
