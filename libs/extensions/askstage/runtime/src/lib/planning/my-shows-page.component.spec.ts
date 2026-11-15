import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MyShowsPageComponent } from './my-shows-page.component';
import { ASKSTAGE_DEVICE_STORE } from './organiser-space';
import { ASKSTAGE_PLANNER } from './planner';
import { ASKSTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import {
  el,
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

function setup(space?: string) {
  TestBed.configureTestingModule({
    imports: [MyShowsPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLANNER, useValue: planner },
      { provide: ASKSTAGE_DEVICE_STORE, useValue: device },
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
});

afterEach(() => TestBed.resetTestingModule());

describe('MyShowsPageComponent', () => {
  it("lists the space's plans with their links and the count toward the limit of 20", async () => {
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
    expect(el(fixture, 'count').textContent?.trim()).toBe('3 of 20');
    expect(text).toContain('Free text shows have no other cap.');
    expect(text).toContain('Plans and published shows that have not started');
  });

  it('says there are no plans yet, and offers to plan one', async () => {
    api.shows = [];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'empty')).toBe(true);
    expect(el(fixture, 'count').textContent?.trim()).toBe('0 of 20');
    expect(el(fixture, 'plan-a-show').hasAttribute('disabled')).toBe(false);
  });

  it('turns "Plan a show" off at 20 plans and says why', async () => {
    api.shows = plans(20);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(el(fixture, 'count').textContent?.trim()).toBe('20 of 20');
    expect(has(fixture, 'full')).toBe(true);
    expect(text).toContain('Delete one to plan another.');
  });

  it.each([
    [NO_ANSWER, 'We could not load your plans.'],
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
