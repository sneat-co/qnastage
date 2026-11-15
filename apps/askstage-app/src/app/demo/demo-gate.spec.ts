import { describe, expect, it } from 'vitest';
import { ASKSTAGE_HOST_SOURCE } from '@sneat/extension-askstage';
import { demoAsked, demoProviders } from './demo-gate';

const at = (hostname: string, search: string, pathname = '/k7f2xm') => ({
  hostname,
  search,
  pathname,
});

describe('demo gate', () => {
  it('asks for the demo only on localhost with ?demo', async () => {
    expect(demoAsked(undefined)).toBe(false);
    expect(demoAsked(at('askstage.tv', '?demo'))).toBe(false);
    expect(demoAsked(at('localhost', ''))).toBe(false);
    expect(demoAsked(at('127.0.0.1', '?demo=live'))).toBe(true);
    expect(await demoProviders(at('askstage.tv', '?demo'))).toEqual([]);
    expect(
      await demoProviders(at('askstage.tv', '?demo', '/host/k7f2xm')),
    ).toEqual([]);
    expect(
      (await demoProviders(at('localhost', '?demo&as=member'))).length,
    ).toBe(3); // audience source, pre-show source, member viewer
  });

  it('adds the host demo on /host/{code}, last so its public board wins', async () => {
    const p = (await demoProviders(
      at('localhost', '?demo', '/host/k7f2xm'),
    )) as { provide: unknown }[];
    expect(p.map((x) => x.provide)).toContain(ASKSTAGE_HOST_SOURCE);
    // The audience demo now also provides the pre-show source (#12): one more than before.
    expect(p.length).toBe(5);
  });
});
