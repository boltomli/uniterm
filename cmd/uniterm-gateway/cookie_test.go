package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestCookieSecure covers S-05: the session cookie must be Secure whenever the
// request actually arrived over TLS, including the reverse-proxy case where
// r.TLS is nil and only X-Forwarded-Proto says so. UNITERM_COOKIE_SECURE stays
// an explicit override in both directions.
func TestCookieSecure(t *testing.T) {
	const unset = "\x00unset"
	cases := []struct {
		name string
		env  string
		tls  bool
		xfp  string
		want bool
	}{
		{name: "plain http, no env", env: unset, want: false},
		{name: "direct tls", env: unset, tls: true, want: true},
		{name: "proxy https", env: unset, xfp: "https", want: true},
		{name: "proxy https mixed case", env: unset, xfp: "HTTPS", want: true},
		{name: "proxy https appended list", env: unset, xfp: "https,http", want: true},
		{name: "proxy http", env: unset, xfp: "http", want: false},
		{name: "proxy list with inner https", env: unset, xfp: "http,https", want: false},
		{name: "env forces on", env: "true", want: true},
		{name: "env forces on (1)", env: "1", want: true},
		{name: "env forces off despite tls", env: "false", tls: true, want: false},
		{name: "empty env falls through to tls", env: "", tls: true, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env == unset {
				unsetenv(t, "UNITERM_COOKIE_SECURE")
			} else {
				t.Setenv("UNITERM_COOKIE_SECURE", tc.env)
			}

			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.xfp != "" {
				r.Header.Set("X-Forwarded-Proto", tc.xfp)
			}
			if tc.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if got := cookieSecure(r); got != tc.want {
				t.Fatalf("cookieSecure = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCookieSecure_NilRequestIsConservative(t *testing.T) {
	unsetenv(t, "UNITERM_COOKIE_SECURE")
	if !cookieSecure(nil) {
		t.Fatal("cookieSecure(nil) must fail closed")
	}
}

// TestSessionCookiesAreHttpOnlyAndSameSite guards the attributes that were
// already correct, so a refactor cannot trade one flag for another.
func TestSessionCookiesAreHttpOnlyAndSameSite(t *testing.T) {
	unsetenv(t, "UNITERM_COOKIE_SECURE")
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	r.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	clearSessionCookie(w, r)

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if !c.HttpOnly {
		t.Error("session cookie lost HttpOnly")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", c.SameSite)
	}
	if !c.Secure {
		t.Error("session cookie lost Secure over TLS")
	}
}

// unsetenv removes key for the duration of the test (t.Setenv cannot express
// "not set at all", which is the branch cookieSecure distinguishes).
func unsetenv(t *testing.T, key string) {
	t.Helper()
	prev, had := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, prev)
			return
		}
		_ = os.Unsetenv(key)
	})
}

// TestRedactToken covers S-09: the session-proxy bearer token must not appear
// verbatim in the gateway log, but a prefix is kept for correlation.
func TestRedactToken(t *testing.T) {
	cases := map[string]string{
		"":                 "***",
		"abc":              "***",
		"abcdef":           "***",
		"abcdefg":          "abcdef…",
		"0123456789abcdef": "012345…",
	}
	for in, want := range cases {
		if got := redactToken(in); got != want {
			t.Errorf("redactToken(%q) = %q, want %q", in, got, want)
		}
	}
	token := "0123456789abcdef"
	if got := redactToken(token); strings.Contains(got, token) {
		t.Errorf("redactToken leaked the token: %q", got)
	}
}
