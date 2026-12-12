package importer

import (
	"strings"

	"github.com/ys-ll/uniterm/backend/session"
)

// SanitizeImported clears fields of a ConnectionConfig that act without
// further UI confirmation when a connection is opened, or that silently
// weaken transport security. An imported file is an untrusted boundary
// (threat-model P4 / S8-I1): post-login automation, certificate-verification
// switches and the program a local pane spawns must never ride along.
//
// Fields cleared:
//   - PostLoginScript / PostLoginExpectSteps: run on connect.
//   - X11DesktopCustomCmd: sshd runs it through /bin/sh -c.
//   - ShellPath / ShellArgs / Cwd: LocalSession.Connect execs ShellPath with
//     ShellArgs the moment the connection is opened, so a crafted .utm would
//     start an arbitrary program as the operator (F-862ab48a0d). The only
//     exception is a `wsl://<distro>` reference on a file pane: it names a
//     distro (validated at connect) and never a program.
//   - X11Forwarding / AgentForwarding: opening the connection would lend the
//     operator's X display or SSH agent to the host the file chose.
//   - FtpSkipVerify / EsSkipVerify / WebInsecureTLS / K8sInsecureTls: an
//     import may not disable certificate verification.
//
// FtpEncryption is deliberately left as imported: its app default is "none",
// so resetting would downgrade an import that asked for TLS.
func SanitizeImported(data *session.ConnectionStoreData) {
	if data == nil {
		return
	}
	for i := range data.Connections {
		c := &data.Connections[i]
		c.PostLoginScript = ""
		c.PostLoginExpectSteps = nil
		// The X11 desktop custom command is passed to sshd verbatim (it runs
		// through /bin/sh -c on the remote) — same silent-exec risk class as
		// the post-login script. Clearing it also makes a "custom" desktop
		// type fail safely at connect time ("custom command is empty").
		c.X11DesktopCustomCmd = ""
		if !isWSLDistroRef(c.ShellPath) {
			c.ShellPath = ""
		}
		c.ShellArgs = ""
		c.Cwd = ""
		c.X11Forwarding = false
		c.AgentForwarding = false
		c.FtpSkipVerify = false
		c.EsSkipVerify = false
		c.WebInsecureTLS = false
		c.K8sInsecureTls = false
	}
	// data.Groups (session.ConnectionGroup: id/name/parentId only) carries no
	// execution fields, so that slice is left untouched.
}

// isWSLDistroRef reports whether a shell path is a `wsl://<distro>` reference
// rather than a program path. The distro name itself is validated again at
// connect time (parseWSLPath / validWSLDistroName).
func isWSLDistroRef(shellPath string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(shellPath)), "wsl://")
}
