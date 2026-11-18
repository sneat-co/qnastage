import { Route, UrlMatchResult, UrlSegment } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import { SHOW_CODE_PATTERN } from './audience/question-form';

/** Matches askstage.tv/{code}: one segment of 6 code characters (Sheet D). */
export function showCodeMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  if (segments.length !== 1) return null;
  const code = segments[0].path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return {
    consumed: segments,
    posParams: { code: new UrlSegment(code, {}) },
  };
}

/** Matches /host/{code}: the host dashboard of one show. */
export function hostCodeMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  if (segments.length !== 2 || segments[0].path !== 'host') return null;
  const code = segments[1].path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return {
    consumed: segments,
    posParams: { code: new UrlSegment(code, {}) },
  };
}

export function followUpCodeMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  if (segments[0]?.path !== 'follow-up') return null;
  const match = showCodeMatcher(segments.slice(1));
  return match ? { ...match, consumed: segments } : null;
}

export const askstageRoutes: Route[] = [
  {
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
    // The audience's show page. Public: reading needs no sign-in; asking and
    // voting send the visitor to sign in and back.
    matcher: showCodeMatcher,
    data: { title: 'Show' },
    loadComponent: () =>
      import('./audience/audience-page.component').then(
        (m) => m.AudiencePageComponent,
      ),
  },
];
