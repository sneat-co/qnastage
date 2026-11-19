// The planning screens' routes. Flow map:
//
//   side menu "My shows" ──▶ /shows (the plans of one Space, ?space=)
//   /shows ──"Plan a show"──▶ /shows/new?space= ──Create──▶ /show/{code} (replaceUrl)
//   /shows/new ──Cancel──▶ /shows?space=
//   /shows ──a plan──▶ /show/{code} (the planned page)
//   /show/{code} ──Edit──▶ /show/{code}/edit ──Save / Cancel──▶ /show/{code} (replaceUrl)
//   /show/{code} ──Delete, confirmed──▶ /shows?space= (replaceUrl)
//   /show/{code} ──Publish (text, dated)──▶ stays; the badge turns "Published"
//   /show/{code} ──Publish (video)──▶ stays; "Paid video shows are not available yet"
//   /show/{code} (published) ──Cancel show, confirmed──▶ stays; "Cancelled"
//   /shows (a published row) ──Cancel show, confirmed──▶ stays; "Cancelled"
//   /show/{code} ──"My shows"──▶ /shows?space=
//
// askstage.tv/show/{code} is the audience's page (askstageRoutes). A plan has the
// same address from its creation (owner, Sheet 1a Q4): the planned page
// matches it first, but only when show_by_code answers a plan to the signed-in
// caller (its Space's owner or admin). Everyone else falls through to the
// audience page, whose `live` read answers a plan as an unknown code: "no
// such show" (Sheet 1a R5).
//
// show_by_code is asked only for a caller who can plan at all: the user
// record lists a group they own or administer. A signed-in viewer without
// one (the audience of a live show) goes straight to the audience page, with
// no extra signed-in read (review M2).

import { inject, Injectable } from '@angular/core';
import {
  type CanActivateFn,
  type CanMatchFn,
  type Route,
  Router,
  type UrlMatchResult,
  UrlSegment,
} from '@angular/router';
import { loginRedirectPath } from '@sneat/auth-core';
import { filter, firstValueFrom, map, race, timer } from 'rxjs';
import { showCodeMatcher } from '../askstage-routing';
import { SHOW_CODE_PATTERN } from '../audience/question-form';
import { ASKSTAGE_PLANNER, type Planner } from './planner';
import { ASKSTAGE_PLANNING_API, type PlannedShow } from './planning-api';

/** How long the planned-page match waits for sign-in to be decided. */
export const SIGN_IN_WAIT_MS = 5000;

/**
 * The plan show_by_code answered while matching the route, kept for the page
 * so it does not ask twice. Taken once: a later visit asks again.
 */
@Injectable({ providedIn: 'root' })
export class PlanLookup {
  private held?: PlannedShow;

  hold(show: PlannedShow): void {
    this.held = show;
  }

  take(code: string): PlannedShow | undefined {
    const s = this.held?.code === code ? this.held : undefined;
    this.held = undefined;
    return s;
  }
}

async function signedIn(): Promise<boolean> {
  const planner = inject(ASKSTAGE_PLANNER);
  return firstValueFrom(
    race(
      planner.signedIn.pipe(
        filter((s): s is boolean => s !== undefined),
        map((s) => s),
      ),
      timer(SIGN_IN_WAIT_MS).pipe(map(() => false)),
    ),
  );
}

/**
 * True when the user record lists a Space the caller owns or administers.
 * False when it lists none, could not be read, or is not read in time.
 */
async function canPlan(planner: Planner): Promise<boolean> {
  return firstValueFrom(
    race(
      planner.spaces.pipe(
        filter((s) => s !== undefined),
        map((s) => s.length > 0),
      ),
      planner.account.pipe(
        filter((a) => a === 'failed'),
        map(() => false),
      ),
      timer(SIGN_IN_WAIT_MS).pipe(map(() => false)),
    ),
  );
}

/** Matches /show/{code} for a plan the signed-in caller may see; anyone else gets the audience page. */
export const plannedShowMatch: CanMatchFn = async (_route, segments) => {
  const api = inject(ASKSTAGE_PLANNING_API);
  const lookup = inject(PlanLookup);
  const planner = inject(ASKSTAGE_PLANNER);
  const code = segments[1]?.path.toLowerCase();
  if (!code || !(await signedIn())) return false;
  if (!(await canPlan(planner))) return false;
  try {
    const show = await api.showByCode(code);
    if (show?.state !== 'planning') return false;
    lookup.hold(show);
    return true;
  } catch {
    // show_not_found, or no answer: the audience page decides what to say.
    return false;
  }
};

/** Signed in, or off to sign in and back. */
export const plannerGuard: CanActivateFn = async (_route, state) => {
  const router = inject(Router);
  if (await signedIn()) return true;
  return router.parseUrl(loginRedirectPath(state.url));
};

/** Matches askstage.tv/show/{code}/edit. */
export function editShowMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  if (segments.length !== 3 || segments[0].path !== 'show') return null;
  if (segments[2].path !== 'edit') return null;
  const code = segments[1].path.toLowerCase();
  if (!SHOW_CODE_PATTERN.test(code)) return null;
  return { consumed: segments, posParams: { code: new UrlSegment(code, {}) } };
}

/**
 * askstage.tv/show/{code} for the planned page: the audience page's matcher, as
 * its own function so the two routes stay told apart.
 */
export function plannedShowMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return showCodeMatcher(segments);
}

/** Put before askstageRoutes: the planned page shares the audience page's address. */
export const askstagePlanningRoutes: Route[] = [
  {
    path: 'shows',
    pathMatch: 'full',
    canActivate: [plannerGuard],
    data: { title: 'My shows' },
    loadComponent: () =>
      import('./my-shows-page.component').then((m) => m.MyShowsPageComponent),
  },
  {
    path: 'shows/new',
    pathMatch: 'full',
    canActivate: [plannerGuard],
    data: { title: 'Plan a show' },
    loadComponent: () =>
      import('./new-show-page.component').then((m) => m.NewShowPageComponent),
  },
  {
    matcher: editShowMatcher,
    canActivate: [plannerGuard],
    data: { title: 'Edit the plan' },
    loadComponent: () =>
      import('./edit-show-page.component').then((m) => m.EditShowPageComponent),
  },
  {
    matcher: plannedShowMatcher,
    canMatch: [plannedShowMatch],
    data: { title: 'Planned show' },
    loadComponent: () =>
      import('./planned-show-page.component').then(
        (m) => m.PlannedShowPageComponent,
      ),
  },
];
