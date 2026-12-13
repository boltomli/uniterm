package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
)

// Regression (2026-12-12 audit F-465d591734 / X-dc8d6e9216): every secret store
// re-encrypts legacy plaintext on load. The identity and proxy stores used to
// drop the DecryptResult and leave the literal value on disk forever.
func TestIdentityStoreLoadMigratesLegacyPlaintext(t *testing.T) {
	dir := t.TempDir()
	is, err := NewIdentityStore(dir)
	if err != nil {
		t.Fatalf("NewIdentityStore: %v", err)
	}
	s := is
	s.SetPasswordStore(fakeCipherStore{})

	seed := session.IdentityStoreData{Identities: []session.Identity{{
		ID: "i1", Name: "prod", Username: "deploy", Password: "legacy-secret", AuthType: "password",
	}}}
	if err := writeJSONFile(s.filePath(), seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	out, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out.Identities[0].Password != "legacy-secret" {
		t.Fatalf("Load should return the plaintext to the caller, got %q", out.Identities[0].Password)
	}
	raw, _ := os.ReadFile(s.filePath())
	if !strings.Contains(string(raw), "enc:v1:") {
		t.Fatalf("identity plaintext not migrated to ciphertext: %s", raw)
	}
	if strings.Contains(string(raw), "legacy-secret") {
		t.Fatalf("identity plaintext still on disk: %s", raw)
	}
}

func TestProxyStoreLoadMigratesLegacyPlaintext(t *testing.T) {
	dir := t.TempDir()
	ps, err := NewProxyStore(dir)
	if err != nil {
		t.Fatalf("NewProxyStore: %v", err)
	}
	s := ps
	s.SetPasswordStore(fakeCipherStore{})

	seed := session.ProxyStoreData{Proxies: []session.Proxy{{
		ID: "p1", Name: "corp", Kind: "socks5", Host: "10.0.0.1", Port: 1080,
		User: "u", Pass: "legacy-proxy-secret",
	}}}
	if err := writeJSONFile(s.filePath(), seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	out, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out.Proxies[0].Pass != "legacy-proxy-secret" {
		t.Fatalf("Load should return the plaintext to the caller, got %q", out.Proxies[0].Pass)
	}
	raw, _ := os.ReadFile(s.filePath())
	if !strings.Contains(string(raw), "enc:v1:") {
		t.Fatalf("proxy plaintext not migrated to ciphertext: %s", raw)
	}
	if strings.Contains(string(raw), "legacy-proxy-secret") {
		t.Fatalf("proxy plaintext still on disk: %s", raw)
	}
}

// Regression (2026-12-12 audit X-7271fc1f88): clearing the password cache must
// make EnsurePassword stop returning a wiped credential, and a locked vault must
// not serve cached plaintext at all.
func TestConnectionStoreClearPasswordCache(t *testing.T) {
	dir := t.TempDir()
	s := &ConnectionStore{configDir: dir, passwordStore: fakeCipherStore{}}

	seed := session.ConnectionStoreData{Connections: []session.ConnectionConfig{{
		ID: "c1", Type: "ssh", AuthType: "password", Password: "cached-secret",
	}}}
	if err := writeJSONFile(s.filePath(), seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := s.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if pw, err := s.EnsurePassword("c1"); err != nil || pw != "cached-secret" {
		t.Fatalf("EnsurePassword after load = %q, %v", pw, err)
	}

	s.ClearPasswordCache()
	if pw, err := s.EnsurePassword("c1"); err != nil || pw != "" {
		t.Fatalf("EnsurePassword after a cache clear = %q, %v; want empty", pw, err)
	}
}

// lockedVaultCipher reports a locked vault, like credentials.Store does.
type lockedVaultCipher struct{ fakeCipherStore }

func (lockedVaultCipher) Unlocked() bool { return false }

func TestConnectionStoreLockedVaultServesNoCachedPassword(t *testing.T) {
	dir := t.TempDir()
	s := &ConnectionStore{configDir: dir, passwordStore: fakeCipherStore{}}
	seed := session.ConnectionStoreData{Connections: []session.ConnectionConfig{{
		ID: "c1", Type: "ssh", AuthType: "password", Password: "cached-secret",
	}}}
	if err := writeJSONFile(s.filePath(), seed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := s.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}

	// The vault locks: the plaintext cache must stop being served.
	s.SetPasswordStore(lockedVaultCipher{})
	if pw, err := s.EnsurePassword("c1"); err != nil || pw != "" {
		t.Fatalf("EnsurePassword with a locked vault = %q, %v; want empty", pw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, storeFileName)); err != nil {
		t.Fatalf("store file missing: %v", err)
	}
}
