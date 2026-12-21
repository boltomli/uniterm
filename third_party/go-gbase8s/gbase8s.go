// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
)

const driverName = "gbase8s"

var (
	_ driver.Driver        = (*gbase8sDriver)(nil)
	_ driver.DriverContext = (*gbase8sDriver)(nil)
)

type gbase8sDriver struct{}

func init() {
	sql.Register(driverName, &gbase8sDriver{})
}

func (g gbase8sDriver) OpenConnector(dsn string) (driver.Connector, error) {
	cfg, err := parseDSN(dsn)
	if err != nil {
		return nil, err
	}

	return newConnector(cfg), nil
}

func (g gbase8sDriver) Open(dsn string) (driver.Conn, error) {
	connector, err := g.OpenConnector(dsn)
	if err != nil {
		return nil, err
	}

	return connector.Connect(context.Background())
}

func NewConnector(cfg *Config) (driver.Connector, error) {
	if cfg == nil {
		return nil, ErrNilConfig
	}

	cfg = cfg.Clone()
	// 手写 Config 的路径同样要解析 TLS 参数，否则 Protocol=onsocssl 会静默退化成明文连接
	if err := cfg.resolveTLS(); err != nil {
		return nil, err
	}
	if cfg.Isolation != sql.LevelDefault {
		if _, err := sessionStatement(sqlModeOf(cfg.Sqlmode), cfg.Isolation); err != nil {
			return nil, fmt.Errorf("%w: 'isolation' %q: %v", ErrInvalidDSNParam, IsolationName(cfg.Isolation), err)
		}
	}

	return newConnector(cfg), nil
}
