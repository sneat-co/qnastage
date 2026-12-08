// Studio's routes (R2, AP-1): My shows, a new plan, the edit form and the
// planned page. Flow map:
//
//   side menu "Studio" ──▶ /studio (My shows: the plans of one Space, ?space=)
//   /studio ──"Plan a show"──▶ /studio/show/new?space= ──Create──▶ /studio/show/{code} (replaceUrl)
//   /studio/show/new ──Cancel──▶ /studio?space=
//   /studio ──a show──▶ /studio/show/{code} (a plan: the planned page; else the host dashboard)
//   /studio/show/{code} ──Edit──▶ /studio/show/{code}/edit ──Save / Cancel──▶ /studio/show/{code} (replaceUrl)
//   /studio/show/{code} ──Delete, confirmed──▶ /studio?space= (replaceUrl)
//   /studio/show/{code} ──Publish (text, dated)──▶ stays; the badge turns "Published"
//   /studio/show/{code} ──Publish (video)──▶ stays; "Paid video shows are not available yet"
//   /studio/show/{code} (published) ──Cancel show, confirmed──▶ stays; "Cancelled"
//   /studio (a published row) ──Cancel show, confirmed──▶ stays; "Cancelled"
//   /studio/show/{code} ──"My shows"──▶ /studio?space=
//
// askstage.tv/show/{code} is the audience's page (qnastageRoutes). A plan has the
// same address from its creation (owner, Sheet 1a Q4): the planned page
// matches it first, but only when show_by_code answers a plan to the signed-in
// caller (its Space's owner or admin). Everyone else falls through to the
// audience page, whose `live` read answers a plan as an unknown code: "no
// such show" (Sheet 1a R5). /studio/show/{code} adapts the same way: a plan
// opens the planned page, any other state the host dashboard.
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
import {
  askShowMatcher,
  studioNewShowMatcher,
  studioPageMatcher,
  studioShowMatcher,
} from '../qnastage-routing';
import { DYNAMIC_SHOW_TARGETS } from '../show-urls';
import { QNASTAGE_PLANNER, type Planner } from './planner';
import { QNASTAGE_PLANNING_API, type PlannedShow } from './planning-api';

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

  takeBySlug(handle: string, slug: string): PlannedShow | undefined {
    const s =
      this.held &&
      this.held.slug === slug &&
      (!this.held.askHandle || this.held.askHandle === handle)
        ? this.held
        : undefined;
    this.held = undefined;
    return s;
  }
}

async function signedIn(): Promise<boolean> {
  const planner = inject(QNASTAGE_PLANNER);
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

/**
 * Matches /ask/{handle}/{slug} or /studio/p/{handle}/{code} for a plan the
 * signed-in caller may see; anyone else gets the audience page or host dashboard.
 */
export const plannedShowMatch: CanMatchFn = async (_route, segments) => {
  const api = inject(QNASTAGE_PLANNING_API);
  const lookup = inject(PlanLookup);
  const planner = inject(QNASTAGE_PLANNER);
  const isStudio = segments[0]?.path === 'studio';
  if (isStudio) {
    const code = segments[3]?.path.toLowerCase();
    if (!code || !(await signedIn())) return false;
    if (!(await canPlan(planner))) return false;
    try {
      const show = await api.showByCode(code);
      if (show?.state !== 'planning') return false;
      lookup.hold(show);
      return true;
    } catch {
      return false;
    }
  }
  const handle = segments[1]?.path.toLowerCase();
  const slug = segments[2]?.path.toLowerCase();
  if (!handle || !slug || DYNAMIC_SHOW_TARGETS.has(slug)) return false;
  if (!(await signedIn()) || !(await canPlan(planner))) return false;
  if (!api.studioShowBySlug) return false;
  try {
    const show = await api.studioShowBySlug(handle, slug);
    if (show?.state !== 'planning') return false;
    lookup.hold(show);
    return true;
  } catch {
    return false;
  }
};

/** Signed in, or off to sign in and back. */
export const plannerGuard: CanActivateFn = async (_route, state) => {
  const router = inject(Router);
  if (await signedIn()) return true;
  return router.parseUrl(loginRedirectPath(state.url));
};

/** Matches askstage.tv/studio/p/{handle}/{code}/edit. */
export function editShowMatcher(segments: UrlSegment[]): UrlMatchResult | null {
  return studioShowMatcher(segments, 'edit');
}

/** Matches askstage.tv/ask/{handle}/{slug} for the planned page. */
export function plannedShowMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return askShowMatcher(segments);
}

/** Matches askstage.tv/studio/p/{handle}/{code} for the planned page. */
export function studioPlannedShowMatcher(
  segments: UrlSegment[],
): UrlMatchResult | null {
  return studioShowMatcher(segments);
}

/** Put before qnastageRoutes: the planned page shares the show and Studio addresses. */
export const qnastagePlanningRoutes: Route[] = [
  {
    // Studio's home: All Ask pages dashboard.
    path: 'studio',
    pathMatch: 'full',
    canActivate: [plannerGuard],
    data: { title: 'My shows' },
    loadComponent: () =>
      import('./my-shows-page.component').then((m) => m.MyShowsPageComponent),
  },
  {
    // One Ask page workspace in Studio: /studio/p/{handle}.
    matcher: studioPageMatcher,
    canActivate: [plannerGuard],
    data: { title: 'My shows' },
    loadComponent: () =>
      import('./my-shows-page.component').then((m) => m.MyShowsPageComponent),
  },
  {
    // Plan a show for an Ask page: /studio/p/{handle}/new-show.
    matcher: studioNewShowMatcher,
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
    matcher: studioPlannedShowMatcher,
    canMatch: [plannedShowMatch],
    data: { title: 'Planned show' },
    loadComponent: () =>
      import('./planned-show-page.component').then(
        (m) => m.PlannedShowPageComponent,
      ),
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
