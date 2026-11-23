import { inject } from '@angular/core';
import {
  type RedirectFunction,
  Route,
  Router,
  UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import { SHOW_CODE_PATTERN } from './audience/question-form';
import {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  questionPageMatcher,
} from './public/public-routing';

// URL rule (founder, 2026-11-19): every page whose URL carries an ID or code
// lives under a directory prefix; no bare /{id} at the root.
//   /show/{code}         the audience's show page (and the planned page for a
//                        plan), with the private follow-up room embedded (R1)
//   /studio/show/{code}  the host dashboard (the planned page for a plan)
//   /shows/              "Find a show": the code entry (U1, AP-2); its
//                        canonical URL keeps the slash (AmastageUrlSerializer)
//   /show/{code}/q/{questionId}[/{slug}]  one aired question of a public show
//   /youtube/@{handle}  dispatcher (convenience redirect, never a page) to
//     /show/{liveCode} or /youtube/@{handle}/profile
// A participant stays on /show/{code} whichever room they are in (founder,
// 2026-11-19); there is no /room/{code} and no /follow-up/{code}. No
// redirects for old addresses: /host, /host/{code} and /follow-up/{code} are
// gone (clean cut).

function codeParams(segment: UrlSegment): UrlMatchResult | null {
  const code = segment.path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return { consumed: [], posParams: { code: new UrlSegment(code, {}) } };
}

/**
 * Matches `prefix…/{code}` plus the optional static `tail`, where `prefix` is
 * one or more static segments: /show/{code}, /studio/show/{code}/edit.
 */
export function prefixedCodeMatcher(
  prefix: readonly string[],
  segments: UrlSegment[],
  tail?: string,
): UrlMatchResult | null {
  const length = prefix.length + 1 + (tail ? 1 : 0);
  if (segments.length !== length) return null;
  if (prefix.some((p, i) => segments[i].path !== p)) return null;
  if (tail && segments[length - 1].path !== tail) return null;
  const match = codeParams(segments[prefix.length]);
  return match ? { ...match, consumed: segments } : null;
}

/** Matches /show/{code}: the audience's show page. */
export function showCodeMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  return prefixedCodeMatcher(['show'], segments);
}

/** Matches /studio/show/{code}: the Studio page of one show. */
export function studioShowMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return prefixedCodeMatcher(['studio', 'show'], segments);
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

export const amastageRoutes: Route[] = [
  {
    // Convenience redirect (not legacy support): a bare /show or /show/ goes
    // to the shows page at /shows/. Angular ignores the trailing slash.
    path: 'show',
    pathMatch: 'full',
    redirectTo: showsRedirect,
  },
  {
    // "Find a show" (AP-2): the code entry. Discovery (Live now, Upcoming)
    // comes later (P3).
    path: 'shows',
    pathMatch: 'full',
    data: { title: 'Find a show' },
    loadComponent: () =>
      import('./audience/find-a-show-page.component').then(
        (m) => m.FindAShowPageComponent,
      ),
  },
  {
    // The host and moderator dashboard of one show. Open to anyone: the
    // page asks to sign in and the server checks the role.
    matcher: studioShowMatcher,
    data: { title: 'Studio' },
    loadComponent: () =>
      import('./host/host-dashboard-page.component').then(
        (m) => m.HostDashboardPageComponent,
      ),
  },
  {
    // A channel link: the guard always redirects (replaceUrl), to the one
    // live public show or to the channel's profile. Never rendered.
    matcher: channelLinkMatcher,
    canActivate: [channelLinkGuard],
    children: [],
  },
  {
    matcher: channelProfileMatcher,
    data: { title: 'Channel' },
    loadComponent: () =>
      import('./public/channel-profile-page.component').then(
        (m) => m.ChannelProfilePageComponent,
      ),
  },
  {
    // One aired question of a public show; the slug is ignored, the
    // question ID kept exactly as typed (case-sensitive).
    matcher: questionPageMatcher,
    data: { title: 'Question' },
    loadComponent: () =>
      import('./public/question-page.component').then(
        (m) => m.QuestionPageComponent,
      ),
  },
  {
    // The audience's show page at /show/{code}. Public: reading needs no
    // sign-in; asking and voting send the visitor to sign in and back. The
    // private follow-up room opens inside it.
    matcher: showCodeMatcher,
    data: { title: 'Show' },
    loadComponent: () =>
      import('./audience/audience-page.component').then(
        (m) => m.AudiencePageComponent,
      ),
  },
];
