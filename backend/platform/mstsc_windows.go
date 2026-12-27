//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// LaunchMstsc opens the connection in the Windows Remote Desktop client
// (mstsc.exe). A minimal .rdp file is written to the temp directory to
// pre-fill the target, username and domain; mstsc prompts for the password
// itself, since neither its command line nor the .rdp format can carry one
// securely. Only offered on Windows; other platforms return an error.
func LaunchMstsc(opts MstscOptions) error {
	if opts.Host == "" {
		return fmt.Errorf("empty host")
	}
	port := opts.Port
	if port <= 0 {
		port = 3389
	}
	// Mirror mstsc's own username syntax: an empty domain falls back to a
	// "DOMAIN\user" prefix in the user name.
	user, domain := opts.User, opts.Domain
	if user != "" && domain == "" {
		if i := strings.LastIndex(user, `\`); i >= 0 {
			domain, user = user[:i], user[i+1:]
		}
	}

	var b strings.Builder
	// "full address" without the port plus a separate "server port" entry is
	// the pair mstsc itself writes for non-default ports. Every value is
	// sanitised: the .rdp file is line-oriented, so a newline in an imported
	// connection would inject further mstsc directives (F-0291969d19).
	fmt.Fprintf(&b, "full address:s:%s\r\n", rdpFileValue(opts.Host))
	fmt.Fprintf(&b, "server port:i:%d\r\n", port)
	if user := rdpFileValue(user); user != "" {
		fmt.Fprintf(&b, "username:s:%s\r\n", user)
	}
	if domain := rdpFileValue(domain); domain != "" {
		fmt.Fprintf(&b, "domain:s:%s\r\n", domain)
	}
	if opts.Admin {
		b.WriteString("administrative session:i:1\r\n")
	}
	// CreateTemp avoids a predictable shared filename in the temp directory
	// (G303): two concurrent launches must not overwrite each other's target,
	// and another local process cannot pre-plant a file/symlink at that name.
	f, err := os.CreateTemp("", "uniterm-launch-*.rdp")
	if err != nil {
		return err
	}
	path := f.Name()
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}

	// No HideConsoleWindow here: it sets STARTUPINFO SW_HIDE, which mstsc
	// honors and keeps its remote-desktop window invisible after connecting.
	// As a GUI program mstsc never opens a console window anyway.
	cmd := exec.Command("mstsc.exe", path)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(path)
		return err
	}
	// mstsc reads the .rdp file on startup; clean it up once the launcher
	// exits so temp files do not accumulate.
	go func() {
		_ = cmd.Wait()
		_ = os.Remove(path)
	}()
	return nil
}

// rdpFileValue sanitises one .rdp directive value. The file is line-oriented
// ("key:s:value\r\n"), so CR/LF (and the NUL byte some parsers stop at) would
// let an attacker-authored connection inject further mstsc directives such as
// "alternate shell" or "shell working directory" (F-0291969d19).
func rdpFileValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.ReplaceAll(v, "\x00", "")
}
