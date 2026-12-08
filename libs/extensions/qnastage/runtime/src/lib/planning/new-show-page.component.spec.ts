import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { NewShowPageComponent } from './new-show-page.component';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { QNASTAGE_PLANNER } from './planner';
import { QNASTAGE_PLANNING_API } from './planning-api';
import {
  el,
  fakePlanner,
  FakePlanningApi,
  FakeDialogs,
  FakeSpaceServer,
  memoryStore,
  has,
  NO_ANSWER,
  refusal,
  settle,
  typeInto,
  choose,
  find,
} from './planning-fakes.testing';
import { QNASTAGE_DEMO_SLOTS_API, type DemoSlots } from './demo-slots';
import { PlanLookup } from './planning-routes';
import {
  QNASTAGE_DEVICE_STORE,
  QNASTAGE_SPACE_CREATOR,
  QNASTAGE_TAB_STORE,
} from './organiser-space';

let api: FakePlanningApi;
let dialogs: FakeDialogs;
let planner: ReturnType<typeof fakePlanner>;
let spaceServer: FakeSpaceServer;
let device: ReturnType<typeof memoryStore>;
let tab: ReturnType<typeof memoryStore>;
const FREE_SLOTS: DemoSlots = {
  free: { used: 3, limit: 12 },
  account: { eligible: true },
  slots: [],
};
const FULL_SLOTS: DemoSlots = {
  free: { used: 12, limit: 12, nextFreeAt: '2026-11-19T16:20:00Z' },
  account: { eligible: true },
  slots: [
    {
      at: '2026-11-19T10:00:00Z',
      liveSeconds: 600,
      participants: 4,
      rtmp: true,
    },
  ],
};
let slots: DemoSlots | Error;

function setup(space?: string) {
  TestBed.configureTestingModule({
    imports: [NewShowPageComponent],
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_PLANNING_API, useValue: api },
      { provide: QNASTAGE_PLANNING_DIALOGS, useValue: dialogs },
      {
        provide: QNASTAGE_DEMO_SLOTS_API,
        useValue: {
          demoSlots: () =>
            slots instanceof Error
              ? Promise.reject(slots)
              : Promise.resolve(slots),
        },
      },
      { provide: QNASTAGE_PLANNER, useValue: planner },
      { provide: QNASTAGE_SPACE_CREATOR, useValue: spaceServer },
      { provide: QNASTAGE_DEVICE_STORE, useValue: device },
      { provide: QNASTAGE_TAB_STORE, useValue: tab },
    ],
  });
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(NewShowPageComponent);
  if (space) fixture.componentRef.setInput('space', space);
  return { fixture, navigate };
}

beforeEach(() => {
  api = new FakePlanningApi();
  slots = FREE_SLOTS;
  dialogs = new FakeDialogs();
  planner = fakePlanner([
    { id: 'spacealpha', title: 'Alpha' },
    { id: 'spacezulu7q', title: 'Zulu studio' },
  ]);
  spaceServer = new FakeSpaceServer();
  device = memoryStore();
  tab = memoryStore();
});

afterEach(() => TestBed.resetTestingModule());

describe('NewShowPageComponent', () => {
  it('offers the show type as a radio list, Video AMA (paid) last and chosen by default, and the audience as Small / Large, small by default', async () => {
    const { fixture } = setup('spacezulu7q');
    const text = await settle(fixture);
    expect(find(fixture, '[data-test="show-type-card"] h2').textContent).toBe(
      'Show type',
    );
    const rows = [
      ...(fixture.nativeElement as HTMLElement).querySelectorAll(
        '[data-test^="show-type-"]:not([data-test="show-type-card"])',
      ),
    ].map((r) => r.getAttribute('data-test'));
    expect(rows).toEqual([
      'show-type-text',
      'show-type-demo',
      'show-type-video',
    ]);
    expect(text).toContain('Text Q&A — free');
    expect(text).toContain('Video AMA — from €19 per show');
    expect(
      (el(fixture, 'show-type') as unknown as { value: string }).value,
    ).toBe('video');
    expect(text).toContain('You can change the show type until you publish.');
    expect(text).toContain('about 2 seconds');
  });

  it('refuses a stale checkout team instead of creating a draft in another team', async () => {
    const { fixture } = setup('removed');
    fixture.componentRef.setInput('singleTier', '0');
    const text = await settle(fixture);
    expect(text).toContain('team is unavailable');
    expect(has(fixture, 'create')).toBe(false);
    expect(api.creates).toHaveLength(0);
  });
  it('creates a video draft from single-show checkout and opens the exact returned show', async () => {
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    const { fixture, navigate } = setup('spacezulu7q');
    fixture.componentRef.setInput('handle', 'alex');
    fixture.componentRef.setInput('singleTier', '2');
    await settle(fixture);
    typeInto(fixture, 'title', 'Friday conversation');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].level?.kind).toBe('video');
    expect(navigate).toHaveBeenCalledWith(['/studio/p', 'alex', 'rc8zf4'], {
      replaceUrl: true,
      queryParams: {
        singleTier: '2',
        space: 'spacezulu7q',
        show: 'sh_w2rh6vxyqudu7ui7ptux',
      },
    });
  });
  it('creates a plan with the contract body and opens its page, replacing the form', async () => {
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    const { fixture, navigate } = setup('spacezulu7q');
    fixture.componentRef.setInput('handle', 'alex');
    await settle(fixture);
    typeInto(fixture, 'title', '  AMA: home studios ');
    typeInto(fixture, 'agenda', 'We talk about home studios.');
    choose(fixture, 'show-type', 'text');
    await settle(fixture);
    el(fixture, 'create').click();
    await settle(fixture);

    expect(api.creates).toHaveLength(1);
    const body = api.creates[0];
    expect(body.requestID).toMatch(/^[a-z0-9]{20}$/);
    expect(body.slug).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect({ ...body, requestID: 'x', slug: '2026-12-20' }).toEqual({
      spaceID: 'spacezulu7q',
      requestID: 'x',
      title: 'AMA: home studios',
      description: 'We talk about home studios.',
      slug: '2026-12-20',
      settings: { visibility: 'unlisted', callerSeconds: 120, counters: 10 },
      level: { kind: 'text' },
    });
    expect(navigate).toHaveBeenCalledWith(['/studio/p', 'alex', 'rc8zf4'], {
      replaceUrl: true,
    });
    expect(TestBed.inject(PlanLookup).take('rc8zf4')?.id).toBe(
      'sh_w2rh6vxyqudu7ui7ptux',
    );
    // review suggestion 1: the share link, with Copy
    expect(dialogs.shared).toEqual([`ask/alex/${body.slug}`]);
  });

  it('sends a large audience as counters 200, a video level, and no description when the agenda is empty', async () => {
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'Mixing');
    choose(fixture, 'show-type', 'video');
    await settle(fixture);
    typeInto(fixture, 'channel-handle', '@second');
    choose(fixture, 'audience', 'large');
    const text = await settle(fixture);
    expect(text).toContain('your team can run a show at this audience tier');
    expect(text).toContain('15–20 seconds');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].settings.counters).toBe(200);
    expect('description' in api.creates[0]).toBe(false);
    expect(api.creates[0].channel).toEqual({
      platform: 'youtube',
      handle: '@second',
    });
    expect(api.creates[0].level).toEqual({ kind: 'video' }); // B1: sent with create_show
  });

  it('offers a free demo while a free slot is open and creates a demo level', async () => {
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    const text = await settle(fixture);
    expect(text).toContain('Video demo — free, 10 min');
    typeInto(fixture, 'title', 'Try it');
    choose(fixture, 'show-type', 'demo');
    const demoText = await settle(fixture);
    expect(demoText).toContain(
      'Free demos: 3 of 12 used in the last 24 hours.',
    );
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].level).toEqual({ kind: 'video', demo: true });
    expect('channel' in api.creates[0]).toBe(false);
  });

  it('preselects the demo from ?level=demo', async () => {
    const { fixture } = setup('spacezulu7q');
    fixture.componentRef.setInput('level', 'demo');
    await settle(fixture);
    expect(
      (el(fixture, 'show-type') as unknown as { value: string }).value,
    ).toBe('demo');
  });

  it('reads "Demo — €5" and lists the slots when the pool is full', async () => {
    slots = FULL_SLOTS;
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    choose(fixture, 'show-type', 'demo');
    const text = await settle(fixture);
    expect(text).toContain('Video demo — €5, 10 min');
    expect(text).toContain('so the demo costs €5');
    expect(text).toContain('The next one frees at');
    expect(text).toContain('RTMP: yes');
    expect(text).toContain('4 people');
  });

  it('says nothing about the price when the slots cannot be read', async () => {
    slots = new Error('down');
    const { fixture } = setup('spacezulu7q');
    const text = await settle(fixture);
    expect(text).toContain('Video demo — 10 min');
    expect(text).not.toContain('Video demo — free');
    expect(text).not.toContain('€5');
  });

  it('asks "Plan for" when ?space= is not one the user may plan in', async () => {
    const { fixture } = setup('someone-elses');
    await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(true);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates).toHaveLength(0);
  });

  it('shows a live "N characters left" counted in bytes', async () => {
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    const title = el(fixture, 'title') as HTMLElement & { helperText?: string };
    const agenda = el(fixture, 'agenda') as HTMLElement & {
      helperText?: string;
    };
    expect(title.helperText).toBe('100 characters left');
    expect(agenda.helperText).toBe('5000 characters left');
    typeInto(fixture, 'title', 'ééé');
    await settle(fixture);
    expect(title.helperText).toBe('94 characters left');
    expect(fixture.nativeElement.textContent).not.toMatch(/bytes/);
  });

  it('refuses an empty title and a title over 100 bytes without calling the server', async () => {
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    el(fixture, 'create').click();
    let text = await settle(fixture);
    expect(text).toContain('Give the show a title.');
    typeInto(fixture, 'title', 'é'.repeat(51)); // 102 bytes
    text = await settle(fixture);
    expect(text).toContain('The title is too long');
    typeInto(fixture, 'agenda', 'a'.repeat(5001));
    el(fixture, 'create').click();
    text = await settle(fixture);
    expect(text).toContain('The agenda is too long');
    expect(api.creates).toHaveLength(0);
  });

  it.each([
    [
      refusal(409, 'limit_reached', { limit: 'notStarted' }),
      'You already have 20 shows that have not started. Delete a plan, or wait until one starts.',
    ],
    [
      refusal(409, 'limit_reached', { limit: 'perDay' }),
      'You created 50 shows today (UTC). Try again tomorrow.',
    ],
    [
      refusal(400, 'bad_request'),
      'This was not accepted. Check what you typed and try again.',
    ],
    [refusal(404, 'show_not_found'), 'No such show.'],
    [refusal(429, 'too_fast'), 'One action a second.'],
    [refusal(503, 'try_again'), 'AskStage is busy.'],
    [refusal(413, 'body_too_large'), 'This is too long to send.'],
    [refusal(503, 'unavailable'), 'AskStage is not available right now.'],
    [
      refusal(409, 'something_new'),
      'We could not tell whether the plan was made.',
    ],
    [NO_ANSWER, 'We could not tell whether the plan was made.'],
  ])('stays on the form and says why: %#', async (err, words) => {
    api.failNext.create = err;
    const { fixture, navigate } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    const text = await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(words);
    expect(text).not.toContain('server text, never shown');
    expect(navigate).not.toHaveBeenCalled();
  });

  it('repeats a create with the same request ID after a lost answer', async () => {
    api.failNext.create = NO_ANSWER;
    const { fixture, navigate } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates).toHaveLength(2);
    expect(api.creates[1].requestID).toBe(api.creates[0].requestID);
    expect(navigate).toHaveBeenCalledTimes(1);
  });

  it('asks once "Plan for" when several spaces exist and none is remembered', async () => {
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(true);
    expect(text).not.toMatch(/space/i);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates).toHaveLength(0); // nothing chosen yet
    choose(fixture, 'plan-for-select', 'spacezulu7q');
    await settle(fixture);
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].spaceID).toBe('spacezulu7q');
    expect(device.data['qnastage.lastPlanningSpace']).toBe('spacezulu7q');
  });

  it('does not ask again once a choice is remembered on this device', async () => {
    device = memoryStore({ 'qnastage.lastPlanningSpace': 'spacezulu7q' });
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'plan-for')).toBe(false);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].spaceID).toBe('spacezulu7q');
  });

  it('first plan with no space: makes one silently, then plans in it', async () => {
    planner = fakePlanner([]);
    spaceServer.planners.push(planner);
    const { fixture, navigate } = setup();
    const text = await settle(fixture);
    expect(text).not.toMatch(/space/i);
    expect(has(fixture, 'plan-for')).toBe(false);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(spaceServer.calls).toEqual([
      {
        type: 'group',
        groupKind: 'general',
        title: 'Ada Organiser',
        requestID: 'qnastage-organiser-space',
      },
    ]);
    expect(api.creates[0].spaceID).toBe('grp_qnastage-organiser-space');
    expect(navigate).toHaveBeenCalledWith(['/studio'], {
      replaceUrl: true,
    });
  });

  it('a double click on the first Create makes one space and one plan', async () => {
    planner = fakePlanner([]);
    spaceServer.planners.push(planner);
    let release!: () => void;
    spaceServer.gate = new Promise((r) => (release = r));
    const { fixture } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    el(fixture, 'create').click();
    await settle(fixture);
    release();
    await settle(fixture);
    expect(spaceServer.calls).toHaveLength(1);
    expect(spaceServer.spaces.size).toBe(1);
    expect(api.creates).toHaveLength(1);
  });

  it('retries after create_show failed in the SAME space', async () => {
    planner = fakePlanner([]);
    spaceServer.planners.push(planner);
    api.failNext.create = NO_ANSWER;
    const { fixture } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain('We could not tell');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(spaceServer.spaces.size).toBe(1);
    expect(api.creates.map((c) => c.spaceID)).toEqual([
      'grp_qnastage-organiser-space',
      'grp_qnastage-organiser-space',
    ]);
    expect(api.creates[1].requestID).toBe(api.creates[0].requestID);
  });

  it('says so when the space cannot be set up, and makes no plan', async () => {
    planner = fakePlanner([]);
    spaceServer.failNext = NO_ANSWER;
    const { fixture } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', 'First show');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'We could not set up your shows.',
    );
    expect(api.creates).toEqual([]);
  });

  it('an invited member without an owner or admin role is asked to see the owner, and nothing is made', async () => {
    planner = fakePlanner([], true, 1);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(true);
    expect(text).toContain('Ask the owner to make you an admin.');
    expect(has(fixture, 'create')).toBe(false);
    expect(spaceServer.calls).toEqual([]);
    expect(api.creates).toEqual([]);
  });
});

describe('NewShowPageComponent pending account changes', () => {
  function switchAccount(uid: string) {
    planner.userID.next(undefined);
    planner.signedIn.next(false);
    planner.account.next('loading');
    planner.spaces.next(undefined);
    planner.userID.next(uid);
    planner.signedIn.next(true);
    planner.spaces.next([{ id: 'b-space', title: 'B' }]);
    planner.memberSpaces.next(0);
    planner.account.next('ready');
  }

  it.each(['uid-b', 'uid-a'])(
    'does not send the old draft after pending space creation and sign-out then %s',
    async (uid) => {
      planner = fakePlanner([]);
      let finish!: (id: string) => void;
      vi.spyOn(spaceServer, 'createSpace').mockReturnValue(
        new Promise((resolve) => (finish = resolve)),
      );
      const { fixture, navigate } = setup();
      await settle(fixture);
      typeInto(fixture, 'title', 'Private draft A');
      el(fixture, 'create').click();
      for (let i = 0; i < 12; i++) await Promise.resolve();
      expect(spaceServer.createSpace).toHaveBeenCalledOnce();
      switchAccount(uid);
      finish('a-space');
      await settle(fixture);
      expect(api.creates).toHaveLength(0);
      expect(navigate).not.toHaveBeenCalled();
      expect(dialogs.shared).toEqual([]);
      expect(
        (el(fixture, 'title') as HTMLElement & { value: string }).value,
      ).toBe('');
      expect(has(fixture, 'error')).toBe(false);
    },
  );

  it.each(['success', 'failure'])(
    'ignores a stale createShow %s and permits a fresh account draft',
    async (result) => {
      let finish!: () => void;
      api.hold = new Promise<void>((resolve) => (finish = resolve));
      if (result === 'failure') api.failNext.create = NO_ANSWER;
      const { fixture, navigate } = setup('spacezulu7q');
      await settle(fixture);
      typeInto(fixture, 'title', 'Private draft A');
      el(fixture, 'create').click();
      expect(api.creates).toHaveLength(1);
      const oldRequest = api.creates[0].requestID;
      switchAccount('uid-b');
      finish();
      await settle(fixture);
      expect(navigate).not.toHaveBeenCalled();
      expect(dialogs.shared).toEqual([]);
      expect(device.data['qnastage.lastPlanningSpace']).toBeUndefined();
      expect(TestBed.inject(PlanLookup).take('rc8zf4')).toBeUndefined();
      expect(has(fixture, 'error')).toBe(false);
      expect(
        (el(fixture, 'title') as HTMLElement & { value: string }).value,
      ).toBe('');
      api.hold = undefined;
      typeInto(fixture, 'title', 'Draft B');
      el(fixture, 'create').click();
      await settle(fixture);
      expect(api.creates).toHaveLength(2);
      expect(api.creates[1].requestID).not.toBe(oldRequest);
      expect(api.creates[1].title).toBe('Draft B');
      expect(navigate).toHaveBeenCalledOnce();
    },
  );

  it('does not open a stale share dialog after navigation finishes for a replaced account', async () => {
    const { fixture, navigate } = setup('spacezulu7q');
    let finish!: (value: boolean) => void;
    navigate.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    await settle(fixture);
    typeInto(fixture, 'title', 'Draft A');
    el(fixture, 'create').click();
    for (let i = 0; i < 8; i++) await Promise.resolve();
    expect(navigate).toHaveBeenCalledOnce();
    switchAccount('uid-b');
    finish(true);
    await settle(fixture);
    expect(dialogs.shared).toEqual([]);
  });
});

describe('NewShowPageComponent view lifetime', () => {
  it.each(['leave', 'destroy'])(
    'retires an unresolved show request on %s',
    async (event) => {
      let finish!: () => void;
      api.hold = new Promise<void>((resolve) => (finish = resolve));
      const { fixture, navigate } = setup('spacezulu7q');
      await settle(fixture);
      typeInto(fixture, 'title', 'Private draft');
      el(fixture, 'create').click();
      expect(api.creates).toHaveLength(1);
      if (event === 'leave') fixture.componentInstance.ionViewWillLeave();
      else fixture.destroy();
      finish();
      // No UI settling is possible on the destroyed view; drain the dispatched promise.
      await api.hold;
      for (let i = 0; i < 8; i++) await Promise.resolve();
      expect(navigate).not.toHaveBeenCalled();
      expect(dialogs.shared).toEqual([]);
      expect(device.data['qnastage.lastPlanningSpace']).toBeUndefined();
    },
  );

  it.each([true, false])(
    'shares only after successful own navigation: %s',
    async (navigated) => {
      api.askPages.set('spacezulu7q', {
        handle: 'alex',
        publishedAt: '2026-11-20T00:00:00Z',
      });
      const { fixture, navigate } = setup('spacezulu7q');
      fixture.componentRef.setInput('handle', 'alex');
      navigate.mockImplementation(async () => {
        fixture.componentInstance.ionViewWillLeave();
        return navigated;
      });
      await settle(fixture);
      typeInto(fixture, 'title', 'Draft');
      el(fixture, 'create').click();
      await settle(fixture);
      expect(navigate).toHaveBeenCalledOnce();
      expect(dialogs.shared).toEqual(
        navigated ? [`ask/alex/${api.creates[0].slug}`] : [],
      );
    },
  );

  it('keeps the new account sending when the previous request fails late', async () => {
    let rejectOld!: (error: unknown) => void;
    let finishNew!: () => void;
    const original = api.createShow.bind(api);
    vi.spyOn(api, 'createShow')
      .mockImplementationOnce(
        () => new Promise((_resolve, reject) => (rejectOld = reject)),
      )
      .mockImplementationOnce((body) =>
        new Promise<void>((resolve) => (finishNew = resolve)).then(() =>
          original(body),
        ),
      );
    const { fixture, navigate } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'A');
    el(fixture, 'create').click();
    planner.userID.next(undefined);
    planner.userID.next('uid-b');
    planner.spaces.next([{ id: 'b-space', title: 'B' }]);
    await settle(fixture);
    typeInto(fixture, 'title', 'B');
    el(fixture, 'create').click();
    rejectOld(NO_ANSWER);
    await settle(fixture);
    expect(
      (el(fixture, 'create') as HTMLElement & { disabled: boolean }).disabled,
    ).toBe(true);
    expect(has(fixture, 'error')).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
    finishNew();
    await settle(fixture);
    expect(navigate).toHaveBeenCalledOnce();
  });
});
