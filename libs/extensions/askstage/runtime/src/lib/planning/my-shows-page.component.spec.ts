import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MyShowsPageComponent } from './my-shows-page.component';
import { ASKSTAGE_DEVICE_STORE } from './organiser-space';
import { ASKSTAGE_PLANNER } from './planner';
import { ASKSTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import {
  el,
  FakeDialogs,
  find,
  fakePlanner,
  FakePlanningApi,
  GOLDEN_SHOW,
  memoryStore,
  has,
  choose,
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

// Vitest runs from the workspace root (the bundled spec's __dirname is not its source folder).
const MIXED_GOLDEN = join(
  process.cwd(),
  'backend/api4askstage/testdata/contract/planning_shows_mixed.json',
);

const mixedGoldenShows = (): PlannedShow[] =>
  (
    JSON.parse(readFileSync(MIXED_GOLDEN, 'utf8')) as {
      body: { shows: PlannedShow[] };
    }
  ).body.shows;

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
      '3 of 20 not started',
    );
    expect(el(fixture, 'limit-note').textContent).toContain(
      'plans and published shows together. Text shows are free.',
    );
    expect(text).not.toContain('no other cap');
  });

  it('says there are no plans yet, shows 0 of 20 not started, and offers to plan one', async () => {
    api.shows = [];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'empty')).toBe(true);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '0 of 20 not started',
    );
    expect(el(fixture, 'plan-a-show').hasAttribute('disabled')).toBe(false);
  });

  it('counts only planning and scheduled shows in planning_shows_mixed.json (live, ended and cancelled do not count)', async () => {
    api.shows = mixedGoldenShows();
    const { fixture } = setup();
    await settle(fixture);
    const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="plan"]',
    );
    expect(rows).toHaveLength(4);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '3 of 20 not started',
    );
  });

  it('does not count live, ended or cancelled shows toward the 20 not started', async () => {
    api.shows = [
      { ...GOLDEN_SHOW, id: 'sh_live', code: 'rc8zf2', state: 'live' },
      { ...GOLDEN_SHOW, id: 'sh_ended', code: 'rc8zf3', state: 'ended' },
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
      '0 of 20 not started',
    );
  });

  it('shows 20 of 20 not started and keeps "Plan a show" on at 20 plans (review M1)', async () => {
    api.shows = plans(20);
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '20 of 20 not started',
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
        '1 of 20 not started',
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

describe('MyShowsPageComponent: languages', () => {
  const mixed = (): PlannedShow[] => [
    {
      ...GOLDEN_SHOW,
      id: 'sh_a',
      code: 'rc8zf2',
      title: 'A',
      languages: ['en', 'de'],
    },
    {
      ...GOLDEN_SHOW,
      id: 'sh_b',
      code: 'rc8zf3',
      title: 'B',
      languages: ['de'],
    },
    {
      ...GOLDEN_SHOW,
      id: 'sh_c',
      code: 'rc8zf5',
      title: 'C',
      languages: ['fr'],
    },
    { ...GOLDEN_SHOW, id: 'sh_d', code: 'rc8zf6', title: 'D', languages: [] },
  ];
  const rowTitles = (f: Parameters<typeof el>[0]) =>
    [
      ...(f.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="plan"] h3',
      ),
    ].map((h) => h.textContent?.trim());

  it("shows each row's languages in words, and nothing for a show with none set", async () => {
    api.shows = mixed();
    const { fixture } = setup();
    await settle(fixture);
    const rows = (fixture.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="plan"]',
    );
    expect(rows[0].textContent).toContain('English, ');
    expect(rows[2].textContent).toContain('French');
    expect(rows[3].querySelector('[data-test="row-languages"]')).toBeNull();
  });

  it('offers the languages the shows have, plus All, and calls planning_shows with the chosen one', async () => {
    api.shows = mixed();
    const { fixture } = setup();
    await settle(fixture);
    const options = [
      ...el(fixture, 'language-filter').querySelectorAll('ion-select-option'),
    ].map((o) => o.textContent?.trim());
    expect(options[0]).toBe('All');
    expect(options).toHaveLength(4); // All, English, German, French
    expect(options.join(' ')).not.toMatch(/Spanish/);

    choose(fixture, 'language-filter', 'de');
    await settle(fixture);
    expect(api.listLanguages).toEqual([undefined, 'de']);
    expect(rowTitles(fixture)).toEqual(['A', 'B']);
    // The count and the choices stay those of the whole list.
    expect(el(fixture, 'count').textContent?.trim()).toBe(
      '4 of 20 not started',
    );
    expect(
      el(fixture, 'language-filter').querySelectorAll('ion-select-option'),
    ).toHaveLength(4);

    choose(fixture, 'language-filter', 'fr');
    await settle(fixture);
    expect(rowTitles(fixture)).toEqual(['C']);

    choose(fixture, 'language-filter', '');
    await settle(fixture);
    expect(api.listLanguages).toEqual([undefined, 'de', 'fr']); // All needs no call
    expect(rowTitles(fixture)).toEqual(['A', 'B', 'C', 'D']);
  });

  it('says so when no show has the language, and leaves the filter out when there is nothing to choose', async () => {
    api.shows = mixed()
      .slice(0, 2)
      .map((s) => ({ ...s, languages: ['de'] }));
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'language-filter')).toBe(false);
  });

  it('reads the list again when Ionic enters the page again, so a new show appears with its languages', async () => {
    api.shows = [{ ...GOLDEN_SHOW, id: 'sh_a', title: 'A', languages: ['en'] }];
    const { fixture } = setup();
    await settle(fixture);
    expect(api.listCalls).toHaveLength(1);
    api.shows = [
      ...api.shows,
      {
        ...GOLDEN_SHOW,
        id: 'sh_b',
        code: 'rc8zf3',
        title: 'B',
        languages: ['fr'],
      },
    ];
    fixture.componentInstance.ionViewWillEnter();
    await settle(fixture);
    expect(api.listCalls).toHaveLength(2);
    expect(rowTitles(fixture)).toEqual(['A', 'B']);
    expect(has(fixture, 'language-filter')).toBe(true);
  });

  it('does nothing on the first entry, while the list is still loading', async () => {
    const { fixture } = setup();
    fixture.componentInstance.ionViewWillEnter();
    await settle(fixture);
    expect(api.listCalls).toHaveLength(1);
  });
});
