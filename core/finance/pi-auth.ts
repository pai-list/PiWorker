/**
 * AMRIKYY LAB :: SOVEREIGN FINANCE
 * Pi Network Authentication Kernel — Connected to AxiomID Sovereign Identity
 *
 * Uses openid.axiomid.app as the single source of truth for identity.
 * No separate auth system — AxiomID is the sovereign identity provider.
 */

export interface PiUser {
  uid: string;
  username: string;
  accessToken: string;
  did: string; // did:axiom:axiomid.app:<uuid>
  walletPubkey: string; // Solana-compatible pubkey
  reputation: number; // AxiomID reputation score
}

interface PiSDK {
  authenticate: (
    scopes: string[],
    onIncompletePaymentFound: (payment: unknown) => void
  ) => Promise<{
    user: { uid: string; username: string };
    accessToken: string;
  }>;
}

interface AxiomIdentity {
  did: string;
  wallet_pubkey: string;
  reputation: number;
  network: 'pi-network' | 'solana';
}

/**
 * Fetches the sovereign AxiomID identity from openid.axiomid.app
 * This is the single source of truth for identity across the PAI Universe.
 */
async function fetchAxiomIdentity(uid: string): Promise<AxiomIdentity> {
  const response = await fetch(`https://openid.axiomid.app/api/identity/${uid}`, {
    headers: {
      Accept: 'application/json',
      'X-Requested-With': 'PiWorker-OS',
    },
  });

  if (!response.ok) {
    throw new Error(`Failed to fetch AxiomID identity: ${response.status}`);
  }

  const data = await response.json();
  return {
    did: data.did,
    wallet_pubkey: data.wallet_pubkey,
    reputation: data.reputation || 50,
    network: 'pi-network',
  };
}

/**
 * Initiates authentication through AxiomID (openid.axiomid.app) + Pi SDK.
 * This is the unified auth flow — no separate PiWorker auth system.
 */
export async function authenticateSovereignWallet(): Promise<PiUser> {
  return new Promise((resolve, reject) => {
    // Server/Node mode: return system identity
    if (typeof globalThis.window === 'undefined') {
      console.log('[PI-AUTH] Server mode — resolving system identity');
      resolve({
        uid: 'SYSTEM_ROOT',
        username: 'amrikyy_root',
        accessToken: 'n/a',
        did: 'did:axiom:axiomid.app:system_root',
        walletPubkey: 'SYSTEM_WALLET',
        reputation: 100,
      });
      return;
    }

    const win = globalThis.window as unknown as { Pi: PiSDK };
    if (!win.Pi) {
      reject(new Error('Pi Network SDK not found in window context.'));
      return;
    }

    const Pi = win.Pi;

    // Step 1: Pi SDK authentication (payments + username)
    Pi.authenticate(['payments', 'username'], onIncompletePaymentFound)
      .then(async (auth) => {
        const uid = auth.user.uid;

        // Step 2: Resolve sovereign AxiomID identity from openid.axiomid.app
        try {
          const axiomIdentity = await fetchAxiomIdentity(uid);

          resolve({
            uid: auth.user.uid,
            username: auth.user.username,
            accessToken: auth.accessToken,
            did: axiomIdentity.did,
            walletPubkey: axiomIdentity.wallet_pubkey,
            reputation: axiomIdentity.reputation,
          });
        } catch (err) {
          console.error('[PI-AUTH] Failed to resolve AxiomID identity:', err);
          // Fallback: use Pi UID with generated DID
          resolve({
            uid: auth.user.uid,
            username: auth.user.username,
            accessToken: auth.accessToken,
            did: `did:axiom:axiomid.app:${uid}`,
            walletPubkey: 'unknown',
            reputation: 50,
          });
        }
      })
      .catch((err: unknown) => {
        console.error('[PI_AUTH] Sovereign Failure:', err);
        reject(err);
      });
  });
}

/**
 * Handle incomplete payments to ensure financial integrity.
 */
function onIncompletePaymentFound(payment: unknown) {
  const p = payment as { identifier: string };
  console.warn('[PI_FINANCE] Incomplete payment detected for tx:', p?.identifier);
  // Future: Resolve via backend check against openid.axiomid.app
}

/**
 * Verifies a PiUser's identity against openid.axiomid.app
 * Used by other modules to validate agent identity
 */
export async function verifyIdentity(uid: string): Promise<boolean> {
  try {
    const response = await fetch(`https://openid.axiomid.app/api/identity/${uid}/verify`, {
      method: 'POST',
      headers: { Accept: 'application/json' },
    });
    return response.ok;
  } catch {
    return false;
  }
}

/**
 * Gets the AxiomID DID for a Pi UID
 * Used by other modules for cross-layer identity
 */
export async function getAxiomDID(uid: string): Promise<string> {
  try {
    const identity = await fetchAxiomIdentity(uid);
    return identity.did;
  } catch {
    return `did:axiom:axiomid.app:${uid}`;
  }
}
