package session

import (
	"encoding/base64"
	"net"
	"strconv"
	"strings"
	"testing"
)

// Mosh dials its bootstrap SSH connection itself, and used to do it with a
// bare net.DialTimeout — the configured proxy was ignored, so mosh sessions
// either failed on proxy-only networks or bypassed the user's proxy policy.
func TestMoshConnectRoutesThroughConfiguredProxy(t *testing.T) {
	proxyAddr, targets := startRecordingSOCKS5(t)
	cfg := ConnectionConfig{
		Host:  "uniterm-no-such-host.example",
		Port:  22,
		User:  "tester",
		Proxy: socksProxyFor(t, proxyAddr),
	}

	s := NewMoshSession("mosh-proxy-test")
	err := s.Connect(cfg)
	if err == nil {
		t.Fatal("expected Connect to fail: the fake proxy has no SSH server behind it")
	}
	// The handshake runs only when the dial went through the proxy; a direct
	// dial dies in DNS resolution instead.
	if !strings.Contains(err.Error(), "handshake") {
		t.Fatalf("error = %v, want a handshake failure (i.e. the proxy was used)", err)
	}
	want := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	if got := targets(); len(got) == 0 || got[0] != want {
		t.Fatalf("proxy saw %v, want CONNECT to %s", got, want)
	}
}

func TestBuildMoshServerCommand(t *testing.T) {
	base := "mosh-server new -s"

	// No options configured: the default command is unchanged.
	got, err := buildMoshServerCommand(ConnectionConfig{})
	if err != nil || got != base {
		t.Fatalf("default = %q, %v; want %q, nil", got, err, base)
	}

	// Port range and locale are appended as -p / -l LANG=.
	got, err = buildMoshServerCommand(ConnectionConfig{MoshPort: "65530:65535", MoshLang: "en_US.UTF-8"})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	want := base + " -p 65530:65535 -l LANG=en_US.UTF-8"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Values are trimmed and empty-after-trim is ignored.
	got, err = buildMoshServerCommand(ConnectionConfig{MoshPort: "  ", MoshLang: " zh_CN.UTF-8 "})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if got != base+" -l LANG=zh_CN.UTF-8" {
		t.Fatalf("got %q", got)
	}

	// Shell metacharacters are rejected outright — the command line is
	// executed by the remote login shell.
	for _, bad := range []string{"65530;rm -rf /", "a b", "$(x)", "a|b", "a&b", "x'y"} {
		if _, err := buildMoshServerCommand(ConnectionConfig{MoshPort: bad}); err == nil {
			t.Fatalf("MoshPort %q: want error, got nil", bad)
		}
		if _, err := buildMoshServerCommand(ConnectionConfig{MoshLang: bad}); err == nil {
			t.Fatalf("MoshLang %q: want error, got nil", bad)
		}
	}
}

func TestResolveMoshUDPAddr(t *testing.T) {
	// Prefer the exact peer IP (including IPv6 zone) from the SSH connection.
	sshV6 := &net.TCPAddr{IP: net.ParseIP("2409:8a56:3409:b594:dd0:bf3f:bbd4:b085"), Port: 22, Zone: "en0"}
	got, err := resolveMoshUDPAddr("example.com", 65535, sshV6)
	if err != nil {
		t.Fatalf("resolveMoshUDPAddr(sshV6) error: %v", err)
	}
	if !got.IP.Equal(sshV6.IP) || got.Port != 65535 || got.Zone != "en0" {
		t.Fatalf("got %+v, want IP=%v Port=65535 Zone=en0", got, sshV6.IP)
	}

	// Fallback to literal IPv6 (with or without brackets / zone).
	got, err = resolveMoshUDPAddr("[fe80::1%en0]", 60001, nil)
	if err != nil {
		t.Fatalf("resolveMoshUDPAddr(literal v6) error: %v", err)
	}
	if !got.IP.Equal(net.ParseIP("fe80::1")) || got.Port != 60001 || got.Zone != "en0" {
		t.Fatalf("got %+v, want IP=fe80::1 Port=60001 Zone=en0", got)
	}

	// IPv4-mapped IPv6 peer IP normalizes to 4-byte IPv4 so dial uses udp4.
	sshV4Mapped := &net.TCPAddr{IP: net.ParseIP("::ffff:192.0.2.10"), Port: 22}
	got, err = resolveMoshUDPAddr("example.com", 60002, sshV4Mapped)
	if err != nil {
		t.Fatalf("resolveMoshUDPAddr(v4-mapped) error: %v", err)
	}
	if got.IP.To4() == nil || got.IP.String() != "192.0.2.10" || got.Port != 60002 {
		t.Fatalf("got %+v, want 192.0.2.10:60002", got)
	}
}

func TestDialMoshClientIPv6(t *testing.T) {
	srv, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback, Port: 0})
	if err != nil {
		t.Skipf("IPv6 loopback UDP unavailable: %v", err)
	}
	defer srv.Close()

	// Unpadded 16-byte key, matching mosh-server's MOSH_KEY output format.
	key := base64.RawStdEncoding.EncodeToString(make([]byte, 16))
	client, err := dialMoshClient(&net.UDPAddr{
		IP:   net.IPv6loopback,
		Port: srv.LocalAddr().(*net.UDPAddr).Port,
	}, key)
	if err != nil {
		t.Fatalf("dialMoshClient over IPv6 failed: %v", err)
	}
	client.Close()
}
