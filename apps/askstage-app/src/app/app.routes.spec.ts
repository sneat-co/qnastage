import { UrlSegment } from '@angular/router';
import { hostCodeMatcher, showCodeMatcher } from '@sneat/extension-askstage';
import { appRoutes } from './app.routes';

const seg = (...paths: string[]) => paths.map((p) => new UrlSegment(p, {}));

describe('appRoutes', () => {
  it('keeps in-app Home at /app and serves public code entry there', () => {
    const root = appRoutes.find((r) => r.path === '');
    expect(root?.pathMatch).toBe('full');
    expect(root?.redirectTo).toBe('/app');
    const home = appRoutes.find((r) => r.path === 'app');
    expect(home?.pathMatch).toBe('full');
    expect(home?.canActivate).toBeUndefined();
    expect(typeof home?.loadComponent).toBe('function');
    expect(appRoutes.find((r) => r.path === 'signed-out')?.redirectTo).toBe(
      '/app',
    );
  });

  it('mounts the audience page at askstage.tv/{code}', () => {
    const show = appRoutes.find((r) => r.matcher === showCodeMatcher);
    expect(typeof show?.loadComponent).toBe('function');
  });

  it('matches only 6-character show codes from the Sheet D alphabet', () => {
    expect(showCodeMatcher(seg('k7f2xm'))?.posParams?.['code'].path).toBe(
      'k7f2xm',
    );
    expect(showCodeMatcher(seg('K7F2XM'))?.posParams?.['code'].path).toBe(
      'k7f2xm',
    );
    expect(showCodeMatcher(seg('login'))).toBeNull();
    expect(showCodeMatcher(seg('abcdef'))).toBeNull(); // vowels are not in the alphabet
    expect(showCodeMatcher(seg('k7f2x1'))).toBeNull(); // 1 is not in the alphabet
    expect(showCodeMatcher(seg('k7f2xm', 'x'))).toBeNull();
  });

  it('mounts the host code entry at /host and the dashboard at /host/{code}', () => {
    const entry = appRoutes.find((r) => r.path === 'host');
    expect(entry?.pathMatch).toBe('full');
    expect(typeof entry?.loadComponent).toBe('function');
    const dash = appRoutes.find((r) => r.matcher === hostCodeMatcher);
    expect(typeof dash?.loadComponent).toBe('function');
  });

  it('matches /host/{code} only for a valid show code', () => {
    expect(
      hostCodeMatcher(seg('host', 'K7F2XM'))?.posParams?.['code'].path,
    ).toBe('k7f2xm');
    expect(hostCodeMatcher(seg('host'))).toBeNull();
    expect(hostCodeMatcher(seg('host', 'abcdef'))).toBeNull();
    expect(hostCodeMatcher(seg('show', 'k7f2xm'))).toBeNull();
    expect(hostCodeMatcher(seg('host', 'k7f2xm', 'x'))).toBeNull();
    expect(showCodeMatcher(seg('host'))).toBeNull();
  });
});
