import { APP_BASE_HREF } from '@angular/common';
import type { EnvironmentProviders, Provider } from '@angular/core';
import {
  PRIMARY_OUTLET,
  provideRouter,
  type RedirectFunction,
  type Routes,
  UrlSegmentGroup,
  UrlTree,
  withComponentInputBinding,
} from '@angular/router';
import { authRoutes } from '@sneat/auth-ui';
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

export const askstageRouterRoutes = withAppAliases([
  ...appRoutes,
  ...authRoutes,
]);

export function provideAskstageRouter(): (Provider | EnvironmentProviders)[] {
  return [
    // Assets use document <base href="/app/">. Navigation remains origin-root
    // so opening /show/{code} never becomes /app/{code} during initialNavigation.
    { provide: APP_BASE_HREF, useValue: '/' },
    { provide: ASKSTAGE_APP_HOME, useValue: '/app' },
    provideRouter(askstageRouterRoutes, withComponentInputBinding()),
  ];
}
