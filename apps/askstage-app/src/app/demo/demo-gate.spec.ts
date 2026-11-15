import { describe, expect, it } from 'vitest';
import { demoAsked, demoProviders } from './demo-gate';

describe('demo gate', () => {
  it('asks for the demo only on localhost with ?demo', async () => {
    expect(demoAsked(undefined)).toBe(false);
    expect(demoAsked({ hostname: 'askstage.tv', search: '?demo' })).toBe(false);
    expect(demoAsked({ hostname: 'localhost', search: '' })).toBe(false);
    expect(demoAsked({ hostname: '127.0.0.1', search: '?demo=live' })).toBe(
      true,
    );
    expect(
      await demoProviders({ hostname: 'askstage.tv', search: '?demo' }),
    ).toEqual([]);
    expect(
      (
        await demoProviders({
          hostname: 'localhost',
          search: '?demo&as=member',
        })
      ).length,
    ).toBe(3); // audience source, pre-show source, member viewer
  });
});
