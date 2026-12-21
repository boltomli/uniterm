# GBase8s Go Driver

GBase8s Go Driver is a Go database driver for GBase8s. It implements Go's standard `database/sql` interface and supports connection pooling, prepared statements, transactions, Context, and common GBase8s data type mappings.

This project is distributed under the **Restricted Source License (GRSL)**. Source code and compiled binaries may be publicly available for download, but all use, modification, commercial deployment, and redistribution remain subject to the terms of the [LICENSE](./LICENSE).

## Features

- **Pure Go implementation** without CGO.
- **Standard interface** compatible with Go's `database/sql`.
- **Connection pooling** through `database/sql`.
- **Prepared statements** for SQL execution.
- **Context support** for context-aware operations.
- **Transaction support** for database transactions.
- **Data type mapping** for common GBase8s data types; `DatabaseTypeName` reflects the real column type, `ScanType` matches the scannable Go type, and declared lengths of character types are available through `ColumnTypeLength`.
- **SQL compatibility modes** `gbase`, `oracle`, and `mysql`, with support for the integer types `TINYINT`, `MEDIUMINT`, `BIT`, and `BIGINT UNSIGNED`.
- **TLS/SSL support** for encrypted connections (`protocol=onsocssl`), with server certificate verification and mutual TLS.
- **Error reporting** that preserves the server error code and the full error chain; use `ServerErrorCode` to extract the code.
- **Flexible configuration** through DSN, Config, and Connector.

## Requirements

- Go 1.19 or later.

Actual compatibility may depend on the database version, server configuration, protocol, and runtime environment.

## Installation

Run the following command in your Go project:

```bash
go get gitee.com/GBase8s/go-gbase8s
```

## Quick Start

The following example demonstrates how to use `database/sql` to establish a connection and execute a query.

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	_ "gitee.com/GBase8s/go-gbase8s"
)

func main() {
	db, err := sql.Open(
		"gbase8s",
		"gbase8s://user:password@host:port/dbname",
	)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		6*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.Fatal(err)
	}

	var now string
	err = db.QueryRowContext(
		ctx,
		"SELECT CURRENT FROM systables WHERE tabid = 1",
	).Scan(&now)
	if err != nil {
		log.Fatal(err)
	}

	log.Println(now)
}
```

**Notes:**

- `sql.Open` generally initializes a database handle without immediately establishing a network connection.
- Use `PingContext` to explicitly verify that a connection can be established.
- Replace the example credentials, host, port, and database name with your actual configuration.
- This example assumes that the driver version supports `PingContext` and the DSN format shown above.

## Connection Configuration

The driver provides three configuration methods: DSN, Config, and Connector.

### 1. DSN String

Use a DSN string when you prefer to configure the connection directly through a connection string.

```go
dsn := "gbase8s://user:password@host:port/dbname?param=value"

db, err := sql.Open("gbase8s", dsn)
if err != nil {
	log.Fatal(err)
}
defer db.Close()
```

### 2. Config Structure

Use the Config structure when you prefer to specify connection settings through structured fields.

```go
package main

import (
	"database/sql"
	"log"

	gbase8s "gitee.com/GBase8s/go-gbase8s"
)

func main() {
	config := &gbase8s.Config{
		User:     "user",
		Passwd:   "password",
		Addr:     "127.0.0.1:9088",
		DBName:   "testdb",
		Sqlmode:  "oracle",
		Protocol: "onsoctcp",
		Params:   map[string]string{},
	}

	db, err := sql.Open("gbase8s", config.FormatDSN())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
}
```

### 3. Connector

Use Connector when you want to explicitly create a connector and then open a database handle through the standard library's `sql.OpenDB`.

```go
package main

import (
	"database/sql"
	"log"

	gbase8s "gitee.com/GBase8s/go-gbase8s"
)

func main() {
	config := &gbase8s.Config{
		User:     "user",
		Passwd:   "password",
		Addr:     "127.0.0.1:9088",
		DBName:   "testdb",
		Sqlmode:  "oracle",
		Protocol: "onsoctcp",
	}

	connector, err := gbase8s.NewConnector(config)
	if err != nil {
		log.Fatal(err)
	}

	db := sql.OpenDB(connector)
	defer db.Close()
}
```

## DSN Format

### Syntax

```text
gbase8s://user:password@host:port/database?param=value
```

### Example

```text
gbase8s://user:pwd@127.0.0.1:9088/testdb?GBASEDBTSERVER=gbaseserver&PROTOCOL=onsoctcp&sqlmode=oracle
```

An example using TLS (see "TLS/SSL Connections" below):

```text
gbase8s://user:pwd@db.example.com:9089/testdb?GBASEDBTSERVER=gbaseserver&PROTOCOL=onsocssl&tlsCA=/etc/gbase/ca.pem
```

### Notes

- Replace the username, password, host, port, and database name with your actual settings.
- If the username or password contains special characters such as `@`, `:`, `/`, `?`, or `#`, encode them according to the driver's DSN parsing rules.
- Parameter names are case-insensitive.
- When the same parameter is specified by multiple configuration sources, the precedence rules below determine the effective value.

## Configuration Parameters and Precedence

### Parameter Precedence

When the same parameter is provided by multiple sources, the precedence order from highest to lowest is:

1. `Config.Params`
2. DSN query parameters
3. Fields in the `Config` structure
4. Driver default values

For example, if a parameter is specified in both `Config.Params` and the DSN query string, the value in `Config.Params` takes precedence.

The precedence rules should match the actual implementation. Parameters with special handling must be verified against their implementation and tests.

### Supported Parameters

| Parameter | Description |
|---|---|
| `timeout` | Connection timeout, including TCP dialing and handshake operations. |
| `readTimeout` | Timeout for network protocol read operations. |
| `writeTimeout` | Timeout for network protocol write operations. |
| `sqlHostFile` | Path to the `sqlhosts` configuration file. Maps to `SQLH_FILE`. |
| `sqlmode` | SQL compatibility mode: `gbase` (default), `oracle`, or `mysql`. Any other value fails while the DSN is parsed. |
| `protocol` | Connection protocol: `onsoctcp` (plaintext) or `onsocssl` (TLS; see "TLS/SSL Connections" below). Case-insensitive. |
| `tls` | TLS verification mode: `true`, `false`, `skip-verify`, or a name registered with `RegisterTLSConfig`. Defaults to `true` when TLS is enabled but unset. |
| `tlsCA` | Path to the root certificate file (PEM) used to verify the server certificate. |
| `tlsCert` | Path to the client certificate file (PEM) for mutual TLS; must be given together with `tlsKey`. |
| `tlsKey` | Path to the client private key file (PEM, must not be passphrase-protected) for mutual TLS. |
| `tlsServerName` | Name used for server certificate host name verification and SNI. Defaults to the host in the connection address. |
| `gbasedbtserver` | GBase8s server name, corresponding to `GBASEDBTSERVER`. Required for some connection configurations. |
| `lockModeWait` | Lock wait timeout in seconds. Maps to `LOCK_MODE_WAIT`. |
| `delimident` | Enables quoted identifiers using double quotes. Supported values: `true`, `false`, `1`, and `0`. |
| `parseTime` | Enables conversion of date/time values to `time.Time`. |
| `loc` | Time location setting, such as `Local`, `UTC`, or `Asia/Shanghai`. Verify case handling against the implementation. |
| `wireTrace` | Enables protocol-level wire tracing for debugging. |
| `fetchBufSize` | Lower bound, in bytes, of the per-fetch (`SQ_NFETCH`) byte budget. `0` or unset keeps the driver default. It only enlarges the read budget and never changes the rows returned. |
| `params` | Additional connection parameters. When supplied through `Config.Params`, these have the highest precedence. |
| `DB_LOCALE` | Database locale, for example `zh_CN.utf8`. |
| `CLIENT_LOCALE` | Client locale, for example `zh_CN.utf8`. |
| `DBDATE` | Date format configuration, for example `Y4MD-`. |

Query parameters not listed above are upper-cased and sent to the server as environment variables (for example `NETBUF`, `OPTCOMPRESS`).

Parameter availability, defaults, accepted values, and platform-specific behavior should be verified against the current implementation and tests.

## TLS/SSL Connections

Set `protocol` to `onsocssl` to use TLS. The driver completes the TLS handshake right after the TCP connection is established and before any protocol data is sent, so authentication and all subsequent traffic are carried inside the encrypted channel.

> **Server prerequisite:** the server must expose a listener alias of type `onsocssl` and have a server certificate configured. For how to prepare `sqlhosts`, `onconfig`, `sqlhosts.ext`, and the certificates, see the official GBase 8s documentation on transport encryption (SSL configuration). An `onsocssl` listener normally uses a different port from the plain one (9089 in common examples), while the driver's default port is still 9088, so specify the port explicitly in the DSN when using TLS.

### Common Usage

```text
# 1. Server certificate issued by a public CA: verified against the system trust store
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl

# 2. Self-signed certificate or internal CA: specify the root certificate (recommended)
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem

# 3. Connecting by IP while the certificate is issued for a host name: set tlsServerName
gbase8s://user:password@10.0.0.5:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem&tlsServerName=db.internal

# 4. Mutual TLS (mTLS): also provide a client certificate and private key
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem&tlsCert=/etc/gbase/client.pem&tlsKey=/etc/gbase/client.key

# 5. Testing only: encrypted, but the server identity is NOT verified
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tls=skip-verify
```

Spaces, non-ASCII characters, and characters such as `\` and `:` in Windows paths must be URL-encoded (for example `C:\certs\ca.pem` becomes `C%3A%5Ccerts%5Cca.pem`). If that is inconvenient, use the code-based configuration described below instead.

### Parameters

| Parameter | Description |
|---|---|
| `protocol` | `onsocssl` enables TLS and `onsoctcp` is plaintext. Case-insensitive. The protocol read from the file referenced by `sqlHostFile` applies as well. |
| `tls` | How the server is verified. See the table below. |
| `tlsCA` | Root certificate file (PEM). When set, **only the CAs in this file are trusted**; the system trust store is not added on top. |
| `tlsCert` | Client certificate file (PEM), used for mutual TLS only. Must be given together with `tlsKey`. |
| `tlsKey` | Client private key file (PEM), used for mutual TLS only. **Must not be passphrase-protected**; see below. |
| `tlsServerName` | Name used for server certificate host name verification and SNI. Defaults to the host in the connection address. |

Values of `tls`:

| Value | Meaning |
|---|---|
| unset | When TLS is enabled, defaults to `true`, i.e. the server certificate is verified |
| `true` / `1` | Verify the server certificate. Only the CAs in `tlsCA` are trusted if it is set; otherwise the system trust store is used |
| `false` / `0` | Do not use TLS. Cannot be combined with `protocol=onsocssl`, `tlsCA`, etc. |
| `skip-verify` | Encrypt but **do not verify** the server identity. Offers no protection against man-in-the-middle attacks; testing only |
| any other name | Refers to a config registered with `RegisterTLSConfig` |

### Configuring in Code

For needs a DSN cannot express (a specific TLS version or cipher suites, a passphrase-protected private key, dynamic certificates), register a named config with `RegisterTLSConfig` and reference it from the DSN with `tls=<name>`:

```go
caPEM, err := os.ReadFile("/etc/gbase/ca.pem")
if err != nil {
	log.Fatal(err)
}
pool := x509.NewCertPool()
pool.AppendCertsFromPEM(caPEM)

// The name must not be true, false, 1, 0 or skip-verify
if err := gbase8s.RegisterTLSConfig("internal", &tls.Config{
	RootCAs:    pool,
	ServerName: "db.internal",
	MinVersion: tls.VersionTLS12,
}); err != nil {
	log.Fatal(err)
}

db, err := sql.Open("gbase8s",
	"gbase8s://user:password@10.0.0.5:9089/testdb?protocol=onsocssl&tls=internal")
```

When using `NewConnector`, put the `*tls.Config` directly into `Config.TLSConfig`:

```go
connector, err := gbase8s.NewConnector(&gbase8s.Config{
	User:      "user",
	Passwd:    "password",
	Addr:      "db.example.com:9089",
	DBName:    "testdb",
	Protocol:  "onsocssl",
	TLSConfig: &tls.Config{RootCAs: pool}, // if ServerName is empty, the host in Addr is used
})
if err != nil {
	log.Fatal(err)
}
db := sql.OpenDB(connector)
```

`Config.TLSConfig` cannot be combined with the `TLS`, `TLSCAFile`, `TLSCertFile`, `TLSKeyFile`, and `TLSServerName` fields. `FormatDSN` cannot serialize `Config.TLSConfig` and ignores it.

## Default Timeouts

The defaults currently documented for the driver are:

| Setting | Default | Description |
|---|---|---|
| `Timeout` | `6 * time.Second` | Connection timeout |
| `ReadTimeout` | `60 * time.Second` | Network read timeout |
| `WriteTimeout` | `30 * time.Second` | Network write timeout |

Connection, read, and write timeouts apply to different operations. The default read timeout of 60s acts as a final safety net for dead connections rather than a query execution limit. For workloads that legitimately exceed 60s, prefer passing a Context with an explicit deadline via `QueryContext`/`ExecContext`, or adjust `readTimeout` in the DSN. Actual behavior may also depend on the connection stage, Context deadlines, and server response times.

## SQL Modes and Type Mapping

`sqlmode` decides which dialect the server uses to interpret SQL. Accepted values are `gbase` (default), `oracle`, and `mysql`. A misspelled or unsupported mode name fails while the DSN is parsed instead of silently falling back to the default mode.

The same column type may behave differently per mode:

| Type or syntax | `gbase` / `oracle` | `mysql` |
|---|---|---|
| `DATETIME` column | Written as `DATETIME YEAR TO SECOND` | Only bare `DATETIME` is accepted; the qualified form fails |
| `INTERVAL DAY TO SECOND` column | Supported | Not supported (create fails with -201) |
| `CLOB` / `CLOB2` / `BSON` / `MONEY` column | Supported | Not supported (create fails with -201) |
| `FLOAT` | 8 bytes, type name `FLOAT` | Remapped by the server to 4 bytes, type name `SMALLFLOAT` |
| `TEXT` | Type name `TEXT`, scans into `[]byte` | Remapped to `VARCHAR2(65535)`, scans into `string` |
| `SERIAL` | Type name `SERIAL` | Type name `BIGSERIAL` |

`TINYINT`, `MEDIUMINT`, `BIT`, and `BIGINT UNSIGNED` are typically used with `mysql` mode. Their bound values are range-checked on the client side: out-of-range input returns an error rather than being truncated or converted silently.

For date/time literals that must work across modes, prefer `EXTEND('2026-01-01 00:00:00', YEAR TO SECOND)`, which supports time arithmetic in every mode.

## Error Handling

The server error code can be extracted from the returned error with `ServerErrorCode`:

```go
if code, ok := gbase8s.ServerErrorCode(err); ok {
	log.Printf("database error code: %d", code)
}
```

- The error chain stays intact, so `errors.Is` and `errors.As` still work for standard and driver errors.
- When a connection fails before the request was sent, the driver returns `driver.ErrBadConn` and `database/sql` retries on another connection. Errors detected after the request has been sent are deliberately not reported as `driver.ErrBadConn`, because that would replay an `INSERT` or `UPDATE` twice; the connection is discarded and the real cause is returned, leaving the retry decision to the application.
- Binding an empty or blank string to a date/time column returns an argument error instead of storing `NULL` silently. Pass `nil` to insert `NULL`.

## Connection Pooling and Resource Management

The driver uses the connection pooling facilities provided by Go's standard `database/sql` package.

Recommendations:

- Reuse `*sql.DB` throughout the application lifecycle instead of creating a new database handle for every query.
- Call `Close` when the database handle is no longer needed.
- Configure connection pool limits according to your application's workload.
- Use Context and deadlines where appropriate to avoid waiting indefinitely.
- Test connection limits, timeouts, and error handling under realistic production workloads.

## Troubleshooting

If a connection fails, check the following items in order:

1. Verify that the GBase8s server is running.
2. Verify network connectivity between the client and the database server.
3. Check the host, port, database name, username, and password.
4. Verify that `GBASEDBTSERVER`, `PROTOCOL`, `sqlHostFile`, and other settings match your environment.
5. Check the SQL mode, database locale, and client locale.
6. Verify that connection, read, and write timeouts are appropriate for your network environment.
7. If further diagnosis is necessary, consider using debugging facilities such as `wireTrace` after ensuring that sensitive information is properly protected.
8. To look up an error by code, use `gbase8s.ServerErrorCode(err)`. Error message wording may change between versions, so do not branch on it.

Do not expose database passwords or other sensitive connection information in public logs, issue trackers, or source repositories.

## Documentation

- [License](./LICENSE)
- [Legal Notices](./NOTICE)

## Technical Support

For GBase8s product information and technical support, visit the [GBase Official Community](https://www.gbase.cn/community).

## License and Commercial Licensing

This project is distributed under the **Restricted Source License (GRSL)**.

The source code and compiled binaries may be publicly available for download. Public availability does not grant unrestricted rights to use, modify, distribute, or commercially deploy the Software.

All users must comply with the terms of the [LICENSE](./LICENSE). Eligibility for production use, commercial use, publication of modified versions, and redistribution with other software are subject to that License. Written authorization may be required for activities not expressly permitted.

For commercial licensing inquiries:

- Email: info@gbase.cn
- Website: [GBase Contact Us](https://www.gbase.cn/about-us/contact)

---

Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase).

[Official Website](https://www.gbase.cn)