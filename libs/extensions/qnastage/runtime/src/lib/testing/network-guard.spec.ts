import http from 'node:http';
import { request } from 'node:https';
import { describe, expect, it } from 'vitest';

interface NetworkGuard {
  leaks(): string[];
  clear(): void;
}

/** The guard's positive control: it is loaded and records every channel. */
function expectNetworkGuard(): void {
  const guard = (globalThis as { __qnastageNetworkGuard?: NetworkGuard })
    .__qnastageNetworkGuard;
  expect(guard, 'vitest.setup.ts is loaded').toBeDefined();
  if (!guard) return;
  const tries: (() => unknown)[] = [
    () => fetch('https://leak.invalid/fetch'),
    () => new XMLHttpRequest().open('GET', 'https://leak.invalid/xhr'),
    () => new WebSocket('wss://leak.invalid/ws'),
    () =>
      new (
        globalThis as unknown as { EventSource: new (u: string) => unknown }
      ).EventSource('https://leak.invalid/sse'),
    () => navigator.sendBeacon('https://leak.invalid/beacon'),
    () => http.get('http://leak.invalid/http'),
    () => request('https://leak.invalid/https'),
  ];
  for (const t of tries) {
    try {
      void Promise.resolve(t()).catch(() => undefined);
    } catch {
      // refused synchronously: recorded all the same
    }
  }
  expect(guard.leaks()).toEqual([
    'https://leak.invalid/fetch',
    'https://leak.invalid/xhr',
    'wss://leak.invalid/ws',
    'https://leak.invalid/sse',
    'https://leak.invalid/beacon',
    'http://leak.invalid/http',
    'https://leak.invalid/https',
  ]);
  void fetch('http://localhost/assets/icon.svg').catch(() => undefined);
  expect(guard.leaks()).toHaveLength(7); // the page's own origin is not a leak
  guard.clear();
}

describe('the network guard', () => {
  it('refuses and records every way out', () => expectNetworkGuard());
});
