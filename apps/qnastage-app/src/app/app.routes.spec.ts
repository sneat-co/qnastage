import { UrlSegment } from '@angular/router';
import {
  askShowMatcher,
  qnastageRoutes,
  studioNewShowMatcher,
  studioPageMatcher,
  studioShowMatcher,
} from '@sneat/extension-qnastage';
import { appRoutes } from './app.routes';

const seg = (...paths: string[]) => paths.map((p) => new UrlSegment(p, {}));

describe('appRoutes', () => {
  it('keeps in-app Home at /app and serves public entry there', () => {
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

  it('mounts the audience page at askstage.tv/ask/{handle}/{slug}', () => {
    const show = appRoutes.find((r) => r.matcher === askShowMatcher);
    expect(typeof show?.loadComponent).toBe('function');
  });

  it('matches /ask/{handle}/{slug} including /live and /next, rejecting /show/{code}', () => {
    expect(
      askShowMatcher(seg('ask', 'Alex', '2026-12-20'))?.posParams,
    ).toEqual({
      handle: new UrlSegment('alex', {}),
      slug: new UrlSegment('2026-12-20', {}),
    });
    expect(askShowMatcher(seg('ask', 'alex', 'live'))?.posParams?.['slug'].path).toBe('live');
    expect(askShowMatcher(seg('ask', 'alex', 'next'))?.posParams?.['slug'].path).toBe('next');
    expect(askShowMatcher(seg('ask', 'alex', 'q'))).toBeNull();
    expect(askShowMatcher(seg('show', 'k7f2xm'))).toBeNull();
    expect(askShowMatcher(seg('k7f2xm'))).toBeNull();
    expect(askShowMatcher(seg('follow-up', 'k7f2xm'))).toBeNull();
  });

  it('mounts Studio at /studio, page workspace at /studio/p/{handle}, new-show, and show dashboard', () => {
    const home = appRoutes.find((r) => r.path === 'studio');
    expect(home?.pathMatch).toBe('full');
    expect(home?.canActivate?.length).toBe(1);
    const page = appRoutes.find((r) => r.matcher === studioPageMatcher);
    expect(typeof page?.loadComponent).toBe('function');
    const created = appRoutes.find((r) => r.matcher === studioNewShowMatcher);
    expect(typeof created?.loadComponent).toBe('function');
    const dash = appRoutes.find((r) => r.data?.['title'] === 'Studio');
    expect(typeof dash?.loadComponent).toBe('function');
    // Legacy paths are gone: no route, no redirect.
    expect(appRoutes.find((r) => r.path === 'studio/show/new')).toBeUndefined();
    expect(appRoutes.find((r) => r.path === 'host')).toBeUndefined();
    expect(appRoutes.find((r) => r.path === 'shows/new')).toBeUndefined();
  });

  it('matches /studio/p/{handle}/{code} only for a valid handle and show code', () => {
    expect(
      studioShowMatcher(seg('studio', 'p', 'Alex', 'K7F2XM'))?.posParams,
    ).toEqual({
      handle: new UrlSegment('alex', {}),
      code: new UrlSegment('k7f2xm', {}),
    });
    expect(studioShowMatcher(seg('studio', 'p', 'alex'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'p', 'alex', 'new-show'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'p', 'alex', 'abcdef'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'show', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('show', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('host', 'k7f2xm'))).toBeNull();
    expect(studioShowMatcher(seg('studio', 'p', 'alex', 'k7f2xm', 'x'))).toBeNull();
  });

  it('puts every ID page under a directory prefix, with no bare /{code} and no redirects', () => {
    const idRoutes = qnastageRoutes.filter((r) => r.matcher);
    // the show page (/ask/{handle}/{slug}), Studio's show page (/studio/p/{handle}/{code}),
    // the channel link and profile (/youtube/@{handle}…) and the question page
    // (/ask/{handle}/{slug}/q/{id}…): each matcher rejects a bare code.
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
