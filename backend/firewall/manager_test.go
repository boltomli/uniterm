package firewall

import "testing"

// Regression (2026-12-12 audit F-cbcb19b24d / X-2d51ce7e03): a caller-supplied
// protocol is interpolated into a remote shell command by both adapters, so
// anything outside tcp/udp must be refused before it can reach the shell.
func TestValidatePortRuleRejectsInjection(t *testing.T) {
	bad := []PortRule{
		{Protocol: Protocol("tcp; rm -rf /"), Port: "22"},
		{Protocol: Protocol("tcp proto tcp`id`"), Port: "22"},
		{Protocol: Protocol("tcp\nrm -rf /"), Port: "22"},
		{Protocol: ProtocolTCP, Port: "22; id"},
		{Protocol: ProtocolTCP, Port: "22/tcp"},
		{Protocol: ProtocolTCP, Port: "80", Source: "1.2.3.4; id"},
	}
	for _, r := range bad {
		if err := validatePortRule(r); err == nil {
			t.Errorf("validatePortRule(%+v) accepted an unsafe rule", r)
		}
	}
	good := []PortRule{
		{Protocol: ProtocolTCP, Port: "22"},
		{Protocol: ProtocolUDP, Port: "53"},
		{Protocol: ProtocolTCP, Port: "8000-8100"},
		{Protocol: ProtocolTCP, Port: "443", Source: "10.0.0.0/8"},
		{Protocol: ProtocolTCP, Port: "443", Source: "2001:db8::1"},
	}
	for _, r := range good {
		if err := validatePortRule(r); err != nil {
			t.Errorf("validatePortRule(%+v) rejected a valid rule: %v", r, err)
		}
	}
}
