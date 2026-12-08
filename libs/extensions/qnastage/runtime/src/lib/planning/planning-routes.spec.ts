import { TestBed } from '@angular/core/testing';
import {
  provideRouter,
  type Route,
  type RouterStateSnapshot,
  UrlSegment,
  UrlTree,
} from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  askShowMatcher,
  studioNewShowMatcher,
  studioPageMatcher,
  studioShowMatcher,
} from '../qnastage-routing';
import { QNASTAGE_PLANNER } from './planner';
import { QNASTAGE_PLANNING_API } from './planning-api';
import {
  fakePlanner,
  FakePlanningApi,
  GOLDEN_SHOW,
  NO_ANSWER,
} from './planning-fakes.testing';
import {
  qnastagePlanningRoutes,
  editShowMatcher,
  PlanLookup,
  plannedShowMatch,
  plannedShowMatcher,
  studioPlannedShowMatcher,
  plannerGuard,
  SIGN_IN_WAIT_MS,
} from './planning-routes';

const seg = (...paths: string[]) => paths.map((p) => new UrlSegment(p, {}));

let api: FakePlanningApi;
let planner: ReturnType<typeof fakePlanner>;

function configure() {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_PLANNING_API, useValue: api },
      { provide: QNASTAGE_PLANNER, useValue: planner },
    ],
  });
}

const match = (code: string) =>
  TestBed.runInInjectionContext(() =>
    plannedShowMatch({} as Route, seg('studio', 'p', 'alex', code), {} as never),
  ) as Promise<boolean>;

const matchAsk = (handle: string, slug: string) =>
  TestBed.runInInjectionContext(() =>
    plannedShowMatch({} as Route, seg('ask', handle, slug), {} as never),
  ) as Promise<boolean>;

beforeEach(() => {
  api = new FakePlanningApi();
  planner = fakePlanner();
});

afterEach(() => {
  TestBed.resetTestingModule();
  vi.useRealTimers();
});

describe('plannedShowMatch (/studio/p/{handle}/{code} and /ask/{handle}/{slug} for a plan)', () => {
  it('matches a plan show_by_code answers on /studio/p/{handle}/{code}, and keeps it for the page', async () => {
    configure();
    expect(await match('RC8ZF4')).toBe(true);
    expect(api.byCodeCalls).toEqual(['rc8zf4']);
    expect(TestBed.inject(PlanLookup).take('rc8zf4')).toEqual(GOLDEN_SHOW);
  });

  it('matches a plan studioShowBySlug answers on /ask/{handle}/{slug}', async () => {
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    configure();
    expect(await matchAsk('alex', '2026-11-20-2')).toBe(true);
    expect(api.studioBySlugCalls).toEqual([
      { handle: 'alex', slug: '2026-11-20-2' },
    ]);
    expect(TestBed.inject(PlanLookup).take('rc8zf4')).toEqual({
      ...GOLDEN_SHOW,
      askHandle: 'alex',
    });
  });

  it('never calls studioShowBySlug for dynamic CTA targets /live and /next', async () => {
    configure();
    expect(await matchAsk('alex', 'live')).toBe(false);
    expect(await matchAsk('alex', 'next')).toBe(false);
    expect(api.studioBySlugCalls).toEqual([]);
  });

  it('falls through to the audience page ("no such show") for everyone else', async () => {
    configure();
    expect(await match('k7f2xm')).toBe(false); // 404 show_not_found
    api.failNext.byCode = NO_ANSWER;
    expect(await match('rc8zf4')).toBe(false);
    api.shows = [{ ...GOLDEN_SHOW, state: 'scheduled' }];
    expect(await match('rc8zf4')).toBe(false);
    expect(TestBed.inject(PlanLookup).take('rc8zf4')).toBeUndefined();
  });

  it('never asks the server for a signed-in viewer who plans nowhere (review M2)', async () => {
    planner = fakePlanner([]);
    configure();
    expect(await match('rc8zf4')).toBe(false);
    planner = fakePlanner([], true, 2); // an invited member, not an admin
    TestBed.resetTestingModule();
    configure();
    expect(await match('rc8zf4')).toBe(false);
    expect(api.byCodeCalls).toEqual([]);
  });

  it('never asks the server when the user record cannot be read', async () => {
    planner = fakePlanner('pending');
    planner.account.next('failed');
    configure();
    expect(await match('rc8zf4')).toBe(false);
    expect(api.byCodeCalls).toEqual([]);
  });

  it('waits for the user record, and gives up after the wait', async () => {
    vi.useFakeTimers();
    planner = fakePlanner('pending');
    configure();
    const m = match('rc8zf4');
    await vi.advanceTimersByTimeAsync(SIGN_IN_WAIT_MS);
    expect(await m).toBe(false);
    expect(api.byCodeCalls).toEqual([]);
  });

  it('asks once the user record lists a group the caller owns', async () => {
    planner = fakePlanner('pending');
    configure();
    const m = match('rc8zf4');
    planner.spaces.next([{ id: 'spacezulu7q', title: 'Zulu' }]);
    expect(await m).toBe(true);
    expect(api.byCodeCalls).toEqual(['rc8zf4']);
  });

  it('never asks the server for a signed-out visitor', async () => {
    planner = fakePlanner([], false);
    configure();
    expect(await match('rc8zf4')).toBe(false);
    expect(api.byCodeCalls).toEqual([]);
  });

  it('waits for sign-in to be decided, then asks', async () => {
    planner = fakePlanner('pending', 'pending');
    configure();
    const p = match('rc8zf4');
    planner.signedIn.next(true);
    planner.spaces.next([{ id: 'spacezulu7q', title: 'Zulu' }]);
    expect(await p).toBe(true);
  });

  it('gives up waiting for sign-in after a while and shows the audience page', async () => {
    vi.useFakeTimers();
    planner = fakePlanner('pending', 'pending');
    configure();
    const p = match('rc8zf4');
    await vi.advanceTimersByTimeAsync(SIGN_IN_WAIT_MS);
    expect(await p).toBe(false);
    expect(api.byCodeCalls).toEqual([]);
  });
});

describe('plannerGuard', () => {
  const run = () =>
    TestBed.runInInjectionContext(() =>
      plannerGuard(
        {} as never,
        { url: '/shows/new?space=s' } as RouterStateSnapshot,
      ),
    ) as Promise<boolean | UrlTree>;

  it('lets a signed-in user in', async () => {
    configure();
    expect(await run()).toBe(true);
  });

  it('sends a signed-out visitor to sign in and back', async () => {
    planner = fakePlanner([], false);
    configure();
    const t = await run();
    expect(t).toBeInstanceOf(UrlTree);
    expect(String(t)).toContain('/login');
  });
});

describe('routes', () => {
  it('matches studio/p/{handle}/{code}/edit only for a handle and show code', () => {
    expect(
      editShowMatcher(seg('studio', 'p', 'alex', 'RC8ZF4', 'edit'))?.posParams?.[
        'code'
      ].path,
    ).toBe('rc8zf4');
    expect(editShowMatcher(seg('studio', 'p', 'alex', 'rc8zf4'))).toBeNull();
    expect(
      editShowMatcher(seg('studio', 'p', 'alex', 'rc8zf4', 'other')),
    ).toBeNull();
    expect(
      editShowMatcher(seg('studio', 'p', 'alex', 'new-show', 'edit')),
    ).toBeNull();
    // Clean cut: /studio/show/*, /show/{code}/edit and bare /{code}/edit are gone.
    expect(editShowMatcher(seg('studio', 'show', 'rc8zf4', 'edit'))).toBeNull();
    expect(editShowMatcher(seg('show', 'rc8zf4', 'edit'))).toBeNull();
    expect(editShowMatcher(seg('rc8zf4', 'edit'))).toBeNull();
    expect(editShowMatcher(seg('host', 'rc8zf4', 'edit'))).toBeNull();
  });

  it("matches the planned page at Studio's show address too, guarded by show_by_code", () => {
    expect(
      studioPlannedShowMatcher(seg('studio', 'p', 'alex', 'rc8zf4')),
    ).toEqual(studioShowMatcher(seg('studio', 'p', 'alex', 'rc8zf4')));
    const planned = qnastagePlanningRoutes.find(
      (r) => r.matcher === studioPlannedShowMatcher,
    );
    expect(planned?.canMatch).toEqual([plannedShowMatch]);
  });

  it('serves My shows at /studio, page workspace at /studio/p/{handle}, and create form at /studio/p/{handle}/new-show', () => {
    expect(
      qnastagePlanningRoutes.find((r) => r.path === 'studio'),
    ).toBeTruthy();
    expect(
      qnastagePlanningRoutes.find((r) => r.matcher === studioPageMatcher),
    ).toBeTruthy();
    expect(
      qnastagePlanningRoutes.find((r) => r.matcher === studioNewShowMatcher),
    ).toBeTruthy();
    expect(
      qnastagePlanningRoutes.find((r) => r.path === 'studio/show/new'),
    ).toBeUndefined();
    expect(
      qnastagePlanningRoutes.find((r) => r.path === 'shows'),
    ).toBeUndefined();
  });

  it("matches the planned page at the public /ask/{handle}/{slug} address, guarded by studioShowBySlug", () => {
    expect(plannedShowMatcher(seg('ask', 'alex', '2026-12-20'))).toEqual(
      askShowMatcher(seg('ask', 'alex', '2026-12-20')),
    );
    const planned = qnastagePlanningRoutes.find(
      (r) => r.matcher === plannedShowMatcher,
    );
    expect(planned?.canMatch).toEqual([plannedShowMatch]);
  });

  it('guards the list, page workspace, create form and edit form', () => {
    for (const r of qnastagePlanningRoutes.filter((r) => r.canActivate))
      expect(r.canActivate).toEqual([plannerGuard]);
    expect(qnastagePlanningRoutes.filter((r) => r.canActivate)).toHaveLength(4);
  });

  it('loads every planning screen', async () => {
    for (const r of qnastagePlanningRoutes) {
      const c = await (r.loadComponent as () => Promise<unknown>)();
      expect(typeof c).toBe('function');
    }
  });
});

describe('PlanLookup', () => {
  it('hands a held plan out once, and only for its code', () => {
    const l = new PlanLookup();
    l.hold(GOLDEN_SHOW);
    expect(l.take('k7f2xm')).toBeUndefined();
    expect(l.take('rc8zf4')).toBeUndefined(); // taken by the miss above
    l.hold(GOLDEN_SHOW);
    expect(l.take('rc8zf4')).toEqual(GOLDEN_SHOW);
    expect(l.take('rc8zf4')).toBeUndefined();
  });
});
