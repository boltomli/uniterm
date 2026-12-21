// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"bufio"
	"crypto/tls"
	"database/sql"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSqlmode = "gbase"
	defaultPort    = "9088"
)

type Config struct {
	User         string
	Passwd       string
	Addr         string // ip:port
	SqlHostFile  string
	DBName       string
	Params       map[string]string
	Timeout      time.Duration // Dial timeout
	ReadTimeout  time.Duration // I/O read timeout
	WriteTimeout time.Duration // I/O write timeout

	Sqlmode        string
	Protocol       string // onsocssl 或 onsoctcp
	GbasedbtServer string
	LockModeWait   int
	Isolation      sql.IsolationLevel

	// FetchBufSize 是单次 fetch（SQ_NFETCH）请求的字节预算下限，0 表示沿用
	FetchBufSize int

	// boolean fields
	ParseTime bool
	WireTrace bool
	Loc       *time.Location

	// ---- TLS（protocol=onsocssl）----
	// 以下 5 项对应 DSN 的 tls / tlsCA / tlsCert / tlsKey / tlsServerName 参数，
	TLS           string // TLS 取值：空（未指定）、false、true、skip-verify，或 RegisterTLSConfig 注册的名字。
	TLSCAFile     string // 根证书（PEM），用于验证服务端；指定后只信任该文件中的 CA
	TLSCertFile   string // 客户端证书（PEM），仅 mTLS 使用，须与 TLSKeyFile 成对出现
	TLSKeyFile    string // 客户端私钥（PEM，不能带口令），仅 mTLS 使用
	TLSServerName string // 证书域名校验与 SNI 使用的名字，默认取 Addr 中的主机名

	// TLSConfig 由代码直接提供完整的 *tls.Config，
	TLSConfig *tls.Config

	tlsCfg *tls.Config // resolveTLS 从 DSN 风格参数构建出的结果；nil 表示明文
}

func NewConfig() *Config {
	cfg := &Config{
		Sqlmode:      defaultSqlmode,
		Params:       make(map[string]string),
		Timeout:      6 * time.Second,
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 30 * time.Second,
		ParseTime:    true,
		Loc:          time.UTC,
	}
	return cfg
}

func parseDSN(dsn string) (cfg *Config, err error) {
	if dsn == "" {
		return nil, fmt.Errorf("%w: string cannot be empty", ErrInvalidDSN)
	}
	cfg = NewConfig()
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("%w: parse URL failed: %v", ErrInvalidDSN, err)
	}

	if u.User != nil {
		cfg.User = u.User.Username()
		if pass, set := u.User.Password(); set {
			cfg.Passwd = pass
		}
	}

	cfg.DBName = strings.TrimPrefix(u.Path, "/")

	if u.RawQuery != "" {
		if err := parseParams(cfg, u.RawQuery); err != nil {
			return nil, err
		}
	}

	// isolation 与 sqlmode 的组合在解析阶段校验（参数顺序无关）
	if cfg.Isolation != sql.LevelDefault {
		if _, err := sessionStatement(sqlModeOf(cfg.Sqlmode), cfg.Isolation); err != nil {
			return nil, fmt.Errorf("%w: 'isolation' %q: %v", ErrInvalidDSNParam, IsolationName(cfg.Isolation), err)
		}
	}

	if cfg.SqlHostFile != "" {
		servername, protocol, host, port, err := parseSQLHostFile(cfg.SqlHostFile)
		if err != nil {
			return nil, err
		}
		cfg.GbasedbtServer = servername
		cfg.Protocol = protocol
		cfg.Addr = net.JoinHostPort(host, port)
	} else if u.Host != "" {
		host, port := u.Hostname(), u.Port()
		if port == "" {
			port = defaultPort
		}
		cfg.Addr = net.JoinHostPort(host, port)
	}
	if cfg.Addr == "" {
		return nil, fmt.Errorf("%w: missing target address (host:port or SQLHOST file)", ErrInvalidDSN)
	}
	// 必须在 Addr 确定之后：TLS 的 ServerName 默认取自 Addr，protocol 也可能来自 sqlhosts 文件
	if err = cfg.resolveTLS(); err != nil {
		return nil, err
	}
	return
}

func parseParams(cfg *Config, params string) (err error) {
	for _, v := range strings.Split(params, "&") {
		key, value, found := strings.Cut(v, "=")
		if !found {
			continue
		}

		// key为了兼容 不区分大小写
		lowKey := strings.ToLower(key)
		switch lowKey {
		case "sqlmode":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'sqlmode' failed: %v", ErrInvalidDSNParam, err)
			}
			// 解析期归一大小写并校验白名单：拼错的、不支持的模式直接报错，
			// 不留到连接后静默按服务端默认模式运行
			name = strings.ToLower(name)
			if name != "" {
				if _, ok := validSqlMode[name]; !ok {
					return fmt.Errorf("%w: invalid sqlmode %q", ErrInvalidDSNParam, name)
				}
			}
			cfg.Sqlmode = name
			cfg.Params["GBASE_DBACCESS_RUN_MODE"] = name // export GBASE_DBACCESS_RUN_MODE=mysql
		case "isolation":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'isolation' failed: %v", ErrInvalidDSNParam, err)
			}
			lv, err := parseIsolation(name)
			if err != nil {
				return fmt.Errorf("%w: invalid 'isolation' value %q: %v", ErrInvalidDSNParam, name, err)
			}
			cfg.Isolation = lv
		case "protocol":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'protocol' failed: %v", ErrInvalidDSNParam, err)
			}
			cfg.Protocol = name
		case "tls", "tlsca", "tlscert", "tlskey", "tlsservername":
			// 必须显式处理：否则会落入 default 分支，被当作环境变量发往服务端
			val, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape '%s' failed: %v", ErrInvalidDSNParam, lowKey, err)
			}
			switch lowKey {
			case "tls":
				cfg.TLS = val
			case "tlsca":
				cfg.TLSCAFile = val
			case "tlscert":
				cfg.TLSCertFile = val
			case "tlskey":
				cfg.TLSKeyFile = val
			case "tlsservername":
				cfg.TLSServerName = val
			}
		case "gbasedbtserver":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'gbasedbtserver' failed: %v", ErrInvalidDSNParam, err)
			}
			cfg.GbasedbtServer = name
		case "sqlhostfile":
			hostFile, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'sqlhostfile' failed: %v", ErrInvalidDSNParam, err)
			}
			cfg.SqlHostFile = hostFile
		case "parsetime":
			var isBool bool
			cfg.ParseTime, isBool = readBool(value)
			if !isBool {
				return fmt.Errorf("%w: invalid 'parseTime' value %q (expected true/false/1/0)", ErrInvalidDSNParam, value)
			}
		case "loc":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'loc' failed: %v", ErrInvalidDSNParam, err)
			}
			loc, err := time.LoadLocation(name)
			if err != nil {
				return fmt.Errorf("invalid loc %q: %w", name, err)
			}
			cfg.Loc = loc
		case "timeout":
			cfg.Timeout, err = time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("%w: invalid 'timeout' duration %q: %v", ErrInvalidDSNParam, value, err)
			}
		case "readtimeout":
			cfg.ReadTimeout, err = time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("%w: invalid 'readTimeout' duration %q: %v", ErrInvalidDSNParam, value, err)
			}
		case "writetimeout":
			cfg.WriteTimeout, err = time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("%w: invalid 'writeTimeout' duration %q: %v", ErrInvalidDSNParam, value, err)
			}
		case "wiretrace":
			var isBool bool
			cfg.WireTrace, isBool = readBool(value)
			if !isBool {
				return fmt.Errorf("%w: invalid 'wiretrace' value %q (expected true/false/1/0)", ErrInvalidDSNParam, value)
			}
		case "lockmodewait":
			lockdecoded, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape 'lockModeWait' failed: %v", ErrInvalidDSNParam, err)
			}
			cfg.LockModeWait, err = strconv.Atoi(lockdecoded)
			if err != nil {
				return fmt.Errorf("%w: invalid 'lockModeWait' integer %q: %v", ErrInvalidDSNParam, value, err)
			}
		case "fetchbufsize":
			num, err := strconv.ParseUint(value, 10, 31)
			if err != nil {
				return fmt.Errorf("%w: invalid 'fetchBufSize' %q (expect a non-negative byte count)", ErrInvalidDSNParam, value)
			}
			cfg.FetchBufSize = int(num)
		default: // 环境变量 默认大写
			val, err := url.QueryUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: unescape custom parameter %q failed: %v", ErrInvalidDSNParam, key, err)
			}
			key = strings.ToUpper(key)
			cfg.Params[key] = val
		}
	}
	return
}

func (cfg *Config) Clone() *Config {
	cp := *cfg
	if cfg.TLSConfig != nil {
		cp.TLSConfig = cfg.TLSConfig.Clone()
	}
	if cfg.tlsCfg != nil {
		cp.tlsCfg = cfg.tlsCfg.Clone()
	}
	if cfg.Params != nil {
		cp.Params = make(map[string]string, len(cfg.Params))
		for k, v := range cfg.Params {
			cp.Params[k] = v
		}
	}
	return &cp
}

func (cfg *Config) FormatDSN() string {
	var sb strings.Builder
	sb.WriteString("gbase8s://")
	if cfg.User != "" {
		if cfg.Passwd != "" {
			sb.WriteString(url.UserPassword(cfg.User, cfg.Passwd).String())
		} else {
			sb.WriteString(url.User(cfg.User).String())
		}
		sb.WriteString("@")
	}

	if cfg.Addr != "" {
		sb.WriteString(cfg.Addr)
	}

	sb.WriteString("/")
	sb.WriteString(url.PathEscape(cfg.DBName))

	params := make([]string, 0)
	// Params 先按 key 排序输出，保证同一 Config 多次 FormatDSN 结果确定；
	// 其中与专用参数同名（不区分大小写）的 key 以 Params 为准——现状是
	// 专用项在前、Params 项在后，重解析时后写的覆盖前写的，去重后
	// 解析结果不变，但同一个 key 不再出现两次。
	paramKeys := make([]string, 0, len(cfg.Params))
	for k := range cfg.Params {
		paramKeys = append(paramKeys, k)
	}
	sort.Strings(paramKeys)
	shadowed := make(map[string]bool, len(paramKeys))
	for _, k := range paramKeys {
		shadowed[strings.ToLower(k)] = true
	}

	if !shadowed["parsetime"] {
		params = append(params, fmt.Sprintf("parseTime=%t", cfg.ParseTime))
	}
	if cfg.Loc != nil && !shadowed["loc"] {
		params = append(params, "loc="+url.QueryEscape(cfg.Loc.String()))
	}
	if !shadowed["timeout"] {
		params = append(params, "timeout="+cfg.Timeout.String())
	}
	if !shadowed["readtimeout"] {
		params = append(params, "readTimeout="+cfg.ReadTimeout.String())
	}
	if !shadowed["writetimeout"] {
		params = append(params, "writeTimeout="+cfg.WriteTimeout.String())
	}
	if !shadowed["wiretrace"] {
		params = append(params, fmt.Sprintf("wiretrace=%t", cfg.WireTrace))
	}
	if len(cfg.Sqlmode) > 0 && !shadowed["sqlmode"] {
		params = append(params, "sqlmode="+url.QueryEscape(cfg.Sqlmode))
	}
	if cfg.Isolation != sql.LevelDefault && !shadowed["isolation"] {
		params = append(params, "isolation="+url.QueryEscape(IsolationName(cfg.Isolation)))
	}
	if len(cfg.Protocol) > 0 && !shadowed["protocol"] {
		params = append(params, "protocol="+url.QueryEscape(cfg.Protocol))
	}
	if len(cfg.GbasedbtServer) > 0 && !shadowed["gbasedbtserver"] {
		params = append(params, "gbasedbtServer="+url.QueryEscape(cfg.GbasedbtServer))
	}
	if cfg.SqlHostFile != "" && !shadowed["sqlhostfile"] {
		params = append(params, "sqlhostfile="+url.QueryEscape(cfg.SqlHostFile))
	}
	// TLS 相关参数只在设置过时输出，默认（明文）DSN 保持不变。
	// 直接提供的 Config.TLSConfig 无法序列化，这里不输出。
	if cfg.TLS != "" && !shadowed["tls"] {
		params = append(params, "tls="+url.QueryEscape(cfg.TLS))
	}
	if cfg.TLSCAFile != "" && !shadowed["tlsca"] {
		params = append(params, "tlsCA="+url.QueryEscape(cfg.TLSCAFile))
	}
	if cfg.TLSCertFile != "" && !shadowed["tlscert"] {
		params = append(params, "tlsCert="+url.QueryEscape(cfg.TLSCertFile))
	}
	if cfg.TLSKeyFile != "" && !shadowed["tlskey"] {
		params = append(params, "tlsKey="+url.QueryEscape(cfg.TLSKeyFile))
	}
	if cfg.TLSServerName != "" && !shadowed["tlsservername"] {
		params = append(params, "tlsServerName="+url.QueryEscape(cfg.TLSServerName))
	}
	for _, k := range paramKeys {
		params = append(params, fmt.Sprintf("%s=%s", k, url.QueryEscape(cfg.Params[k])))
	}
	if cfg.LockModeWait > 0 && !shadowed["lockmodewait"] {
		params = append(params, fmt.Sprintf("lockModeWait=%d", cfg.LockModeWait))
	}
	// 0 是“未配置”，写出去会让默认 DSN 变长且无信息量，跟随 lockModeWait 的做法省略
	if cfg.FetchBufSize > 0 && !shadowed["fetchbufsize"] {
		params = append(params, fmt.Sprintf("fetchBufSize=%d", cfg.FetchBufSize))
	}
	if len(params) > 0 {
		sb.WriteString("?")
		sb.WriteString(strings.Join(params, "&"))
	}
	return sb.String()
}

func parseSQLHostFile(filepath string) (sername, protocol, host, port string, err error) {
	file, err := os.Open(filepath)
	if err != nil {
		err = fmt.Errorf("%w: open file %q failed: %v", ErrInvalidSQLHost, filepath, err)
		return
	}
	defer file.Close()
	return parseSQLHost(file)
}

func parseSQLHost(r io.Reader) (sername, protocol, host, port string, err error) {
	scanner := bufio.NewScanner(r)
	// gbaseserver onsoctcp 127.0.0.1 9089
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 4 {
			return parts[0], parts[1], parts[2], parts[3], nil
		}
	}

	err = scanner.Err()
	if err != nil {
		err = fmt.Errorf("%w: read file failed: %v", ErrInvalidSQLHost, err)
	} else {
		err = fmt.Errorf("%w: no valid host and port configuration found", ErrInvalidSQLHost)
	}
	return
}

func readBool(input string) (value bool, valid bool) {
	switch input {
	case "1", "true", "TRUE", "True":
		return true, true
	case "0", "false", "FALSE", "False":
		return false, true
	}
	return
}
