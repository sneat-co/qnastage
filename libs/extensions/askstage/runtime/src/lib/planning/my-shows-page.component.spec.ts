import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MyShowsPageComponent } from './my-shows-page.component';
import { ASKSTAGE_DEVICE_STORE } from './organiser-space';
import { ASKSTAGE_TIME_ZONE } from './plan-dates';
import { ASKSTAGE_PLANNER } from './planner';
import { ASKSTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { DATE_TEXT, START_TEXT } from './planning-errors';
import {
  el,
  FakeDialogs,
  find,
  PUBLISHED_SHOW,
  typeInto,
  fakePlanner,
  FakePlanningApi,
  GOLDEN_SHOW,
  memoryStore,
  has,
  NO_ANSWER,
  refusal,
  settle,
} from './planning-fakes.testing';

let api: FakePlanningApi;
let planner: ReturnType<typeof fakePlanner>;
let device: ReturnType<typeof memoryStore>;
let dialogs: FakeDialogs;

function setup(space?: string) {
  TestBed.configureTestingModule({
    imports: [MyShowsPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLANNER, useValue: planner },
      { provide: ASKSTAGE_DEVICE_STORE, useValue: device },
      { provide: ASKSTAGE_PLANNING_DIALOGS, useValue: dialogs },
      { provide: ASKSTAGE_TIME_ZONE, useValue: 'Europe/London' },
    ],
  });
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(MyShowsPageComponent);
  if (space) fixture.componentRef.setInput('space', space);
  return { fixture, navigate };
}

const plans = (n: number): PlannedShow[] =>
  Array.from({ length: n }, (_, i) => ({
    ...GOLDEN_SHOW,
    id: `sh_${i}`,
    code: `rc8zf${'23456789bcdfghjkmnpqrstvwxz'[i]}`,
    title: `Plan ${i}`,
  }));

// The four shows of planning_shows_mixed.json (a dated plan, an undated plan,
// a published show and a live one), inline so the test reads no backend file.
const mixedShows = (): PlannedShow[] => [
  {
    ...GOLDEN_SHOW,
    id: 'sh_zp2pswy4mjijsle3rfmu',
    code: 'wng3pr',
    start: '2026-11-21T18:00:00Z',
    durationMinutes: 60,
  },
  { ...GOLDEN_SHOW, id: 'sh_r5eynfi4esxb2imyvo4g', code: '3b2c9b' },
  {
    ...GOLDEN_SHOW,
    id: 'sh_pftlehqsq2wfsdue7pvv',
    code: '9tx8j2',
    state: 'scheduled',
    start: '2026-11-22T20:30:00Z',
    durationMinutes: 45,
  },
  {
    ...GOLDEN_SHOW,
    id: 'sh_k3guwx2u3mdmtpefjas6',
    code: 'xjgcx2',
    state: 'live',
    start: '2026-11-20T20:00:00Z',
    durationMinutes: 60,
  },
];

beforeEach(() => {
  api = new FakePlanningApi();
  planner = fakePlanner();
  device = memoryStore();
  dialogs = new FakeDialogs();
});

afterEach(() => TestBed.resetTestingModule());

describe('MyShowsPageComponent', () => {
  it("lists the space's plans with their links, state, and the not-started count", async () => {
    api.shows = plans(3);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="plan"]',
    );
    expect(rows).toHaveLength(3);
    expect(rows[0].textContent).toContain('Plan 0');
    expect(rows[0].textContent).toContain('askstage.tv/rc8zf2');
    expect(rows[0].textContent).toContain('Planned');
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '3 of 20 planned, published or live',
    );
    expect(el(fixture, 'limit-note').textContent).toContain(
      'planned, published or live shows together. Text shows are free.',
    );
    expect(text).not.toContain('no other cap');
  });

  it('says there are no plans yet, shows 0 of 20, and offers to plan one', async () => {
    api.shows = [];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'empty')).toBe(true);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '0 of 20 planned, published or live',
    );
    expect(el(fixture, 'plan-a-show').hasAttribute('disabled')).toBe(false);
  });

  it('counts planning, scheduled and live shows in the four-show mix (Sheet 1d C-3)', async () => {
    api.shows = mixedShows();
    const { fixture } = setup();
    await settle(fixture);
    const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="plan"]',
    );
    expect(rows).toHaveLength(4);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '4 of 20 planned, published or live',
    );
  });

  it('counts a live show toward the 20, but not a cancelled one', async () => {
    api.shows = [
      { ...GOLDEN_SHOW, id: 'sh_live', code: 'rc8zf2', state: 'live' },
      {
        ...GOLDEN_SHOW,
        id: 'sh_cancelled',
        code: 'rc8zf5',
        state: 'cancelled',
      },
    ];
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '1 of 20 planned, published or live',
    );
  });

  it('shows 20 of 20 and keeps "Plan a show" on at 20 plans (review M1)', async () => {
    api.shows = plans(20);
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '20 of 20 planned, published or live',
    );
    expect(
      (el(fixture, 'plan-a-show') as unknown as { disabled?: boolean })
        .disabled,
    ).toBeFalsy();
    expect(has(fixture, 'full')).toBe(false);
  });

  it('gives the loading card a header (review m3)', async () => {
    planner = fakePlanner('pending');
    const { fixture } = setup();
    await settle(fixture);
    expect(
      find(fixture, '[data-test="loading"] ion-item-divider').textContent,
    ).toContain('Shows');
  });

  describe('a published row (cancel_show)', () => {
    const published = (): PlannedShow[] => [
      {
        ...GOLDEN_SHOW,
        state: 'scheduled',
        start: '2026-11-22T20:30:00Z',
        publishedAt: '2026-11-20T18:00:07.7Z',
      },
      ...plans(1),
    ];

    it('shows "Published" with a Cancel action; a plan has none', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="plan"]',
      );
      expect(rows[0].textContent).toContain('Published');
      expect(rows[0].querySelector('[data-test="row-cancel"]')).not.toBeNull();
      expect(rows[1].querySelector('[data-test="row-cancel"]')).toBeNull();
    });

    it('cancels after the confirm, and the row turns "Cancelled"', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'row-cancel').click();
      await settle(fixture);
      expect(dialogs.confirms[0].message).toBe(
        'The show page will say Cancelled. Questions will no longer be shown. This cannot be undone.',
      );
      expect(api.cancels).toEqual([
        { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
      ]);
      const row = find(fixture, '[data-test="plan"]');
      expect(row.textContent).toContain('Cancelled');
      expect(row.querySelector('[data-test="row-cancel"]')).toBeNull();
      expect(el(fixture, 'count').textContent?.trim()).toBe(
        '1 of 20 planned, published or live',
      );
    });

    it('"Keep the show" sends nothing', async () => {
      api.shows = published();
      dialogs.answer = false;
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'row-cancel').click();
      await settle(fixture);
      expect(api.cancels).toEqual([]);
      expect(find(fixture, '[data-test="plan"]').textContent).toContain(
        'Published',
      );
    });

    it.each([
      [refusal(409, 'invalid_state'), 'it has started or ended'],
      [
        refusal(404, 'show_not_found'),
        'No such show, or you cannot manage it.',
      ],
      [NO_ANSWER, 'We could not tell whether the show was cancelled.'],
    ])('says under the row why a Cancel is refused: %#', async (err, words) => {
      api.shows = published();
      api.failNext.cancel = err;
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'row-cancel').click();
      await settle(fixture);
      expect(el(fixture, 'row-error').textContent).toContain(words);
      expect(find(fixture, '[data-test="plan"]').textContent).toContain(
        'Published',
      );
    });
  });

  describe('Go live on a published row (start_show)', () => {
    const NOW = new Date('2026-11-22T17:00:00Z');
    const startingIn = (minutes: number): PlannedShow[] => [
      {
        ...PUBLISHED_SHOW,
        start: new Date(NOW.getTime() + minutes * 60_000).toISOString(),
      },
      ...plans(1),
    ];
    const row = (fixture: Parameters<typeof find>[0]) =>
      find(fixture, '[data-test="plan"]');
    const disabled = (e: HTMLElement) =>
      !!(e as unknown as { disabled?: boolean }).disabled;

    beforeEach(() => {
      vi.useFakeTimers({
        toFake: ['Date', 'setTimeout', 'clearTimeout'],
        shouldAdvanceTime: true,
      });
      vi.setSystemTime(NOW);
    });
    afterEach(() => vi.useRealTimers());

    it('is on within 30 minutes of the start; pressed, the row turns Live, Cancel is hidden and the host board is offered', async () => {
      api.shows = startingIn(20);
      const { fixture } = setup();
      await settle(fixture);
      expect(disabled(el(fixture, 'row-go-live'))).toBe(false);
      expect(has(fixture, 'row-go-live-from')).toBe(false);
      el(fixture, 'row-go-live').click();
      await settle(fixture);
      expect(api.starts).toEqual([
        { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
      ]);
      expect(row(fixture).textContent).toContain('Live');
      expect(has(fixture, 'row-cancel')).toBe(false);
      expect(has(fixture, 'row-change-date')).toBe(false);
      expect(has(fixture, 'row-go-live')).toBe(false);
      expect(has(fixture, 'row-host-board')).toBe(true);
      expect(el(fixture, 'count').textContent?.trim()).toBe(
        '2 of 20 planned, published or live',
      );
    });

    it('closes 24 h after the start: button and hint go without a reload, just before keeps it', async () => {
      api.shows = startingIn(-24 * 60 + 1);
      const { fixture } = setup();
      await settle(fixture);
      expect(disabled(el(fixture, 'row-go-live'))).toBe(false);
      vi.advanceTimersByTime(59_000);
      await settle(fixture);
      expect(has(fixture, 'row-go-live')).toBe(true);
      vi.advanceTimersByTime(1_000);
      await settle(fixture);
      expect(has(fixture, 'row-go-live')).toBe(false);
      expect(has(fixture, 'row-go-live-from')).toBe(false);
      expect(has(fixture, 'row-cancel')).toBe(true);
    });

    it('is off with "You can go live from HH:MM" earlier, and turns on at that moment without a reload', async () => {
      api.shows = startingIn(45);
      const { fixture } = setup();
      await settle(fixture);
      expect(disabled(el(fixture, 'row-go-live'))).toBe(true);
      const opens = new Date(NOW.getTime() + 15 * 60_000).toLocaleTimeString(
        undefined,
        { hour: '2-digit', minute: '2-digit' },
      );
      expect(el(fixture, 'row-go-live-from').textContent?.trim()).toBe(
        `You can go live from ${opens}`,
      );
      vi.advanceTimersByTime(15 * 60_000);
      await settle(fixture);
      expect(disabled(el(fixture, 'row-go-live'))).toBe(false);
      expect(has(fixture, 'row-go-live-from')).toBe(false);
      expect(api.listCalls).toHaveLength(1);
    });

    it.each([
      ['invalid_state', 409],
      ['no_calendar_entry', 409],
      ['unavailable', 503],
      ['show_not_found', 404],
    ])(
      'says under the row why Go live is refused: %s',
      async (code, status) => {
        api.shows = startingIn(10);
        api.failNext.start = refusal(status, code);
        const { fixture } = setup();
        await settle(fixture);
        el(fixture, 'row-go-live').click();
        await settle(fixture);
        expect(el(fixture, 'row-error').textContent?.trim()).toBe(
          START_TEXT[code],
        );
        expect(row(fixture).textContent).toContain('Published');
      },
    );

    it('says when the answer is lost', async () => {
      api.shows = startingIn(10);
      api.failNext.start = NO_ANSWER;
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'row-go-live').click();
      await settle(fixture);
      expect(el(fixture, 'row-error').textContent).toContain(
        'We could not tell whether the show went live.',
      );
    });

    it('re-reads the list quietly when the page is entered again (Ionic keeps it alive)', async () => {
      api.shows = startingIn(45);
      const { fixture } = setup();
      await settle(fixture);
      const page = fixture.componentInstance;
      page.ionViewWillEnter();
      expect(api.listCalls).toHaveLength(1);
      api.shows = [{ ...api.shows[0], state: 'live' }];
      page.ionViewWillEnter();
      expect(has(fixture, 'loading')).toBe(false);
      await settle(fixture);
      expect(api.listCalls).toHaveLength(2);
      expect(find(fixture, '[data-test="plan"]').textContent).toContain('Live');
    });

    it('a live row from the list has no Cancel, no Go live, and links to the host board', async () => {
      api.shows = [{ ...PUBLISHED_SHOW, state: 'live' }];
      const { fixture } = setup();
      await settle(fixture);
      expect(row(fixture).textContent).toContain('Live');
      expect(has(fixture, 'row-cancel')).toBe(false);
      expect(has(fixture, 'row-go-live')).toBe(false);
      expect(has(fixture, 'row-host-board')).toBe(true);
    });
  });

  describe('Change date on a published row (change_show_date)', () => {
    const published = (): PlannedShow[] => [PUBLISHED_SHOW, ...plans(1)];
    const open = async (fixture: ReturnType<typeof setup>['fixture']) => {
      el(fixture, 'row-change-date').click();
      await settle(fixture);
    };

    it('is offered on a published row only, next to Cancel show', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="plan"]',
      );
      expect(
        rows[0].querySelector('[data-test="row-change-date"]'),
      ).not.toBeNull();
      expect(rows[0].querySelector('[data-test="row-cancel"]')).not.toBeNull();
      expect(rows[1].querySelector('[data-test="row-change-date"]')).toBeNull();
      expect(has(fixture, 'date-form')).toBe(false);
    });

    it('opens the date form under the row with the twice note and no Remove', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      expect(has(fixture, 'date-form')).toBe(true);
      expect(el(fixture, 'zone').textContent).toContain(
        'Times are in Europe/London time.',
      );
      expect(el(fixture, 'zone').textContent).toContain(
        'start can move at most twice',
      );
      expect(el(fixture, 'public-note').textContent).toContain(
        'The public show page shows the new date as soon as you save.',
      );
      expect(el(fixture, 'save-date').textContent).toContain('Save date');
      expect(has(fixture, 'remove-date')).toBe(false);
      expect((fixture.nativeElement as HTMLElement).textContent).not.toMatch(
        /space/i,
      );
    });

    it('Cancel closes the form and sends nothing', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      el(fixture, 'cancel-date').click();
      await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(false);
      expect(api.dateChanges).toEqual([]);
    });

    it('moves the start: the row shows the new date and the form closes', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      typeInto(fixture, 'date', '2099-01-10');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateChanges).toHaveLength(1);
      expect(api.dateChanges[0]).toMatchObject({
        spaceID: 'spacezulu7q',
        showID: PUBLISHED_SHOW.id,
        date: '2099-01-10',
        timeZone: 'Europe/London',
      });
      expect(has(fixture, 'date-form')).toBe(false);
      expect(el(fixture, 'row-start').textContent).toContain('10');
      expect(find(fixture, '[data-test="plan"]').textContent).toContain(
        'Published',
      );
    });

    it('moves twice and refuses the third with the limit sentence', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      for (const day of ['2099-01-10', '2099-01-11', '2099-01-12']) {
        await open(fixture);
        typeInto(fixture, 'date', day);
        el(fixture, 'save-date').click();
        await settle(fixture);
      }
      expect(api.dateChanges).toHaveLength(3);
      expect(has(fixture, 'date-form')).toBe(true);
      expect(el(fixture, 'date-error').textContent).toBe(
        DATE_TEXT['change-date']['limit_reached'],
      );
    });

    it('a start in the past is not sent', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      typeInto(fixture, 'date', '2020-01-01');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateChanges).toEqual([]);
      expect(el(fixture, 'date-problem').textContent).toContain(
        'Pick a start in the future.',
      );
    });

    it('says a clock time that does not exist that day, and sends nothing', async () => {
      api.shows = published();
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      typeInto(fixture, 'date', '2099-03-29');
      typeInto(fixture, 'time', '01:30');
      el(fixture, 'save-date').click();
      await settle(fixture);
      // Europe/London skips 01:00-02:00 on the last Sunday of March in 2099.
      expect(api.dateChanges).toEqual([]);
      expect(el(fixture, 'date-problem').textContent).toContain(
        'That time does not exist on this day — clocks go forward. Pick another time.',
      );
    });

    it('checks "in the future" against the clock at Save, not at the last edit', async () => {
      vi.useFakeTimers({ toFake: ['Date'] });
      try {
        vi.setSystemTime(new Date('2026-11-20T18:00:00Z'));
        api.shows = published();
        const { fixture } = setup();
        await settle(fixture);
        await open(fixture);
        typeInto(fixture, 'date', '2026-11-25');
        vi.setSystemTime(new Date('2026-12-01T09:00:00Z'));
        el(fixture, 'save-date').click();
        await settle(fixture);
        expect(api.dateChanges).toEqual([]);
        expect(el(fixture, 'date-problem').textContent).toContain(
          'Pick a start in the future.',
        );
      } finally {
        vi.useRealTimers();
      }
    });

    it('says when the answer is lost, and keeps the form open', async () => {
      api.shows = published();
      api.failNext.changeDate = NO_ANSWER;
      const { fixture } = setup();
      await settle(fixture);
      await open(fixture);
      typeInto(fixture, 'date', '2099-01-10');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(el(fixture, 'date-error').textContent).toContain(
        'We could not tell whether the date was saved.',
      );
      expect(has(fixture, 'date-form')).toBe(true);
    });
  });

  it.each([
    [NO_ANSWER, 'We could not load your shows.'],
    [refusal(404, 'show_not_found'), 'No such show.'],
    [refusal(429, 'too_fast'), 'One action a second.'],
  ])('says why the list failed and retries: %#', async (err, words) => {
    api.failNext.list = err;
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'list-error').textContent).toContain(words);
    find(fixture, '[data-test="list-error"] ion-button').click();
    await settle(fixture);
    expect(api.listCalls).toHaveLength(2);
    expect(has(fixture, 'plan')).toBe(true);
  });

  it('shows the space from ?space=, and lets the user switch spaces', async () => {
    planner = fakePlanner([
      { id: 'spacealpha', title: 'Alpha' },
      { id: 'spacezulu7q', title: 'Zulu studio' },
    ]);
    const { fixture, navigate } = setup('spacezulu7q');
    const text = await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    expect(text).toContain('Alpha');
    find(fixture, 'ion-select').dispatchEvent(
      new CustomEvent('ionChange', { detail: { value: 'spacealpha' } }),
    );
    expect(navigate).toHaveBeenCalledWith([], {
      queryParams: { space: 'spacealpha' },
      replaceUrl: true,
    });
    fixture.componentRef.setInput('space', 'spacealpha');
    await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q', 'spacealpha']);
  });

  it('falls back to the first space for an unknown ?space=', async () => {
    const { fixture } = setup('not-mine');
    await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
  });

  it('with no space yet, offers the first "Plan a show" without the word space', async () => {
    planner = fakePlanner([]);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'first-plan')).toBe(true);
    expect(has(fixture, 'plan-a-show')).toBe(true);
    expect(text).not.toMatch(/space/i);
    expect(api.listCalls).toEqual([]);
  });

  it('an invited member without an owner or admin role is asked to see the owner', async () => {
    planner = fakePlanner([], true, 2);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'ask-owner')).toBe(true);
    expect(has(fixture, 'plan-a-show')).toBe(false);
    expect(text).toContain('Ask the owner to make you an admin.');
    expect(api.listCalls).toEqual([]);
  });

  it('opens the space last used on this device, and remembers a switch', async () => {
    planner = fakePlanner([
      { id: 'spacealpha', title: 'Alpha' },
      { id: 'spacezulu7q', title: 'Zulu studio' },
    ]);
    device = memoryStore({ 'askstage.lastPlanningSpace': 'spacezulu7q' });
    const { fixture } = setup();
    await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    find(fixture, 'ion-select').dispatchEvent(
      new CustomEvent('ionChange', { detail: { value: 'spacealpha' } }),
    );
    expect(device.data['askstage.lastPlanningSpace']).toBe('spacealpha');
  });

  it('waits while the user record loads', async () => {
    planner = fakePlanner('pending');
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'no-space')).toBe(false);
    expect(api.listCalls).toEqual([]);
  });
});
