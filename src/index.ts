/**
 * PiWorker 2.0 — Cloudflare Worker Entrypoint
 * Exposes HTTP health + Telegram webhook endpoints and a scheduled bounty discovery cron.
 */

import type { ExecutionContext, ScheduledController } from '@cloudflare/workers-types';
import { SuperteamJobEngine } from './agentic/job_engine';
import { PiWorkerTelegramBot } from './telegram/bot';
import type { TelegramMessage } from './telegram/bot';

export { SuperteamJobEngine } from './agentic/job_engine';
export type { Bounty, ClaimReceipt } from './agentic/job_engine';

export { ZeroCostInferenceEngine } from './inference/nvidia';
export type { InferenceOptions, InferenceResponse } from './inference/nvidia';

export { PiNodeComputeNetwork } from './node/compute_network';
export type { PioneerNode, RewardDistribution } from './node/compute_network';

export { PiWorkerTelegramBot } from './telegram/bot';
export type { TelegramConfig, TelegramMessage } from './telegram/bot';

export interface PiWorkerEnv {
  ENVIRONMENT?: string;
  TELEGRAM_BOT_TOKEN?: string;
  NVIDIA_API_KEY?: string;
  GEMINI_API_KEY?: string;
}

interface TelegramWebhookUpdate {
  message?: TelegramMessage;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  });
}

const worker = {
  async fetch(request: Request, env: PiWorkerEnv): Promise<Response> {
    const url = new URL(request.url);
    const { pathname } = url;

    if (request.method === 'GET' && (pathname === '/' || pathname === '/health')) {
      return jsonResponse({
        status: 'ok',
        service: 'piworker-os',
        environment: env.ENVIRONMENT ?? 'production',
      });
    }

    if (request.method === 'POST' && pathname === '/telegram/webhook') {
      if (!env.TELEGRAM_BOT_TOKEN) {
        return jsonResponse({ error: 'Telegram bot token not configured' }, 503);
      }

      let payload: TelegramWebhookUpdate;
      try {
        payload = (await request.json()) as TelegramWebhookUpdate;
      } catch {
        return jsonResponse({ error: 'Invalid JSON payload' }, 400);
      }

      const bot = new PiWorkerTelegramBot({
        botToken: env.TELEGRAM_BOT_TOKEN,
        nvidiaApiKey: env.NVIDIA_API_KEY,
        geminiApiKey: env.GEMINI_API_KEY,
      });
      const result = await bot.handleUpdate(payload);
      return jsonResponse(result, 200);
    }

    return jsonResponse({ error: 'Not Found' }, 404);
  },

  async scheduled(
    _controller: ScheduledController,
    _env: PiWorkerEnv,
    ctx: ExecutionContext
  ): Promise<void> {
    const engine = new SuperteamJobEngine();
    ctx.waitUntil(
      engine
        .discoverBounties()
        .then(() => undefined)
        .catch(() => undefined)
    );
  },
};

export default worker;
