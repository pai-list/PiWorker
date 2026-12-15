import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const SOLOHOST_DIR = resolve(process.cwd(), 'solohost');

describe('PAI Universe Pi SoloHost Distribution Template', () => {
  const composeRaw = readFileSync(resolve(SOLOHOST_DIR, 'docker-compose.yml'), 'utf8');
  const configRaw = readFileSync(resolve(SOLOHOST_DIR, 'config_options.yml'), 'utf8');
  const envExampleRaw = readFileSync(resolve(SOLOHOST_DIR, '.env.example'), 'utf8');
  const manifest = JSON.parse(
    readFileSync(resolve(SOLOHOST_DIR, 'solohost.manifest.json'), 'utf8')
  ) as {
    name: string;
    piDesktop: {
      composeFile: string;
      configOptionsFile: string;
      entryService: string;
      entryPort: number;
    };
    identity: { didFormat: string; claimUrl: string; piverifyDiscovery: string };
    mcp: { paiGateway: string; piDevelopersOfficial: string };
    services: string[];
  };

  it('declares all three sovereign services with restart policies and healthchecks', () => {
    for (const svc of ['piworker-engine', 'pai-agent-runtime', 'auraos-console']) {
      expect(composeRaw).toContain(`${svc}:`);
      expect(manifest.services).toContain(svc);
    }
    const restartMatches = composeRaw.match(/restart:\s*unless-stopped/g) ?? [];
    expect(restartMatches.length).toBe(3);

    const healthMatches = composeRaw.match(/healthcheck:/g) ?? [];
    expect(healthMatches.length).toBe(3);
  });

  it('wires canonical AxiomID identity, PiVerify, and Official Pi Developers MCP', () => {
    expect(manifest.identity.didFormat).toBe('did:axiom:pi:<uid>');
    expect(manifest.identity.claimUrl).toBe('https://axiomid.app/claim');
    expect(manifest.identity.piverifyDiscovery).toBe(
      'https://piverify.axiomid.app/.well-known/piverify.json'
    );
    expect(manifest.mcp.paiGateway).toBe('https://mcp.axiomid.app/mcp');
    expect(manifest.mcp.piDevelopersOfficial).toBe('https://developers.minepi.com/mcp');
    expect(composeRaw).toContain('https://piverify.axiomid.app');
    expect(composeRaw).toContain('https://mcp.axiomid.app');
    expect(composeRaw).toContain('https://developers.minepi.com/mcp');
  });

  it('declares every docker-compose ${VAR} in config_options.yml and .env.example', () => {
    const varMatches = Array.from(composeRaw.matchAll(/\$\{([A-Z0-9_]+)/g)).map((m) => m[1]);
    const uniqueVars = Array.from(new Set(varMatches));
    expect(uniqueVars.length).toBeGreaterThanOrEqual(8);

    for (const envVar of uniqueVars) {
      expect(configRaw).toContain(`name: ${envVar}`);
      expect(envExampleRaw).toContain(`${envVar}=`);
    }
  });

  it('never hardcodes default secrets or dev tokens in docker-compose.yml', () => {
    expect(composeRaw).not.toContain('SOVEREIGN_DEV_TOKEN');
    expect(composeRaw).toContain('SOVEREIGN_AUTH_TOKEN:?');
    expect(composeRaw).toContain('AXIOMID_HUMAN_DID:?');
  });
});
