// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"context"
	"database/sql/driver"
)

var (
	driverInstance = &gbase8sDriver{}

	connectorConnect = func(c *connector, ctx context.Context) (driver.Conn, error) {
		conn := newConnection(c)
		if err := conn.connectWithContext(ctx); err != nil {
			return nil, err
		}
		return conn, nil
	}
)

type connector struct {
	cfg *Config
}

func newConnector(cfg *Config) *connector {
	return &connector{
		cfg: cfg,
	}
}

func (c *connector) Driver() driver.Driver {
	return driverInstance
}

func (c *connector) Connect(ctx context.Context) (driver.Conn, error) {
	return connectorConnect(c, ctx)
}
