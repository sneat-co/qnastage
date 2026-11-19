import { UrlSegment } from '@angular/router';
import {
  askstageRoutes,
  followUpCodeMatcher,
  hostCodeMatcher,
  showCodeMatcher,
} from '@sneat/extension-askstage';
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

  it('mounts the audience page at askstage.tv/show/{code}', () => {
    const show = appRoutes.find((r) => r.matcher === showCodeMatcher);
    expect(typeof show?.loadComponent).toBe('function');
  });

  it('matches only 6-character show codes from the Sheet D alphabet', () => {
    expect(showCodeMatcher(seg('show', 'k7f2xm'))?.posParams?.['code'].path).toBe(
      'k7f2xm',
    );
    expect(showCodeMatcher(seg('show', 'K7F2XM'))?.posParams?.['code'].path).toBe(
      'k7f2xm',
    );
    expect(showCodeMatcher(seg('show', 'login'))).toBeNull();
    expect(showCodeMatcher(seg('show', 'abcdef'))).toBeNull(); // vowels are not in the alphabet
    expect(showCodeMatcher(seg('show', 'k7f2x1'))).toBeNull(); // 1 is not in the alphabet
    expect(showCodeMatcher(seg('show', 'k7f2xm', 'x'))).toBeNull();
    expect(showCodeMatcher(seg('k7f2xm'))).toBeNull(); // no bare /{code}
    expect(showCodeMatcher(seg('follow-up', 'k7f2xm'))).toBeNull();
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

  it('puts every ID page under a directory prefix, with no bare /{code} and no redirects', () => {
    const idRoutes = askstageRoutes.filter((r) => r.matcher);
    // show, host, the interim follow-up page, the channel link and profile
    // (/youtube/@{handle}…) and the question page (/show/{code}/q/{id}…):
    // each matcher rejects a bare code.
    expect(idRoutes.length).toBe(6);
    for (const r of idRoutes) {
      expect(r.matcher?.(seg('k7f2xm'), {} as never, {} as never)).toBeNull();
      expect(r.matcher?.(seg('k7f2xm', 'edit'), {} as never, {} as never)).toBeNull();
      expect(r.redirectTo).toBeUndefined();
    }
  });

  it('redirects a bare /show to the /shows list', () => {
    const bare = askstageRoutes.find((r) => r.path === 'show');
    expect(bare?.pathMatch).toBe('full');
    expect(typeof bare?.redirectTo).toBe('function');
  });

  it('serves /follow-up/{code} as a real route until it is embedded in the show page', () => {
    expect(
      followUpCodeMatcher(seg('follow-up', 'K7F2XM'))?.posParams?.['code'].path,
    ).toBe('k7f2xm');
    const room = askstageRoutes.find((r) => r.matcher === followUpCodeMatcher);
    expect(typeof room?.loadComponent).toBe('function');
    expect(room?.redirectTo).toBeUndefined();
    expect(followUpCodeMatcher(seg('follow-up', 'abc'))).toBeNull();
    expect(followUpCodeMatcher(seg('room', 'k7f2xm'))).toBeNull();
  });
});
