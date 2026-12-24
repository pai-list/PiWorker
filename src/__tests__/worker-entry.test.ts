import type { ExecutionContext, ScheduledController } from '@cloudflare/workers-types';
import { afterEach, describe, expect, it, vi } from 'vitest';
import worker from '../index';
import type { PiWorkerEnv } from '../index';

describe('piworker-os Cloudflare Worker entrypoint', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('returns 200 with service metadata on GET /health and GET /', async () => {
    const env: PiWorkerEnv = { ENVIRONMENT: 'staging' };

    for (const path of ['/health', '/']) {
      const res = await worker.fetch(new Request(`https://piworker.example${path}`), env);
      expect(res.status).toBe(200);
      const body = (await res.json()) as {
        status: string;
        service: string;
        environment: string;
      };
      expect(body).toEqual({
        status: 'ok',
        service: 'piworker-os',
        environment: 'staging',
      });
    }
  });

  it('fails closed with 503 on POST /telegram/webhook when TELEGRAM_BOT_TOKEN is unset', async () => {
    const req = new Request('https://piworker.example/telegram/webhook', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        message: { message_id: 1, chat: { id: 100, type: 'private' }, text: '/status', date: 1 },
      }),
    });

    const res = await worker.fetch(req, {});
    expect(res.status).toBe(503);
    const body = (await res.json()) as { error: string };
    expect(body.error).toBe('Telegram bot token not configured');
  });

  it('returns 400 on malformed JSON for POST /telegram/webhook when token is set', async () => {
    const req = new Request('https://piworker.example/telegram/webhook', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{not-valid-json',
    });

    const res = await worker.fetch(req, { TELEGRAM_BOT_TOKEN: 'test-token' });
    expect(res.status).toBe(400);
    const body = (await res.json()) as { error: string };
    expect(body.error).toBe('Invalid JSON payload');
  });

  it('handles /status webhook update and returns 200 when token is set', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify({ ok: true })));

    const req = new Request('https://piworker.example/telegram/webhook', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        message: {
          message_id: 42,
          chat: { id: 100, type: 'private' },
          text: '/status',
          date: 1700000000,
        },
      }),
    });

    const res = await worker.fetch(req, { TELEGRAM_BOT_TOKEN: 'test-token' });
    expect(res.status).toBe(200);
    const body = (await res.json()) as { status: string; response?: string };
    expect(body.status).toBe('handled');
    expect(body.response).toContain('PiWorker 2.0 Status Report');
  });

  it('returns 404 for unknown routes', async () => {
    const res = await worker.fetch(new Request('https://piworker.example/unknown'), {});
    expect(res.status).toBe(404);
    const body = (await res.json()) as { error: string };
    expect(body.error).toBe('Not Found');
  });

  it('invokes ctx.waitUntil without throwing during scheduled runs', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ bounties: [] }), { status: 200 })
    );

    const pending: Promise<unknown>[] = [];
    const ctx = {
      waitUntil: vi.fn((promise: Promise<unknown>) => {
        pending.push(promise);
      }),
      passThroughOnException: vi.fn(),
    } as unknown as ExecutionContext;

    await worker.scheduled({} as ScheduledController, {}, ctx);
    expect(ctx.waitUntil).toHaveBeenCalledTimes(1);
    await expect(Promise.all(pending)).resolves.toBeDefined();
  });
});
