package importer

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// maxImportBytes bounds a single import file read. Import sources are
// user-selected files, but the parsers (and the NyaTerm decrypt path, which
// allocates a plaintext buffer the size of the ciphertext) must not be able to
// exhaust memory on a hostile or accidentally huge file.
const maxImportBytes = 64 << 20 // 64 MiB

// readImportFile reads srcPath with a hard size cap. The stat check rejects
// oversized files before any allocation; the LimitReader closes the TOCTOU gap
// if the file grows between the stat and the read.
func readImportFile(srcPath string) ([]byte, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxImportBytes {
		return nil, fmt.Errorf("import file is too large (%d bytes, limit %d)", info.Size(), maxImportBytes)
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxImportBytes {
		return nil, fmt.Errorf("import file is too large (limit %d bytes)", maxImportBytes)
	}
	return data, nil
}

// Parse reads the source file and dispatches to the matching provider. Providers
// return groups/connections with freshly generated ids and restored group paths.
// OpenSSH uses the default ~/.ssh/config when no path is given; DBeaver
// auto-detects its default workspace when no path is given; FinalShell
// auto-detects its conn directory (~/.finalshell or %LOCALAPPDATA%).
func Parse(format, srcPath string, opts ParseOptions) (*ImportResult, error) {
	if format == FormatOpenSSH && srcPath == "" {
		srcPath = defaultSSHConfigPath()
	}
	if format == FormatDBeaver && srcPath == "" {
		// parseDBeaver resolves the platform-default workspace itself; pass a
		// sentinel so the generic ReadFile below is skipped.
		return parseDBeaver("", opts)
	}
	if format == FormatFinalShell {
		// Handles the empty path (auto-detect) itself, and the source is a
		// directory or zip rather than a single file to read here.
		return parseFinalShell(srcPath)
	}
	data, err := readImportFile(srcPath)
	if err != nil {
		return nil, err
	}
	switch format {
	case FormatUniterm:
		return parseUniterm(data, opts)
	case FormatXshell:
		return parseXshell(data)
	case FormatMobaXterm:
		return parseMobaXterm(data)
	case FormatMRemoteNG:
		return parseMRemoteNG(data, opts)
	case FormatWindTerm:
		return parseWindTerm(data, srcPath, opts)
	case FormatSecureCRT:
		return parseSecureCRT(data)
	case FormatOpenSSH:
		return parseOpenSSH(data)
	case FormatDBeaver:
		return parseDBeaver(srcPath, opts)
	case FormatNavicat:
		return parseNavicat(srcPath, ParseOptions{})
	case FormatVirtViewer:
		return parseVirtViewer(data, srcPath)
	case FormatNyaTerm:
		return parseNyaTerm(data, opts)
	case FormatRDM:
		return parseRDM(data)
	default:
		return nil, fmt.Errorf("unknown import format %q", format)
	}
}

// defaultSSHConfigPath returns the platform default OpenSSH config location.
func defaultSSHConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".ssh/config"
	}
	return filepath.Join(home, ".ssh", "config")
}
