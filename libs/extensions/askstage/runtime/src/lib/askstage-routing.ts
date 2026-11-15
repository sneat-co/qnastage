import { Route, UrlMatchResult, UrlSegment } from '@angular/router';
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

export const askstageRoutes: Route[] = [
  {
    // The audience's show page. Public: reading needs no sign-in; asking and
    // voting send the visitor to sign in and back.
    matcher: showCodeMatcher,
    data: { title: 'Show' },
    loadComponent: () =>
      import('./audience/audience-page.component').then((m) => m.AudiencePageComponent),
  },
];
