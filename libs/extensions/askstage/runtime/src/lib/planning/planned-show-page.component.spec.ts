import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ASKSTAGE_PLAN_PUBLISHING } from './plan-publishing';
import { PlannedShowPageComponent } from './planned-show-page.component';
import { ASKSTAGE_PLANNING_API } from './planning-api';
import {
  choose,
  el,
  find,
  FakePlanningApi,
  FakePublishing,
  GOLDEN_SHOW,
  has,
  NO_ANSWER,
  refusal,
  settle,
} from './planning-fakes.testing';
import { PlanLookup } from './planning-routes';

let api: FakePlanningApi;
let publishing: FakePublishing;

function setup(code = 'rc8zf4', held = false) {
  TestBed.configureTestingModule({
    imports: [PlannedShowPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLAN_PUBLISHING, useValue: publishing },
    ],
  });
  if (held) TestBed.inject(PlanLookup).hold(GOLDEN_SHOW);
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(PlannedShowPageComponent);
  fixture.componentRef.setInput('code', code);
  return { fixture, navigate };
}

beforeEach(() => {
  api = new FakePlanningApi();
  publishing = new FakePublishing();
});

afterEach(() => TestBed.resetTestingModule());

describe('PlannedShowPageComponent', () => {
  it('shows the plan from show_by_code: title, agenda, "Planned", its link and who can see it', async () => {
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(api.byCodeCalls).toEqual(['rc8zf4']);
    expect(el(fixture, 'title').textContent).toContain('AMA: home studios');
    expect(el(fixture, 'agenda').textContent).toContain(
      'We talk about home studios.',
    );
    expect(el(fixture, 'planned').textContent).toContain('Planned');
    expect(text).toContain('askstage.tv/rc8zf4');
    expect(text).toContain('Everyone else sees "no such show"');
    expect(text).toContain('Publish for free');
  });

  it('uses the plan the route already read, without asking again', async () => {
    const { fixture } = setup('rc8zf4', true);
    await settle(fixture);
    expect(api.byCodeCalls).toEqual([]);
    expect(el(fixture, 'title').textContent).toContain('AMA: home studios');
  });

  it('says "no such show" for show_not_found (not an owner or admin, deleted, published)', async () => {
    const { fixture } = setup('k7f2xm');
    const text = await settle(fixture);
    expect(has(fixture, 'missing')).toBe(true);
    expect(text).toContain('No such show');
    expect(text).not.toContain('Planned');
  });

  it('says "no such show" for a show that is no longer a plan', async () => {
    api.shows = [{ ...GOLDEN_SHOW, state: 'scheduled' }];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'missing')).toBe(true);
  });

  it.each([
    [NO_ANSWER, 'We could not load the plan.'],
    [refusal(503, 'unavailable'), 'AskStage is not available right now.'],
    [refusal(401, 'unauthenticated'), 'Sign in to do this.'],
  ])('offers a retry when the plan cannot be read: %#', async (err, words) => {
    api.failNext.byCode = err;
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'failed').textContent).toContain(words);
    find(fixture, '[data-test="failed"] ion-button').click();
    const text = await settle(fixture);
    expect(text).toContain('AMA: home studios');
  });

  it('changes the level while planning', async () => {
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'level', 'video');
    const text = await settle(fixture);
    expect(publishing.setCalls).toEqual([
      ['spacezulu7q', 'sh_w2rh6vxyqudu7ui7ptux', 'video'],
    ]);
    expect(text).not.toContain('Publish for free');
  });

  it('puts the level back and says so when the change fails', async () => {
    publishing.failNext.setLevel = refusal(409, 'invalid_state');
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'level', 'video');
    const text = await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'This is not possible right now.',
    );
    expect(text).toContain('Publish for free');
  });

  it('says so when the level cannot be read', async () => {
    publishing.failNext.level = NO_ANSWER;
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'We could not read the level.',
    );
  });

  it('publishes a text plan with one call and no payment', async () => {
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'publish').click();
    const text = await settle(fixture);
    expect(publishing.publishCalls).toEqual([
      ['spacezulu7q', 'sh_w2rh6vxyqudu7ui7ptux'],
    ]);
    expect(has(fixture, 'published')).toBe(true);
    expect(text).toContain('opens to everyone within about a minute');
    expect(text).not.toMatch(/pay|€|checkout/i);
  });

  it('answers a video plan\'s Publish with "Paid video shows are not available yet" and stays a plan', async () => {
    publishing.levels.set(GOLDEN_SHOW.id, 'video');
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'publish').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'Paid video shows are not available yet.',
    );
    expect(has(fixture, 'published')).toBe(false);
    expect(el(fixture, 'planned').textContent).toContain('Planned');
  });

  it.each([
    [NO_ANSWER, 'We could not tell whether the show was published.'],
    [refusal(403, 'forbidden'), 'You are not on this show’s team for this.'],
    [refusal(404, 'show_not_found'), 'No such show.'],
  ])('stays a plan and says why when Publish fails: %#', async (err, words) => {
    publishing.failNext.publish = err;
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'publish').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(words);
    expect(has(fixture, 'published')).toBe(false);
  });

  it('asks before deleting, and "Keep it" keeps the plan', async () => {
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'delete').click();
    const text = await settle(fixture);
    expect(has(fixture, 'confirm-delete')).toBe(true);
    expect(text).toContain('This cannot be undone.');
    expect(text).not.toMatch(/cancel/i);
    el(fixture, 'delete-keep').click();
    await settle(fixture);
    expect(has(fixture, 'confirm-delete')).toBe(false);
    expect(api.deletes).toEqual([]);
  });

  it("deletes a confirmed plan and goes back to the space's list", async () => {
    const { fixture, navigate } = setup();
    await settle(fixture);
    el(fixture, 'delete').click();
    await settle(fixture);
    el(fixture, 'delete-confirm').click();
    await settle(fixture);
    expect(api.deletes).toEqual([
      { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
    ]);
    expect(navigate).toHaveBeenCalledWith(['/shows'], {
      queryParams: { space: 'spacezulu7q' },
      replaceUrl: true,
    });
  });

  it.each([
    [NO_ANSWER, 'We could not tell whether the plan was deleted.'],
    [refusal(409, 'invalid_state'), 'This is not possible right now.'],
  ])('stays and says why when Delete fails: %#', async (err, words) => {
    api.failNext.delete = err;
    const { fixture, navigate } = setup();
    await settle(fixture);
    el(fixture, 'delete').click();
    await settle(fixture);
    el(fixture, 'delete-confirm').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(words);
    expect(navigate).not.toHaveBeenCalled();
    expect(has(fixture, 'confirm-delete')).toBe(true);
  });

  it('shows an empty agenda as "No agenda yet."', async () => {
    api.shows = [{ ...GOLDEN_SHOW, description: '' }];
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'agenda').textContent).toContain('No agenda yet.');
  });
});
