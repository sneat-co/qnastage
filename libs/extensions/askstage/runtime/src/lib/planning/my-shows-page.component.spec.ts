import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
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

beforeEach(() => {
  api = new FakePlanningApi();
  planner = fakePlanner();
  device = memoryStore();
  dialogs = new FakeDialogs();
});

afterEach(() => TestBed.resetTestingModule());

describe('MyShowsPageComponent', () => {
  it("lists the space's plans with their links and state, and no count it cannot know (review M1)", async () => {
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
    expect(has(fixture, 'count')).toBe(false);
    expect(text).not.toMatch(/\d+ of 20/);
    expect(el(fixture, 'limit-note').textContent).toContain(
      'plans and published shows together. Text shows are free.',
    );
    expect(text).not.toContain('no other cap');
  });

  it('says there are no plans yet, and offers to plan one', async () => {
    api.shows = [];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'empty')).toBe(true);
    expect(el(fixture, 'plan-a-show').hasAttribute('disabled')).toBe(false);
  });

  it('keeps "Plan a show" on at 20 plans: the server counts published shows too, and says which limit a create hit (review M1)', async () => {
    api.shows = plans(20);
    const { fixture } = setup();
    await settle(fixture);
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
