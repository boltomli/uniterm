// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

type result struct {
	affectedRow int64
	insertId    int64
}

func (res *result) LastInsertId() (int64, error) {
	return res.insertId, nil
}

func (res *result) RowsAffected() (int64, error) {
	return res.affectedRow, nil
}
