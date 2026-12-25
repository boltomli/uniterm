// Frontend-side identity resolution for the remote-desktop family (RDP/VNC/
// SPICE). Those protocols run in WASM clients inside the webview, which read
// the credentials straight off the panel config — the backend's
// MaterializeIdentity output never reaches them. The resolution therefore
// happens here, from the identity store the frontend already holds decrypted.
//
// Only password-type identities can drive these protocols (no private-key
// concept), so key/keyText references resolve to null. The user field is the
// explicit per-connection override (issue #959 semantics): non-empty wins,
// empty falls back to the identity's username. Password-only authentication
// ignores the user part.
import type { ConnectionConfig } from '../types/session'
import type { Identity } from '../types/identity'
import { ResolveIdentitySecret } from '../../bindings/github.com/ys-ll/uniterm/app'

export interface ResolvedIdentityCredentials {
  user: string
  password: string
}

/** Minimal view of the identity store needed for on-demand resolution. */
export interface IdentityVault {
  readonly identities: Identity[]
  load(): Promise<unknown>
}

export function resolveIdentityCredentials(
  config: ConnectionConfig,
  identities: Identity[]
): ResolvedIdentityCredentials | null {
  if (config.authType !== 'identity' || !config.identityId) return null
  const identity = identities.find(i => i.id === config.identityId)
  if (!identity || identity.authType !== 'password') return null
  return {
    user: config.user || identity.username || '',
    password: identity.password || '',
  }
}

// LoadIdentities ships redacted identities (password blanked, hasPassword is
// the presence flag), so clients that need the plaintext in the renderer must
// (1) wait for the vault to load on a fresh window and (2) fetch the referenced
// secret by ID when the store copy has no password. Shared by the VNC/SPICE
// tab contents and the RDP credential composable.
export async function resolveIdentityCredentialsAsync(
  config: ConnectionConfig,
  vault: IdentityVault
): Promise<ResolvedIdentityCredentials | null> {
  let identity = resolveIdentityCredentials(config, vault.identities)
  if (!identity && config.authType === 'identity' && config.identityId) {
    await vault.load()
    identity = resolveIdentityCredentials(config, vault.identities)
  }
  if (!identity || identity.password) return identity
  if (!config.identityId) return identity
  try {
    const secret = await ResolveIdentitySecret(config.identityId) as { password?: string }
    return secret?.password ? { ...identity, password: secret.password } : identity
  } catch {
    return identity
  }
}
