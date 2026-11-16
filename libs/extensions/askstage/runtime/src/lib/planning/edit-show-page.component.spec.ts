import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { EditShowPageComponent } from './edit-show-page.component';
import { ASKSTAGE_PLANNING_API } from './planning-api';
import {
  el,
  find,
  FakePlanningApi,
  GOLDEN_SHOW,
  has,
  NO_ANSWER,
  refusal,
  settle,
  typeInto,
  choose,
} from './planning-fakes.testing';
import { PlanLookup } from './planning-routes';

let api: FakePlanningApi;

function setup(code = 'rc8zf4') {
  TestBed.configureTestingModule({
    imports: [EditShowPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
    ],
  });
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(EditShowPageComponent);
  fixture.componentRef.setInput('code', code);
  return { fixture, navigate };
}

beforeEach(() => {
  api = new FakePlanningApi();
});

afterEach(() => TestBed.resetTestingModule());

describe('EditShowPageComponent', () => {
  it('sends only the changed title, then opens the plan with the saved copy', async () => {
    const { fixture, navigate } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', 'AMA: small rooms');
    el(fixture, 'save').click();
    await settle(fixture);
    expect(api.edits).toEqual([
      {
        spaceID: 'spacezulu7q',
        showID: 'sh_w2rh6vxyqudu7ui7ptux',
        title: 'AMA: small rooms',
      },
    ]);
    expect(navigate).toHaveBeenCalledWith(['/', 'rc8zf4'], {
      replaceUrl: true,
    });
    expect(TestBed.inject(PlanLookup).take('rc8zf4')?.title).toBe(
      'AMA: small rooms',
    );
  });

  it('sends an emptied agenda as an empty description', async () => {
    const { fixture } = setup();
    await settle(fixture);
    typeInto(fixture, 'agenda', '   ');
    el(fixture, 'save').click();
    await settle(fixture);
    expect(api.edits[0]).toEqual({
      spaceID: 'spacezulu7q',
      showID: 'sh_w2rh6vxyqudu7ui7ptux',
      description: '',
    });
  });

  it('goes back without a call when nothing changed', async () => {
    const { fixture, navigate } = setup();
    await settle(fixture);
    el(fixture, 'save').click();
    await settle(fixture);
    expect(api.edits).toEqual([]);
    expect(navigate).toHaveBeenCalledWith(['/', 'rc8zf4'], {
      replaceUrl: true,
    });
  });

  it('refuses an empty title without calling the server', async () => {
    const { fixture } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', ' ');
    el(fixture, 'save').click();
    const text = await settle(fixture);
    expect(text).toContain('Give the show a title.');
    expect(api.edits).toEqual([]);
  });

  it.each([
    [refusal(400, 'bad_request'), 'This was not accepted.'],
    [
      refusal(404, 'show_not_found'),
      'No such show. It may have been deleted or published.',
    ],
    [refusal(409, 'invalid_state'), 'This is not possible right now.'],
    [NO_ANSWER, 'We could not tell whether the changes were saved.'],
  ])('stays and says why when Save fails: %#', async (err, words) => {
    api.failNext.edit = err;
    const { fixture, navigate } = setup();
    await settle(fixture);
    typeInto(fixture, 'title', 'New');
    el(fixture, 'save').click();
    await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(words);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('says "no such show" for a code that is not a plan the user may edit', async () => {
    const { fixture } = setup('k7f2xm');
    await settle(fixture);
    expect(has(fixture, 'missing')).toBe(true);
  });

  it('says "no such show" for a published show', async () => {
    api.shows = [{ ...GOLDEN_SHOW, state: 'scheduled' }];
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'missing')).toBe(true);
  });

  it('offers a retry when the plan cannot be read', async () => {
    api.failNext.byCode = NO_ANSWER;
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'failed').textContent).toContain(
      'We could not load the plan.',
    );
    find(fixture, '[data-test="failed"] ion-button').click();
    await settle(fixture);
    expect(has(fixture, 'save')).toBe(true);
  });
});

describe('EditShowPageComponent: languages', () => {
  it('shows the chosen languages and sends the new list only when it changed', async () => {
    api.shows = [{ ...GOLDEN_SHOW, languages: ['en', 'de'] }];
    const { fixture } = setup();
    await settle(fixture);
    expect(
      (fixture.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="language"]',
      ),
    ).toHaveLength(2);
    el(fixture, 'save').click();
    await settle(fixture);
    expect(api.edits).toEqual([]);
  });

  it('sends the whole new list when a language is added', async () => {
    api.shows = [{ ...GOLDEN_SHOW, languages: ['en', 'de'] }];
    const again = setup();
    await settle(again.fixture);
    choose(again.fixture, 'add-language', 'fr');
    await settle(again.fixture);
    el(again.fixture, 'save').click();
    await settle(again.fixture);
    expect(api.edits).toEqual([
      {
        spaceID: 'spacezulu7q',
        showID: 'sh_w2rh6vxyqudu7ui7ptux',
        languages: ['en', 'de', 'fr'],
      },
    ]);
  });

  it('offers the browser language for a show that has none, and saves it', async () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['pt-BR']);
    api.shows = [{ ...GOLDEN_SHOW, languages: [] }];
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'save').click();
    await settle(fixture);
    expect(api.edits[0].languages).toEqual(['pt']);
  });
});
