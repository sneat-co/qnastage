import { inject } from '@angular/core';
import {
  type RedirectFunction,
  Route,
  Router,
  UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import { SHOW_CODE_PATTERN } from './audience/question-form';
import { ASK_SEGMENT_PATTERN } from './show-urls';
import {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  questionPageMatcher,
} from './public/public-routing';

// URL rule (zero Space IDs in URLs; clean cut dropping /show/*):
//   /ask/{handle}               creator's permanent Ask page
//   /ask/{handle}/{slug}        audience show page (default YYYY-MM-DD, editable;
//                               planned page when opened by owner/admin)
//   /ask/{handle}/live          dynamic CTA shortcut -> live public show
//   /ask/{handle}/next          dynamic CTA shortcut -> next upcoming public show
//   /ask/{handle}/{slug}/q/{questionId}[/{qSlug}]  aired question of a public show
//   /studio                     All Ask pages dashboard
//   /studio/p/{handle}          One Ask page workspace
//   /studio/p/{handle}/new-show Plan a show on that page
//   /studio/p/{handle}/{code}   Host dashboard (or planned page while planning)
//   /studio/p/{handle}/{code}/edit  Edit show plan
//   /shows/                     Public shows directory (canonical trailing slash)
//   /youtube/@{handle}          Channel dispatcher -> /ask/{handle}/{slug} or profile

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

/** Matches /ask/{handle}/{slug} (including dynamic "live" and "next" CTA shortcuts). */
export function askShowMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  if (segments.length !== 3 || segments[0].path !== 'ask') return null;
  const handle = segments[1].path.toLowerCase();
  const slug = segments[2].path.toLowerCase();
  if (!ASK_SEGMENT_PATTERN.test(handle) || !ASK_SEGMENT_PATTERN.test(slug)) {
    return null;
  }
  if (slug === 'q') return null;
  return {
    consumed: segments,
    posParams: {
      handle: new UrlSegment(handle, {}),
      slug: new UrlSegment(slug, {}),
    },
  };
}

/** Matches /studio/p/{handle}: one Ask page workspace in Studio. */
export function studioPageMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (
    segments.length !== 3 ||
    segments[0].path !== 'studio' ||
    segments[1].path !== 'p'
  ) {
    return null;
  }
  const handle = segments[2].path.toLowerCase();
  if (!ASK_SEGMENT_PATTERN.test(handle)) return null;
  return {
    consumed: segments,
    posParams: { handle: new UrlSegment(handle, {}) },
  };
}

/** Matches /studio/p/{handle}/new-show: plan a show for an Ask page. */
export function studioNewShowMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (
    segments.length !== 4 ||
    segments[0].path !== 'studio' ||
    segments[1].path !== 'p' ||
    segments[3].path !== 'new-show'
  ) {
    return null;
  }
  const handle = segments[2].path.toLowerCase();
  if (!ASK_SEGMENT_PATTERN.test(handle)) return null;
  return {
    consumed: segments,
    posParams: { handle: new UrlSegment(handle, {}) },
  };
}

/** Matches /studio/p/{handle}/{code}[/edit]: Studio show page or edit page. */
export function studioShowMatcher(
  segments: UrlSegment[],
  tail?: string,
): UrlMatchResult | null {
  const expected = tail ? 5 : 4;
  if (
    segments.length !== expected ||
    segments[0].path !== 'studio' ||
    segments[1].path !== 'p'
  ) {
    return null;
  }
  if (tail && segments[4].path !== tail) return null;
  const handle = segments[2].path.toLowerCase();
  if (!ASK_SEGMENT_PATTERN.test(handle)) return null;
  const code = segments[3].path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return {
    consumed: segments,
    posParams: {
      handle: new UrlSegment(handle, {}),
      code: new UrlSegment(code, {}),
    },
  };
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

export const qnastageRoutes: Route[] = [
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
    // The host and moderator dashboard of one show at /studio/p/{handle}/{code}.
    matcher: (segments: UrlSegment[]) => studioShowMatcher(segments),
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
    // The audience's show page at /ask/{handle}/{slug} (plus /live and /next CTA shortcuts).
    matcher: askShowMatcher,
    data: { title: 'Show' },
    loadComponent: () =>
      import('./audience/audience-page.component').then(
        (m) => m.AudiencePageComponent,
      ),
  },
];
