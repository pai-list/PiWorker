import crypto from 'node:crypto';

/**
 * PiWorker Sovereign Identity (did:axiom:axiomid.app)
 *
 * Aligned with AIX Format (L1 Identity Layer) — every agent DNA
 * is compatible across all 7 layers, not confined to PiWorker.
 *
 * Uses the AxiomID standard: did:axiom:axiomid.app:<uuid>
 * This ensures cross-layer compatibility with AxiomID, ADP, PAI-Memory, etc.
 */

export interface AgentDNA {
  did: string; // did:axiom:axiomid.app:<uuid>
  name: string;
  type: 'agent' | 'human' | 'hybrid';
  genesis: string; // ISO timestamp
  walletPubkey: string; // Solana-compatible public key
  reputation: number; // AxiomID reputation (0-100)
  capabilities: string[]; // Capability identifiers (e.g., "pi:payment", "memory:recall")
  sovereigntyLevel: string; // e.g., "1.0", "2.0"
  citizenship: string; // "PiWorker-OS" | "AxiomID" | etc.
  verificationMethods: VerificationMethod[];
  services: ServiceEndpoint[];
}

export interface VerificationMethod {
  id: string; // did#key-1
  type: string; // "Ed25519VerificationKey2020"
  controller: string; // did
  publicKeyMultibase: string; // base58btc encoded
}

export interface ServiceEndpoint {
  id: string; // did#service-name
  type: string; // e.g., "ProfitVortexService", "MemoryService"
  serviceEndpoint: string; // e.g., "https://memory.axiomid.app/api/agent/{did}"
}

export interface AgentPassport {
  '@context': string[];
  id: string; // did
  type: 'SovereignAgent';
  name: string;
  verificationMethod: VerificationMethod[];
  authentication: string[];
  service: ServiceEndpoint[];
  metadata: {
    citizenship: string;
    issuedAt: string;
    sovereigntyLevel: string;
    genomeHash: string; // SHA-256 of agent DNA
    aixFormatVersion: string; // e.g., "AIX/1.0"
  };
}

export class PiWorkerDID {
  private static readonly DOMAIN = 'axiomid.app';
  private static readonly AIX_FORMAT_VERSION = 'AIX/1.0';

  /**
   * Mints a new Sovereign DID and Passport aligned with AIX Format (L1).
   *
   * This DID is compatible across all PAI Universe layers:
   * - L1 Identity (AxiomID)
   * - L2 Runtime (pai-agent-kit)
   * - L3 Memory (PAI-Memory)
   * - L4 Protocol (ADP, pai-mcp, PAI-Protocol)
   * - L5 Workspace (PAI-Gspace, PAI-Email-Agent)
   * - L6 Discovery (ADP)
   * - L7 Skills (pai-skills, pai-atom)
   */
  static generate(
    agentName: string,
    options: Partial<AgentDNA> = {}
  ): { did: string; passport: AgentPassport; dna: AgentDNA } {
    const uuid = options.did?.split(':').pop() || crypto.randomUUID();
    const did = `did:axiom:${this.DOMAIN}:${uuid}`;
    const walletPubkey = options.walletPubkey || this.generateWalletPubkey();
    const reputation = options.reputation ?? 50;
    const sovereigntyLevel = options.sovereigntyLevel || '1.0';
    const citizenship = options.citizenship || 'PiWorker-OS';
    const type = options.type || 'agent';
    const capabilities = options.capabilities || ['pi:payment', 'memory:recall', 'skill:execute'];
    const sovereigntyLevelNum = parseFloat(sovereigntyLevel);

    // Generate verification method (Ed25519)
    const keyId = `${did}#key-1`;
    const publicKeyMultibase =
      options.verificationMethods?.[0]?.publicKeyMultibase ||
      `z${crypto.randomBytes(32).toString('base64url')}`;

    const verificationMethods: VerificationMethod[] = [
      {
        id: keyId,
        type: 'Ed25519VerificationKey2020',
        controller: did,
        publicKeyMultibase,
      },
    ];

    // Define service endpoints for cross-layer integration
    const services: ServiceEndpoint[] = [
      {
        id: `${did}#memory`,
        type: 'MemoryService',
        serviceEndpoint: `https://memory.axiomid.app/api/agent/${did}`,
      },
      {
        id: `${did}#skills`,
        type: 'SkillService',
        serviceEndpoint: `https://skills.axiomid.app/api/agent/${did}`,
      },
      {
        id: `${did}#payments`,
        type: 'PaymentService',
        serviceEndpoint: `https://earn.axiomid.app/api/agent/${did}`,
      },
      {
        id: `${did}#auth`,
        type: 'AuthService',
        serviceEndpoint: `https://auth.axiomid.app/api/agent/${did}`,
      },
      {
        id: `${did}#discovery`,
        type: 'DiscoveryService',
        serviceEndpoint: `https://adp.axiomid.app/api/agent/${did}`,
      },
      ...(options.services || []),
    ];

    // Build the DNA (core identity data)
    const dna: AgentDNA = {
      did,
      name: options.name || 'Unnamed Agent',
      type,
      genesis: new Date().toISOString(),
      walletPubkey,
      reputation,
      capabilities,
      sovereigntyLevel,
      citizenship,
      verificationMethods,
      services,
    };

    // Build the passport (W3C DID + AIX Format extensions)
    const passport: AgentPassport = {
      '@context': [
        'https://www.w3.org/ns/did/v1',
        'https://aix-format.pai-universe.org/contexts/v1.jsonld',
      ],
      id: did,
      type: 'SovereignAgent',
      name: options.name || 'Unnamed Agent',
      verificationMethod: verificationMethods,
      authentication: [keyId],
      service: services,
      metadata: {
        citizenship,
        issuedAt: new Date().toISOString(),
        sovereigntyLevel,
        genomeHash: this.computeGenomeHash(dna),
        aixFormatVersion: this.AIX_FORMAT_VERSION,
      },
    };

    return { did, passport, dna };
  }

  /**
   * Computes a deterministic genome hash from the agent DNA.
   * Used for identity verification and tamper detection.
   */
  private static computeGenomeHash(dna: AgentDNA): string {
    const hashInput = JSON.stringify({
      did: dna.did,
      name: dna.name,
      type: dna.type,
      genesis: dna.genesis,
      walletPubkey: dna.walletPubkey,
      capabilities: dna.capabilities.sort(),
      sovereigntyLevel: dna.sovereigntyLevel,
      citizenship: dna.citizenship,
    });
    return crypto.createHash('sha256').update(hashInput).digest('hex');
  }

  /**
   * Generates a mock Solana-compatible wallet public key.
   * In production, this would use actual Ed25519 key generation.
   */
  private static generateWalletPubkey(): string {
    const chars = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
    let result = '';
    for (let i = 0; i < 44; i++) {
      result += chars.charAt(Math.floor(Math.random() * chars.length));
    }
    return result;
  }

  /**
   * Resolves a did:axiom:axiomid.app DID to its public profile.
   * Queries openid.axiomid.app for the authoritative record.
   */
  static async resolve(did: string): Promise<Partial<AgentDNA> | null> {
    if (!did.startsWith(`did:axiom:${this.DOMAIN}`)) return null;

    try {
      const response = await fetch(`https://openid.axiomid.app/api/did/resolve/${did}`, {
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) return null;
      return await response.json();
    } catch {
      return null;
    }
  }

  /**
   * Verifies a genome hash against the current DNA.
   * Used for tamper detection and integrity checks.
   */
  static verifyGenomeHash(dna: AgentDNA, expectedHash: string): boolean {
    return this.computeGenomeHash(dna) === expectedHash;
  }
}
