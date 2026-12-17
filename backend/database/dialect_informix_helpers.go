package database

import (
	"fmt"
	"strings"
)

// Helpers for the Informix-family dialect (GBase 8s). Ported from the
// provider layer that the dialect split moved SQL assembly out of.

func informixBaseType(coltype int) int {
	return coltype & 0x00FF
}

func informixColTypeName(code, collength int) (name string, ok bool) {
	switch code {
	case 0: // CHAR
		return fmt.Sprintf("CHAR(%d)", collength), true
	case 1:
		return "SMALLINT", true
	case 2:
		return "INTEGER", true
	case 3:
		return "FLOAT", true
	case 4:
		return "SMALLFLOAT", true
	case 5: // DECIMAL: precision = collength>>8, scale = collength&0xFF
		if collength > 0 {
			return fmt.Sprintf("DECIMAL(%d,%d)", collength>>8, collength&0xFF), true
		}
		return "DECIMAL", true
	case 6:
		return "SERIAL", true
	case 7:
		return "DATE", true
	case 8: // MONEY
		if collength > 0 {
			return fmt.Sprintf("MONEY(%d,%d)", collength>>8, collength&0xFF), true
		}
		return "MONEY", true
	case 10: // DATETIME (qualifier encoded; show generic form)
		return "DATETIME", true
	case 11:
		return "BYTE", true
	case 12:
		return "TEXT", true
	case 13: // VARCHAR: collength is the max length directly on GBase 8s
		if collength > 0 {
			return fmt.Sprintf("VARCHAR(%d)", collength), true
		}
		return "VARCHAR", true
	case 14:
		return "INTERVAL", true
	case 15: // NCHAR
		return fmt.Sprintf("NCHAR(%d)", collength), true
	case 16: // NVARCHAR: collength is the max length directly on GBase 8s
		if collength > 0 {
			return fmt.Sprintf("NVARCHAR(%d)", collength), true
		}
		return "NVARCHAR", true
	case 17:
		return "INT8", true
	case 18:
		return "SERIAL8", true
	case 40:
		return "LVARCHAR", true
	case 41:
		return "BOOLEAN", true
	case 52:
		return "BIGINT", true
	case 53:
		return "BIGSERIAL", true
	}
	return "", false
}

func informixPrimaryColumns(db execer, dbName, tableName string) (map[string]bool, error) {
	sysT, sysC, sysK, sysI := "systables", "syscolumns", "sysconstraints", "sysindexes"
	if dbName != "" {
		q := func(n string) string { return dbName + ":" + n }
		sysT, sysC, sysK, sysI = q("systables"), q("syscolumns"), q("sysconstraints"), q("sysindexes")
	}
	rows, err := queryStrings(db, `
		SELECT i.part1, i.part2, i.part3, i.part4, i.part5,
		       i.part6, i.part7, i.part8, i.part9, i.part10,
		       i.part11, i.part12, i.part13, i.part14, i.part15, i.part16
		FROM `+sysT+` t
		JOIN `+sysK+` k ON k.tabid = t.tabid AND k.constrtype = 'P'
		JOIN `+sysI+` i ON i.idxname = k.idxname AND i.tabid = t.tabid
		WHERE t.tabname = ? AND t.tabid >= 100`, tableName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return map[string]bool{}, nil
	}

	// colno → colname for this table.
	colRows, err := queryStrings(db, `
		SELECT c.colno, c.colname FROM `+sysT+` t
		JOIN `+sysC+` c ON c.tabid = t.tabid
		WHERE t.tabname = ? AND t.tabid >= 100`, tableName)
	if err != nil {
		return nil, err
	}
	byColno := make(map[string]string, len(colRows))
	for _, r := range colRows {
		byColno[r["COLNO"]] = r["COLNAME"]
	}

	pk := make(map[string]bool)
	for _, r := range rows {
		for i := 1; i <= 16; i++ {
			key := fmt.Sprintf("PART%d", i)
			if r[key] == "" {
				continue
			}
			pos := strings.TrimPrefix(r[key], "-")
			if name, ok := byColno[pos]; ok {
				pk[name] = true
			}
		}
	}
	return pk, nil
}

func informixDefaultValue(defaultVal string) string {
	upper := strings.ToUpper(strings.TrimSpace(defaultVal))
	switch upper {
	case "CURRENT", "TODAY":
		return upper
	}
	return "'" + strings.ReplaceAll(defaultVal, "'", "''") + "'"
}
