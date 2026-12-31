package session

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/ys-ll/uniterm/backend/log"
)

const vncHandshakeTimeout = 15 * time.Second

// wsPair is one active WebSocket↔TCP bridge: both live legs plus a channel
// that closes once the pair's two pump goroutines have exited.
type wsPair struct {
	ws   *websocket.Conn
	tcp  net.Conn
	done chan struct{}
	once sync.Once
}

func (pr *wsPair) finish() { pr.once.Do(func() { close(pr.done) }) }

// wsPairRegistry tracks the active pairs of a local proxy (shared by the VNC
// and SPICE bridges). A proxy serves one client at a time: while a pair is
// registered, new connections are rejected, and Stop closes every registered
// pair so no pump goroutine can outlive it.
type wsPairRegistry struct {
	mu      sync.Mutex
	pairs   []*wsPair
	stopped bool
}

// claim reserves the single client slot. false means the slot is taken or the
// proxy is stopping. Claiming happens before the WebSocket upgrade, so a
// client only learns it owns the slot once the 101 has been sent.
func (r *wsPairRegistry) claim() (*wsPair, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped || len(r.pairs) > 0 {
		return nil, false
	}
	p := &wsPair{done: make(chan struct{})}
	r.pairs = append(r.pairs, p)
	return p, true
}

// attachWS binds the upgraded WebSocket to a claimed pair. false means the
// proxy stopped in the meantime: the caller must close ws and finish the pair.
func (r *wsPairRegistry) attachWS(p *wsPair, ws *websocket.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	p.ws = ws
	return true
}

// attachTCP binds the TCP leg to a claimed pair. false means the proxy
// stopped in the meantime: the caller must close both legs and finish the pair.
func (r *wsPairRegistry) attachTCP(p *wsPair, tcp net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	p.tcp = tcp
	return true
}

// drop unregisters a finished (or never-started) pair, releasing the slot and
// signalling Stop. Safe to call more than once.
func (r *wsPairRegistry) drop(p *wsPair) {
	r.mu.Lock()
	for i, q := range r.pairs {
		if q == p {
			r.pairs = append(r.pairs[:i], r.pairs[i+1:]...)
			break
		}
	}
	r.mu.Unlock()
	p.finish()
}

// closeAll marks the registry stopped, closes every leg under the lock (so a
// concurrent attach cannot leave a connection nobody closes) and returns the
// pairs for the caller to wait on.
func (r *wsPairRegistry) closeAll() []*wsPair {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	pairs := r.pairs
	r.pairs = nil
	for _, p := range pairs {
		if p.ws != nil {
			p.ws.Close()
		}
		if p.tcp != nil {
			p.tcp.Close()
		}
	}
	return pairs
}

// VNCProxy bridges WebSocket (frontend noVNC) to TCP/TLS (VNC server).
// One instance per VNC session, bound to a random local port. When upstream
// is set the server-side dial goes through the configured SOCKS5/HTTP proxy.
//
// The proxy intercepts the RFB handshake to terminate VeNCrypt/TLS (which
// browser-side noVNC cannot do), enforce security/auth preferences, and
// report actionable diagnostics on dial/handshake failure.
type VNCProxy struct {
	listener      net.Listener
	target        string
	upstream      *SocksProxy
	handshakeOpts VNCHandshakeOptions
	// authToken is the per-listen random secret: it scopes the proxy's path
	// in server mode, keys the /api/web dispatch registry, and is the only
	// way to attach in loopback mode (?token=). Knowing the port is not
	// enough — CheckOrigin cannot distinguish the app's webview from another
	// local process or a web page.
	authToken string
	stopCh    chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup // the http.Serve goroutine
	mu        sync.Mutex
	wsConn    *websocket.Conn
	tcpConn   net.Conn
	onError   func(string)
	pairs     wsPairRegistry
}

func NewVNCProxy(target string, upstream *SocksProxy, opts ...VNCHandshakeOptions) *VNCProxy {
	var hOpts VNCHandshakeOptions
	if len(opts) > 0 {
		hOpts = opts[0]
	} else {
		hOpts = VNCHandshakeOptions{AllowPassthrough: true}
	}
	return &VNCProxy{
		target:        target,
		upstream:      upstream,
		handshakeOpts: hOpts,
		stopCh:        make(chan struct{}),
	}
}

// SetOnError registers a callback invoked when TCP dialing or RFB security
// negotiation fails so the session layer can surface the exact reason to the UI.
func (p *VNCProxy) SetOnError(cb func(string)) {
	p.mu.Lock()
	p.onError = cb
	p.mu.Unlock()
}

func (p *VNCProxy) reportError(msg string) {
	select {
	case <-p.stopCh:
		return
	default:
	}
	p.mu.Lock()
	cb := p.onError
	p.mu.Unlock()
	if cb != nil {
		cb(msg)
	}
}

// closeWSWithReason sends a WebSocket close control frame with a UTF-8 safe
// reason (RFC 6455 limits close reasons to 123 bytes) and closes the socket.
func closeWSWithReason(ws *websocket.Conn, reason string) {
	const maxCloseReason = 120
	if len(reason) > maxCloseReason {
		// Trim at a valid UTF-8 rune boundary.
		cut := maxCloseReason
		for cut > 0 && !utf8.RuneStart(reason[cut]) {
			cut--
		}
		reason = reason[:cut]
	}
	_ = ws.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(4000, reason),
		time.Now().Add(time.Second),
	)
	_ = ws.Close()
}

// wsBinaryStream adapts a *websocket.Conn to io.ReadWriter for the short
// local RFB handshake with noVNC, preserving any extra bytes read from a
// coalesced binary frame via Remaining().
type wsBinaryStream struct {
	ws  *websocket.Conn
	buf []byte
}

func (s *wsBinaryStream) Read(p []byte) (int, error) {
	for len(s.buf) == 0 {
		msgType, data, err := s.ws.ReadMessage()
		if err != nil {
			return 0, err
		}
		if msgType != websocket.BinaryMessage {
			continue
		}
		s.buf = data
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

func (s *wsBinaryStream) Write(p []byte) (int, error) {
	if err := s.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *wsBinaryStream) Remaining() []byte {
	rem := s.buf
	s.buf = nil
	return rem
}

// Start begins listening on a random local port and returns the WebSocket URL.
func (p *VNCProxy) Start() (string, error) {
	var tok [16]byte
	if _, err := rand.Read(tok[:]); err != nil {
		return "", fmt.Errorf("vnc proxy token: %w", err)
	}
	p.authToken = hex.EncodeToString(tok[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("vnc proxy listen: %w", err)
	}
	p.listener = ln

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !sessionProxyTokenAuthorized(r, p.authToken) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		pair, ok := p.pairs.claim()
		if !ok {
			log.Writef("[VNCProxy] Rejecting additional WebSocket connection")
			http.Error(w, "already connected", http.StatusConflict)
			return
		}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			p.pairs.drop(pair)
			log.Writef("[VNCProxy] WebSocket upgrade failed: %v", err)
			return
		}
		p.handleWebSocket(ws, pair)
	})
	// Also reachable through the server build's /api/web mount: the gateway
	// resolves the internal listener via the lookup endpoint and relays the
	// upgrade here (the asset server itself cannot upgrade).
	addr := ln.Addr().(*net.TCPAddr)
	registerSessionProxyHandler(p.authToken, mux, addr.String())

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		_ = newWSProxyServer(mux).Serve(ln)
	}()

	log.Writef("[VNCProxy] Listening on ws://127.0.0.1:%d, target: %s", addr.Port, p.target)
	return sessionProxyAddress(p.authToken, fmt.Sprintf("ws://127.0.0.1:%d?token=%s", addr.Port, p.authToken)), nil
}

// handleWebSocket bridges one claimed pair. It returns as soon as the pumps
// are running: the pair (not the handler's lifetime) owns the slot, so a
// second connection stays rejected until both pumps exit.
func (p *VNCProxy) handleWebSocket(ws *websocket.Conn, pair *wsPair) {
	if !p.pairs.attachWS(pair, ws) {
		ws.Close()
		p.pairs.drop(pair)
		return
	}
	log.Writef("[VNCProxy] WebSocket client connected")

	tcp, err := dialFirstHop(p.target, p.upstream)
	if err != nil {
		log.Writef("[VNCProxy] TCP dial to %s failed: %v", p.target, err)
		errMsg := fmt.Sprintf("TCP connect to %s failed: %v", p.target, err)
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		p.pairs.drop(pair)
		return
	}
	if !p.pairs.attachTCP(pair, tcp) {
		tcp.Close()
		ws.Close()
		p.pairs.drop(pair)
		return
	}
	log.Writef("[VNCProxy] TCP connection to %s established", p.target)

	var pumps sync.WaitGroup
	pumps.Add(2)

	p.mu.Lock()
	p.tcpConn = tcp
	p.mu.Unlock()

	// Perform upstream RFB handshake (with timeout) to handle VeNCrypt/TLS,
	// security policy enforcement, and structured diagnostics.
	_ = tcp.SetDeadline(time.Now().Add(vncHandshakeTimeout))
	hsRes, err := performVNCHandshake(tcp, p.handshakeOpts)
	if err != nil {
		errMsg := fmt.Sprintf("VNC handshake with %s failed: %v", p.target, err)
		log.Writef("[VNCProxy] %s", errMsg)
		_ = tcp.Close()
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		p.pairs.drop(pair)
		return
	}
	remoteConn := hsRes.Conn
	_ = remoteConn.SetDeadline(time.Time{})

	p.mu.Lock()
	p.tcpConn = remoteConn
	p.mu.Unlock()

	log.Writef("[VNCProxy] Upstream handshake OK: %s (tls=%v, passthrough=%v)", hsRes.Summary, hsRes.TLS, hsRes.Passthrough)

	// Complete the local RFB handshake with noVNC over WebSocket.
	_ = ws.SetReadDeadline(time.Now().Add(vncHandshakeTimeout))
	stream := &wsBinaryStream{ws: ws}
	if err := runLocalNoVNCHandshake(stream, hsRes); err != nil {
		errMsg := fmt.Sprintf("Local VNC client handshake failed: %v", err)
		log.Writef("[VNCProxy] %s", errMsg)
		_ = remoteConn.Close()
		p.reportError(errMsg)
		closeWSWithReason(ws, errMsg)
		p.pairs.drop(pair)
		return
	}
	_ = ws.SetReadDeadline(time.Time{})

	if rem := stream.Remaining(); len(rem) > 0 {
		if _, err := remoteConn.Write(rem); err != nil {
			log.Writef("[VNCProxy] TCP write (pipelined) error: %v", err)
			_ = remoteConn.Close()
			_ = ws.Close()
			p.pairs.drop(pair)
			return
		}
	}

	// Check stopCh before starting pumps so Stop() cannot race with the
	// pair registration.
	select {
	case <-p.stopCh:
		_ = remoteConn.Close()
		_ = ws.Close()
		p.pairs.drop(pair)
		return
	default:
	}

	go func() {
		defer pumps.Done()
		defer remoteConn.Close()
		for {
			select {
			case <-p.stopCh:
				return
			default:
			}
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				log.Writef("[VNCProxy] WebSocket read error: %v", err)
				return
			}
			if msgType == websocket.BinaryMessage {
				if _, err := remoteConn.Write(data); err != nil {
					log.Writef("[VNCProxy] Remote write error: %v", err)
					return
				}
			}
		}
	}()

	go func() {
		defer pumps.Done()
		defer ws.Close()
		buf := make([]byte, 32768)
		for {
			select {
			case <-p.stopCh:
				return
			default:
			}
			n, err := remoteConn.Read(buf)
			if err != nil {
				log.Writef("[VNCProxy] Remote read error: %v", err)
				return
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				log.Writef("[VNCProxy] WebSocket write error: %v", err)
				return
			}
		}
	}()

	go func() {
		pumps.Wait()
		p.pairs.drop(pair)
	}()
}

// Stop closes every active pair and returns once none of them is left
// running. It is safe to call more than once, and safe while a handler is
// still dialing: the handler notices the stopped registry and finishes its
// pair instead of leaking it.
func (p *VNCProxy) Stop() {
	p.stopOnce.Do(func() { close(p.stopCh) })
	// Nothing is registered when Start never ran (Stop after a failed start).
	if p.authToken != "" {
		unregisterSessionProxyHandler(p.authToken)
	}
	pairs := p.pairs.closeAll()
	// Close the listener BEFORE waiting so an in-flight handler cannot claim
	// a slot that nobody will ever close (SESSION-04).
	if p.listener != nil {
		p.listener.Close()
	}
	for _, pr := range pairs {
		<-pr.done
	}
	p.wg.Wait()
}
