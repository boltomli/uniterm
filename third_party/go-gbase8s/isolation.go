// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"database/sql"
	"fmt"
	"strings"
)

const (
	LevelLastCommitted   sql.IsolationLevel = 64 // COMMITTED READ LAST COMMITTED
	LevelCursorStability sql.IsolationLevel = 65 // CURSOR STABILITY
)

type sqlModeKind int

const (
	modeGBase sqlModeKind = iota
	modeOracle
	modeMySQL
)

func sqlModeOf(s string) sqlModeKind {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "oracle":
		return modeOracle
	case "mysql":
		return modeMySQL
	}
	return modeGBase
}

type isoSpec struct {
	name    string
	session string
	tx      string
}

var isoSpecs = map[sql.IsolationLevel]isoSpec{
	sql.LevelReadUncommitted: {"read uncommitted", "DIRTY READ", "READ UNCOMMITTED"},
	sql.LevelReadCommitted:   {"read committed", "COMMITTED READ", "READ COMMITTED"},
	sql.LevelRepeatableRead:  {"repeatable read", "REPEATABLE READ", "REPEATABLE READ"},
	sql.LevelSerializable:    {"serializable", "SERIALIZABLE", "SERIALIZABLE"},
	LevelLastCommitted:       {"committed read last committed", "COMMITTED READ LAST COMMITTED", ""},
	LevelCursorStability:     {"cursor stability", "CURSOR STABILITY", ""},
}

// isoAliases 收录 ANSI/Informix 的互称，规范化（小写、_ - + 视为空格、合并空白）后匹配。
var isoAliases = map[string]sql.IsolationLevel{
	"dirty read":     sql.LevelReadUncommitted,
	"committed read": sql.LevelReadCommitted,
}

func normIsoName(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("_", " ", "-", " ", "+", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// parseIsolation 解析 DSN 的 isolation 参数；空串 / default 表示不设置。
func parseIsolation(s string) (sql.IsolationLevel, error) {
	n := normIsoName(s)
	if n == "" || n == "default" {
		return sql.LevelDefault, nil
	}
	for lv, sp := range isoSpecs {
		if sp.name == n {
			return lv, nil
		}
	}
	if lv, ok := isoAliases[n]; ok {
		return lv, nil
	}
	return sql.LevelDefault, fmt.Errorf("unknown isolation level %q", s)
}

// IsolationName 返回隔离级别的规范名称（可用于 DSN 的 isolation 参数）。
func IsolationName(l sql.IsolationLevel) string {
	if sp, ok := isoSpecs[l]; ok {
		return sp.name
	}
	if l == sql.LevelDefault {
		return "default"
	}
	return fmt.Sprintf("unsupported(%d)", int(l))
}

// sessionStatement（会话级， dsn连接参数，初始化连接）
func sessionStatement(mode sqlModeKind, l sql.IsolationLevel) (string, error) {
	sp, ok := isoSpecs[l]
	if !ok {
		return "", fmt.Errorf("gbase8s: unsupported isolation level %d", int(l))
	}
	switch mode {
	case modeMySQL:
		switch l {
		case sql.LevelReadUncommitted, sql.LevelReadCommitted, sql.LevelRepeatableRead:
			return "SET SESSION TRANSACTION ISOLATION LEVEL " + sp.tx, nil
		}
		// SERIALIZABLE 会话级会被服务端改写为 REPEATABLE READ，扩展级别无 SESSION 语法，均拒绝
		return "", fmt.Errorf("gbase8s: sqlmode=mysql does not support session isolation %q", sp.name)
	case modeOracle:
		if l == sql.LevelSerializable {
			return "", fmt.Errorf("gbase8s: sqlmode=oracle does not support session isolation %q", sp.name)
		}
	}
	return "SET ISOLATION TO " + sp.session, nil
}

// planTx 返回一次 BeginTx 需要下发的事务级语句（（事务级）
func planTx(readOnly bool, l sql.IsolationLevel) (string, error) {
	var parts []string
	if readOnly {
		parts = append(parts, "READ ONLY")
	}
	if l != sql.LevelDefault {
		sp, ok := isoSpecs[l]
		if !ok {
			return "", fmt.Errorf("gbase8s: unsupported transaction isolation level %d", int(l))
		}
		if sp.tx == "" {
			return "", fmt.Errorf("gbase8s: isolation level %q is session-scoped; set it via the DSN isolation parameter", sp.name)
		}
		parts = append(parts, "ISOLATION LEVEL "+sp.tx)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "SET TRANSACTION " + strings.Join(parts, ", "), nil
}
