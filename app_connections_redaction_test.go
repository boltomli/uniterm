package main

// Regression tests for the LoadConnections secret redaction (security.md,
// "LoadConnections sends every decrypted secret to the webview"):
//   - the bulk list ships no plaintext and no enc:v1 ciphertext, only flags;
//   - a load→edit→save round-trip keeps stored secrets ("leave blank to
//     keep");
//   - secrets still resolve Go-side by connection ID (fillStoredSecrets for
//     CreateSession/TestConnection, ResolveConnectionSecret for the few
//     renderer features that need the plaintext).

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// newRedactionTestApp wires an App with an encrypted connection store seeded
// with one connection per secret-bearing auth flavour.
func newRedactionTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	cs := credentials.New(dir, newCredTestKeychain())
	key, err := randomKey32()
	if err != nil {
		t.Fatalf("randomKey32: %v", err)
	}
	cs.SetKey(key)
	conn, err := store.NewConnectionStore(dir)
	if err != nil {
		t.Fatalf("NewConnectionStore: %v", err)
	}
	conn.SetPasswordStore(cs)
	return &App{dataDir: dir, credentialStore: cs, connectionStore: conn}
}

func seedConnections(t *testing.T, a *App, conns []session.ConnectionConfig) {
	t.Helper()
	if err := a.connectionStore.Save(session.ConnectionStoreData{
		Groups:      []session.ConnectionGroup{{ID: "g1", Name: "prod"}},
		Connections: conns,
	}); err != nil {
		t.Fatalf("seed Save: %v", err)
	}
}

func TestLoadConnectionsRedactsSecrets(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{
		{ID: "c-pw", Name: "pw", Type: "ssh", Host: "h1", Port: 22, User: "u", AuthType: "password", Password: "pw-secret"},
		{ID: "c-key", Name: "key", Type: "ssh", Host: "h2", Port: 22, User: "u", AuthType: "keyText", KeyContent: "-----BEGIN key-----", Password: "passphrase-secret"},
		{ID: "c-tun", Name: "tun", Type: "ssh", Host: "h3", Port: 22, User: "u", AuthType: "password", Password: "x", TunnelSSHPassword: "tunnel-secret"},
		{ID: "c-k8s", Name: "k8s", Type: "k8s", AuthType: "password", K8sConfigInline: "apiVersion: v1\nkind: Secret", K8sNamespace: "default"},
		{ID: "c-sen", Name: "redis", Type: "database", DBType: "redis", AuthType: "password", SentinelPassword: "sentinel-secret"},
	})

	out, err := a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}

	// The wire payload must carry neither plaintext secrets nor ciphertext.
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, secret := range []string{
		"pw-secret", "passphrase-secret", "tunnel-secret", "sentinel-secret",
		"apiVersion: v1", "enc:v1:", "BEGIN key",
	} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("LoadConnections payload leaked %q: %s", secret, raw)
		}
	}

	byID := map[string]RedactedConnection{}
	for _, c := range out.Connections {
		byID[c.ID] = c
	}
	if len(out.Groups) != 1 || out.Groups[0].ID != "g1" {
		t.Fatalf("groups not preserved: %+v", out.Groups)
	}

	cases := []struct {
		id                                      string
		hasPassword, hasKey, hasTunnel, hasSent bool
		hasSentinel, hasK8s                     bool
	}{
		{id: "c-pw", hasPassword: true},
		{id: "c-key", hasPassword: true, hasKey: true},
		{id: "c-tun", hasPassword: true, hasTunnel: true},
		{id: "c-k8s", hasK8s: true},
		{id: "c-sen", hasSentinel: true},
	}
	for _, tc := range cases {
		c, ok := byID[tc.id]
		if !ok {
			t.Fatalf("connection %s missing from output", tc.id)
		}
		if c.Password != "" || c.KeyContent != "" || c.TunnelSSHPassword != "" ||
			c.SentinelPassword != "" || c.K8sConfigInline != "" {
			t.Fatalf("%s: secret field not blanked: %+v", tc.id, c.ConnectionConfig)
		}
		if c.HasPassword != tc.hasPassword || c.HasKeyContent != tc.hasKey ||
			c.HasTunnelSSHPassword != tc.hasTunnel || c.HasSentinelPassword != tc.hasSentinel ||
			c.HasK8sConfigInline != tc.hasK8s {
			t.Fatalf("%s: wrong flags: pw=%v key=%v tun=%v sen=%v k8s=%v", tc.id,
				c.HasPassword, c.HasKeyContent, c.HasTunnelSSHPassword, c.HasSentinelPassword, c.HasK8sConfigInline)
		}
	}
	// Non-secret fields stay intact for the UI.
	if byID["c-pw"].Host != "h1" || byID["c-pw"].User != "u" || byID["c-k8s"].K8sNamespace != "default" {
		t.Fatalf("non-secret fields damaged: %+v %+v", byID["c-pw"], byID["c-k8s"])
	}
}

func TestSaveConnectionsKeepsRedactedSecrets(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{
		{ID: "c-pw", Name: "pw", Type: "ssh", Host: "h1", Port: 22, User: "u", AuthType: "password", Password: "keep-me"},
		{ID: "c-key", Name: "key", Type: "ssh", Host: "h2", Port: 22, User: "u", AuthType: "keyText", KeyContent: "keep-key-text", Password: "keep-passphrase"},
		{ID: "c-k8s", Name: "k8s", Type: "k8s", AuthType: "password", K8sConfigInline: "keep-kubeconfig"},
	})

	loaded, err := a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}
	// Simulate the frontend edit: rename one connection, blank secrets stay
	// blank with their flags (leave-blank-to-keep).
	for i := range loaded.Connections {
		loaded.Connections[i].Name = loaded.Connections[i].Name + "-renamed"
	}
	// And change one password on purpose.
	for i := range loaded.Connections {
		if loaded.Connections[i].ID == "c-pw" {
			loaded.Connections[i].Password = "rotated"
		}
	}
	if err := a.SaveConnections(loaded); err != nil {
		t.Fatalf("SaveConnections: %v", err)
	}

	stored, err := a.connectionStore.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	byID := map[string]session.ConnectionConfig{}
	for _, c := range stored.Connections {
		byID[c.ID] = c
	}
	if byID["c-pw"].Password != "rotated" {
		t.Fatalf("explicit new password not saved: %q", byID["c-pw"].Password)
	}
	if byID["c-key"].KeyContent != "keep-key-text" || byID["c-key"].Password != "keep-passphrase" {
		t.Fatalf("blanked keyText secrets wiped: %+v", byID["c-key"])
	}
	if byID["c-k8s"].K8sConfigInline != "keep-kubeconfig" {
		t.Fatalf("blanked kubeconfig wiped: %q", byID["c-k8s"].K8sConfigInline)
	}
	if byID["c-pw"].Name != "pw-renamed" {
		t.Fatalf("rename lost: %q", byID["c-pw"].Name)
	}

	// CreateSession's credential path still resolves after redaction: the
	// store cache (filled by populatePasswords during Load) serves
	// EnsurePassword, and the inline "keep-me" password round-tripped.
	if pw, err := a.connectionStore.EnsurePassword("c-pw"); err != nil || pw != "rotated" {
		t.Fatalf("EnsurePassword after round-trip = %q, %v; want rotated", pw, err)
	}
	// Key-text secrets are not in the password cache (password auth only);
	// CreateSession/TestConnection get them through fillStoredSecrets.
	cfg := session.ConnectionConfig{ID: "c-key", AuthType: "keyText"}
	a.fillStoredSecrets(&cfg)
	if cfg.Password != "keep-passphrase" || cfg.KeyContent != "keep-key-text" {
		t.Fatalf("fillStoredSecrets after round-trip = %q / %q", cfg.Password, cfg.KeyContent)
	}
}

func TestResolveConnectionSecret(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{
		{ID: "c1", Name: "one", Type: "ssh", Host: "h", Port: 22, User: "u", AuthType: "password", Password: "p1", TunnelSSHPassword: "t1"},
	})

	sec, err := a.ResolveConnectionSecret("c1")
	if err != nil {
		t.Fatalf("ResolveConnectionSecret: %v", err)
	}
	if sec.Password != "p1" || sec.TunnelSSHPassword != "t1" {
		t.Fatalf("wrong secret: %+v", sec)
	}
	if _, err := a.ResolveConnectionSecret("missing"); err == nil {
		t.Fatal("ResolveConnectionSecret(missing) should error")
	}
}

func TestFillStoredSecrets(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{
		{ID: "c-pw", Name: "pw", Type: "ssh", Host: "h", Port: 22, User: "u", AuthType: "password", Password: "login-pw"},
		{ID: "c-key", Name: "key", Type: "ssh", Host: "h", Port: 22, User: "u", AuthType: "key", Password: "key-passphrase"},
		{ID: "c-keytext", Name: "keytext", Type: "ssh", Host: "h", Port: 22, User: "u", AuthType: "keyText", KeyContent: "pem-inline", Password: "key-passphrase"},
		{ID: "c-sen", Name: "redis", Type: "database", DBType: "redis", AuthType: "password", Password: "login-pw", SentinelPassword: "sen-pw"},
		{ID: "c-api", Name: "es", Type: "elasticsearch", AuthType: "apikey", Password: "es-api-key"},
	})

	cases := []struct {
		name   string
		in     session.ConnectionConfig
		expect func(t *testing.T, c session.ConnectionConfig)
	}{
		{
			name: "password auth resolves login password",
			in:   session.ConnectionConfig{ID: "c-pw", AuthType: "password"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "login-pw" {
					t.Fatalf("Password = %q", c.Password)
				}
			},
		},
		{
			name: "inline password wins over stored",
			in:   session.ConnectionConfig{ID: "c-pw", AuthType: "password", Password: "from-dialog"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "from-dialog" {
					t.Fatalf("inline password overwritten: %q", c.Password)
				}
			},
		},
		{
			name: "key auth resolves the key passphrase, never the login-password cache",
			in:   session.ConnectionConfig{ID: "c-key", AuthType: "key"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "key-passphrase" {
					t.Fatalf("passphrase = %q", c.Password)
				}
			},
		},
		{
			name: "keyText resolves passphrase and inline key",
			in:   session.ConnectionConfig{ID: "c-keytext", AuthType: "keyText"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "key-passphrase" || c.KeyContent != "pem-inline" {
					t.Fatalf("keyText secrets = %q / %q", c.Password, c.KeyContent)
				}
			},
		},
		{
			name: "sentinel secret resolves for redis",
			in:   session.ConnectionConfig{ID: "c-sen", AuthType: "password"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.SentinelPassword != "sen-pw" {
					t.Fatalf("SentinelPassword = %q", c.SentinelPassword)
				}
			},
		},
		{
			name: "apikey resolves the stored API key",
			in:   session.ConnectionConfig{ID: "c-api", AuthType: "apikey"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "es-api-key" {
					t.Fatalf("Password = %q", c.Password)
				}
			},
		},
		{
			name: "auth-mode switch never transfers the old mode's secret",
			in:   session.ConnectionConfig{ID: "c-api", AuthType: "password"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "" {
					t.Fatalf("apikey secret leaked into password auth: %q", c.Password)
				}
			},
		},
		{
			name: "unknown id leaves config untouched",
			in:   session.ConnectionConfig{ID: "nope", AuthType: "password"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "" {
					t.Fatalf("Password = %q", c.Password)
				}
			},
		},
		{
			name: "empty id is a no-op",
			in:   session.ConnectionConfig{AuthType: "password"},
			expect: func(t *testing.T, c session.ConnectionConfig) {
				if c.Password != "" {
					t.Fatalf("Password = %q", c.Password)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.in
			a.fillStoredSecrets(&cfg)
			tc.expect(t, cfg)
		})
	}
}

// TestSessionStartResolvesRedactedSecrets: terminal session types (ssh,
// local, telnet, mosh, serial) dial from SessionStart with a FRESH config
// that the webview rebuilt from the REDACTED connection list — CreateSession's
// fill only covered its own discarded copy. Without a fill in SessionStart a
// saved-list connect / tab restore / reconnect reaches the SSH handshake with
// an empty password and prompts in the terminal for a secret that is already
// stored (reported as "SSH 连接保存的密码无用"); the old EnsurePassword
// fallback there was removed with the password cache (19747633).
func TestSessionStartResolvesRedactedSecrets(t *testing.T) {
	a := newRedactionTestApp(t)
	a.sessionManager = session.NewSessionManager()
	seedConnections(t, a, []session.ConnectionConfig{
		{ID: "c-pw", Name: "pw", Type: "ssh", Host: "127.0.0.1", Port: 1, User: "u", AuthType: "password", Password: "pw-secret"},
	})

	s, err := a.sessionManager.Create("ssh", session.ConnectionConfig{Type: "ssh"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// The config as the webview holds it for the saved connection: every
	// secret blanked, the connection ID present.
	redacted := session.ConnectionConfig{ID: "c-pw", Type: "ssh", Host: "127.0.0.1", Port: 1, User: "u", AuthType: "password"}
	if err := a.SessionStart(s.ID(), redacted); err != nil {
		t.Fatalf("SessionStart: %v", err)
	}
	defer func() { _ = a.CloseSession(s.ID()) }()

	sshSess, ok := s.(*session.SSHSession)
	if !ok {
		t.Fatalf("session is %T, want *session.SSHSession", s)
	}
	// Connect runs async and stores the materialized config before dialing;
	// poll for the resolved password instead of waiting on the dial.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if got := sshSess.ConnectionConfig().Password; got == "pw-secret" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("SessionStart dial password = %q, want the stored %q", sshSess.ConnectionConfig().Password, "pw-secret")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestGetBackgroundImageRejectsTraversal(t *testing.T) {
	a := &App{dataDir: t.TempDir()}
	for _, name := range []string{
		"../evil.png", "..\\evil.png", "sub/evil.png", "sub\\evil.png",
		filepath.Join("a", "..", "..", "b.png"),
	} {
		if _, err := a.GetBackgroundImage(name); err == nil {
			t.Fatalf("GetBackgroundImage(%q) accepted a traversal name", name)
		}
	}
	// Missing-but-valid name degrades gracefully (empty, no error).
	if got, err := a.GetBackgroundImage("bg.png"); err != nil || got != "" {
		t.Fatalf("GetBackgroundImage(bg.png) = %q, %v; want empty, nil", got, err)
	}
}

// Regression (2026-12-12 audit F-cbc603d84a): the TOTP seed and the post-login
// script are vault secret fields too, so the listing must blank them and a
// load→edit→save round trip must keep them.
func TestLoadConnectionsRedactsTOTPAndPostLoginScript(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{{
		ID: "c-totp", Name: "bastion", Type: "ssh", Host: "h1", Port: 22, User: "u",
		AuthType: "password", Password: "pw", TOTPEnabled: true,
		TOTPSecret:      "JBSWY3DPEHPK3PXP",
		PostLoginScript: "export TOKEN=secret-token\nwhoami",
	}})

	out, err := a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, secret := range []string{"JBSWY3DPEHPK3PXP", "secret-token"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("LoadConnections payload leaked %q: %s", secret, raw)
		}
	}
	c := out.Connections[0]
	if !c.HasTOTPSecret || !c.HasPostLoginScript {
		t.Fatalf("presence flags missing: %+v", c)
	}

	// The edit dialog resolves the values for this one connection.
	secret, err := a.ResolveConnectionSecret("c-totp")
	if err != nil {
		t.Fatalf("ResolveConnectionSecret: %v", err)
	}
	if secret.TOTPSecret != "JBSWY3DPEHPK3PXP" || !strings.Contains(secret.PostLoginScript, "secret-token") {
		t.Fatalf("ResolveConnectionSecret lost the values: %+v", secret)
	}

	// A blanked save keeps both.
	for i := range out.Connections {
		out.Connections[i].Name = "renamed"
	}
	if err := a.SaveConnections(out); err != nil {
		t.Fatalf("SaveConnections: %v", err)
	}
	stored, err := a.connectionStore.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := stored.Connections[0]
	if got.TOTPSecret != "JBSWY3DPEHPK3PXP" || !strings.Contains(got.PostLoginScript, "secret-token") {
		t.Fatalf("blanked TOTP/script wiped: %+v", got)
	}
}

// Regression (2026-12-12 audit X-e5a605efa7): the Password slot carries a
// different secret per auth type, so a blanked save round-trip must not restore
// a stored key passphrase into it after an auth-type switch — password auth
// would then send that passphrase to the server.
func TestSaveConnectionsDoesNotCrossAuthTypeSecrets(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{{
		ID: "c1", Name: "keyconn", Type: "ssh", Host: "h1", Port: 22, User: "u",
		AuthType: "keyText", KeyContent: "-----BEGIN KEY-----", Password: "key-passphrase",
	}})

	loaded, err := a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}
	// The user switches the connection to password auth; the presence flags
	// still say "a password is saved" (the form has no reset, hence the backend
	// guard).
	loaded.Connections[0].AuthType = "password"
	if err := a.SaveConnections(loaded); err != nil {
		t.Fatalf("SaveConnections: %v", err)
	}

	stored, err := a.connectionStore.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := stored.Connections[0]
	if got.Password == "key-passphrase" {
		t.Fatal("the stored key passphrase was restored into the password slot")
	}
	if got.KeyContent != "" {
		t.Fatalf("inline key text survived a switch away from key auth: %q", got.KeyContent)
	}

	// An unchanged auth type still keeps a blanked password.
	seedConnections(t, a, []session.ConnectionConfig{{
		ID: "c2", Name: "pwconn", Type: "ssh", Host: "h2", Port: 22, User: "u",
		AuthType: "password", Password: "login-secret",
	}})
	loaded, err = a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}
	for i := range loaded.Connections {
		if loaded.Connections[i].ID == "c2" {
			loaded.Connections[i].Name = "renamed"
		}
	}
	if err := a.SaveConnections(loaded); err != nil {
		t.Fatalf("SaveConnections: %v", err)
	}
	stored, err = a.connectionStore.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, c := range stored.Connections {
		if c.ID == "c2" && c.Password != "login-secret" {
			t.Fatalf("same-auth-type password was not restored: %q", c.Password)
		}
	}
}

// Regression: the post-login script is a vault secret, so LoadConnections
// blanks it and only carries the presence flag. A terminal connect from the
// saved list therefore arrives with an EMPTY PostLoginScript, and the script
// (the commands sent after the shell starts) never runs.
//
// fillStoredSecrets is the connect-time resolver for every redacted secret
// (the password, the inline key text, the sentinel and kubeconfig secrets all
// resolve there), so the post-login script and the TOTP seed must resolve
// there too — otherwise the redaction silently disabled a working feature.
func TestFillStoredSecretsResolvesPostLoginScriptAndTOTP(t *testing.T) {
	a := newRedactionTestApp(t)
	seedConnections(t, a, []session.ConnectionConfig{{
		ID: "c1", Name: "ssh", Type: "ssh", Host: "h", Port: 22, User: "u",
		AuthType: "password", Password: "login-pw",
		TOTPEnabled: true, TOTPSecret: "JBSWY3DPEHPK3PXP",
		PostLoginScript: "export TOKEN=secret-token\nwhoami",
	}})

	// The listing the webview holds: the script and the TOTP seed are blank,
	// only their presence flags survive.
	out, err := a.LoadConnections()
	if err != nil {
		t.Fatalf("LoadConnections: %v", err)
	}
	c := out.Connections[0]
	if c.PostLoginScript != "" || c.TOTPSecret != "" {
		t.Fatalf("listing should be redacted: %+v", c)
	}
	if !c.HasPostLoginScript || !c.HasTOTPSecret {
		t.Fatalf("presence flags missing: %+v", c)
	}

	// A connect from that listing carries the redacted config.
	cfg := c.ConnectionConfig
	a.fillStoredSecrets(&cfg)
	if cfg.PostLoginScript != "export TOKEN=secret-token\nwhoami" {
		t.Fatalf("post-login script not resolved at connect time: %q", cfg.PostLoginScript)
	}
	if cfg.TOTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("TOTP seed not resolved at connect time: %q", cfg.TOTPSecret)
	}

	// An inline value (the edit dialog resolved the secret for this one
	// connection) must win over the stored one.
	inline := c.ConnectionConfig
	inline.PostLoginScript = "inline-script"
	inline.TOTPSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	a.fillStoredSecrets(&inline)
	if inline.PostLoginScript != "inline-script" {
		t.Fatalf("inline post-login script overwritten: %q", inline.PostLoginScript)
	}
	if inline.TOTPSecret != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" {
		t.Fatalf("inline TOTP seed overwritten: %q", inline.TOTPSecret)
	}
}
