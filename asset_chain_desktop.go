//go:build !server

package main

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// assetChainMiddleware is the desktop/Android build's entry point for the
// per-worker token check. The desktop app has no worker/gateway split, so the
// chain is untouched.
func assetChainMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler { return next }
}
