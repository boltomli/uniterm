package session

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/ys-ll/uniterm/backend/log"
)

// tunnelEntry holds the SSH clients and listener for a single tunnel.
type tunnelEntry struct {
	sshClients []*ssh.Client
	listener   net.Listener
	quit       chan struct{}
}

// TunnelService manages SSH tunnel lifecycles.
//
// Two independent kinds of tunnel share it: session tunnels (keyed by the
// parent session ID — the implicit jump-host forwarding used by CreateSession),
// and user tunnels (keyed by Tunnel.ID — the standalone port forwards managed
// from the tunnels panel; see tunnel_forward.go).
type TunnelService struct {
	mu          sync.Mutex
	stateMu     sync.Mutex // serialize state changes and callback delivery
	closed      bool
	tunnels     map[string]*tunnelEntry
	userTunnels map[string]*userTunnelEntry
	states      map[string]TunnelState
	onState     func(TunnelState)
	// dialHop dials a user tunnel's first hop. nil selects dialFirstHop;
	// tests replace it to observe or stall dialing without a network.
	dialHop func(addr string, upstream *SocksProxy) (net.Conn, error)
}

func NewTunnelService() *TunnelService {
	return &TunnelService{
		tunnels:     make(map[string]*tunnelEntry),
		userTunnels: make(map[string]*userTunnelEntry),
		states:      make(map[string]TunnelState),
	}
}

// Start establishes an SSH connection using the given config, opens a local
// TCP listener on an auto-assigned port, and forwards every accepted connection
// to targetHost:targetPort through the SSH tunnel.
// Returns the local port number that was assigned.
func (ts *TunnelService) Start(sessionID string, sshConfig ConnectionConfig, targetHost string, targetPort int, upstream *SocksProxy) (int, error) {
	return ts.StartChain(sessionID, []ConnectionConfig{sshConfig}, targetHost, targetPort, upstream)
}

// StartChain forwards a session through SSH hops ordered from entry to exit.
// Every client belongs to this session and is closed by Stop or Shutdown.
func (ts *TunnelService) StartChain(sessionID string, chain []ConnectionConfig, targetHost string, targetPort int, upstream *SocksProxy) (int, error) {
	// 0. Reserve the session slot BEFORE dialing. The auth setup, dial and
	//    handshake below are network I/O: holding ts.mu across them let a
	//    single stalled jump host block setState, Stop, TunnelStates and
	//    every other session's tunnel. The reservation also closes the
	//    exists-check → dial → insert race: a second Start for the same
	//    session while the first is still dialing is refused instead of
	//    dialing a second chain.
	quit := make(chan struct{})
	ts.mu.Lock()
	if ts.closed {
		ts.mu.Unlock()
		return 0, fmt.Errorf("tunnel service is shut down")
	}
	if _, exists := ts.tunnels[sessionID]; exists {
		ts.mu.Unlock()
		return 0, fmt.Errorf("tunnel already exists for session %s", sessionID)
	}
	// Placeholder entry; the finished clients/listener replace it on publish.
	ts.tunnels[sessionID] = &tunnelEntry{quit: quit}
	ts.mu.Unlock()

	// release drops the reservation after a failed dial. Stop/Shutdown may
	// already have removed it — never delete someone else's entry.
	release := func() {
		ts.mu.Lock()
		if cur, ok := ts.tunnels[sessionID]; ok && cur.quit == quit {
			delete(ts.tunnels, sessionID)
		}
		ts.mu.Unlock()
	}

	if len(chain) == 0 {
		release()
		return 0, fmt.Errorf("no SSH jump hosts configured")
	}
	// Bound the whole setup, including handshakes over channels that do not
	// support socket deadlines. Allow 30 seconds per hop.
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(len(chain))*30*time.Second)
	defer cancel()
	client, clients, err := ts.dialChain(ctx, chain, upstream, sessionID)
	if err != nil {
		release()
		return 0, err
	}

	// 2. Listen on random local port
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		closeClients(clients)
		release()
		return 0, fmt.Errorf("tunnel listen: %w", err)
	}

	localPort := listener.Addr().(*net.TCPAddr).Port
	target := net.JoinHostPort(targetHost, strconv.Itoa(targetPort))

	// 3. Accept loop — forward each connection through SSH
	go func() {
		for {
			localConn, err := listener.Accept()
			if err != nil {
				// Listener closed; tunnel is shutting down
				return
			}
			go func() {
				dialStart := time.Now()
				remoteConn, err := client.Dial("tcp", target)
				dialDur := time.Since(dialStart).Round(time.Millisecond)
				if err != nil {
					log.Writef("[tunnel] forward dial %s failed after %s: %v", target, dialDur, err)
					localConn.Close()
					return
				}
				pipe(localConn, remoteConn)
			}()
		}
	}()

	// Publish over the reservation: if Stop/Shutdown removed it while we
	// were dialing, tear down instead of orphaning a listener that nothing
	// can stop any more.
	ts.mu.Lock()
	cur, ok := ts.tunnels[sessionID]
	if !ok || cur.quit != quit {
		ts.mu.Unlock()
		listener.Close()
		closeClients(clients)
		return 0, fmt.Errorf("tunnel %s stopped while establishing", sessionID)
	}
	ts.tunnels[sessionID] = &tunnelEntry{
		sshClients: clients,
		listener:   listener,
		quit:       quit,
	}
	ts.mu.Unlock()

	for i, hop := range clients {
		// Per-connection keepalive switch/cadence (issue #1696): hop i rides
		// chain[i]'s config. Servers that reject global requests need the
		// user-off escape hatch here just like the terminal session.
		if ka := sshKeepAliveCadence(chain[i]); ka > 0 {
			go tunnelKeepAlive(hop, quit, ka, "session="+sessionID)
		}
	}

	return localPort, nil
}

// tunnelKeepAlive periodically pings the tunnel's SSH connection with a
// send-only global keepalive request (cadence from the hop's connection
// config) purely to keep traffic flowing so an idle jump-host hop isn't
// dropped by a server/NAT/firewall idle timeout. It does not wait for a reply
// or tear the connection down: a dead hop surfaces as EOF on the forwarded
// sessions riding it, and the OS TCP keepalive covers a silently-dropped
// socket. Callers skip the goroutine when the config disables the keepalive.
func tunnelKeepAlive(client *ssh.Client, quit chan struct{}, interval time.Duration, label string) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// wantReply=false: crypto/ssh takes no lock and returns
			// immediately, so a slow/silent jump host can never stall this loop.
			_, _, _ = client.SendRequest("keepalive@openssh.com", false, nil)

		case <-quit:
			return
		}
	}
}

// Stop closes the tunnel and SSH connections for the given session. Safe on a
// reservation entry (a dial still in flight): closing quit cancels it, and the
// dialing Start tears down whatever it produced when it finds the reservation
// gone.
func (ts *TunnelService) Stop(sessionID string) {
	ts.mu.Lock()
	entry, ok := ts.tunnels[sessionID]
	if ok {
		delete(ts.tunnels, sessionID)
	}
	ts.mu.Unlock()
	if !ok {
		return
	}

	// Close outside the lock: closing sockets is I/O and must not block
	// other tunnel bookkeeping.
	close(entry.quit)
	if entry.listener != nil {
		entry.listener.Close()
	}
	closeClients(entry.sshClients)
}

// Shutdown closes all tunnels. Call on app shutdown.
func (ts *TunnelService) Shutdown() {
	ts.mu.Lock()
	ts.closed = true
	userIDs := make([]string, 0, len(ts.userTunnels))
	for id, entry := range ts.userTunnels {
		entry.cancel()
		userIDs = append(userIDs, id)
	}
	entries := make([]*tunnelEntry, 0, len(ts.tunnels))
	for id, entry := range ts.tunnels {
		entries = append(entries, entry)
		delete(ts.tunnels, id)
	}
	ts.mu.Unlock()

	for _, id := range userIDs {
		ts.StopTunnel(id)
	}
	for _, entry := range entries {
		close(entry.quit)
		if entry.listener != nil {
			entry.listener.Close()
		}
		closeClients(entry.sshClients)
	}
}
