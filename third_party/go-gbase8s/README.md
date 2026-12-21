# GBase8s Go Driver

GBase8s Go Driver 是面向 GBase8s 数据库的 Go 数据库驱动，遵循 Go 标准库 `database/sql` 接口，支持连接池、预处理语句、事务、Context 以及 GBase8s 常用数据类型映射。

本项目采用 **Restricted Source License (GRSL)** 授权。源码和编译版本可公开获取，但使用、修改、商业部署及再分发均须遵守 [LICENSE](./LICENSE) 中的具体条款。

## 功能特性

- **纯 Go 实现**：无需 CGO。
- **标准接口**：兼容 Go `database/sql`。
- **连接管理**：支持数据库连接池。
- **SQL 执行**：支持预处理语句。
- **上下文控制**：支持 Context。
- **事务处理**：支持数据库事务。
- **数据类型映射**：支持 GBase8s 常用数据类型；`DatabaseTypeName` 反映真实列类型，`ScanType` 与可扫描的 Go 类型一致，字符类型的声明长度可通过 `ColumnTypeLength` 获取。
- **SQL 兼容模式**：支持 `gbase`、`oracle`、`mysql` 三种模式，并支持 `TINYINT`、`MEDIUMINT`、`BIT`、`BIGINT UNSIGNED` 等整数类型。
- **安全连接**：支持 TLS/SSL 连接（`protocol=onsocssl`），支持服务端证书验证与双向认证。
- **错误信息**：保留服务端错误码与完整错误链，可用 `ServerErrorCode` 取出错误码。
- **连接配置**：支持 DSN、Config 和 Connector。

## 环境要求

- Go 1.19 或更高版本。

实际支持的数据库版本、协议及功能可能受服务器配置和运行环境影响。

## 安装

在项目中执行：

```bash
go get gitee.com/GBase8s/go-gbase8s
```

## 快速开始

下面的示例展示如何通过 `database/sql` 建立连接并执行简单查询。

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

**注意：**

- `sql.Open` 通常只初始化数据库句柄，不保证立即建立实际网络连接。
- 使用 `PingContext` 可以主动验证连接是否可用。
- 请将示例中的用户名、密码、主机、端口和数据库名替换为实际配置。
- 上述示例假设当前驱动版本支持 `PingContext` 和对应的 DSN 格式。

## 连接配置

驱动提供 DSN、Config 和 Connector 三种配置方式。

### 1. DSN 字符串

适用于配置简单、希望直接通过连接字符串建立数据库句柄的场景。

```go
dsn := "gbase8s://user:password@host:port/dbname?param=value"

db, err := sql.Open("gbase8s", dsn)
if err != nil {
	log.Fatal(err)
}
defer db.Close()
```

### 2. Config 结构体

适用于需要通过结构化字段配置连接参数的场景。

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

适用于希望显式创建 Connector，再通过标准库 `sql.OpenDB` 创建数据库句柄的场景。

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

## DSN 格式

### 基本语法

```text
gbase8s://user:password@host:port/database?param=value
```

### 示例

```text
gbase8s://user:pwd@127.0.0.1:9088/testdb?GBASEDBTSERVER=gbaseserver&PROTOCOL=onsoctcp&sqlmode=oracle
```

使用 TLS 的示例（详见下文“TLS/SSL 连接”）：

```text
gbase8s://user:pwd@db.example.com:9089/testdb?GBASEDBTSERVER=gbaseserver&PROTOCOL=onsocssl&tlsCA=/etc/gbase/ca.pem
```

### 使用注意事项

- DSN 中的用户名、密码、主机、端口和数据库名应替换为实际值。
- 如果用户名或密码包含 `@`、`:`、`/`、`?`、`#` 等特殊字符，应根据驱动采用的 DSN 解析规则进行 URL 编码。
- 查询参数名称不区分大小写。
- 同一个参数由多个配置来源提供时，按下方的优先级规则确定最终值。

## 配置参数与优先级

### 参数优先级

当同一个参数同时出现在多个配置来源中时，优先级从高到低为：

1. `Config.Params`
2. DSN 查询参数
3. `Config` 结构体字段
4. 驱动默认值

例如，如果 `Config.Params` 和 DSN 查询参数都指定了同一个配置项，则以 `Config.Params` 中的值为准。

> 以上优先级应与实际代码实现保持一致。若某个参数存在特殊处理规则，应以对应参数的实现和测试为准。

### 支持的参数

| 参数 | 说明 |
|---|---|
| `timeout` | 连接超时配置，涵盖 TCP 拨号及握手操作。 |
| `readTimeout` | 网络协议读取操作的超时配置。 |
| `writeTimeout` | 网络协议写入操作的超时配置。 |
| `sqlHostFile` | `sqlhosts` 配置文件路径，对应 `SQLH_FILE`。 |
| `sqlmode` | SQL 兼容模式，取值 `gbase`（默认）、`oracle`、`mysql`；其他值在解析 DSN 时直接报错。 |
| `protocol` | 连接协议：`onsoctcp`（明文）或 `onsocssl`（TLS，见下文“TLS/SSL 连接”）。不区分大小写。 |
| `tls` | TLS 验证方式：`true`、`false`、`skip-verify`，或 `RegisterTLSConfig` 注册的名字。启用 TLS 但未指定时默认为 `true`。 |
| `tlsCA` | 根证书文件路径（PEM），用于验证服务端证书。 |
| `tlsCert` | 客户端证书文件路径（PEM），用于双向认证，须与 `tlsKey` 成对出现。 |
| `tlsKey` | 客户端私钥文件路径（PEM，不能带口令），用于双向认证。 |
| `tlsServerName` | 校验服务端证书域名及 SNI 所用的名字，默认取连接地址中的主机名。 |
| `gbasedbtserver` | GBase8s 服务器名称，对应 `GBASEDBTSERVER`；部分连接配置需要此参数。 |
| `lockModeWait` | 锁等待超时，单位为秒，对应 `LOCK_MODE_WAIT`。 |
| `isolation` | 连接的会话默认隔离级别，例如 `committed+read+last+committed`、`cursor+stability`、`serializable`（共 6 种，见下文）；按 `sqlmode` 校验。 |
| `delimident` | 是否启用双引号引用标识符。支持值：`true`、`false`、`1`、`0`。 |
| `parseTime` | 是否将日期或时间类型转换为 `time.Time`。 |
| `loc` | 时间位置配置，例如 `Local`、`UTC`、`Asia/Shanghai`。具体大小写规则以实现为准。 |
| `wireTrace` | 是否启用协议层数据跟踪，用于调试。 |
| `fetchBufSize` | 单次 fetch（`SQ_NFETCH`）请求的字节预算下限，单位为字节；`0` 或不设置表示沿用驱动默认预算。仅放大读取预算，不改变返回的行内容。 |
| `params` | 附加连接参数；通过 `Config.Params` 提供时具有最高优先级。 |
| `DB_LOCALE` | 数据库区域设置，例如 `zh_CN.utf8`。 |
| `CLIENT_LOCALE` | 客户端区域设置，例如 `zh_CN.utf8`。 |
| `DBDATE` | 日期格式配置，例如 `Y4MD-`。 |

未被上表列出的查询参数会按原名大写后作为环境变量下发服务端（如 `NETBUF`、`OPTCOMPRESS`）。

参数是否适用于所有连接方式，以及各参数的默认值、格式与平台限制，应以当前版本代码和测试为准。

### 事务隔离级别

`isolation` 设置的是**连接会话默认隔离级别**，不是某一次事务的隔离级别。支持 6 种经验证的 GBase/Oracle 会话级选项；MySQL 模式只开放已验证的标准 SESSION 隔离级别。示例：

```text
gbase8s://user:password@127.0.0.1:9088/db?sqlmode=gbase&isolation=committed+read+last+committed
```

标准 `database/sql` `TxOptions`（READ UNCOMMITTED、READ COMMITTED、REPEATABLE READ、SERIALIZABLE）由 `BeginTx` 使用事务级 `SET TRANSACTION` 设置。三种 sqlmode 均保留事务级 `SERIALIZABLE` 语义，不会回落为 REPEATABLE READ。

GBase 8s 扩展级别（`COMMITTED READ LAST COMMITTED`、`CURSOR STABILITY`）目前只有经过验证的会话级语法，**仅支持通过 DSN 的 `isolation` 设置**，不接受作为 `TxOptions.Isolation`；驱动不会用会话级语句伪装成事务级设置。

实测不支持的组合会在 DSN 解析或 `BeginTx` 参数校验阶段明确报错：MySQL 模式不支持会话级 LAST COMMITTED / CURSOR STABILITY 扩展；Oracle 模式不支持会话级 SERIALIZABLE。MySQL 模式会话默认 READ COMMITTED 对应服务端 `CRU`，GBase/Oracle 默认对应 `CR`。

驱动自身的 `BeginTx` 只使用事务级语句，不会污染会话。连接池复用时驱动有意**不重放** `isolation` 设置（`ResetSession` 不发 SQL，避免每次取连接多一次往返）；应用自行执行的 `SET ...` 由应用负责恢复。

会话级选项矩阵（`✓` 表示本驱动按实测语法开放）：

| 会话隔离级别 | GBase | Oracle | MySQL |
|---|:---:|:---:|:---:|
| `DIRTY READ` | ✓ | ✓ | ✓（READ UNCOMMITTED） |
| `COMMITTED READ` | ✓ | ✓ | ✓（READ COMMITTED） |
| `COMMITTED READ LAST COMMITTED` | ✓ | ✓ | — |
| `CURSOR STABILITY` | ✓ | ✓ | — |
| `REPEATABLE READ` | ✓ | ✓ | ✓ |
| `SERIALIZABLE` | ✓ | — | —（会话级会降为 RR，故拒绝） |

注意：MySQL 模式的 `SET SESSION TRANSACTION ... READ COMMITTED` 在实测中显示 `CRU`，不是 `CR`；`SET SESSION ... SERIALIZABLE` 虽然可被接受，但实际显示 `RR`，因此驱动拒绝该 DSN 配置，避免静默降级。事务级 `BeginTx` 的 SERIALIZABLE 则仍使用 `SET TRANSACTION ... SERIALIZABLE`。

## TLS/SSL 连接

将 `protocol` 设为 `onsocssl` 即可使用 TLS。驱动在 TCP 连接建立后、发送任何协议数据之前先完成 TLS 握手，登录认证及之后的全部通信都在加密通道中进行。

> **服务端前提**：服务端需要有一个 `onsocssl` 类型的监听别名，并配置好服务端证书。`sqlhosts`、`onconfig`、`sqlhosts.ext` 及证书的准备方法，请参考 GBase 8s 官方的“传输加密 SSL 配置”文档。`onsocssl` 监听通常使用与普通连接不同的端口（常见示例为 9089），而驱动的默认端口仍是 9088，因此使用 TLS 时请在 DSN 中写明端口。

### 常用写法

```text
# 1. 服务端证书由公网 CA 签发：使用系统信任库验证，只需指定 protocol
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl

# 2. 自签名证书或内部 CA：指定根证书（推荐）
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem

# 3. 用 IP 连接，而证书里签的是域名：用 tlsServerName 指定证书中的名字
gbase8s://user:password@10.0.0.5:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem&tlsServerName=db.internal

# 4. 双向认证（mTLS）：再提供客户端证书和私钥
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tlsCA=/etc/gbase/ca.pem&tlsCert=/etc/gbase/client.pem&tlsKey=/etc/gbase/client.key

# 5. 仅用于测试：加密，但不验证服务端身份
gbase8s://user:password@db.example.com:9089/testdb?protocol=onsocssl&tls=skip-verify
```

路径中的空格、非 ASCII 字符及 Windows 路径中的 `\`、`:` 等需要进行 URL 编码（例如 `C:\certs\ca.pem` 写作 `C%3A%5Ccerts%5Cca.pem`）。如果觉得不方便，可以改用下文“在代码中配置”的方式。

### 参数说明

| 参数 | 说明 |
|---|---|
| `protocol` | `onsocssl` 启用 TLS，`onsoctcp` 为明文。不区分大小写。`sqlHostFile` 指向的文件中的协议同样生效。 |
| `tls` | 如何验证服务端，取值见下表。 |
| `tlsCA` | 根证书文件（PEM）。指定后**只信任该文件中的 CA**，不再叠加系统信任库。 |
| `tlsCert` | 客户端证书文件（PEM），仅双向认证使用，必须与 `tlsKey` 成对出现。 |
| `tlsKey` | 客户端私钥文件（PEM），仅双向认证使用。**不能带口令**，见下文。 |
| `tlsServerName` | 校验服务端证书域名及 SNI 所用的名字，默认取连接地址中的主机名。 |

`tls` 的取值：

| 取值 | 含义 |
|---|---|
| 不写 | 启用 TLS 后默认等同于 `true`，即验证服务端证书 |
| `true` / `1` | 验证服务端证书。指定了 `tlsCA` 时只信任该 CA，否则使用系统信任库 |
| `false` / `0` | 不使用 TLS。不能与 `protocol=onsocssl`、`tlsCA` 等同时出现 |
| `skip-verify` | 加密但**不验证**服务端身份，无法防范中间人攻击，仅限测试环境 |
| 其他名字 | 引用通过 `RegisterTLSConfig` 注册的配置 |

### 在代码中配置

DSN 无法表达的需求（指定 TLS 版本或加密套件、私钥带口令、动态证书等），可以用 `RegisterTLSConfig` 注册一个具名配置，然后在 DSN 中通过 `tls=<名字>` 引用：

```go
caPEM, err := os.ReadFile("/etc/gbase/ca.pem")
if err != nil {
	log.Fatal(err)
}
pool := x509.NewCertPool()
pool.AppendCertsFromPEM(caPEM)

// 名字不能是 true、false、1、0、skip-verify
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

使用 `NewConnector` 时可以直接把 `*tls.Config` 放进 `Config.TLSConfig`：

```go
connector, err := gbase8s.NewConnector(&gbase8s.Config{
	User:      "user",
	Passwd:    "password",
	Addr:      "db.example.com:9089",
	DBName:    "testdb",
	Protocol:  "onsocssl",
	TLSConfig: &tls.Config{RootCAs: pool}, // 未设置 ServerName 时，使用 Addr 中的主机名
})
if err != nil {
	log.Fatal(err)
}
db := sql.OpenDB(connector)
```

`Config.TLSConfig` 不能与 `TLS`、`TLSCAFile`、`TLSCertFile`、`TLSKeyFile`、`TLSServerName` 字段同时设置。`FormatDSN` 无法序列化 `Config.TLSConfig`，会将其忽略。

## 默认超时配置

当前文档记录的默认值如下：

| 配置项 | 默认值 | 说明 |
|---|---|---|
| `Timeout` | `6 * time.Second` | 连接超时 |
| `ReadTimeout` | `60 * time.Second` | 网络读取超时 |
| `WriteTimeout` | `30 * time.Second` | 网络写入超时 |

请注意，连接超时、读取超时和写入超时的生效范围不同。读取超时的默认值 60s 主要作为死连接的最终兜底，并非查询执行时限；若业务存在更长的慢查询，建议通过 `QueryContext`/`ExecContext` 传入带截止时间的 Context 进行精确控制，或在 DSN 中调整 `readTimeout`。实际行为还可能受连接阶段、Context 截止时间以及服务器响应情况影响。

## SQL 兼容模式与类型映射

`sqlmode` 决定服务端按哪种方言解释 SQL，取值为 `gbase`（默认）、`oracle`、`mysql`。模式名拼错或不支持时，解析 DSN 阶段直接报错，不会静默按默认模式运行。

同一类型在不同模式下的表现可能不同，常见差异如下：

| 类型或写法 | `gbase` / `oracle` | `mysql` |
|---|---|---|
| `DATETIME` 列 | 写 `DATETIME YEAR TO SECOND` | 只认裸 `DATETIME`，限定写法报错 |
| `INTERVAL DAY TO SECOND` 列 | 支持 | 不支持（建表报 -201） |
| `CLOB` / `CLOB2` / `BSON` / `MONEY` 列 | 支持 | 不支持（建表报 -201） |
| `FLOAT` | 8 字节，类型名 `FLOAT` | 服务端重映射为 4 字节，类型名 `SMALLFLOAT` |
| `TEXT` | 类型名 `TEXT`，扫描为 `[]byte` | 重映射为 `VARCHAR2(65535)`，扫描为 `string` |
| `SERIAL` | 类型名 `SERIAL` | 类型名 `BIGSERIAL` |

`TINYINT`、`MEDIUMINT`、`BIT`、`BIGINT UNSIGNED` 一般配合 `mysql` 模式使用，驱动在客户端校验取值范围，越界直接报错，不截断也不静默转换。

需要跨模式书写的日期时间字面量，建议使用 `EXTEND('2026-01-01 00:00:00', YEAR TO SECOND)`，各模式均可参与时间运算。

## 错误处理

服务端错误码可通过 `ServerErrorCode` 沿错误链取出：

```go
if code, ok := gbase8s.ServerErrorCode(err); ok {
	log.Printf("database error code: %d", code)
}
```

- 错误链保持完整，可同时使用 `errors.Is` 和 `errors.As` 判断标准错误与驱动错误。
- 请求尚未发出时连接失败，驱动返回 `driver.ErrBadConn`，由 `database/sql` 换连接自动重试。请求已发出后才发生的断连或失步错误不会包装成 `driver.ErrBadConn`，以免 `INSERT`、`UPDATE` 被重放执行两次；此时驱动作废该连接并返回真实原因，是否重试由应用决定。
- 空字符串或纯空格字符串绑定到日期时间列会直接返回参数错误，不会被静默转为 `NULL`；需要写入 `NULL` 请显式传 `nil`。

## 连接池与资源管理

驱动通过 Go 标准库 `database/sql` 提供的数据库句柄使用连接池。

建议：

- 在应用生命周期内复用 `*sql.DB`，避免为每个查询反复创建数据库句柄。
- 不再使用数据库句柄时调用 `Close`。
- 根据应用负载合理配置连接池。
- 在适当的操作中使用 Context 和截止时间，避免请求无限期等待。
- 对生产环境中的连接数、超时及错误处理进行实际测试。

## 故障排查

连接失败时，建议依次检查：

1. GBase8s 服务是否正常运行。
2. 客户端到数据库服务器的网络是否可达。
3. 主机、端口、数据库名、用户名和密码是否正确。
4. `GBASEDBTSERVER`、`PROTOCOL`、`sqlHostFile` 等配置是否符合当前环境要求。
5. SQL 模式、数据库区域设置及客户端区域设置是否匹配。
6. 连接超时、读取超时及写入超时是否符合实际网络环境。
7. 如需进一步定位问题，可在确认敏感信息已妥善处理后，使用 `wireTrace` 等调试能力。
8. 需要按错误码查阅文档时，使用 `gbase8s.ServerErrorCode(err)` 取出服务端错误码；返回错误的具体文案可能随版本调整，不要用于分支判断。

排查过程中不要在公开日志、工单或代码仓库中暴露数据库密码及其他敏感连接信息。

## 文档

- [许可证（LICENSE）](./LICENSE)
- [法律声明（NOTICE）](./NOTICE)

## 技术支持

如需了解 GBase8s 产品或获取相关技术支持，请访问：

[GBase 官方社区](https://www.gbase.cn/community)

## 许可证与商业授权

本项目采用 **Restricted Source License (GRSL)**。

源码和编译版本可以公开获取，但这不代表用户可以不受限制地使用、修改、分发或商业部署本软件。

使用者必须遵守 [LICENSE](./LICENSE) 中的具体条款。生产环境使用资格、商业用途、修改版本发布以及随其他软件分发等行为，均受该许可证约束；未经许可的行为可能需要事先取得书面授权。

商业授权咨询：

- 邮箱：info@gbase.cn
- 网站：[GBase 联系我们](https://www.gbase.cn/about-us/contact)

---

Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase).

[官方网站](https://www.gbase.cn)