import { appRoutes } from '../../app.routes';
import { devShowDesignRoutes, localhostOnly } from './show-design.routes';

describe('dev-only /dev/show-design gate', () => {
  it('matches only on localhost and 127.0.0.1', () => {
    expect(localhostOnly({ hostname: 'localhost' })).toBe(true);
    expect(localhostOnly({ hostname: '127.0.0.1' })).toBe(true);
    expect(localhostOnly({ hostname: 'qnastage.tv' })).toBe(false);
    expect(localhostOnly({ hostname: 'staging.qnastage.tv' })).toBe(false);
  });

  it('guards every child with the hostname check', () => {
    expect(devShowDesignRoutes).toHaveLength(1);
    expect(devShowDesignRoutes[0].canMatch).toHaveLength(1);
    expect(devShowDesignRoutes[0].children?.length).toBeGreaterThan(5);
  });

  it('is registered lazily in dev builds, before the planning routes', () => {
    const at = appRoutes.findIndex((r) => r.path === 'dev/show-design');
    expect(at).toBeGreaterThan(-1);
    const route = appRoutes[at];
    expect(typeof route.loadChildren).toBe('function');
    expect(route.canMatch).toHaveLength(1);
    expect(appRoutes.findIndex((r) => r.path === 'shows')).toBeGreaterThan(at);
  });

  it('refuses a non-local host at the top-level route', () => {
    const route = appRoutes.find((r) => r.path === 'dev/show-design');
    const match = route?.canMatch?.[0] as () => boolean;
    const original = globalThis.location;
    Object.defineProperty(globalThis, 'location', {
      value: { hostname: 'qnastage.tv' },
      configurable: true,
    });
    try {
      expect(match()).toBe(false);
    } finally {
      Object.defineProperty(globalThis, 'location', {
        value: original,
        configurable: true,
      });
    }
  });
});
