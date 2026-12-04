package copilot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sdk "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

// Pending device-code flows are bounded: an abandoned flow keeps an SDK
// session alive, so both a hard cap and a TTL apply.
const (
	maxPendingLogins = 4
	defaultLoginTTL  = 15 * time.Minute
	maxLoginTTL      = 30 * time.Minute
)

type pendingLogin struct {
	session   *sdk.Session
	flowID    string
	expiresAt time.Time
	busy      bool
}

// Manager owns the Copilot SDK runtime. Runtime-owned credentials stay inside
// the user's Copilot profile; only account summaries and one-time codes cross
// the uniTerm binding boundary.
type Manager struct {
	openURL func(string) error

	startOnce sync.Once
	startErr  error
	client    *sdk.Client

	mu           sync.Mutex
	authSession  *sdk.Session
	pendingLogin map[string]*pendingLogin
}

func NewManager(openURL func(string) error) *Manager {
	return &Manager{openURL: openURL, pendingLogin: make(map[string]*pendingLogin)}
}

func copilotClientOptions(home string) *sdk.ClientOptions {
	return &sdk.ClientOptions{
		// ModeEmpty intentionally disables the runtime's OS keychain adapter.
		// Keep the keychain-capable mode and constrain each uniTerm session with
		// an explicit AvailableTools allowlist instead.
		Mode: sdk.ModeCodingAgent,
		// COPILOT_HOME (see copilotHome) and COPILOT_SDK_DEFAULT_CONNECTION are
		// environment inputs: whoever controls the process environment controls
		// the runtime profile directory and the hosting mode, which is the same
		// trust level as the user account running uniTerm.
		Runtime:    sdk.ForDefault(&sdk.OwnedRuntimeOptions{BaseDirectory: home}),
		ClientInfo: &sdk.ClientInfo{ApplicationName: "uniTerm"},
	}
}

// validateRuntimeEnv rejects an unusable COPILOT_SDK_DEFAULT_CONNECTION value
// before the SDK sees it: sdk.ForDefault panics on anything other than "",
// "inprocess" or "stdio", and a panic there would take the whole app down.
func validateRuntimeEnv() error {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COPILOT_SDK_DEFAULT_CONNECTION"))) {
	case "", "inprocess", "stdio":
		return nil
	default:
		return errors.New("COPILOT_SDK_DEFAULT_CONNECTION must be \"inprocess\", \"stdio\" or unset")
	}
}

func (m *Manager) start(ctx context.Context) error {
	m.startOnce.Do(func() {
		m.startErr = m.startRuntime(ctx)
	})
	return m.startErr
}

func (m *Manager) startRuntime(ctx context.Context) (err error) {
	// The SDK panics on a malformed runtime configuration (unrecognized
	// connection mode, bad embedded-CLI hash config). A misconfigured
	// environment must surface as an error, never as an app crash.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("start Copilot runtime: %v", r)
		}
	}()
	if err := validateRuntimeEnv(); err != nil {
		return err
	}
	home, err := copilotHome()
	if err != nil {
		return err
	}
	client := sdk.NewClient(copilotClientOptions(home))
	if err := client.Start(ctx); err != nil {
		_ = client.Stop()
		return fmt.Errorf("start Copilot runtime: %w", err)
	}
	m.client = client
	return nil
}

func copilotHome() (string, error) {
	if configured := os.Getenv("COPILOT_HOME"); configured != "" {
		return filepath.Abs(configured)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve Copilot profile directory: %w", err)
	}
	return filepath.Join(home, ".copilot"), nil
}

func (m *Manager) session(ctx context.Context) (*sdk.Session, error) {
	if err := m.start(ctx); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.authSession != nil {
		return m.authSession, nil
	}
	session, err := m.client.CreateSession(ctx, &sdk.CreateSessionOptions{
		ClientName: "uniTerm",
		Tools: sdk.SessionToolOptions{
			// Keep this auth session limited to account RPCs; no model or host
			// tool execution surface is available in this session.
			AvailableTools: []string{},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create Copilot account session: %w", err)
	}
	m.authSession = session
	return session, nil
}

// Accounts returns credential-free GitHub account summaries from the runtime.
func (m *Manager) Accounts(ctx context.Context) ([]AccountSummary, error) {
	session, err := m.session(ctx)
	if err != nil {
		return nil, err
	}
	refresh := true
	accounts, err := session.RPC.Accounts.List(ctx, &rpc.AccountsListRequest{Refresh: &refresh})
	if err != nil {
		return nil, fmt.Errorf("list Copilot accounts: %w", err)
	}
	return SummarizeAccounts(*accounts), nil
}

// loginTTL turns a challenge's ExpiresIn into an absolute deadline, clamped
// so a hostile or bogus value cannot pin a flow open indefinitely.
func loginTTL(expiresIn int64) time.Time {
	ttl := defaultLoginTTL
	if expiresIn > 0 {
		ttl = time.Duration(expiresIn) * time.Second
	}
	if ttl > maxLoginTTL {
		ttl = maxLoginTTL
	}
	return time.Now().Add(ttl)
}

// prunePendingLoginsLocked drops expired flows and returns them so the caller
// can cancel them outside the lock.
func (m *Manager) prunePendingLoginsLocked(now time.Time) []*pendingLogin {
	var expired []*pendingLogin
	for id, pending := range m.pendingLogin {
		if now.After(pending.expiresAt) {
			expired = append(expired, pending)
			delete(m.pendingLogin, id)
		}
	}
	return expired
}

// cancelFlows best-effort cancels abandoned device flows so the runtime does
// not keep polling for a code nobody will enter.
func cancelFlows(ctx context.Context, flows []*pendingLogin) {
	for _, pending := range flows {
		if pending == nil || pending.session == nil || pending.flowID == "" {
			continue
		}
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = pending.session.RPC.Accounts.Login().Cancel(cancelCtx, &rpc.AuthLoginCancelRequest{FlowID: pending.flowID})
		cancel()
	}
}

// BeginSignIn starts GitHub's device authorization flow and opens the
// verification page in the system browser when a browser opener is available.
func (m *Manager) BeginSignIn(ctx context.Context) (LoginChallenge, error) {
	session, err := m.session(ctx)
	if err != nil {
		return LoginChallenge{}, err
	}
	method := rpc.AuthLoginMethodDeviceCode
	begun, err := session.RPC.Accounts.Login().Begin(ctx, &rpc.AuthLoginBeginRequest{
		Kind:   rpc.LoginProviderKindGitHub,
		Method: &method,
	})
	if err != nil {
		return LoginChallenge{}, fmt.Errorf("begin GitHub Copilot sign-in: %w", err)
	}
	challenge, err := ChallengeFromStep(begun.Step)
	if err != nil {
		_, _ = session.RPC.Accounts.Login().Cancel(ctx, &rpc.AuthLoginCancelRequest{FlowID: begun.FlowID})
		return LoginChallenge{}, err
	}
	challenge.FlowID = begun.FlowID
	m.mu.Lock()
	expired := m.prunePendingLoginsLocked(time.Now())
	overLimit := len(m.pendingLogin) >= maxPendingLogins
	if !overLimit {
		m.pendingLogin[begun.FlowID] = &pendingLogin{
			session:   session,
			flowID:    begun.FlowID,
			expiresAt: loginTTL(challenge.ExpiresIn),
		}
	}
	m.mu.Unlock()
	cancelFlows(ctx, expired)
	if overLimit {
		_, _ = session.RPC.Accounts.Login().Cancel(ctx, &rpc.AuthLoginCancelRequest{FlowID: begun.FlowID})
		return LoginChallenge{}, errors.New("too many pending GitHub Copilot sign-in flows; finish one or wait for the others to expire")
	}
	if m.openURL != nil {
		if err := m.openURL(challenge.VerificationURI); err != nil {
			m.mu.Lock()
			delete(m.pendingLogin, begun.FlowID)
			m.mu.Unlock()
			_, _ = session.RPC.Accounts.Login().Cancel(ctx, &rpc.AuthLoginCancelRequest{FlowID: begun.FlowID})
			return LoginChallenge{}, fmt.Errorf("open GitHub device authorization page: %w", err)
		}
	}
	return challenge, nil
}

// CompleteSignIn advances the runtime's device-code polling flow after the user
// confirms authorization. The SDK performs the polling and retains credentials.
func (m *Manager) CompleteSignIn(ctx context.Context, flowID string) ([]AccountSummary, error) {
	m.mu.Lock()
	pending := m.pendingLogin[flowID]
	if pending != nil && time.Now().After(pending.expiresAt) {
		delete(m.pendingLogin, flowID)
		pending = nil
	}
	if pending == nil {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in flow was not found or has expired")
	}
	if pending.busy {
		m.mu.Unlock()
		return nil, errors.New("Copilot sign-in is already being completed")
	}
	pending.busy = true
	m.mu.Unlock()

	step, err := pending.session.RPC.Accounts.Login().Advance(ctx, &rpc.AuthLoginAdvanceRequest{FlowID: flowID})
	m.mu.Lock()
	delete(m.pendingLogin, flowID)
	m.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("complete GitHub Copilot sign-in: %w", err)
	}
	result, err := CompletedResultFromStep(step)
	if err != nil {
		return nil, err
	}
	if result.Status != rpc.AuthLoginResultStatusCompleted {
		return nil, LoginResultError(result.Status)
	}
	return m.Accounts(ctx)
}

// DisconnectAccount asks the Copilot runtime to remove its credentials for the
// selected account; uniTerm never reads, persists, or returns token material.
func (m *Manager) DisconnectAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return errors.New("Copilot account ID is required")
	}
	session, err := m.session(ctx)
	if err != nil {
		return err
	}
	_, err = session.RPC.Accounts.Logout(ctx, &rpc.AccountsLogoutRequest{AccountID: &accountID})
	if err != nil {
		return fmt.Errorf("disconnect Copilot account: %w", err)
	}
	return nil
}

// Close stops the runtime and closes its sessions. The SDK retains its own
// profile credentials; this method does not erase the user's Copilot data.
func (m *Manager) Close() error {
	if m.client == nil {
		return nil
	}
	return m.client.Stop()
}
