# PAI Universe — Pi Desktop SoloHost Template

> Run **AuraOS + PAI-Agent-Kit + PiWorker** locally on your own machine via **Pi Desktop SoloHost (v0.6.2+)** and control your sovereign AI agent from anywhere inside **Pi Browser** using your verified **AxiomID** (`did:axiom:pi:<uid>`).

> شغّل منظومة **AuraOS + PAI-Agent-Kit + PiWorker** محلياً على جهازك عبر **Pi Desktop SoloHost** وتحكّم بوكيلك السيادي من **Pi Browser** بهوية **AxiomID** الموثّقة (`did:axiom:pi:<uid>`).

## Stack Architecture

| Service             | Role                                                                                       | Port                          | Persistent Volume  |
| ------------------- | ------------------------------------------------------------------------------------------ | ----------------------------- | ------------------ |
| `auraos-console`    | AuraOS Pi Browser control plane & AxiomID KYA portal                                       | `${AURAOS_PORT:-3000}` (host) | —                  |
| `pai-agent-runtime` | PAI-Agent-Kit runtime + local MCP bridge (`mcp.axiomid.app` & `developers.minepi.com/mcp`) | `4100` (internal)             | `pai_agent_memory` |
| `piworker-engine`   | Go Sovereign Engine (Soroban Protocol 28 batch escrow & KYA anchoring)                     | `8080`, `50051` (internal)    | `pai_worker_data`  |

## 1. Prerequisites

1. Claim your canonical **`did:axiom:pi:<uid>`** at [https://axiomid.app/claim](https://axiomid.app/claim) (via Pi Browser or external **Pi Sign-In + PiVerify**).
2. Install **Pi Desktop v0.6.2+** (SoloHost enabled) or Docker Engine + Docker Compose v2.

## 2. One-Click Install on Pi Desktop SoloHost

1. Import `solohost/docker-compose.yml` and `solohost/config_options.yml` into Pi Desktop SoloHost.
2. Fill in `AXIOMID_HUMAN_DID` (`did:axiom:pi:<uid>`), `SOVEREIGN_AUTH_TOKEN`, and your preferred `AI_PROVIDER` / `AI_API_KEY` (or leave blank for local Ollama).
3. Launch the stack and open your SoloHost app directly from **Pi Browser**!

## 3. Manual Local Launch (`docker compose`)

```bash
cd solohost
cp .env.example .env
# Edit .env with your AXIOMID_HUMAN_DID and a strong SOVEREIGN_AUTH_TOKEN
docker compose up -d
```

Verify health:

```bash
docker compose ps
curl -s http://localhost:3000/api/health
```
