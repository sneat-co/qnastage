import { APP_BASE_HREF } from '@angular/common';
import type { EnvironmentProviders, Provider } from '@angular/core';
import {
  DefaultUrlSerializer,
  PRIMARY_OUTLET,
  provideRouter,
  type RedirectFunction,
  type Routes,
  UrlSegmentGroup,
  UrlSerializer,
  UrlTree,
  withComponentInputBinding,
} from '@angular/router';
import { authRoutes, ssoRoutes } from '@sneat/auth-ui';
import { ASKSTAGE_APP_HOME } from '@sneat/extension-askstage';
import { appRoutes } from './app.routes';

// Only the consumed registered route is redirected. Keep query, fragment and
// segment parameters intact; the canonical route then runs its original guards.
const canonicalRedirect: RedirectFunction = ({ url, queryParams, fragment }) =>
  new UrlTree(
    new UrlSegmentGroup([], {
      [PRIMARY_OUTLET]: new UrlSegmentGroup(url, {}),
    }),
    queryParams,
    fragment,
  );

export function withAppAliases(canonicalRoutes: Routes): Routes {
  return [
    ...canonicalRoutes,
    {
      path: 'app',
      children: canonicalRoutes
        .filter((route) => route.path !== '' && route.path !== 'app')
        .map((route) => ({
          path: route.path,
          matcher: route.matcher,
          pathMatch: 'full',
          redirectTo: canonicalRedirect,
        })),
    },
  ];
}

// Founder, 2026-11-19: "Rule: canonical is /shows/". The edge sends /shows,
// /show and /show/ to /shows/ with a 308. Angular's Location strips a trailing
// slash when it reads the address and its serializer parses one as an extra
// empty segment, so this serializer reads /shows/ as the 'shows' route and
// writes that route back as /shows/: links, redirects and the address bar after
// boot all say /shows/, and nothing in the app ever asks for the bare /shows.
const trailingSlashPaths = new Set(['/shows']);

function splitPath(url: string): [path: string, rest: string] {
  const end = url.search(/[?#]/);
  return end < 0 ? [url, ''] : [url.slice(0, end), url.slice(end)];
}

export class AskstageUrlSerializer extends DefaultUrlSerializer {
  override parse(url: string): UrlTree {
    const [path, rest] = splitPath(url);
    const bare = path.replace(/\/$/, '');
    return super.parse(trailingSlashPaths.has(bare) ? bare + rest : url);
  }

  override serialize(tree: UrlTree): string {
    const url = super.serialize(tree);
    const [path, rest] = splitPath(url);
    return trailingSlashPaths.has(path) ? `${path}/${rest}` : url;
  }
}

// AskStage has no company SSO: drop the shared /sso pages from the auth routes.
const ssoPaths = new Set(ssoRoutes.map((route) => route.path));
export const askstageAuthRoutes = authRoutes.filter(
  (route) => !ssoPaths.has(route.path),
);

export const askstageRouterRoutes = withAppAliases([
  ...appRoutes,
  ...askstageAuthRoutes,
]);

export function provideAskstageRouter(): (Provider | EnvironmentProviders)[] {
  return [
    // Assets use document <base href="/app/">. Navigation remains origin-root
    // so opening /show/{code} never becomes /app/{code} during initialNavigation.
    { provide: APP_BASE_HREF, useValue: '/' },
    { provide: ASKSTAGE_APP_HOME, useValue: '/app' },
    provideRouter(askstageRouterRoutes, withComponentInputBinding()),
    { provide: UrlSerializer, useClass: AskstageUrlSerializer },
  ];
}
