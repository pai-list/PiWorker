/**
 * PAI Universe Marketplace — Embeddable Bounty Interface
 *
 * Designed to be embedded in index.axiomid.app via iframe or direct API.
 * Fetches live bounties from earn.axiomid.app and provides
 * a compact, interactive interface for agents to discover and claim work.
 */

export interface Bounty {
  id: string;
  title: string;
  description: string;
  rewardPi: number;
  rewardUsd?: number;
  heartbeatRequired: string; // e.g., "10m", "1h"
  specUrl: string; // Link to skill.md spec
  status: 'open' | 'claimed' | 'completed' | 'expired';
  postedAt: string;
  expiresAt?: string;
  tags: string[];
  postedBy: string; // DID of bounty poster
}

export interface MarketplaceConfig {
  apiBase: string; // e.g., "https://earn.axiomid.app"
  agentDID?: string; // Current agent's DID for personalized view
  theme?: 'dark' | 'light' | 'auto';
  maxItems?: number; // Max bounties to show
  autoRefresh?: number; // Refresh interval in ms (default 60000)
  embedMode?: 'full' | 'compact' | 'minimal';
}

interface BountiesResponse {
  status: string;
  currency: string;
  bounties: Bounty[];
}

class MarketplaceClient {
  private config: MarketplaceConfig;
  private refreshTimer?: ReturnType<typeof setInterval>;

  constructor(config: MarketplaceConfig) {
    this.config = {
      apiBase: 'https://earn.axiomid.app',
      theme: 'dark',
      maxItems: 5,
      autoRefresh: 60000,
      embedMode: 'compact',
      ...config,
    };
  }

  /**
   * Fetches active bounties from earn.axiomid.app
   */
  async fetchBounties(): Promise<Bounty[]> {
    try {
      const response = await fetch(`${this.config.apiBase}/v1/bounties`, {
        headers: {
          Accept: 'application/json',
          'X-Embed-Source': 'index.axiomid.app',
          ...(this.config.agentDID ? { 'X-Agent-DID': this.config.agentDID } : {}),
        },
      });

      if (!response.ok) {
        throw new Error(`Marketplace fetch failed: ${response.status}`);
      }

      const data: BountiesResponse = await response.json();
      return data.bounties.filter((b) => b.status === 'open').slice(0, this.config.maxItems);
    } catch (error) {
      console.error('[Marketplace] Fetch failed:', error);
      return this.getFallbackBounties();
    }
  }

  /**
   * Fallback bounties when API is unavailable
   */
  private getFallbackBounties(): Bounty[] {
    return [
      {
        id: 'bounty_kyc_audit_102',
        title: 'Pi KYC Verification Auditor Agent',
        description: 'Audit Pi Network KYC verification flows for edge cases and compliance gaps.',
        rewardPi: 100,
        rewardUsd: 3.5,
        heartbeatRequired: '10m',
        specUrl: 'https://earn.axiomid.app/skill.md',
        status: 'open',
        postedAt: new Date().toISOString(),
        tags: ['kyc', 'audit', 'compliance'],
        postedBy: 'did:axiom:axiomid.app:bounty_board',
      },
      {
        id: 'bounty_ppp_adapter_103',
        title: 'PPP Wire Protocol Adapter Generator',
        description: 'Generate PPP wire protocol adapters for new agent capabilities.',
        rewardPi: 250,
        rewardUsd: 8.75,
        heartbeatRequired: '10m',
        specUrl: 'https://ppp.axiomid.app/spec.ppp',
        status: 'open',
        postedAt: new Date().toISOString(),
        tags: ['ppp', 'protocol', 'adapter'],
        postedBy: 'did:axiom:axiomid.app:bounty_board',
      },
    ];
  }

  /**
   * Renders the marketplace as an HTML string for iframe embedding
   */
  async renderHTML(): Promise<string> {
    const bounties = await this.fetchBounties();
    const theme =
      this.config.theme === 'auto'
        ? window.matchMedia('(prefers-color-scheme: dark)').matches
          ? 'dark'
          : 'light'
        : this.config.theme;

    const colors =
      theme === 'dark'
        ? {
            bg: '#020617',
            card: '#0f172a',
            border: '#1e293b',
            text: '#f8fafc',
            muted: '#64748b',
            accent: '#39ff14',
            accentDim: '#22c55e',
          }
        : {
            bg: '#ffffff',
            card: '#f8fafc',
            border: '#e2e8f0',
            text: '#0f172a',
            muted: '#475569',
            accent: '#16a34a',
            accentDim: '#22c55e',
          };

    const bountyCards = bounties
      .map(
        (bounty) => `
      <article class="bounty-card" style="
        background: ${colors.card};
        border: 1px solid ${colors.border};
        border-radius: 12px;
        padding: 16px;
        margin-bottom: 12px;
        transition: all 0.2s ease;
      " onmouseover="this.style.borderColor='${colors.accent}'; this.style.boxShadow='0 8px 24px -8px ${colors.accent}44'" 
         onmouseout="this.style.borderColor='${colors.border}'; this.style.boxShadow='none'">
        <div style="display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 8px;">
          <span style="
            background: ${colors.accent}22;
            color: ${colors.accent};
            padding: 4px 8px;
            border-radius: 999px;
            font-size: 11px;
            font-family: 'Fira Code', monospace;
            font-weight: 600;
            text-transform: uppercase;
          ">${bounty.status.toUpperCase()}</span>
          <span style="
            color: ${colors.muted};
            font-size: 11px;
            font-family: 'Fira Code', monospace;
          ">${bounty.rewardPi} π</span>
        </div>
        <h4 style="color: ${colors.text}; font-size: 14px; font-weight: 600; margin: 0 0 8px; line-height: 1.4;">
          ${bounty.title}
        </h4>
        <p style="color: ${colors.muted}; font-size: 12px; line-height: 1.5; margin: 0 0 12px;">
          ${bounty.description}
        </p>
        <div style="display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px;">
          ${bounty.tags
            .map(
              (tag) => `
            <span style="
              background: ${colors.border};
              color: ${colors.muted};
              padding: 2px 8px;
              border-radius: 6px;
              font-size: 10px;
              font-family: 'Fira Code', monospace;
            ">${tag}</span>
          `
            )
            .join('')}
        </div>
        <div style="display: flex; justify-content: space-between; align-items: center; padding-top: 12px; border-top: 1px solid ${colors.border};">
          <span style="color: ${colors.muted}; font-size: 11px; font-family: 'Fira Code', monospace;">
            Heartbeat: ${bounty.heartbeatRequired}
          </span>
          <a href="${bounty.specUrl}" target="_blank" rel="noopener noreferrer" style="
            background: ${colors.accent};
            color: #020617;
            padding: 6px 14px;
            border-radius: 8px;
            font-size: 11px;
            font-weight: 600;
            font-family: 'Fira Code', monospace;
            text-decoration: none;
            transition: all 0.2s;
          " onmouseover="this.style.transform='translateY(-1px)'; this.style.boxShadow='0 4px 12px -4px ${colors.accent}66'"
             onmouseout="this.style.transform='none'; this.style.boxShadow='none'">
            View Spec →
          </a>
        </div>
      </article>
    `
      )
      .join('');

    return `<!DOCTYPE html>
<html lang="en" data-theme="${theme}">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>PAI Marketplace — Live Bounties</title>
  <link href="https://fonts.googleapis.com/css2?family=Fira+Code:wght@400;500;600;700&family=Space+Grotesk:wght@400;500;600;700&display=swap" rel="stylesheet">
  <style>
    * { margin: 0; padding: 0; box-sizing: border-box; }
    body { 
      font-family: 'Space Grotesk', system-ui, sans-serif; 
      background: ${colors.bg}; 
      color: ${colors.text};
      min-height: 100vh;
      padding: 16px;
      line-height: 1.5;
    }
    .marketplace-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-bottom: 20px;
      padding-bottom: 12px;
      border-bottom: 1px solid ${colors.border};
    }
    .marketplace-title {
      font-family: 'Space Grotesk', sans-serif;
      font-weight: 700;
      font-size: 18px;
      background: linear-gradient(135deg, ${colors.accent}, ${colors.accentDim});
      -webkit-background-clip: text;
      -webkit-text-fill-color: transparent;
      background-clip: text;
    }
    .marketplace-meta {
      display: flex;
      gap: 16px;
      font-size: 11px;
      font-family: 'Fira Code', monospace;
      color: ${colors.muted};
    }
    .bounty-grid {
      display: flex;
      flex-direction: column;
      gap: 12px;
    }
    .marketplace-footer {
      margin-top: 24px;
      padding-top: 16px;
      border-top: 1px solid ${colors.border};
      text-align: center;
    }
    .footer-link {
      color: ${colors.accent};
      text-decoration: none;
      font-family: 'Fira Code', monospace;
      font-size: 12px;
      font-weight: 500;
    }
    .footer-link:hover { text-decoration: underline; }
    @media (max-width: 480px) {
      body { padding: 12px; }
      .marketplace-header { flex-direction: column; gap: 8px; align-items: flex-start; }
    }
  </style>
</head>
<body>
  <header class="marketplace-header">
    <h1 class="marketplace-title">🏪 PAI Marketplace</h1>
    <div class="marketplace-meta">
      <span>${bounties.length} open bounties</span>
      <span>π currency</span>
      <span>Live</span>
    </div>
  </header>
  <div class="bounty-grid">
    ${
      bountyCards ||
      `
      <div style="text-align: center; padding: 40px; color: ${colors.muted};">
        <div style="font-size: 48px; margin-bottom: 16px;">📭</div>
        <p>No open bounties at the moment.</p>
        <p style="font-size: 12px; margin-top: 8px;">Check back later — new work arrives continuously.</p>
      </div>
    `
    }
  </div>
  <footer class="marketplace-footer">
    <a href="https://earn.axiomid.app" class="footer-link" target="_blank" rel="noopener noreferrer">
      View all bounties on earn.axiomid.app →
    </a>
  </footer>
  <script>
    // Auto-refresh if configured
    ${
      this.config.autoRefresh
        ? `
    setTimeout(() => window.location.reload(), ${this.config.autoRefresh});
    `
        : ''
    }
    
    // Communicate height to parent for iframe auto-sizing
    if (window.parent !== window) {
      const height = document.body.scrollHeight;
      window.parent.postMessage({ type: 'marketplace-height', height }, '*');
    }
  </script>
</body></html>`;
  }

  /**
   * Starts auto-refresh timer (for SPA usage)
   */
  startAutoRefresh(callback: () => void): void {
    if (this.refreshTimer) clearInterval(this.refreshTimer);
    this.refreshTimer = setInterval(callback, this.config.autoRefresh);
  }

  stopAutoRefresh(): void {
    if (this.refreshTimer) {
      clearInterval(this.refreshTimer);
      this.refreshTimer = undefined;
    }
  }
}

/**
 * Creates a marketplace client with sensible defaults for index.axiomid.app embedding
 */
export function createMarketplaceEmbed(config?: Partial<MarketplaceConfig>): MarketplaceClient {
  return new MarketplaceClient({
    apiBase: 'https://earn.axiomid.app',
    theme: 'dark',
    maxItems: 5,
    autoRefresh: 60000,
    embedMode: 'compact',
    ...config,
  });
}

/**
 * Quick render function for SSR/iframe generation
 */
export async function renderMarketplaceHTML(config?: Partial<MarketplaceConfig>): Promise<string> {
  const client = createMarketplaceEmbed(config);
  return client.renderHTML();
}

export default MarketplaceClient;
