// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package gbase8s

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
)

const (
	protocolPlain = "onsoctcp"
	protocolTLS   = "onsocssl"

	tlsModeSkipVerify = "skip-verify"
)

// tls 参数的保留字，不能用作 RegisterTLSConfig 的名字。
var reservedTLSNames = map[string]struct{}{
	"":                {},
	"true":            {},
	"false":           {},
	"1":               {},
	"0":               {},
	tlsModeSkipVerify: {},
}

var tlsRegistry = struct {
	sync.RWMutex
	m map[string]*tls.Config
}{m: make(map[string]*tls.Config)}

// RegisterTLSConfig 注册一个具名的 TLS 配置，之后可在 DSN 中用 tls=<name> 引用。
// true、false、1、0、skip-verify 为保留字，不能作为名字。
func RegisterTLSConfig(name string, cfg *tls.Config) error {
	if cfg == nil {
		return fmt.Errorf("gbase8s: RegisterTLSConfig %q: config must not be nil", name)
	}
	if _, reserved := reservedTLSNames[strings.ToLower(strings.TrimSpace(name))]; reserved {
		return fmt.Errorf("gbase8s: RegisterTLSConfig: name %q is reserved or empty", name)
	}

	tlsRegistry.Lock()
	tlsRegistry.m[name] = cfg.Clone()
	tlsRegistry.Unlock()
	return nil
}

func DeregisterTLSConfig(name string) {
	tlsRegistry.Lock()
	delete(tlsRegistry.m, name)
	tlsRegistry.Unlock()
}

func getRegisteredTLSConfig(name string) (*tls.Config, bool) {
	tlsRegistry.RLock()
	defer tlsRegistry.RUnlock()
	c, ok := tlsRegistry.m[name]
	if !ok {
		return nil, false
	}
	return c.Clone(), true
}

func tlsParamErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidDSNParam, fmt.Sprintf(format, args...))
}

func (cfg *Config) effectiveTLSConfig() *tls.Config {
	if cfg.tlsCfg != nil {
		return cfg.tlsCfg
	}
	return cfg.TLSConfig
}

// resolveTLS 根据 protocol 与 tls/tlsCA/tlsCert/tlsKey/tlsServerName 决定是否启用 TLS，结果保存在 cfg.tlsCfg。
func (cfg *Config) resolveTLS() error {
	cfg.tlsCfg = nil

	proto := strings.ToLower(strings.TrimSpace(cfg.Protocol))
	mode := strings.TrimSpace(cfg.TLS)
	lmode := strings.ToLower(mode)
	hasFiles := cfg.TLSCAFile != "" || cfg.TLSCertFile != "" || cfg.TLSKeyFile != ""
	off := lmode == "false" || lmode == "0"

	// 调用方通过 NewConnector 直接给了 *tls.Config：原样使用，不允许再叠加 DSN 风格的参数
	if cfg.TLSConfig != nil {
		if mode != "" || hasFiles || cfg.TLSServerName != "" {
			return tlsParamErr("Config.TLSConfig cannot be combined with tls/tlsCA/tlsCert/tlsKey/tlsServerName")
		}
		if proto == protocolPlain {
			return tlsParamErr("protocol=%s is plaintext but Config.TLSConfig is set", cfg.Protocol)
		}
		tc := cfg.TLSConfig.Clone()
		if tc.ServerName == "" && !tc.InsecureSkipVerify {
			if tc.ServerName = hostFromAddr(cfg.Addr); tc.ServerName == "" {
				return tlsParamErr("cannot determine server name for certificate verification, set ServerName in Config.TLSConfig")
			}
		}
		cfg.tlsCfg = tc
		return nil
	}

	if off {
		if proto == protocolTLS || hasFiles || cfg.TLSServerName != "" {
			return tlsParamErr("tls=%s conflicts with protocol=%s / tlsCA / tlsCert / tlsKey / tlsServerName", mode, cfg.Protocol)
		}
		return nil
	}

	wantTLS := proto == protocolTLS || hasFiles || mode != ""
	if !wantTLS {
		if cfg.TLSServerName != "" {
			return tlsParamErr("tlsServerName requires TLS (protocol=onsocssl or tls=...)")
		}
		return nil // 普通明文连接，与以往行为一致
	}
	if proto == protocolPlain {
		return tlsParamErr("protocol=%s is plaintext, but TLS was requested by tls/tlsCA/tlsCert/tlsKey; use protocol=onsocssl", cfg.Protocol)
	}

	var (
		tc  *tls.Config
		err error
	)
	switch lmode {
	case "", "true", "1":
		tc, err = cfg.buildVerifyTLS()
		if err != nil {
			return err
		}
	case tlsModeSkipVerify:
		if hasFiles {
			return tlsParamErr("tls=skip-verify does not verify anything, tlsCA/tlsCert/tlsKey would be ignored")
		}
		tc = &tls.Config{InsecureSkipVerify: true}
	default:
		if hasFiles {
			return tlsParamErr("tls=%s refers to a registered config, tlsCA/tlsCert/tlsKey cannot be combined with it", mode)
		}
		reg, ok := getRegisteredTLSConfig(mode)
		if !ok {
			return tlsParamErr("unknown tls config %q (use true, skip-verify or register it with RegisterTLSConfig)", mode)
		}
		tc = reg
	}

	switch {
	case cfg.TLSServerName != "":
		tc.ServerName = cfg.TLSServerName
	case tc.ServerName == "":
		tc.ServerName = hostFromAddr(cfg.Addr)
	}
	if tc.ServerName == "" && !tc.InsecureSkipVerify {
		return tlsParamErr("cannot determine server name for certificate verification, set tlsServerName")
	}

	cfg.tlsCfg = tc
	return nil
}

func (cfg *Config) buildVerifyTLS() (*tls.Config, error) {
	tc := &tls.Config{} // MinVersion 沿用 Go 的默认值，随 Go 版本演进

	if cfg.TLSCAFile != "" {
		caPEM, err := os.ReadFile(cfg.TLSCAFile)
		if err != nil {
			return nil, tlsParamErr("read tlsCA %q failed: %v", cfg.TLSCAFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, tlsParamErr("tlsCA %q contains no valid PEM certificate", cfg.TLSCAFile)
		}
		tc.RootCAs = pool
	}

	if cfg.TLSCertFile != "" || cfg.TLSKeyFile != "" {
		if cfg.TLSCertFile == "" || cfg.TLSKeyFile == "" {
			return nil, tlsParamErr("tlsCert and tlsKey must be set together")
		}
		cert, err := loadClientKeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return nil, err
		}
		tc.Certificates = []tls.Certificate{cert}
	}
	return tc, nil
}

func loadClientKeyPair(certFile, keyFile string) (tls.Certificate, error) {
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		return tls.Certificate{}, tlsParamErr("read tlsCert %q failed: %v", certFile, err)
	}
	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		return tls.Certificate{}, tlsParamErr("read tlsKey %q failed: %v", keyFile, err)
	}
	// crypto/tls 无法解析带口令的私钥。口令不应出现在 DSN 里（DSN 会被日志、FormatDSN 带出去），
	// 因此这里直接给出明确指引，而不是抛出一个晦涩的 parse 错误。
	if isEncryptedPEMKey(keyPEM) {
		return tls.Certificate{}, tlsParamErr("tlsKey %q is passphrase-protected, which a DSN cannot carry; "+
			"decrypt it first, or load it in code and use RegisterTLSConfig", keyFile)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, tlsParamErr("load client key pair (%q, %q) failed: %v", certFile, keyFile, err)
	}
	return cert, nil
}

func isEncryptedPEMKey(keyPEM []byte) bool {
	rest := keyPEM
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			return false
		}
		if b.Type == "ENCRYPTED PRIVATE KEY" { // PKCS#8 加密
			return true
		}
		if _, ok := b.Headers["DEK-Info"]; ok { // 传统 PEM 加密（RFC 1421）
			return true
		}
		if strings.Contains(b.Headers["Proc-Type"], "ENCRYPTED") {
			return true
		}
	}
}

func hostFromAddr(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}
