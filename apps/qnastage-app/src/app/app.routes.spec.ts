import { UrlSegment } from '@angular/router';
import {
  qnastageRoutes,
  showCodeMatcher,
  studioShowMatcher,
} from '@sneat/extension-qnastage';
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
    expect(
      showCodeMatcher(seg('show', 'k7f2xm'))?.posParams?.['code'].path,
    ).toBe('k7f2xm');
    expect(
      showCodeMatcher(seg('show', 'K7F2XM'))?.posParams?.['code'].path,
    ).toBe('k7f2xm');
    expect(showCodeMatcher(seg('show', 'login'))).toBeNull();
    expect(showCodeMatcher(seg('show', 'abcdef'))).toBeNull(); // vowels are not in the alphabet
    expect(showCodeMatcher(seg('show', 'k7f2x1'))).toBeNull(); // 1 is not in the alphabet
    expect(showCodeMatcher(seg('show', 'k7f2xm', 'x'))).toBeNull();
    expect(showCodeMatcher(seg('k7f2xm'))).toBeNull(); // no bare /{code}
    expect(showCodeMatcher(seg('follow-up', 'k7f2xm'))).toBeNull();
  });

  it("mounts Studio at /studio and the show's Studio page at /studio/show/{code}", () => {
    const home = appRoutes.find((r) => r.path === 'studio');
    expect(home?.pathMatch).toBe('full');
    expect(home?.canActivate?.length).toBe(1);
    const created = appRoutes.find((r) => r.path === 'studio/show/new');
    expect(created?.pathMatch).toBe('full');
    const dash = appRoutes.find((r) => r.matcher === studioShowMatcher);
    expect(typeof dash?.loadComponent).toBe('function');
    // /host is folded into /studio (AP-1): no route, no redirect.
    expect(appRoutes.find((r) => r.path === 'host')).toBeUndefined();
    expect(appRoutes.find((r) => r.path === 'shows/new')).toBeUndefined();
  });

  it('matches /studio/show/{code} only for a valid show code', () => {
    expect(
      studioShowMatcher(seg('studio', 'show', 'K7F2XM'))?.posParams?.['code']
        .path,
    ).toBe('k7f2xm');
    expect(studioShowMatcher(seg('studio', 'show'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'show', 'new'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'show', 'abcdef'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('show', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('host', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'show', 'k7f2xm', 'x'))).toBeNull();
  });

  it('puts every ID page under a directory prefix, with no bare /{code} and no redirects', () => {
    const idRoutes = qnastageRoutes.filter((r) => r.matcher);
    // the show page, Studio's show page, the channel link and profile
    // (/youtube/@{handle}…) and the question page (/show/{code}/q/{id}…):
    // each matcher rejects a bare code.
    expect(idRoutes.length).toBe(5);
    for (const r of idRoutes) {
      expect(r.matcher?.(seg('k7f2xm'), {} as never, {} as never)).toBeNull();
      expect(
        r.matcher?.(seg('k7f2xm', 'edit'), {} as never, {} as never),
      ).toBeNull();
      expect(r.redirectTo).toBeUndefined();
    }
  });

  it('redirects a bare /show to the shows page at /shows/', () => {
    const bare = qnastageRoutes.find((r) => r.path === 'show');
    expect(bare?.pathMatch).toBe('full');
    expect(typeof bare?.redirectTo).toBe('function');
  });

  it('serves "Find a show" at /shows (the redirect target, AP-2)', () => {
    const shows = qnastageRoutes.find((r) => r.path === 'shows');
    expect(shows?.pathMatch).toBe('full');
    expect(shows?.canActivate).toBeUndefined();
    expect(typeof shows?.loadComponent).toBe('function');
  });

  it('has no /follow-up/{code} route: the room is embedded in the show page (A2)', () => {
    for (const r of appRoutes.filter((x) => x.matcher))
      expect(
        r.matcher?.(seg('follow-up', 'k7f2xm'), {} as never, {} as never),
      ).toBeNull();
    expect(
      appRoutes.find((r) => r.path?.startsWith('follow-up')),
    ).toBeUndefined();
  });
});
