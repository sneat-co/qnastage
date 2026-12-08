import { QNASTAGE_APP_HOME } from '../app-home';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MyShowsPageComponent } from './my-shows-page.component';
import { DISCOUNT_LINKS_KEY } from './discount-links';
import { QNASTAGE_STUDIO_DISCOUNTS_API } from './studio-discounts.component';
import {
  QNASTAGE_DEVICE_STORE,
  QNASTAGE_SPACE_CREATOR,
  type CreateSpaceBody,
} from './organiser-space';
import { QNASTAGE_TIME_ZONE } from './plan-dates';
import { QNASTAGE_PLANNER } from './planner';
import { QNASTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { DATE_TEXT } from './planning-errors';
import {
  choose,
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
let createdSpaces: CreateSpaceBody[];
const studioDiscounts = {
  list: async () => ({
    voucher: { month: '2026-11', state: 'none' as const },
    codes: [],
  }),
  createVoucher: async () => ({ month: '2026-11', state: 'left' as const }),
  createCode: async () => {
    throw new Error('unused');
  },
  revoke: async () => undefined,
};

function setup(handle?: string) {
  TestBed.configureTestingModule({
    imports: [MyShowsPageComponent],
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_PLANNING_API, useValue: api },
      { provide: QNASTAGE_PLANNER, useValue: planner },
      { provide: QNASTAGE_DEVICE_STORE, useValue: device },
      { provide: QNASTAGE_PLANNING_DIALOGS, useValue: dialogs },
      {
        provide: QNASTAGE_SPACE_CREATOR,
        useValue: {
          createSpace: async (body: CreateSpaceBody) => {
            createdSpaces.push(body);
            const id = `space-new-${createdSpaces.length}`;
            const cur = planner.spaces.value ?? [];
            planner.spaces.next([...cur, { id, title: body.title }]);
            return id;
          },
        },
      },
      { provide: QNASTAGE_TIME_ZONE, useValue: 'Europe/London' },
      { provide: QNASTAGE_STUDIO_DISCOUNTS_API, useValue: studioDiscounts },
    ],
  });
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(MyShowsPageComponent);
  if (handle) fixture.componentRef.setInput('handle', handle);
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
  createdSpaces = [];
});

afterEach(() => TestBed.resetTestingModule());

describe('MyShowsPageComponent discounts (Studio)', () => {
  afterEach(() => localStorage.removeItem(DISCOUNT_LINKS_KEY));

  for (const [param, id, amount] of [
    ['voucher', 'V7K2QX9MPA', '€15'],
    ['code', 'ASK7QX2P', '€10'],
  ] as const) {
    it(`keeps a shared ?${param}= link on this device and says so`, async () => {
      const { fixture } = setup();
      fixture.componentRef.setInput(param, id);
      await settle(fixture);
      expect(el(fixture, 'discount-held').textContent).toContain(
        `${amount} off your first paid show`,
      );
      expect(
        el(fixture, 'discount-held')
          .querySelector('ion-item-divider')
          ?.getAttribute('color'),
      ).toBe('light');
      expect(
        JSON.parse(localStorage.getItem(DISCOUNT_LINKS_KEY) ?? '{}')[param],
      ).toBe(id);
    });
  }

  it('names the voucher a code link leaves in effect', async () => {
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ voucher: 'V7K2QX9MPA' }),
    );
    const { fixture } = setup();
    fixture.componentRef.setInput('code', 'ASK7QX2P');
    await settle(fixture);
    // The voucher wins at checkout, so the saved discount is its €15.
    expect(el(fixture, 'discount-held').textContent).toContain(
      '€15 off your first paid show',
    );
  });

  it('ignores a malformed link, and shows the Studio discounts section', async () => {
    const { fixture } = setup();
    fixture.componentRef.setInput('voucher', 'not-a-voucher');
    await settle(fixture);
    expect(has(fixture, 'discount-held')).toBe(false);
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
    expect(has(fixture, 'studio-discounts')).toBe(true);
  });
});

describe('MyShowsPageComponent', () => {
  it.each([undefined, '/app'])(
    'renders the planning home link for %s',
    async (home) => {
      if (home) TestBed.overrideProvider(QNASTAGE_APP_HOME, { useValue: home });
      const { fixture } = setup();
      await settle(fixture);
      const brand = (fixture.nativeElement as HTMLElement).querySelector(
        'a.brand',
      ) as HTMLAnchorElement;
      expect(brand.getAttribute('href')).toBe(home ?? '/');
      expect(new URL(brand.href).pathname).toBe(home ?? '/');
    },
  );

  it("lists the space's plans with bold titles, their CTA links and state, under Planning with its count", async () => {
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    api.shows = plans(3);
    const { fixture } = setup('alex');
    const text = await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="plan"]',
    );
    expect(rows).toHaveLength(3);
    expect(rows[0].textContent).toContain('Plan 0');
    expect(rows[0].querySelector('h3.row-title')).toBeTruthy();
    expect(rows[0].textContent).toContain('askstage.tv/ask/alex/2026-11-20-2');
    expect(rows[0].textContent).toContain('Planned');
    expect((el(fixture, 'tabs') as unknown as { value: string }).value).toBe(
      'planning',
    );
    expect(el(fixture, 'count-planning').textContent?.trim()).toBe('3');
    expect(el(fixture, 'count-live').textContent?.trim()).toBe('0');
    // The confusing "N of 20 not started" line is gone (founder, 2026-11-20).
    expect(has(fixture, 'count')).toBe(false);
    expect(has(fixture, 'limit-note')).toBe(false);
    expect(text).not.toContain('not started');
  });

  it('puts the tabs in the shows card header', async () => {
    api.shows = plans(1);
    const { fixture } = setup();
    await settle(fixture);
    expect(find(fixture, 'ion-item-divider [data-test="tabs"]')).toBeTruthy();
  });

  it('says there are no upcoming shows yet and offers to plan one', async () => {
    api.shows = [];
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'empty')).toBe(true);
    expect(text).toContain('No upcoming shows.');
    expect(el(fixture, 'count-planning').textContent?.trim()).toBe('0');
    expect(el(fixture, 'plan-a-show').hasAttribute('disabled')).toBe(false);
  });

  it('opens on Live when a show is live, and splits the four-show mix by tab', async () => {
    api.shows = mixedShows();
    const { fixture } = setup();
    await settle(fixture);
    const rows = () =>
      (fixture.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="plan"]',
      ).length;
    const live = mixedShows().filter((s) => s.state === 'live').length;
    expect(el(fixture, 'count-live').textContent?.trim()).toBe(String(live));
    expect(el(fixture, 'count-planning').textContent?.trim()).toBe(
      String(4 - live),
    );
    expect((el(fixture, 'tabs') as unknown as { value: string }).value).toBe(
      live ? 'live' : 'planning',
    );
    choose(fixture, 'tabs', 'planning');
    await settle(fixture);
    expect(rows()).toBe(4 - live);
    choose(fixture, 'tabs', 'live');
    await settle(fixture);
    expect(rows()).toBe(live);
  });

  it('reads the completed shows when Completed is first opened, newest first, linking to the show page', async () => {
    api.shows = [
      ...plans(1),
      {
        ...GOLDEN_SHOW,
        id: 'sh_ended',
        code: 'rc8zf7',
        title: 'Last week',
        state: 'ended',
        endedAt: '2026-11-13T20:00:00Z',
      },
    ];
    const { fixture } = setup();
    await settle(fixture);
    expect(api.endedCalls).toEqual([]);
    choose(fixture, 'tabs', 'completed');
    await settle(fixture);
    expect(api.endedCalls).toEqual(['spacezulu7q']);
    const row = find(fixture, '[data-test="ended"]');
    expect(row.textContent).toContain('Last week');
    expect(el(fixture, 'ended-at').textContent).toContain('Ended');
    choose(fixture, 'tabs', 'planning');
    choose(fixture, 'tabs', 'completed');
    await settle(fixture);
    expect(api.endedCalls).toHaveLength(1);
  });

  it('says when the completed shows cannot be read, and retries', async () => {
    api.shows = plans(1);
    api.failNext.ended = NO_ANSWER;
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'tabs', 'completed');
    await settle(fixture);
    expect(el(fixture, 'ended-error').textContent).toContain(
      'could not load your completed shows',
    );
    // Leaving and coming back retries a failed read.
    choose(fixture, 'tabs', 'planning');
    choose(fixture, 'tabs', 'completed');
    await settle(fixture);
    expect(api.endedCalls).toHaveLength(2);
    expect(has(fixture, 'ended-error')).toBe(false);
    expect(el(fixture, 'empty').textContent).toContain(
      'No completed shows yet.',
    );
  });

  it('notes nothing far from the limit', async () => {
    api.shows = plans(16);
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'limit-note')).toBe(false);
  });

  it('notes the limit near it and keeps "Plan a show" on (review M1)', async () => {
    api.shows = plans(20);
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'limit-note').textContent).toContain(
      'You have 20 upcoming and live shows. You can have up to 20 at a time',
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
      expect(el(fixture, 'zone').textContent).toContain('Europe / London');
      expect(el(fixture, 'move-note').textContent).toContain(
        'start can move at most twice',
      );
      expect(el(fixture, 'public-note').textContent).toContain(
        'The public show page shows the new date as soon as you save.',
      );
      // Save appears only once the date changes (founder, 2026-11-20).
      expect(has(fixture, 'save-date')).toBe(false);
      typeInto(fixture, 'date', '2099-01-10');
      await settle(fixture);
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
      await settle(fixture);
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
        await settle(fixture);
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
      await settle(fixture);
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
      await settle(fixture);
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
        await settle(fixture);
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
      await settle(fixture);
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

  it('opens a page by /studio/p/{handle} and switches pages using handle URLs (zero Space IDs)', async () => {
    planner = fakePlanner([
      { id: 'spacealpha', title: 'Alpha' },
      { id: 'spacezulu7q', title: 'Zulu studio' },
    ]);
    api.askPages.set('spacealpha', {
      handle: 'alpha',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    api.askPages.set('spacezulu7q', {
      handle: 'zulu',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    const { fixture, navigate } = setup('zulu');
    const text = await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    expect(text).toContain('Alpha');
    el(fixture, 'scope-page-spacealpha').click();
    await settle(fixture);
    expect(navigate).toHaveBeenCalledWith(['/studio/p/alpha'], {
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
    expect(api.listCalls).toEqual(['spacezulu7q', 'spacealpha']);
  });

  it('falls back to the first space for an unknown handle', async () => {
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

  it('loads pages on /studio and remembers a page switch on this device', async () => {
    planner = fakePlanner([
      { id: 'spacealpha', title: 'Alpha' },
      { id: 'spacezulu7q', title: 'Zulu studio' },
    ]);
    api.askPages.set('spacealpha', {
      handle: 'alpha',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    api.askPages.set('spacezulu7q', {
      handle: 'zulu',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    device = memoryStore({ 'qnastage.lastPlanningSpace': 'spacezulu7q' });
    const { fixture } = setup('zulu');
    await settle(fixture);
    expect(api.listCalls).toEqual(['spacezulu7q']);
    el(fixture, 'scope-page-spacealpha').click();
    await settle(fixture);
    expect(device.data['qnastage.lastPlanningSpace']).toBe('spacealpha');
  });

  it('waits while the user record loads', async () => {
    planner = fakePlanner('pending');
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'no-space')).toBe(false);
    expect(api.listCalls).toEqual([]);
  });

  describe('Ask page handle', () => {
    it('lets an owner claim a handle and shows the claimed URL', async () => {
      const { fixture } = setup();
      await settle(fixture);
      expect(has(fixture, 'ask-page-card')).toBe(true);
      expect(has(fixture, 'ask-handle-input')).toBe(true);

      typeInto(fixture, 'ask-handle-input', 'Alex');
      await settle(fixture);
      expect(el(fixture, 'ask-handle-preview').textContent).toContain(
        'askstage.tv/ask/alex',
      );
      find(fixture, '[data-test="ask-handle-save"]').click();
      await settle(fixture);

      expect(api.askPageClaims).toEqual([
        { spaceID: 'spacezulu7q', handle: 'alex' },
      ]);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alex',
      );
      expect(has(fixture, 'ask-handle-edit')).toBe(true);
    });

    it('lets an owner rename their Ask page handle and reports conflicts', async () => {
      api.askPages.set('spacezulu7q', {
        handle: 'alex-old',
        publishedAt: '2026-12-01T00:00:00Z',
      });
      const { fixture } = setup();
      await settle(fixture);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alex-old',
      );

      el(fixture, 'ask-handle-edit').click();
      await settle(fixture);

      typeInto(fixture, 'ask-handle-input', 'askstage');
      find(fixture, '[data-test="ask-handle-save"]').click();
      await settle(fixture);
      expect(el(fixture, 'ask-handle-error').textContent).toContain(
        'already taken',
      );

      typeInto(fixture, 'ask-handle-input', 'alex-new');
      find(fixture, '[data-test="ask-handle-save"]').click();
      await settle(fixture);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alex-new',
      );
    });

    it('shows a retry state rather than claiming when loading Ask page fails transiently', async () => {
      api.failNext.getAskPage = NO_ANSWER;
      const { fixture } = setup();
      await settle(fixture);
      expect(has(fixture, 'ask-load-error')).toBe(true);
      expect(has(fixture, 'ask-handle-input')).toBe(false);

      api.askPages.set('spacezulu7q', {
        handle: 'alex',
        publishedAt: '2026-12-01T00:00:00Z',
      });
      find(fixture, '[data-test="ask-load-retry"]').click();
      await settle(fixture);
      expect(has(fixture, 'ask-load-error')).toBe(false);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alex',
      );
    });
  });

  describe('Multi-page Studio Dashboard, channels, and page creation', () => {
    it('opens on the Aggregated Dashboard by default when 2+ pages exist and aggregates KPIs and shows', async () => {
      planner = fakePlanner([
        { id: 'space-yt', title: 'Alex YouTube' },
        { id: 'space-tw', title: 'Alex Twitch' },
      ]);
      api.askPages.set('space-yt', {
        handle: 'alex',
        publishedAt: '2026-12-01T00:00:00Z',
      });
      api.askPages.set('space-tw', {
        handle: 'alextwitch',
        publishedAt: '2026-12-02T00:00:00Z',
      });
      api.pageChannels.set('space-yt', [
        { platform: 'youtube', handle: '@AlexGotQuestions' },
      ]);
      api.pageChannels.set('space-tw', [
        { platform: 'twitch', handle: 'alextwitch' },
      ]);
      api.shows = [
        {
          ...GOLDEN_SHOW,
          id: 'sh_yt_live',
          spaceID: 'space-yt',
          state: 'live',
          code: 'ytlv22',
          title: 'YouTube Live AMA',
        },
        {
          ...GOLDEN_SHOW,
          id: 'sh_tw_plan',
          spaceID: 'space-tw',
          state: 'planning',
          code: 'twpl33',
          title: 'Twitch Speedrun Q&A',
        },
      ];

      const { fixture } = setup();
      const text = await settle(fixture);
      expect(has(fixture, 'dashboard-overview')).toBe(true);
      expect(has(fixture, 'pages-overview-card')).toBe(true);
      expect(el(fixture, 'kpi-live').textContent?.trim()).toBe('1');
      expect(el(fixture, 'kpi-upcoming').textContent?.trim()).toBe('1');
      expect(el(fixture, 'kpi-pages').textContent?.trim()).toBe('2');
      expect(el(fixture, 'kpi-channels').textContent?.trim()).toBe('2');
      expect(text).toContain('askstage.tv/ask/alex');
      expect(text).toContain('askstage.tv/ask/alextwitch');
      expect(text).toContain('@AlexGotQuestions');
      expect(text).toContain('alextwitch');
      expect(text).toContain('YouTube Live AMA');

      // Switch into the Twitch page workspace.
      el(fixture, 'open-workspace-space-tw').click();
      await settle(fixture);
      expect(has(fixture, 'dashboard-overview')).toBe(false);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alextwitch',
      );
      expect(el(fixture, 'page-channels-list').textContent).toContain(
        'alextwitch',
      );
    });

    it('creates a new Ask page with a Twitch channel and handle, then switches to it', async () => {
      const { fixture } = setup();
      await settle(fixture);

      el(fixture, 'new-page-btn').click();
      await settle(fixture);
      expect(has(fixture, 'create-page-card')).toBe(true);

      typeInto(fixture, 'new-page-title', 'Alex Gaming');
      typeInto(fixture, 'new-page-channel', 'https://twitch.tv/alexgaming');
      await settle(fixture);
      expect(el(fixture, 'new-page-channel-preview').textContent).toContain(
        'Twitch · alexgaming',
      );
      expect(el(fixture, 'new-page-handle-preview').textContent).toContain(
        'askstage.tv/ask/alexgaming',
      );

      find(fixture, '[data-test="new-page-submit"]').click();
      await settle(fixture);

      expect(createdSpaces).toHaveLength(1);
      expect(createdSpaces[0].title).toBe('Alex Gaming');
      expect(api.channelUpdates).toHaveLength(1);
      expect(api.channelUpdates[0].channels[0]).toMatchObject({
        platform: 'twitch',
        handle: 'alexgaming',
      });
      expect(api.askPageClaims).toEqual([
        { spaceID: 'space-new-1', handle: 'alexgaming' },
      ]);
      expect(has(fixture, 'create-page-card')).toBe(false);
      expect(el(fixture, 'ask-page-url').textContent).toContain(
        'askstage.tv/ask/alexgaming',
      );
    });

    it('lets an owner add and persist channels on an existing Ask page', async () => {
      api.askPages.set('spacezulu7q', {
        handle: 'alex',
        publishedAt: '2026-12-01T00:00:00Z',
      });
      const { fixture } = setup();
      await settle(fixture);

      el(fixture, 'edit-channels-btn').click();
      await settle(fixture);
      expect(has(fixture, 'channel-editor')).toBe(true);

      typeInto(fixture, 'channel-editor-input', 'https://twitch.tv/alexlive');
      await settle(fixture);
      el(fixture, 'channel-editor-save').click();
      await settle(fixture);

      expect(api.channelUpdates).toHaveLength(1);
      expect(api.channelUpdates[0].spaceID).toBe('spacezulu7q');
      expect(api.channelUpdates[0].channels[0]).toMatchObject({
        platform: 'twitch',
        handle: 'alexlive',
      });
      expect(has(fixture, 'channel-editor')).toBe(false);
      expect(el(fixture, 'page-channels-list').textContent).toContain(
        'alexlive',
      );
    });

    it('opens a show by code from the Shows card footer', async () => {
      api.askPages.set('spacezulu7q', {
        handle: 'alex',
        publishedAt: '2026-11-20T00:00:00Z',
      });
      const { fixture } = setup('alex');
      const router = TestBed.inject(Router);
      const navByUrl = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
      await settle(fixture);

      expect(has(fixture, 'open-by-code-form')).toBe(false);
      el(fixture, 'toggle-open-by-code').click();
      await settle(fixture);
      expect(has(fixture, 'open-by-code-form')).toBe(true);

      typeInto(fixture, 'show-code', 'k7f2xm');
      await settle(fixture);
      el(fixture, 'open-show').click();
      await settle(fixture);

      expect(navByUrl).toHaveBeenCalledWith('/studio/p/alex/k7f2xm');
    });
  });
});
