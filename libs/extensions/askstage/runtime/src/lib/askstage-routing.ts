import { inject } from '@angular/core';
import {
  type RedirectFunction,
  Route,
  Router,
  UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import { SHOW_CODE_PATTERN } from './audience/question-form';

// URL rule (founder, 2026-11-19): every page whose URL carries an ID or code
// lives under a directory prefix; no bare /{id} at the root.
//   /show/{code}  the audience's show page (and the planned page for a plan)
//   /host/{code}  the host dashboard (becomes /studio/show/{id} later)
// A participant stays on /show/{code} whichever room they are in (founder,
// 2026-11-19); there is no /room/{code}. /follow-up/{code} is interim, until
// the follow-up room is embedded in the show page. No redirects: clean cut.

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

/** Matches /follow-up/{code}: the private follow-up page, until it is embedded in the show page. */
export function followUpCodeMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return prefixedCodeMatcher('follow-up', segments);
}

/**
 * /show → the shows page, keeping the query string and fragment. Its canonical
 * URL is /shows/ (founder, 2026-11-19: "Rule: canonical is /shows/"); the app's
 * URL serializer writes the trailing slash, and the edge 308s /show, /show/ and
 * /shows there before the app loads, so this covers in-app navigation only.
 */
export const showsRedirect: RedirectFunction = ({ queryParams, fragment }) =>
  inject(Router).createUrlTree(['/shows'], {
    queryParams,
    fragment: fragment ?? undefined,
  });

export const askstageRoutes: Route[] = [
  {
    // Convenience redirect (not legacy support): a bare /show or /show/ goes
    // to the shows page at /shows/. Angular ignores the trailing slash.
    path: 'show',
    pathMatch: 'full',
    redirectTo: showsRedirect,
  },
  {
    // Interim: the embed in /show/{code} replaces this route.
    matcher: followUpCodeMatcher,
    canActivate: [sneatAuthGuard],
    data: { title: 'Private follow-up' },
    loadComponent: () =>
      import('./follow-up/follow-up-page.component').then(
        (m) => m.FollowUpPageComponent,
      ),
  },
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
];
