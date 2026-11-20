import { PlatformLocation } from '@angular/common';
import { MockPlatformLocation } from '@angular/common/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  NavigationEnd,
  ROUTES,
  Router,
  type Routes,
  UrlSerializer,
} from '@angular/router';
import { authRoutes, ssoRoutes } from '@sneat/auth-ui';
import { filter, firstValueFrom } from 'rxjs';
import { vi } from 'vitest';
import {
  askstageAuthRoutes,
  askstageRouterRoutes,
  AskstageUrlSerializer,
  provideAskstageRouter,
  withAppAliases,
} from './app-router';
import { appRoutes } from './app.routes';

@Component({ template: '' })
class RoutePage {}

// Exercise the real registered route shapes and Angular redirects without
// constructing Firebase/provider-backed screens or consulting product APIs.
function pages(): Routes {
  return [...appRoutes, ...askstageAuthRoutes].map((route) => {
    if (route.redirectTo !== undefined) return route;
    return {
      ...route,
      component: RoutePage,
      loadComponent: undefined,
      canActivate: route.canActivate ? [() => true] : undefined,
      canMatch: route.canMatch ? [() => false] : undefined,
    };
  });
}

function configure(startPath: string, routes = pages()) {
  // Model the deployed HTML's asset base independently from router base.
  const platform = new MockPlatformLocation({
    startUrl: `https://askstage.test${startPath}`,
    appBaseHref: '/app/',
  });
  TestBed.configureTestingModule({
    providers: [
      ...provideAskstageRouter(),
      { provide: PlatformLocation, useValue: platform },
    ],
  });
  TestBed.overrideProvider(ROUTES, { useValue: [withAppAliases(routes)] });
  return { platform, router: TestBed.inject(Router) };
}

async function startAt(path: string) {
  const result = configure(path);
  const completed = firstValueFrom(
    result.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
    ),
  );
  result.router.initialNavigation();
  const end = await completed;
  return { ...result, end };
}

describe('canonical-root AskStage navigation with /app assets', () => {
  afterEach(() => TestBed.resetTestingModule());

  it.each([
    '/show/k7f2xm',
    '/show/k7f2xm/q/q_AbCdEf0123456789xY',
    '/show/k7f2xm/q/q_AbCdEf0123456789xY/any-slug',
    '/youtube/@TheCreator/profile',
    '/studio/show/k7f2xm/edit',
    '/studio/show/K7F2XM',
    '/studio/show/new',
    '/shows/',
    '/my',
    '/login',
  ])(
    'does not prepend the asset base during initial navigation to %s',
    async (path) => {
      const { platform, router } = await startAt(path);
      expect(router.url).toBe(path);
      expect(platform.pathname).toBe(path);
      expect(platform.getBaseHrefFromDOM()).toBe('/app/');
    },
  );

  it.each(['/', '/signed-out', '/app', '/app/'])(
    'keeps Home/sign-out navigation in the app from %s',
    async (path) => {
      const { platform, router } = await startAt(path);
      expect(router.url.replace(/\/$/, '')).toBe('/app');
      expect(platform.pathname.replace(/\/$/, '')).toBe('/app');
      await router.navigateByUrl('/');
      expect(router.url).toBe('/app');
      expect(platform.pathname).toBe('/app');
    },
  );

  it.each([
    '/show/k7f2xm',
    '/studio',
    '/studio/show/new',
    '/studio/show/K7F2XM',
    '/studio/show/K7F2XM/edit',
    '/shows/',
    '/my',
    '/login',
    '/sign-in-from-email-link',
  ])(
    'redirects the registered /app alias to %s with query and fragment',
    async (path) => {
      const suffix = '?returnTo=%2Fshow%2Fk7f2xm&mode=signIn#continue';
      const { router, platform } = await startAt(`/app${path}${suffix}`);
      expect(router.url).toBe(`${path}${suffix}`);
      expect(platform.pathname).toBe(path);
      expect(platform.hash).toBe('#continue');
    },
  );

  it.each(['/show', '/show/'])(
    'redirects %s to /shows/, keeping the query (convenience, not legacy)',
    async (path) => {
      const { router, platform } = await startAt(`${path}?space=a#top`);
      expect(router.url).toBe('/shows/?space=a#top');
      expect(platform.pathname).toBe('/shows/');
      expect(platform.search).toBe('?space=a');
    },
  );

  // Founder, 2026-11-19: "Rule: canonical is /shows/".
  it('keeps /shows/ in the address bar after boot, without a redirect', async () => {
    const { router, platform, end } = await startAt('/shows/?space=a');
    expect(end.url).toBe('/shows/?space=a');
    expect(end.urlAfterRedirects).toBe('/shows/?space=a');
    expect(router.url).toBe('/shows/?space=a');
    expect(platform.pathname).toBe('/shows/');
  });

  it.each(['/shows', '/shows/'])(
    'navigates in the app to the canonical /shows/ from %s',
    async (target) => {
      const { router, platform } = await startAt('/my');
      expect(await router.navigateByUrl(`${target}?space=a`)).toBe(true);
      expect(router.url).toBe('/shows/?space=a');
      expect(platform.pathname).toBe('/shows/');
      expect(platform.search).toBe('?space=a');
    },
  );

  it('writes the trailing slash into links and command navigation to the shows page', async () => {
    const { router, platform } = await startAt('/my');
    const link = router.createUrlTree(['/shows'], {
      queryParams: { space: 'a' },
    });
    expect(router.serializeUrl(link)).toBe('/shows/?space=a');
    expect(
      await router.navigate(['/shows'], { queryParams: { space: 'b' } }),
    ).toBe(true);
    expect(platform.pathname).toBe('/shows/');
    expect(router.serializeUrl(router.createUrlTree(['/shows/new']))).toBe(
      '/shows/new',
    );
  });

  it('reaches the question page with the question ID exactly as typed (never lowercased)', async () => {
    const id = 'q_AbCdEf0123456789xY';
    const { router } = await startAt(`/show/K7F2XM/q/${id}/Some-Slug`);
    expect(router.url).toBe(`/show/K7F2XM/q/${id}/Some-Slug`);
    let leaf = router.routerState.snapshot.root;
    while (leaf.firstChild) leaf = leaf.firstChild;
    expect(leaf.data['title']).toBe('Question');
    expect(leaf.params).toEqual({ code: 'k7f2xm', questionId: id });
  });

  it('runs the channel link dispatcher for /youtube/@{handle}', async () => {
    const guard = vi.fn(() => true);
    const routes = pages().map((route) =>
      route.canActivate && route.children
        ? { ...route, canActivate: [guard] }
        : route,
    );
    const { router } = configure('/app', routes);
    expect(await router.navigateByUrl('/youtube/@TheCreator')).toBe(true);
    expect(guard).toHaveBeenCalledTimes(1);
  });

  it('retains segment parameters through a prefixed auth alias', async () => {
    const { router } = await startAt('/app/show/k7f2xm;view=details?x=1#ok');
    expect(router.url).toBe('/show/k7f2xm;view=details?x=1#ok');
  });

  it('runs the original canonical guard after alias redirection', async () => {
    const guard = vi.fn(() => false);
    const routes = pages().map((route) =>
      route.path === 'my' ? { ...route, canActivate: [guard] } : route,
    );
    const { router } = configure('/app', routes);
    expect(await router.navigateByUrl('/app/my')).toBe(false);
    expect(guard).toHaveBeenCalledTimes(1);
  });

  it.each([
    '/app/unknown',
    '/app/abcdef',
    '/app/k7f2xm/extra',
    '/app/host/abcdef',
    '/app/follow-up/abcdef',
    // Clean cut (A2, A3): the old addresses are gone, with no redirect.
    '/app/host',
    '/app/host/k7f2xm',
    '/app/follow-up/k7f2xm',
    '/app/shows/new',
    '/app/show/k7f2xm/edit',
    '/app/studio/show/abcdef',
    '/app/studio/k7f2xm',
    '/app/login/extra',
    '/app/space/group/team/settings/sso/extra',
    // Company SSO is not offered: its pages are not routed.
    '/app/sso',
    '/app/sso/callback',
    '/app/sso/setup',
    '/app/spaces/team/settings/sso',
    '/app/space/group/team/settings/sso',
    '/app/reset-password',
    '/app/verify-email',
  ])('does not invent a route for %s', async (path) => {
    const { router } = configure('/app');
    await expect(router.navigateByUrl(path)).rejects.toThrow(
      /Cannot match any routes/,
    );
  });
});

describe('AskstageUrlSerializer', () => {
  const serializer = new AskstageUrlSerializer();

  it('is the router URL serializer', () => {
    TestBed.configureTestingModule({ providers: provideAskstageRouter() });
    expect(TestBed.inject(UrlSerializer)).toBeInstanceOf(AskstageUrlSerializer);
    TestBed.resetTestingModule();
  });

  it.each([
    ['/shows/', '/shows/'],
    ['/shows', '/shows/'],
    ['/shows/?space=a#top', '/shows/?space=a#top'],
    ['/shows#top', '/shows/#top'],
    ['/shows/new', '/shows/new'],
    ['/show/k7f2xm', '/show/k7f2xm'],
    ['/app/shows/', '/app/shows/'],
    ['/my?x=/shows', '/my?x=%2Fshows'],
    ['/', '/'],
  ])('reads %s and writes %s', (url, written) => {
    expect(serializer.serialize(serializer.parse(url))).toBe(written);
  });

  it('reads /shows/ as the one shows segment', () => {
    const tree = serializer.parse('/shows/?space=a');
    expect(tree.root.children['primary'].segments.map((s) => s.path)).toEqual([
      'shows',
    ]);
    expect(tree.queryParams).toEqual({ space: 'a' });
  });
});

describe('AskStage auth routes', () => {
  it('serves the shared auth routes without the company SSO pages', () => {
    const ssoPaths = ssoRoutes.map((route) => route.path);
    expect(ssoPaths.length).toBeGreaterThan(0);
    expect(askstageAuthRoutes.length).toBeGreaterThan(0);
    expect(authRoutes.length).toBeGreaterThan(askstageAuthRoutes.length);
    for (const route of askstageAuthRoutes)
      expect(ssoPaths).not.toContain(route.path);
    for (const route of askstageRouterRoutes)
      expect(route.path ?? '').not.toMatch(/(^|\/)sso(\/|$)/);
  });
});
