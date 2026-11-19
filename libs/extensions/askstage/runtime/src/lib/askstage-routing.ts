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
import {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  questionPageMatcher,
} from './public/public-routing';

// URL rule (founder, 2026-11-19): every page whose URL carries an ID or code
// lives under a directory prefix; no bare /{id} at the root.
//   /show/{code}  the audience's show page (and the planned page for a plan)
//   /host/{code}  the host dashboard (becomes /studio/show/{id} later)
//   /show/{code}/q/{questionId}[/{slug}]  one aired question of a public show
//   /youtube/@{handle}  dispatcher (convenience redirect, never a page) to
//     /show/{liveCode} or /youtube/@{handle}/profile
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

/** /show → /shows, keeping the query string and fragment. */
export const showsRedirect: RedirectFunction = ({ queryParams, fragment }) =>
  inject(Router).createUrlTree(['/shows'], {
    queryParams,
    fragment: fragment ?? undefined,
  });

export const askstageRoutes: Route[] = [
  {
    // Convenience redirect (not legacy support): a bare /show or /show/ goes
    // to the list at /shows. Angular ignores the trailing slash.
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
