//go:build windows

package platform

import (
	"strings"
	"testing"
)

// Regression (2026-12-12 audit F-0291969d19): a value written into the .rdp
// file must not be able to start a new directive line.
func TestRDPFileValueStripsLineBreaks(t *testing.T) {
	cases := map[string]string{
		"10.0.0.5":                                       "10.0.0.5",
		"10.0.0.5\r\nalternate shell:s:cmd.exe":          "10.0.0.5alternate shell:s:cmd.exe",
		"host\nshell working directory:s:C:\\Windows":     "hostshell working directory:s:C:\\Windows",
		"  padded  ":                                      "padded",
		"nul\x00byte":                                     "nulbyte",
	}
	for in, want := range cases {
		if got := rdpFileValue(in); got != want {
			t.Errorf("rdpFileValue(%q) = %q, want %q", in, got, want)
		}
	}
	if strings.ContainsAny(rdpFileValue("a\r\nb"), "\r\n") {
		t.Fatal("a line break survived sanitisation")
	}
}
