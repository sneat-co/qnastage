import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { NewShowPageComponent } from './new-show-page.component';
import { ASKSTAGE_PLAN_PUBLISHING } from './plan-publishing';
import { ASKSTAGE_PLANNER } from './planner';
import { ASKSTAGE_PLANNING_API } from './planning-api';
import {
  el,
  fakePlanner,
  FakePlanningApi,
  FakePublishing,
  has,
  NO_ANSWER,
  refusal,
  settle,
  typeInto,
  choose,
} from './planning-fakes.testing';
import { PlanLookup } from './planning-routes';

let api: FakePlanningApi;
let publishing: FakePublishing;
let planner: ReturnType<typeof fakePlanner>;

function setup(space?: string) {
  TestBed.configureTestingModule({
    imports: [NewShowPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLAN_PUBLISHING, useValue: publishing },
      { provide: ASKSTAGE_PLANNER, useValue: planner },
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
  publishing = new FakePublishing();
  planner = fakePlanner([
    { id: 'spacealpha', title: 'Alpha' },
    { id: 'spacezulu7q', title: 'Zulu studio' },
  ]);
});

afterEach(() => TestBed.resetTestingModule());

describe('NewShowPageComponent', () => {
  it('offers the level as "Text · free / Video · paid" and the audience as Small / Large, small by default', async () => {
    const { fixture } = setup('spacezulu7q');
    const text = await settle(fixture);
    expect(text).toContain('Text · free');
    expect(text).toContain('Video · paid');
    expect(text).toContain('You can change the level until you publish.');
    expect(text).toContain('about 2 seconds');
  });

  it('creates a plan with the contract body and opens its page, replacing the form', async () => {
    const { fixture, navigate } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', '  AMA: home studios ');
    typeInto(fixture, 'agenda', 'We talk about home studios.');
    el(fixture, 'create').click();
    await settle(fixture);

    expect(api.creates).toHaveLength(1);
    const body = api.creates[0];
    expect(body.requestID).toMatch(/^[a-z0-9]{20}$/);
    expect({ ...body, requestID: 'x' }).toEqual({
      spaceID: 'spacezulu7q',
      requestID: 'x',
      title: 'AMA: home studios',
      description: 'We talk about home studios.',
      settings: { visibility: 'unlisted', callerSeconds: 120, counters: 10 },
    });
    expect(publishing.setCalls).toEqual([
      ['spacezulu7q', 'sh_w2rh6vxyqudu7ui7ptux', 'text'],
    ]);
    expect(navigate).toHaveBeenCalledWith(['/', 'rc8zf4'], {
      replaceUrl: true,
    });
    expect(TestBed.inject(PlanLookup).take('rc8zf4')?.id).toBe(
      'sh_w2rh6vxyqudu7ui7ptux',
    );
  });

  it('sends a large audience as counters 200, a video level, and no description when the agenda is empty', async () => {
    const { fixture } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'Mixing');
    choose(fixture, 'level', 'video');
    choose(fixture, 'audience', 'large');
    const text = await settle(fixture);
    expect(text).toContain('Paid video shows are not available yet');
    expect(text).toContain('15–20 seconds');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].settings.counters).toBe(200);
    expect('description' in api.creates[0]).toBe(false);
    expect(publishing.setCalls[0][2]).toBe('video');
  });

  it('plans in the first space when ?space= is missing or not one the user may plan in', async () => {
    const { fixture } = setup('someone-elses');
    await settle(fixture);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(api.creates[0].spaceID).toBe('spacealpha');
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
      'This space already has 20 shows not yet started. Delete a plan, or wait until one starts.',
    ],
    [
      refusal(409, 'limit_reached', { limit: 'perDay' }),
      'This space created 50 shows today (UTC). Try again tomorrow.',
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

  it('still opens the new plan when the level could not be stored', async () => {
    publishing.failNext.setLevel = NO_ANSWER;
    const err = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const { fixture, navigate } = setup('spacezulu7q');
    await settle(fixture);
    typeInto(fixture, 'title', 'T');
    el(fixture, 'create').click();
    await settle(fixture);
    expect(navigate).toHaveBeenCalledWith(['/', 'rc8zf4'], {
      replaceUrl: true,
    });
    err.mockRestore();
  });

  it('says there is no space to plan in when the user owns or administers none', async () => {
    planner = fakePlanner([]);
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(has(fixture, 'no-space')).toBe(true);
    expect(text).toContain('owner or an admin');
    expect(has(fixture, 'create')).toBe(false);
  });
});
