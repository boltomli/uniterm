package main

import "testing"

// Regression (2026-12-12 audit X-19adcb8c7d): a newly created token must carry
// an explicit capability scope, and the scope vocabulary must be deny-by-default.
func TestNormalizeMCPScope(t *testing.T) {
	cases := []struct{ in, want string; wantErr bool }{
		{"", "readonly", false},
		{"   ", "readonly", false},
		{"readonly", "readonly", false},
		{"exec", "exec", false},
		{"files", "files", false},
		{"full", "full", false},
		{"exec,files", "exec,files", false},
		{"files, exec", "files,exec", false},
		{"exec,exec,exec", "exec", false},
		{"full,exec", "", true},
		{"admin", "", true},
		{"root", "", true},
	}
	for _, c := range cases {
		got, err := normalizeMCPScope(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("normalizeMCPScope(%q) = %q, want an error", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("normalizeMCPScope(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}
