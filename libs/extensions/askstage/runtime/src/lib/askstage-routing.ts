import {
  type RedirectFunction,
  Route,
  Router,
  UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import { inject } from '@angular/core';
import { sneatAuthGuard } from '@sneat/auth-core';
import { SHOW_CODE_PATTERN } from './audience/question-form';

// URL rule (founder, 2026-11-19): every page whose URL carries an ID or code
// lives under a directory prefix; no bare /{id} at the root.
//   /show/{code}  the audience's show page (and the planned page for a plan)
//   /host/{code}  the host dashboard
// A participant stays on /show/{code} whichever room they are in (founder,
// 2026-11-19); there is no /room/{code}. Old links /{code}, /{code}/edit and
// /follow-up/{code} redirect (below).

function codeParams(segment: UrlSegment): UrlMatchResult | null {
  const code = segment.path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return { consumed: [], posParams: { code: new UrlSegment(code, {}) } };
}

function prefixedCodeMatcher(
  prefix: string,
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments.length !== 2 || segments[0].path !== prefix) return null;
  const match = codeParams(segments[1]);
  return match ? { ...match, consumed: segments } : null;
}

/** Matches /show/{code}: the audience's show page. */
export function showCodeMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  return prefixedCodeMatcher('show', segments);
}

/** Matches /host/{code}: the host dashboard of one show. */
export function hostCodeMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  return prefixedCodeMatcher('host', segments);
}

/** Legacy: matches the old bare /{code}. */
export function legacyShowCodeMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments.length !== 1) return null;
  const match = codeParams(segments[0]);
  return match ? { ...match, consumed: segments } : null;
}

/** Legacy: matches the old bare /{code}/edit. */
export function legacyEditCodeMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments.length !== 2 || segments[1].path !== 'edit') return null;
  const match = codeParams(segments[0]);
  return match ? { ...match, consumed: segments } : null;
}

/** Legacy: matches the old /follow-up/{code}. */
export function followUpCodeMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return prefixedCodeMatcher('follow-up', segments);
}

/** Redirect to `/{prefix}/{code}[/tail]`, keeping the query string and fragment. */
function redirectToPrefixed(prefix: string, tail?: string): RedirectFunction {
  return ({ params, queryParams, fragment }) => {
    const commands = ['/', prefix, params['code']];
    if (tail) commands.push(tail);
    return inject(Router).createUrlTree(commands, {
      queryParams,
      fragment: fragment ?? undefined,
    });
  };
}

/** Old links keep working: each redirects to its prefixed path. */
export const askstageLegacyRoutes: Route[] = [
  {
    matcher: legacyShowCodeMatcher,
    redirectTo: redirectToPrefixed('show'),
  },
  {
    matcher: legacyEditCodeMatcher,
    redirectTo: redirectToPrefixed('show', 'edit'),
  },
  {
    matcher: followUpCodeMatcher,
    redirectTo: redirectToPrefixed('show'),
  },
];

export const askstageRoutes: Route[] = [
  {
    // Hosts and moderators: enter the show code. Open to anyone; the
    // dashboard asks to sign in and the server checks the role.
    path: 'host',
    pathMatch: 'full',
    data: { title: 'Host a show' },
    loadComponent: () =>
      import('./host/host-entry-page.component').then(
        (m) => m.HostEntryPageComponent,
      ),
  },
  {
    // The host and moderator dashboard of one show.
    matcher: hostCodeMatcher,
    data: { title: 'Host dashboard' },
    loadComponent: () =>
      import('./host/host-dashboard-page.component').then(
        (m) => m.HostDashboardPageComponent,
      ),
  },
  {
    // The audience's show page at /show/{code}. Public: reading needs no sign-in; asking and
    // voting send the visitor to sign in and back.
    matcher: showCodeMatcher,
    data: { title: 'Show' },
    loadComponent: () =>
      import('./audience/audience-page.component').then(
        (m) => m.AudiencePageComponent,
      ),
  },
  ...askstageLegacyRoutes,
];
