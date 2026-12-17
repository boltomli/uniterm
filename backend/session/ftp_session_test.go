package session

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- LIST names must not carry the server's column-padding spaces ---

// Legacy/embedded devices pad every column of their `ls`-style LIST output
// with several spaces. The LIST parser consumes a single delimiter after the
// last field, so the surplus spaces land inside the entry name (" led_data").
// The file panel hides them (HTML collapses whitespace), but the first
// navigation into the entry fails: the client sends CWD "/ led_data" and the
// server — which only knows "led_data" — rejects it. Every name coming out
// of ftpList must therefore be trimmed at both ends; interior spaces stay put.
func TestFTPListTrimsPaddedNames(t *testing.T) {
	srv := newFakeFTPServer(t)
	s := NewFTPSession("ftp-test")
	cfg := ConnectionConfig{
		Host:          srv.host,
		Port:          srv.port,
		User:          "tester",
		Password:      "secret",
		FtpEncryption: "none",
	}
	if err := s.Connect(cfg); err != nil {
		t.Fatalf("connect: %v", err)
	}

	res, err := s.ListRemote("")
	if err != nil {
		t.Fatalf("root listing: %v", err)
	}

	want := []struct {
		name  string
		isDir bool
	}{
		{"etc", true},
		{"usr", true},
		{"file1.txt", false},
		{"my file2.txt", false},
	}
	if len(res.Files) != len(want) {
		t.Fatalf("root listing: got %d entries, want %d", len(res.Files), len(want))
	}
	for i, w := range want {
		got := res.Files[i]
		if got.Name != w.name {
			t.Errorf("entry %d name = %q, want %q", i, got.Name, w.name)
		}
		if got.IsDir != w.isDir {
			t.Errorf("entry %d (%s) isDir = %v, want %v", i, got.Name, got.IsDir, w.isDir)
		}
	}

	// Navigate with the names exactly as the file panel received them. The
	// fake server only accepts CWD for the clean paths, so a padded name
	// would fail exactly like the real device does.
	if _, err := s.ChangeRemoteDir("etc"); err != nil {
		t.Errorf("ChangeRemoteDir(\"etc\"): %v", err)
	}
	if _, err := s.ListRemote("/usr"); err != nil {
		t.Errorf("ListRemote(\"/usr\"): %v", err)
	}
}

// setFTPCodec configures s with the encoding a Connect(config) would pick.
func setFTPCodec(s *FTPSession, name string) {
	if name == "" || name == "utf-8" {
		name = ""
	}
	s.encName = name
	s.enc = encodingByName(name)
}

// --- Name decoding (garbled Chinese directory names) ---

func TestFTPDecodeNameUTF8Fallback(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "utf-8")

	// Server sends GBK bytes for "中文" — invalid UTF-8, must be decoded.
	if got := s.ftpDecodeName("\xd6\xd0\xce\xc4"); got != "中文" {
		t.Fatalf("GBK fallback decode: got %q, want 中文", got)
	}
	// Valid UTF-8 names must pass through untouched.
	if got := s.ftpDecodeName("日本語.txt"); got != "日本語.txt" {
		t.Fatalf("valid UTF-8 passthrough: got %q", got)
	}
}

func TestFTPDecodeNameExplicitGBK(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "gbk")

	if got := s.ftpDecodeName("\xd6\xd0\xce\xc4"); got != "中文" {
		t.Fatalf("GBK decode: got %q, want 中文", got)
	}
}

func TestFTPDecodeNameShiftJIS(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "shift-jis")

	if got := s.ftpDecodeName("\x93\xfa\x96{"); got != "日本" {
		t.Fatalf("Shift-JIS decode: got %q, want 日本", got)
	}
}

func TestFTPDecodeNameLatin1(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "latin-1")

	if got := s.ftpDecodeName("\xe9"); got != "é" {
		t.Fatalf("latin-1 decode: got %q, want é", got)
	}
}

// --- Path encoding (outgoing Retr/Stor/etc. must speak the server charset) ---

func TestFTPEncodePathGBK(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "gbk")

	want := "/a/\xd6\xd0\xce\xc4/x.txt"
	if got := s.ftpEncodePath("/a/中文/x.txt"); got != want {
		t.Fatalf("GBK encode: got %q, want %q", got, want)
	}
}

func TestFTPEncodePathPassthroughUTF8(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "utf-8")

	in := "/a/中文/x.txt"
	if got := s.ftpEncodePath(in); got != in {
		t.Fatalf("UTF-8 passthrough: got %q, want %q", got, in)
	}
}

// A name recovered via the GBK fallback must round-trip: operations on it
// go out with the exact raw bytes the server originally sent.
func TestFTPEncodePathRestoresRawBytes(t *testing.T) {
	s := NewFTPSession("ftp-test")
	setFTPCodec(s, "utf-8")

	raw := "\xd6\xd0\xce\xc4"
	dec := s.ftpDecodeName(raw)
	if dec != "中文" {
		t.Fatalf("decode prerequisite failed: got %q", dec)
	}
	want := "/d/" + raw
	if got := s.ftpEncodePath("/d/" + dec); got != want {
		t.Fatalf("raw-byte restore: got %q, want %q", got, want)
	}
}

// --- Transfer cancellation (X button has no effect) ---

type blockingReader struct{ ch chan struct{} }

func (b *blockingReader) Read([]byte) (int, error) {
	<-b.ch
	return 0, errors.New("unreachable")
}

func TestFTPProgressReaderCancel(t *testing.T) {
	s := NewFTPSession("ftp-test")
	task := &TransferTask{ID: "t1"}
	task.start()
	defer task.done()
	task.cancel() // cancel before the first read

	pr := &progressReader{r: &blockingReader{ch: make(chan struct{})}, task: task, s: s}
	errCh := make(chan error, 1)
	go func() {
		_, err := pr.Read(make([]byte, 128))
		errCh <- err
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Read after cancel: got %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Read blocked after cancellation")
	}
}

// --- Fake FTP server harness -------------------------------------------------
//
// Scripted plaintext FTP control server for Connect/transfer tests: one
// goroutine per accepted connection, every command line recorded into a
// mutex-protected transcript, handlers chosen by accept order (Connect may
// open several connections during TLS negotiation and probing).

type fakeFTP struct {
	ln       net.Listener
	mu       sync.Mutex
	cmds     []string
	reps     []string // server reply lines, in send order
	conns    []*fakeFTPConn
	handlers []func(*fakeFTPConn)
	stors    map[string][]byte // STOR path -> uploaded body
	wg       sync.WaitGroup
}

type fakeFTPConn struct {
	srv  *fakeFTP
	conn net.Conn
	r    *bufio.Reader
	mu   sync.Mutex
	data net.Listener // pending PASV/EPSV data listener
}

func newFakeFTP(t *testing.T, handlers ...func(*fakeFTPConn)) *fakeFTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake FTP listen: %v", err)
	}
	fs := &fakeFTP{ln: ln, handlers: handlers}
	fs.wg.Add(1)
	go func() {
		defer fs.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			fc := &fakeFTPConn{srv: fs, conn: c, r: bufio.NewReader(c)}
			fs.mu.Lock()
			fs.conns = append(fs.conns, fc)
			idx := len(fs.conns) - 1
			fs.mu.Unlock()
			fs.wg.Add(1)
			go func() {
				defer fs.wg.Done()
				defer c.Close()
				if idx < len(fs.handlers) {
					fs.handlers[idx](fc)
				}
			}()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		fs.killConns()
		fs.wg.Wait()
	})
	return fs
}

func (fs *fakeFTP) port() int { return fs.ln.Addr().(*net.TCPAddr).Port }

// transcript returns a copy of every command received so far (all conns).
func (fs *fakeFTP) transcript() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]string(nil), fs.cmds...)
}

// recordStor stores a body received on STOR (mutex-guarded).
func (fs *fakeFTP) recordStor(path string, data []byte) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.stors == nil {
		fs.stors = make(map[string][]byte)
	}
	fs.stors[path] = data
}

// stored returns the body STOR uploaded for path.
func (fs *fakeFTP) stored(path string) ([]byte, bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	b, ok := fs.stors[path]
	return b, ok
}

// read reads one command line and records it in the transcript.
func (f *fakeFTPConn) read() (string, error) {
	line, err := f.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	f.srv.mu.Lock()
	f.srv.cmds = append(f.srv.cmds, line)
	f.srv.mu.Unlock()
	return line, nil
}

func (f *fakeFTPConn) send(line string) error {
	f.srv.mu.Lock()
	f.srv.reps = append(f.srv.reps, line)
	f.srv.mu.Unlock()
	_, err := io.WriteString(f.conn, line+"\r\n")
	return err
}

// replies returns every server reply line sent so far (all conns, in order).
func (fs *fakeFTP) replies() []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]string(nil), fs.reps...)
}

// listenData opens a fresh passive data listener for the next EPSV/PASV.
func (f *fakeFTPConn) listenData() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	f.mu.Lock()
	old := f.data
	f.data = ln
	f.mu.Unlock()
	if old != nil {
		old.Close()
	}
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func (f *fakeFTPConn) closeData() {
	f.mu.Lock()
	ln := f.data
	f.data = nil
	f.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
}

// serveData accepts the pending data connection, announces 150, runs body
// over it, closes the data connection (classic order) and completes the
// transfer with 226 on the control connection.
func (f *fakeFTPConn) serveData(body func(net.Conn)) {
	f.mu.Lock()
	ln := f.data
	f.data = nil
	f.mu.Unlock()
	if ln == nil {
		f.send("425 Use EPSV or PASV first")
		return
	}
	dc, err := ln.Accept()
	ln.Close()
	if err != nil {
		f.send("425 Cannot accept data connection")
		return
	}
	defer func() {
		dc.Close()
		f.send("226 Transfer complete")
	}()
	f.send("150 Opening data connection")
	if body != nil {
		body(dc)
	}
}

type ftpFakeFile struct {
	data  string
	abort bool // after sending data, reset the data conn instead of closing it
}

type ftpPlainOpts struct {
	feat       []string          // FEAT feature lines (sent with a leading space)
	listing    map[string]string // MLSD <path> -> listing payload
	files      map[string]*ftpFakeFile
	refuseStor bool // answer STOR with 550 instead of accepting the upload
}

// ftpPlainServer serves a full plaintext session: login, FEAT, TYPE, passive
// mode, MLSD and RETR. Unknown commands get 500.
func ftpPlainServer(opts ftpPlainOpts) func(*fakeFTPConn) {
	return func(f *fakeFTPConn) {
		if err := f.send("220 fake FTP server ready"); err != nil {
			return
		}
		// The session lists via CWD <dir> + MLSD/LIST "" (legacy servers
		// reject a path argument on the data command), so the fake tracks
		// the control connection's working directory.
		cwd := "/"
		for {
			line, err := f.read()
			if err != nil {
				return
			}
			cmd, arg, _ := strings.Cut(line, " ")
			switch strings.ToUpper(cmd) {
			case "USER":
				f.send("331 Password required")
			case "PASS":
				f.send("230 User logged in")
			case "FEAT":
				f.send("211-Features:")
				for _, feature := range opts.feat {
					f.send(" " + feature)
				}
				f.send("211 End")
			case "CWD":
				if _, isFile := opts.files[arg]; isFile {
					f.send("550 Not a directory")
					continue
				}
				cwd = arg
				if cwd == "" {
					cwd = "/"
				}
				f.send("250 Directory changed")
			case "TYPE":
				f.send("200 " + arg + " okay")
			case "OPTS":
				f.send("200 okay")
			case "EPSV":
				port, err := f.listenData()
				if err != nil {
					f.send("425 Cannot open data connection")
					continue
				}
				f.send(fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|)", port))
			case "PASV":
				port, err := f.listenData()
				if err != nil {
					f.send("425 Cannot open data connection")
					continue
				}
				f.send(fmt.Sprintf("227 Entering Passive Mode (127,0,0,1,%d,%d)", port/256, port%256))
			case "MLSD":
				dir := arg
				if dir == "" {
					dir = cwd
				}
				payload, ok := opts.listing[dir]
				if !ok {
					f.send("550 No such directory")
					continue
				}
				f.serveData(func(dc net.Conn) { io.WriteString(dc, payload) })
			case "RETR":
				file, ok := opts.files[arg]
				if !ok {
					f.send("550 No such file")
					continue
				}
				f.serveData(func(dc net.Conn) {
					io.WriteString(dc, file.data)
					if file.abort {
						if tc, ok := dc.(*net.TCPConn); ok {
							tc.SetLinger(0)
						}
					}
				})
			case "DELE", "RMD":
				f.send("250 Okay")
			case "STOR":
				if opts.refuseStor {
					f.send("550 Permission denied")
					continue
				}
				f.serveData(func(dc net.Conn) {
					body, err := io.ReadAll(dc)
					if err != nil {
						return
					}
					f.srv.recordStor(arg, body)
				})
			case "QUIT":
				f.send("221 Bye")
				return
			default:
				f.send("500 Unknown command")
			}
		}
	}
}

// ftpAuthTLSReject greets and refuses AUTH TLS with the given reply code.
func ftpAuthTLSReject(code int) func(*fakeFTPConn) {
	return func(f *fakeFTPConn) {
		if err := f.send("220 fake FTP server ready"); err != nil {
			return
		}
		line, err := f.read()
		if err != nil {
			return
		}
		if !strings.HasPrefix(strings.ToUpper(line), "AUTH TLS") {
			return
		}
		f.send(fmt.Sprintf("%d AUTH TLS not supported here", code))
	}
}

// ftpCloseOnAuthTLS greets, reads AUTH TLS and hangs up without replying —
// a transport-level failure, not a protocol rejection.
func ftpCloseOnAuthTLS() func(*fakeFTPConn) {
	return func(f *fakeFTPConn) {
		if err := f.send("220 fake FTP server ready"); err != nil {
			return
		}
		_, _ = f.read() // AUTH TLS — vanish without a reply
	}
}

// connectPlain connects a fresh session to fs with default (plaintext) settings.
func connectPlain(t *testing.T, fs *fakeFTP) *FTPSession {
	t.Helper()
	s := NewFTPSession("ftp-fake")
	if err := s.Connect(ConnectionConfig{Host: "127.0.0.1", Port: fs.port(), User: "u", Password: "p"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { s.Disconnect() })
	return s
}

// --- Recursive download: server-supplied names (security.md P0) ---

// MLSD servers list cdir/pdir (".", "..") as entries; they are listing noise,
// not downloadable children. A recursive walker must skip them — following
// "." recurses forever — and must route every other name through
// safeDownloadChild so a malicious "..\x" name cannot escape the target dir.
func TestFTPDownloadDirLegitNames(t *testing.T) {
	fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
		feat: []string{"MLST size;type;modify;"},
		listing: map[string]string{
			"/dl": "type=file;size=5; .\r\ntype=file;size=9; ..\r\ntype=file;size=11; hello.txt\r\n",
		},
		files: map[string]*ftpFakeFile{
			"/dl/hello.txt": {data: "hello world"},
		},
	}))
	s := connectPlain(t, fs)

	localDir := filepath.Join(t.TempDir(), "out")
	task := &TransferTask{ID: "dl-dot", Type: "download", RemotePath: "/dl", LocalPath: localDir}
	task.start()
	defer task.done()

	if err := s.downloadDir("/dl", localDir, task); err != nil {
		t.Fatalf("downloadDir: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(localDir, "hello.txt"))
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(got) != "hello world" {
		t.Errorf("content = %q, want %q", got, "hello world")
	}
	for _, cmd := range fs.transcript() {
		if rest, ok := strings.CutPrefix(cmd, "RETR "); ok && rest != "/dl/hello.txt" {
			t.Errorf("dot entries must never be fetched, got %q", cmd)
		}
	}
}

// A "..\evil.txt" listing name must be rejected before any local join: on
// Windows the backslash is a separator and filepath.Join would escape
// localDir (CVE-2019-6111 class).
func TestFTPDownloadDirRejectsTraversalName(t *testing.T) {
	fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
		feat: []string{"MLST size;type;"},
		listing: map[string]string{
			"/dl": "type=file;size=6; ..\\evil.txt\r\n",
		},
		files: map[string]*ftpFakeFile{
			"/dl/..\\evil.txt": {data: "escape"},
		},
	}))
	s := connectPlain(t, fs)

	out := t.TempDir()
	localDir := filepath.Join(out, "d")
	escaped := filepath.Join(out, "evil.txt")
	defer os.Remove(escaped)

	task := &TransferTask{ID: "dl-trav", Type: "download", RemotePath: "/dl", LocalPath: localDir}
	task.start()
	defer task.done()

	err := s.downloadDir("/dl", localDir, task)
	if err == nil {
		t.Fatal("downloadDir must reject a server name containing a path separator")
	}
	if !strings.Contains(err.Error(), "unsafe remote file name") {
		t.Errorf("error = %v, want unsafe remote file name", err)
	}
	if _, statErr := os.Stat(escaped); statErr == nil {
		t.Errorf("file escaped localDir: %s exists", escaped)
	}
	for _, cmd := range fs.transcript() {
		if strings.HasPrefix(cmd, "RETR ") {
			t.Errorf("traversal name must be rejected before RETR, got %q", cmd)
		}
	}
}

// rmRecursive/dirSizeRemote must ignore cdir/pdir entries: following ".."
// walks the parent directory (deleting/scanning outside the requested tree),
// following "." recurses forever.
func TestFTPRemoteRecursionSkipsDotEntries(t *testing.T) {
	listings := map[string]string{
		"/dl": "type=dir;size=0; ..\r\ntype=file;size=4; a.txt\r\n",
		"/":   "type=file;size=1; x\r\n",
	}
	newSession := func(t *testing.T) (*FTPSession, *fakeFTP) {
		t.Helper()
		fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
			feat:    []string{"MLST size;type;"},
			listing: listings,
		}))
		return connectPlain(t, fs), fs
	}
	assertNoParent := func(t *testing.T, fs *fakeFTP) {
		t.Helper()
		for _, cmd := range fs.transcript() {
			if cmd == "CWD /" || cmd == "MLSD /" || cmd == "RMD /" || cmd == "DELE /x" {
				t.Errorf("recursed into parent directory: %q", cmd)
			}
		}
	}

	t.Run("rmRecursive", func(t *testing.T) {
		s, fs := newSession(t)
		if err := s.rmRecursive("/dl"); err != nil {
			t.Fatalf("rmRecursive: %v", err)
		}
		assertNoParent(t, fs)
	})

	t.Run("dirSizeRemote", func(t *testing.T) {
		s, fs := newSession(t)
		size, err := s.dirSizeRemote("/dl")
		if err != nil {
			t.Fatalf("dirSizeRemote: %v", err)
		}
		if size != 4 {
			t.Errorf("size = %d, want 4 (parent listing must not be counted)", size)
		}
		assertNoParent(t, fs)
	})
}

// --- FTPS TLS configuration ---

// Without ServerName a verified TLS handshake always fails with "either
// ServerName or InsecureSkipVerify must be specified", which pushed users to
// disable verification entirely. The name is the host with any :port stripped
// (certificates never carry the port), including the bracketed IPv6 form.
func TestFTPAuthTLSServerName(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		want       string
		skipVerify bool
	}{
		{name: "bare hostname", host: "ftp.example.com", want: "ftp.example.com"},
		{name: "hostname with port", host: "ftp.example.com:2121", want: "ftp.example.com"},
		{name: "ipv4 with port", host: "192.168.10.7:990", want: "192.168.10.7", skipVerify: true},
		{name: "bracketed ipv6 with port", host: "[::1]:2121", want: "::1"},
		{name: "bracketed ipv6", host: "[::1]", want: "::1"},
		{name: "bare ipv6", host: "::1", want: "::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := ConnectionConfig{Host: tt.host, FtpSkipVerify: tt.skipVerify}
			got := ftpTLSConfig(cfg)
			if got.ServerName != tt.want {
				t.Errorf("ServerName = %q, want %q", got.ServerName, tt.want)
			}
			if got.InsecureSkipVerify != tt.skipVerify {
				t.Errorf("InsecureSkipVerify = %v, want %v", got.InsecureSkipVerify, tt.skipVerify)
			}
		})
	}
}

// --- auto-mode TLS downgrade policy ---

// FtpEncryption "auto" may fall back to plaintext only when the server
// genuinely has no FTPS: a real 500 to AUTH TLS plus a credential-free FEAT
// probe that does NOT advertise AUTH TLS. The downgrade itself must be
// visible in the session feed — sending a password in the clear must never
// look like a normal connection.
func TestFTPConnectAutoDowngradesWithVisibleWarning(t *testing.T) {
	fs := newFakeFTP(t,
		ftpAuthTLSReject(500), // conn 1: explicit-TLS dial, AUTH TLS refused with 500
		// conn 2: FEAT probe — no AUTH TLS advertised. Also serves as the
		// plaintext login target of the pre-fix fallback (RED run).
		ftpPlainServer(ftpPlainOpts{feat: []string{"MLST size;type;"}}),
		ftpPlainServer(ftpPlainOpts{feat: []string{"MLST size;type;"}}), // conn 3: login
	)
	s := NewFTPSession("ftp-fake")
	var out strings.Builder
	s.SetOnDataCallback(func(data []byte) { out.Write(data) })
	err := s.Connect(ConnectionConfig{
		Host: "127.0.0.1", Port: fs.port(), User: "u", Password: "p",
		FtpEncryption: "auto",
	})
	if err != nil {
		t.Fatalf("Connect with auto encryption: %v", err)
	}
	defer s.Disconnect()
	if !strings.Contains(out.String(), "NOT encrypted") {
		t.Errorf("plaintext downgrade must warn in the session feed; captured output:\n%s", out.String())
	}
}

// A MITM answering 500 to AUTH TLS while the server's FEAT still advertises
// it is inconsistent (STARTTLS stripping shape): auto mode must refuse the
// downgrade and must never send PASS.
func TestFTPConnectAutoRefusesWhenFeatAdvertisesTLS(t *testing.T) {
	fs := newFakeFTP(t,
		ftpAuthTLSReject(500),
		ftpPlainServer(ftpPlainOpts{feat: []string{"AUTH TLS", "MLST size;type;"}}),
	)
	s := NewFTPSession("ftp-fake")
	err := s.Connect(ConnectionConfig{
		Host: "127.0.0.1", Port: fs.port(), User: "u", Password: "p",
		FtpEncryption: "auto",
	})
	if err == nil {
		s.Disconnect()
		t.Fatal("Connect must fail: AUTH TLS rejected yet FEAT advertises it (likely tampering)")
	}
	for _, cmd := range fs.transcript() {
		if strings.HasPrefix(cmd, "PASS ") {
			t.Errorf("credentials sent in clear despite tampering shape: %q", cmd)
		}
	}
}

// AUTH TLS failing at transport level (connection dropped, no reply) is not
// a server rejection — auto mode must fail instead of downgrading and must
// never send PASS.
func TestFTPConnectAutoRefusesOnConnectionError(t *testing.T) {
	fs := newFakeFTP(t,
		ftpCloseOnAuthTLS(), // conn 1: drops the connection when AUTH TLS arrives
		ftpPlainServer(ftpPlainOpts{feat: []string{"MLST size;type;"}}), // conn 2: working plaintext server, must not be used
	)
	s := NewFTPSession("ftp-fake")
	err := s.Connect(ConnectionConfig{
		Host: "127.0.0.1", Port: fs.port(), User: "u", Password: "p",
		FtpEncryption: "auto",
	})
	if err == nil {
		s.Disconnect()
		t.Fatal("Connect must fail: AUTH TLS failed at transport level, downgrade forbidden")
	}
	for _, cmd := range fs.transcript() {
		if strings.HasPrefix(cmd, "PASS ") {
			t.Errorf("password sent after transport-level AUTH TLS failure: %q", cmd)
		}
	}
}

// --- transferFile error handling ---

// A data connection reset mid-transfer leaves a short local file: transferFile
// must surface the read error instead of reporting a completed download
// (security.md "Write and read errors are ignored").
func TestFTPTransferFileReturnsReadError(t *testing.T) {
	fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
		feat: []string{"MLST size;type;"},
		files: map[string]*ftpFakeFile{
			"/dl/part.bin": {data: "0123456789", abort: true},
		},
	}))
	s := connectPlain(t, fs)

	task := &TransferTask{ID: "rf-1", Type: "download", RemotePath: "/dl/part.bin"}
	task.start()
	defer task.done()

	local := filepath.Join(t.TempDir(), "part.bin")
	err := s.transferFile(task, local, "/dl/part.bin", "download")
	if err == nil {
		t.Fatal("transferFile must report the truncated data connection, got nil")
	}
	if errors.Is(err, io.EOF) {
		t.Errorf("truncation must not look like a clean end of stream: %v", err)
	}
}

// --- Copy (download + re-upload) -------------------------------------------

// killConns closes every accepted control connection and pending data
// listener, unblocking a command goroutine stuck waiting for a reply.
func (fs *fakeFTP) killConns() {
	fs.mu.Lock()
	conns := append([]*fakeFTPConn(nil), fs.conns...)
	fs.mu.Unlock()
	for _, fc := range conns {
		fc.conn.Close()
		fc.closeData()
	}
}

// copyWatchdog runs s.Copy on its own goroutine and fails the test if it
// never returns: a broken download/upload hand-off can hang on the control
// connection instead of erroring, and a hang would otherwise wedge cleanup
// (Disconnect also takes connMu).
func copyWatchdog(t *testing.T, fs *fakeFTP, s *FTPSession, oldPath, newPath string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.Copy(oldPath, newPath) }()
	select {
	case err := <-done:
		return err
	case <-time.After(15 * time.Second):
		fs.killConns() // unblock the stuck Copy so cleanup can finish
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		t.Fatal("Copy hung instead of returning")
		return nil
	}
}

// ftpCopyPayload builds a payload comfortably larger than one socket buffer
// so a Copy implementation must cope with backpressure, not just one read.
func ftpCopyPayload() string {
	var b strings.Builder
	for b.Len() < 256*1024 {
		fmt.Fprintf(&b, "line %08d of the FTP copy payload\n", b.Len())
	}
	return b.String()
}

// TestFTPCopyCopiesFileContent: FTP has no server-side copy — Copy must
// download the source and re-upload it byte-identically. A reset download
// and a refused upload must both surface as errors instead of hanging or
// reporting a short-but-successful copy (security.md 文件会话 Medium
// "FTP Copy holds the whole file in memory twice" — behavioural guard).
func TestFTPCopyCopiesFileContent(t *testing.T) {
	payload := ftpCopyPayload()

	t.Run("content", func(t *testing.T) {
		fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
			feat:  []string{"MLST size;type;"},
			files: map[string]*ftpFakeFile{"/src.bin": {data: payload}},
		}))
		s := connectPlain(t, fs)
		if err := copyWatchdog(t, fs, s, "/src.bin", "/dst.bin"); err != nil {
			t.Fatalf("Copy: %v\nftp transcript: %v\nftp replies: %v", err, fs.transcript(), fs.replies())
		}
		got, ok := fs.stored("/dst.bin")
		if !ok {
			t.Fatal("server never received STOR /dst.bin")
		}
		if string(got) != payload {
			t.Fatalf("copied %d bytes, want the source's %d bytes byte-identically", len(got), len(payload))
		}
	})

	t.Run("download failure surfaces", func(t *testing.T) {
		fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
			feat:  []string{"MLST size;type;"},
			files: map[string]*ftpFakeFile{"/src.bin": {data: payload, abort: true}},
		}))
		s := connectPlain(t, fs)
		if err := copyWatchdog(t, fs, s, "/src.bin", "/dst.bin"); err == nil {
			t.Fatal("Copy must report a data connection reset during download")
		}
	})

	t.Run("upload refusal surfaces", func(t *testing.T) {
		fs := newFakeFTP(t, ftpPlainServer(ftpPlainOpts{
			feat:       []string{"MLST size;type;"},
			files:      map[string]*ftpFakeFile{"/src.bin": {data: payload}},
			refuseStor: true,
		}))
		s := connectPlain(t, fs)
		if err := copyWatchdog(t, fs, s, "/src.bin", "/dst.bin"); err == nil {
			t.Fatal("Copy must report a refused upload")
		}
	})
}

// TestFTPCopyDoesNotBufferWholeFile reads this package's ftp_session.go and
// asserts the Copy body does not buffer the file in memory: io.ReadAll plus
// a string(data) round-trip held roughly twice the file size per copy
// (security.md 文件会话 Medium "FTP Copy holds the whole file in memory
// twice"). Copy must stream through io.Copy instead.
func TestFTPCopyDoesNotBufferWholeFile(t *testing.T) {
	src, err := os.ReadFile("ftp_session.go")
	if err != nil {
		t.Fatalf("read ftp_session.go: %v", err)
	}
	code := string(src)
	start := strings.Index(code, "func (s *FTPSession) Copy(")
	if start < 0 {
		t.Fatal("FTPSession.Copy not found in ftp_session.go")
	}
	rest := code[start:]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		end = len(rest)
	}
	body := rest[:end]
	for _, bad := range []string{"io.ReadAll", "strings.NewReader(string("} {
		if strings.Contains(body, bad) {
			t.Errorf("FTPSession.Copy still buffers the whole file: body contains %q", bad)
		}
	}
	if !strings.Contains(body, "io.Copy") {
		t.Errorf("FTPSession.Copy must stream through io.Copy; body:\n%s", body)
	}
}

// The idle deadline must be re-armed before every read so a silent server
// cannot park the data-socket read forever.
type deadlineRecorder struct {
	calls []time.Time
}

func (d *deadlineRecorder) SetDeadline(t time.Time) error {
	d.calls = append(d.calls, t)
	return nil
}

func TestFTPProgressReaderIdleDeadline(t *testing.T) {
	s := NewFTPSession("ftp-test")
	task := &TransferTask{ID: "t2"}
	task.start()
	defer task.done()

	rec := &deadlineRecorder{}
	r := &sliceReader{data: []byte("ab"), errs: []error{nil, io.EOF}}
	pr := &progressReader{r: r, task: task, s: s, deadline: rec}

	buf := make([]byte, 8)
	for {
		if _, err := pr.Read(buf); err != nil {
			break
		}
	}
	if len(rec.calls) != 2 {
		t.Fatalf("SetDeadline calls: got %d, want 2", len(rec.calls))
	}
	for _, call := range rec.calls {
		delay := time.Until(call)
		if delay < ftpDataIdleTimeout-time.Second || delay > ftpDataIdleTimeout+time.Second {
			t.Fatalf("deadline delay %v, want ~%v", delay, ftpDataIdleTimeout)
		}
	}
}

type sliceReader struct {
	data []byte
	errs []error
	i    int
}

func (r *sliceReader) Read(p []byte) (int, error) {
	if r.i >= len(r.errs) {
		return 0, io.EOF
	}
	e := r.errs[r.i]
	r.i++
	if e != nil {
		return 0, e
	}
	n := copy(p, r.data)
	return n, nil
}

// --- Shut-timeout deadline must not poison the control connection ---

// After every data operation (List/Retr/Stor) the library bounds its wait for
// the "226 closing data connection" reply with an absolute deadline of
// now+ftpShutTimeout on the control connection. If that deadline is not
// cleared after the reply is read, every command sent once it has expired
// fails instantly with i/o timeout: the session dies after ~30s of idle
// browsing, directory entry reports "no such directory" while the path bar
// still updates, and nothing recovers until reconnect.
func TestFTPControlConnSurvivesShutDeadline(t *testing.T) {
	old := ftpShutTimeout
	ftpShutTimeout = 1200 * time.Millisecond
	defer func() { ftpShutTimeout = old }()

	srv := newFakeFTPServer(t)
	s := NewFTPSession("ftp-test")
	cfg := ConnectionConfig{
		Host:          srv.host,
		Port:          srv.port,
		User:          "tester",
		Password:      "secret",
		FtpEncryption: "none",
	}
	if err := s.Connect(cfg); err != nil {
		t.Fatalf("connect: %v", err)
	}

	if _, err := s.ListRemote(""); err != nil {
		t.Fatalf("first listing: %v", err)
	}

	// Simulate the user studying the root listing before double-clicking a
	// directory: wait until the stale shut deadline is long past.
	time.Sleep(ftpShutTimeout + 1500*time.Millisecond)

	if _, err := s.ListRemote(""); err != nil {
		t.Fatalf("listing after shut deadline expired (control connection poisoned): %v", err)
	}
	if _, err := s.ChangeRemoteDir("/etc"); err != nil {
		t.Fatalf("subdir listing after shut deadline expired: %v", err)
	}
}

// fakeFTPServer speaks just enough of the RFC 959 command set to exercise the
// session's List/ChangeRemoteDir paths, mirroring a minimal legacy server
// (AIX ftpd): FEAT and EPSV are unknown commands, so the client must fall
// back to PASV and plain LIST, and directories must be entered with CWD
// before the bare LIST.
type fakeFTPServer struct {
	ln   net.Listener
	host string
	port int
	cwd  string
}

func newFakeFTPServer(t *testing.T) *fakeFTPServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake ftp listen: %v", err)
	}
	s := &fakeFTPServer{
		ln:   ln,
		host: "127.0.0.1",
		port: ln.Addr().(*net.TCPAddr).Port,
	}
	go s.serve()
	t.Cleanup(func() {
		ln.Close()
	})
	return s
}

func (s *fakeFTPServer) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeFTPServer) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	w := bufio.NewWriter(conn)
	reply := func(format string, args ...any) {
		fmt.Fprintf(w, format+"\r\n", args...)
		_ = w.Flush()
	}

	reply("220 fake FTP server ready")

	var dataLn net.Listener
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		fields := strings.Fields(strings.TrimSpace(scanner.Text()))
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "USER":
			reply("331 Password required")
		case "PASS":
			reply("230 User logged in")
		case "FEAT":
			reply("500 'FEAT': command not understood.")
		case "EPSV":
			reply("500 'EPSV': command not understood.")
		case "PASV":
			ln, err := net.Listen("tcp", s.host+":0")
			if err != nil {
				reply("425 cannot open data connection")
				continue
			}
			dataLn = ln
			port := ln.Addr().(*net.TCPAddr).Port
			reply("227 Entering Passive Mode (%s,%d,%d)",
				strings.ReplaceAll(s.host, ".", ","), port/256, port%256)
		case "CWD":
			dir := strings.Join(fields[1:], " ")
			if dir == "/" || dir == "/etc" || dir == "/usr" {
				s.cwd = dir
				reply("250 directory changed to %s", dir)
			} else {
				reply("550 %s: no such directory", dir)
			}
		case "LIST":
			if dataLn == nil {
				reply("425 use PASV first")
				continue
			}
			if tl, ok := dataLn.(*net.TCPListener); ok {
				_ = tl.SetDeadline(time.Now().Add(5 * time.Second))
			}
			dataConn, err := dataLn.Accept()
			if err != nil {
				reply("425 data connection failed")
				continue
			}
			reply("150 Opening data connection for %s", s.cwd)

			// Unix ls -l lines; parseListLine needs the 10-char mode field.
			// The columns are padded device-style with several spaces, so the
			// surplus delimiters land inside the parsed names ("  etc") —
			// exactly what embedded servers emit and the session must trim.
			var listing string
			if s.cwd == "/etc" {
				listing = strings.Join([]string{
					"total 2",
					"-rw-r--r--    1 root     system          5 Nov 15 08:00   cfg1.conf",
					"-rw-r--r--    1 root     system          5 Nov 15 08:00   cfg2.conf",
				}, "\r\n") + "\r\n"
			} else {
				listing = strings.Join([]string{
					"total 4",
					"drwxr-xr-x    2 root     system       4096 Nov 15 08:00   etc",
					"drwxr-xr-x    4 root     system       4096 Nov 15 08:00   usr",
					"-rw-r--r--    1 root     system         14 Nov 15 08:00   file1.txt",
					"-rw-r--r--    1 root     system         14 Nov 15 08:00   my file2.txt",
				}, "\r\n") + "\r\n"
			}
			_, _ = dataConn.Write([]byte(listing))
			_ = dataConn.Close()
			dataLn.Close()
			dataLn = nil

			reply("226 Transfer complete")
		case "QUIT":
			reply("221 Goodbye")
			return
		default:
			// TYPE and friends succeed silently.
			reply("200 command OK")
		}
	}
}

func TestFTPTLSConfigSetsServerNameAndIsolatedSessionCache(t *testing.T) {
	c1 := ftpTLSConfig(ConnectionConfig{Host: "192.168.1.10", FtpSkipVerify: true})
	c2 := ftpTLSConfig(ConnectionConfig{Host: "192.168.1.10", FtpSkipVerify: true})
	if c1.ServerName != "192.168.1.10" {
		t.Fatalf("ServerName=%q, want 192.168.1.10", c1.ServerName)
	}
	if !c1.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify must reflect FtpSkipVerify")
	}
	if c1.ClientSessionCache == nil || c2.ClientSessionCache == nil {
		t.Fatal("ClientSessionCache must be initialized for FTPS session resumption")
	}
	if c1.ClientSessionCache == c2.ClientSessionCache {
		t.Fatal("each FTPS connection must get its own ClientSessionCache")
	}

	tunneled := ftpTLSConfig(ConnectionConfig{Host: "127.0.0.1", TunnelTargetHost: "[::1]"})
	if tunneled.ServerName != "::1" {
		t.Fatalf("tunneled ServerName=%q, want ::1", tunneled.ServerName)
	}
}

// TestFTPSResumesTLSSessionOnDataConnections mirrors FileZilla Server's strict
// "Require TLS session resumption on data connection" enforcement (#1837):
// every PASV data connection (LIST/RETR/STOR) must resume the control channel's
// TLS session or the server rejects it with 425.
func TestFTPSResumesTLSSessionOnDataConnections(t *testing.T) {
	cert := generateSelfSignedFTPSCert(t)

	for _, tc := range []struct {
		name       string
		minVersion uint16
		maxVersion uint16
		encryption string
	}{
		{"tls12-auto", tls.VersionTLS12, tls.VersionTLS12, "auto"},
		{"tls13-auto", tls.VersionTLS13, tls.VersionTLS13, "auto"},
		{"tls13-required", tls.VersionTLS13, tls.VersionTLS13, "required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newFakeFTPSServer(t, cert, tc.minVersion, tc.maxVersion)
			s := NewFTPSession("ftps-test-" + tc.name)
			cfg := ConnectionConfig{
				Host:          srv.host,
				Port:          srv.port,
				User:          "tester",
				Password:      "secret",
				FtpEncryption: tc.encryption,
				FtpSkipVerify: true,
			}
			if err := s.Connect(cfg); err != nil {
				t.Fatalf("connect: %v", err)
			}
			defer s.Disconnect()

			res, err := s.ListRemote("")
			if err != nil {
				t.Fatalf("ListRemote root: %v", err)
			}
			if len(res.Files) == 0 {
				t.Fatal("ListRemote root returned no files")
			}

			if _, err := s.ChangeRemoteDir("/etc"); err != nil {
				t.Fatalf("ChangeRemoteDir(/etc): %v", err)
			}

			got, err := s.GetContent("/etc/cfg1.conf")
			if err != nil {
				t.Fatalf("GetContent: %v", err)
			}
			if string(got) != "hello" {
				t.Fatalf("GetContent=%q, want %q", got, "hello")
			}

			if err := s.PutContent("/etc/uploaded.txt", []byte("ftps-ok")); err != nil {
				t.Fatalf("PutContent: %v", err)
			}
			if stored := srv.uploaded("/etc/uploaded.txt"); stored != "ftps-ok" {
				t.Fatalf("uploaded content=%q, want %q", stored, "ftps-ok")
			}
		})
	}
}

func generateSelfSignedFTPSCert(t *testing.T) tls.Certificate {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
}

type fakeFTPSServer struct {
	ln        net.Listener
	host      string
	port      int
	tlsConfig *tls.Config

	mu    sync.Mutex
	files map[string]string
}

func newFakeFTPSServer(t *testing.T, cert tls.Certificate, minVer, maxVer uint16) *fakeFTPSServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake ftps listen: %v", err)
	}
	var ticketKey [32]byte
	_, _ = rand.Read(ticketKey[:])
	s := &fakeFTPSServer{
		ln:   ln,
		host: "127.0.0.1",
		port: ln.Addr().(*net.TCPAddr).Port,
		tlsConfig: &tls.Config{
			Certificates:     []tls.Certificate{cert},
			MinVersion:       minVer,
			MaxVersion:       maxVer,
			SessionTicketKey: ticketKey,
		},
		files: map[string]string{
			"/etc/cfg1.conf": "hello",
		},
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handle(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return s
}

func (s *fakeFTPSServer) uploaded(p string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[p]
}

func (s *fakeFTPSServer) handle(rawConn net.Conn) {
	conn := rawConn
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	w := bufio.NewWriter(conn)
	r := bufio.NewReader(conn)
	reply := func(format string, args ...any) {
		fmt.Fprintf(w, format+"\r\n", args...)
		_ = w.Flush()
	}

	reply("220 FileZilla-style FTPS test server ready")

	var (
		tlsActive bool
		protP     bool
		cwd       = "/"
		dataLn    net.Listener
	)
	defer func() {
		if dataLn != nil {
			_ = dataLn.Close()
		}
	}()

	acceptResumedDataConn := func() (*tls.Conn, bool) {
		if dataLn == nil {
			reply("425 use PASV first")
			return nil, false
		}
		if tl, ok := dataLn.(*net.TCPListener); ok {
			_ = tl.SetDeadline(time.Now().Add(5 * time.Second))
		}
		dc, err := dataLn.Accept()
		_ = dataLn.Close()
		dataLn = nil
		if err != nil {
			reply("425 data connection failed")
			return nil, false
		}
		if !protP {
			_ = dc.Close()
			reply("521 PROT P required")
			return nil, false
		}
		reply("150 Opening TLS data connection")
		tlsDC := tls.Server(dc, s.tlsConfig)
		_ = tlsDC.SetDeadline(time.Now().Add(5 * time.Second))
		if err := tlsDC.Handshake(); err != nil {
			_ = tlsDC.Close()
			reply("425 TLS handshake on data connection failed: %v", err)
			return nil, false
		}
		if !tlsDC.ConnectionState().DidResume {
			_ = tlsDC.Close()
			reply("425 Unable to build data connection: TLS session of data connection not resumed.")
			return nil, false
		}
		return tlsDC, true
	}

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		cmd := strings.ToUpper(fields[0])
		arg := ""
		if len(fields) > 1 {
			arg = strings.Join(fields[1:], " ")
		}
		switch cmd {
		case "AUTH":
			if strings.ToUpper(arg) != "TLS" {
				reply("504 Unsupported AUTH mechanism")
				continue
			}
			reply("234 Using authentication type TLS")
			tlsConn := tls.Server(conn, s.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			conn = tlsConn
			w = bufio.NewWriter(conn)
			r = bufio.NewReader(conn)
			tlsActive = true
		case "USER":
			if !tlsActive {
				reply("530 Use AUTH first.")
				continue
			}
			reply("331 Password required")
		case "PASS":
			reply("230 Logged on")
		case "FEAT":
			reply("211-Features:\r\n AUTH TLS\r\n PBSZ\r\n PROT\r\n UTF8\r\n211 End")
		case "OPTS", "TYPE", "PBSZ":
			reply("200 OK")
		case "PROT":
			if strings.ToUpper(arg) == "P" {
				protP = true
				reply("200 Protection level set to P")
			} else {
				reply("536 Unsupported protection level")
			}
		case "EPSV":
			reply("500 EPSV not supported")
		case "PASV":
			if dataLn != nil {
				_ = dataLn.Close()
			}
			ln, err := net.Listen("tcp", s.host+":0")
			if err != nil {
				reply("425 cannot open data listener")
				continue
			}
			dataLn = ln
			port := ln.Addr().(*net.TCPAddr).Port
			reply("227 Entering Passive Mode (%s,%d,%d)",
				strings.ReplaceAll(s.host, ".", ","), port/256, port%256)
		case "CWD":
			if arg == "/" || arg == "/etc" {
				cwd = arg
				reply("250 CWD successful")
			} else {
				reply("550 Directory not found")
			}
		case "PWD":
			reply("257 %q is current directory", cwd)
		case "LIST":
			dc, ok := acceptResumedDataConn()
			if !ok {
				continue
			}
			var listing string
			if cwd == "/etc" {
				listing = "-rw-r--r-- 1 user group 5 Nov 15 08:00 cfg1.conf\r\n"
			} else {
				listing = "drwxr-xr-x 1 user group 0 Nov 15 08:00 etc\r\n"
			}
			_, _ = dc.Write([]byte(listing))
			_ = dc.Close()
			reply("226 Transfer OK")
		case "RETR":
			dc, ok := acceptResumedDataConn()
			if !ok {
				continue
			}
			s.mu.Lock()
			content := s.files[arg]
			s.mu.Unlock()
			_, _ = dc.Write([]byte(content))
			_ = dc.Close()
			reply("226 Transfer OK")
		case "STOR":
			dc, ok := acceptResumedDataConn()
			if !ok {
				continue
			}
			data, _ := io.ReadAll(dc)
			_ = dc.Close()
			s.mu.Lock()
			s.files[arg] = string(data)
			s.mu.Unlock()
			reply("226 Transfer OK")
		case "QUIT":
			reply("221 Goodbye")
			return
		default:
			reply("200 OK")
		}
	}
}
