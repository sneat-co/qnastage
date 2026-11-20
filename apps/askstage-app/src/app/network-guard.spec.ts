import { describe, expect, it } from 'vitest';

interface NetworkGuard {
  leaks(): string[];
  clear(): void;
}

// The positive control for the app project: the runtime lib's network guard
// (libs/extensions/askstage/runtime/vitest.setup.ts) is loaded here too.
// Its own spec checks every channel.
describe('the network guard (app)', () => {
  it('is loaded and records a non-local request', async () => {
    const guard = (globalThis as { __askstageNetworkGuard?: NetworkGuard })
      .__askstageNetworkGuard;
    expect(guard, 'the guard is a setup file of this project').toBeDefined();
    await expect(fetch('https://leak.invalid/app')).rejects.toThrow(
      'https://leak.invalid/app',
    );
    expect(() => new WebSocket('wss://leak.invalid/app-ws')).toThrow();
    expect(guard?.leaks()).toEqual([
      'https://leak.invalid/app',
      'wss://leak.invalid/app-ws',
    ]);
    guard?.clear();
  });
});
