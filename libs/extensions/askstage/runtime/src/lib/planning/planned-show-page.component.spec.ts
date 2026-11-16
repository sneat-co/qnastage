import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ASKSTAGE_TIME_ZONE } from './plan-dates';
import { DATE_TEXT, START_TEXT } from './planning-errors';
import { PlannedShowPageComponent } from './planned-show-page.component';
import { ASKSTAGE_PLANNING_API } from './planning-api';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import {
  choose,
  DATED_SHOW,
  el,
  FakeDialogs,
  FakePlanningApi,
  find,
  GOLDEN_SHOW,
  has,
  NO_ANSWER,
  PUBLISHED_SHOW,
  refusal,
  settle,
  typeInto,
} from './planning-fakes.testing';
import { PlanLookup } from './planning-routes';

let api: FakePlanningApi;
let dialogs: FakeDialogs;

function setup(code = 'rc8zf4', held?: typeof GOLDEN_SHOW) {
  TestBed.configureTestingModule({
    imports: [PlannedShowPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PLANNING_API, useValue: api },
      { provide: ASKSTAGE_PLANNING_DIALOGS, useValue: dialogs },
      { provide: ASKSTAGE_TIME_ZONE, useValue: 'Europe/London' },
    ],
  });
  if (held) TestBed.inject(PlanLookup).hold(held);
  const router = TestBed.inject(Router);
  const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const fixture = TestBed.createComponent(PlannedShowPageComponent);
  fixture.componentRef.setInput('code', code);
  return { fixture, navigate };
}

beforeEach(() => {
  api = new FakePlanningApi();
  api.shows = [DATED_SHOW];
  dialogs = new FakeDialogs();
});

afterEach(() => TestBed.resetTestingModule());

describe('PlannedShowPageComponent', () => {
  it('shows the plan from show_by_code: title, agenda, "Planned", its link, its date and who can see it', async () => {
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(api.byCodeCalls).toEqual(['rc8zf4']);
    expect(el(fixture, 'title').textContent).toContain('AMA: home studios');
    expect(el(fixture, 'agenda').textContent).toContain(
      'We talk about home studios.',
    );
    expect(el(fixture, 'state').textContent).toContain('Planned');
    expect(has(fixture, 'start')).toBe(true);
    expect(el(fixture, 'start').textContent).toContain('45 min');
    expect(text).toContain('askstage.tv/rc8zf4');
    expect(text).toContain('Everyone else sees "no such show"');
    expect(text).toContain('Publish for free');
  });

  it("keeps the agenda's line breaks: no ion-text-wrap on it (review m1)", async () => {
    api.shows = [{ ...DATED_SHOW, description: 'Line one\nLine two' }];
    const { fixture } = setup();
    await settle(fixture);
    const agenda = el(fixture, 'agenda');
    expect(agenda.classList.contains('ion-text-wrap')).toBe(false);
    expect(agenda.classList.contains('agenda')).toBe(true);
    expect(agenda.textContent).toContain('Line one\nLine two');
  });

  it('gives the loading card a header (review m3)', async () => {
    let release!: () => void;
    api.hold = new Promise<void>((r) => (release = r));
    const { fixture } = setup();
    fixture.detectChanges();
    expect(
      find(fixture, '[data-test="loading"] ion-item-divider').textContent,
    ).toContain('Loading the plan');
    release();
    await settle(fixture);
  });

  it('uses the plan the route already read, without asking again', async () => {
    const { fixture } = setup('rc8zf4', GOLDEN_SHOW);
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
    api.shows = [PUBLISHED_SHOW];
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
    // review m3: the failed card has a header too
    expect(
      find(fixture, '[data-test="failed"] ion-item-divider').textContent,
    ).toContain('We could not load the plan');
    find(fixture, '[data-test="failed"] ion-item ion-button').click();
    const text = await settle(fixture);
    expect(text).toContain('AMA: home studios');
  });

  it('shows the level the server stored', async () => {
    api.shows = [{ ...DATED_SHOW, level: { kind: 'video' } }];
    const { fixture } = setup();
    const text = await settle(fixture);
    expect((el(fixture, 'level') as unknown as { value: string }).value).toBe(
      'video',
    );
    expect(text).not.toContain('Publish for free');
  });

  it('changes the level with edit_show {level} and keeps what it answers (B1)', async () => {
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'level', 'video');
    const text = await settle(fixture);
    expect(api.edits).toEqual([
      {
        spaceID: 'spacezulu7q',
        showID: 'sh_w2rh6vxyqudu7ui7ptux',
        level: { kind: 'video' },
      },
    ]);
    expect(text).not.toContain('Publish for free');
  });

  it('puts the level back and says so when the change fails', async () => {
    api.failNext.edit = refusal(409, 'invalid_state');
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'level', 'video');
    const text = await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'This is not possible right now.',
    );
    expect(text).toContain('Publish for free');
  });

  it('publishes a dated text plan with publish_show, and the badge turns "Published" (B1)', async () => {
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'publish').click();
    const text = await settle(fixture);
    expect(api.publishes).toEqual([
      { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
    ]);
    expect(has(fixture, 'published')).toBe(true);
    expect(el(fixture, 'state').textContent).toContain('Published');
    expect(text).toContain('opens to everyone within about a minute');
    expect(text).not.toMatch(/pay|€|checkout/i);
    expect(has(fixture, 'publish')).toBe(false);
    expect(has(fixture, 'edit')).toBe(false);
    expect(has(fixture, 'cancel-show')).toBe(true);
  });

  it('turns Publish off for a plan without a date, and says why', async () => {
    api.shows = [GOLDEN_SHOW];
    const { fixture } = setup();
    await settle(fixture);
    expect(
      (el(fixture, 'publish') as unknown as { disabled: boolean }).disabled,
    ).toBe(true);
    expect(el(fixture, 'no-date').textContent?.trim()).toBe(
      'Set a date to publish',
    );
  });

  describe('Date and time (set_show_date, change_show_date, remove_show_date)', () => {
    const disabled = (e: HTMLElement) =>
      (e as unknown as { disabled: boolean }).disabled;

    it('opens an undated plan on its date form, in the zone named in words', async () => {
      api.shows = [GOLDEN_SHOW];
      const { fixture } = setup();
      const text = await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(true);
      expect(el(fixture, 'zone').textContent).toContain(
        'Times are in Europe/London time.',
      );
      expect(el(fixture, 'save-date').textContent).toContain('Set date');
      expect(has(fixture, 'cancel-date')).toBe(false);
      expect(text).not.toMatch(/space/i);
    });

    it('sets a date: set_show_date with the zone and its offset, then Publish is on', async () => {
      api.shows = [GOLDEN_SHOW];
      const { fixture } = setup();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-07-01');
      typeInto(fixture, 'time', '19:30');
      choose(fixture, 'duration', '90');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateSets).toEqual([
        {
          spaceID: 'spacezulu7q',
          showID: 'sh_w2rh6vxyqudu7ui7ptux',
          date: '2099-07-01',
          time: '19:30',
          timeZone: 'Europe/London',
          utcOffset: '+01:00',
          durationMinutes: 90,
        },
      ]);
      expect(has(fixture, 'date-form')).toBe(false);
      expect(el(fixture, 'date-text').textContent).toContain('90 min');
      expect(el(fixture, 'zone').textContent).toContain('Europe/London time');
      expect(disabled(el(fixture, 'publish'))).toBe(false);
      expect(has(fixture, 'no-date')).toBe(false);
    });

    it('says what is wrong instead of sending a start in the past', async () => {
      api.shows = [GOLDEN_SHOW];
      const { fixture } = setup();
      await settle(fixture);
      typeInto(fixture, 'date', '2020-01-01');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateSets).toEqual([]);
      expect(el(fixture, 'date-problem').textContent).toContain(
        'Pick a start in the future.',
      );
    });

    it('changes a date: change_show_date, Cancel closes the form unchanged', async () => {
      const { fixture } = setup();
      await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(false);
      el(fixture, 'change-date').click();
      await settle(fixture);
      expect(el(fixture, 'save-date').textContent).toContain('Save date');
      el(fixture, 'cancel-date').click();
      await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(false);
      el(fixture, 'change-date').click();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-01-10');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateChanges).toHaveLength(1);
      expect(api.dateChanges[0]).toMatchObject({
        date: '2099-01-10',
        time: '20:30',
        utcOffset: '+00:00',
        durationMinutes: 45,
      });
      expect(api.dateSets).toEqual([]);
      expect(api.shows[0].start).toBe('2099-01-10T20:30:00Z');
    });

    it('removes a date: remove_show_date, back to the form with the old date, Publish off', async () => {
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'remove-date').click();
      await settle(fixture);
      expect(api.dateRemoves).toEqual([
        { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
      ]);
      expect(has(fixture, 'date-form')).toBe(true);
      expect(disabled(el(fixture, 'publish'))).toBe(true);
      expect(el(fixture, 'no-date').textContent?.trim()).toBe(
        'Set a date to publish',
      );
    });

    it.each([
      ['setDate', 'already_dated', 'set-date', GOLDEN_SHOW, {}],
      ['setDate', 'invalid_state', 'set-date', GOLDEN_SHOW, {}],
      ['changeDate', 'no_calendar_entry', 'change-date', DATED_SHOW, {}],
      ['changeDate', 'invalid_state', 'change-date', DATED_SHOW, {}],
      [
        'changeDate',
        'limit_reached',
        'change-date',
        DATED_SHOW,
        { limit: 'moves' },
      ],
    ] as const)(
      'says why when %s answers 409 %s',
      async (kind, code, step, show, extra) => {
        api.shows = [show];
        api.failNext[kind] = refusal(409, code, extra);
        const { fixture } = setup();
        await settle(fixture);
        if (show.start) {
          el(fixture, 'change-date').click();
          await settle(fixture);
        }
        typeInto(fixture, 'date', '2099-01-10');
        el(fixture, 'save-date').click();
        await settle(fixture);
        expect(el(fixture, 'date-error').textContent).toBe(
          DATE_TEXT[step][code],
        );
        expect(has(fixture, 'date-form')).toBe(true);
      },
    );

    it('says why when remove_show_date answers 409, and on a lost answer', async () => {
      api.failNext.removeDate = refusal(409, 'invalid_state');
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'remove-date').click();
      await settle(fixture);
      expect(el(fixture, 'date-error').textContent).toBe(
        DATE_TEXT['remove-date']['invalid_state'],
      );
      api.failNext.removeDate = NO_ANSWER;
      el(fixture, 'remove-date').click();
      await settle(fixture);
      expect(el(fixture, 'date-error').textContent).toContain(
        'We could not tell whether the date was removed.',
      );
    });

    it('a published show: the date can change (two moves), not be removed', async () => {
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'publish').click();
      await settle(fixture);
      expect(has(fixture, 'remove-date')).toBe(false);
      expect(el(fixture, 'date-card').textContent).toContain(
        'the start can move at most twice',
      );
      for (const day of ['2099-01-10', '2099-01-11', '2099-01-12']) {
        el(fixture, 'change-date').click();
        await settle(fixture);
        typeInto(fixture, 'date', day);
        el(fixture, 'save-date').click();
        await settle(fixture);
      }
      expect(api.dateChanges).toHaveLength(3);
      expect(el(fixture, 'date-error').textContent).toBe(
        DATE_TEXT['change-date']['limit_reached'],
      );
    });

    it('checks "in the future" against the clock at Save, not at the last edit', async () => {
      vi.useFakeTimers({ toFake: ['Date'] });
      try {
        vi.setSystemTime(new Date('2026-11-20T18:00:00Z'));
        const { fixture } = setup();
        await settle(fixture);
        el(fixture, 'change-date').click();
        await settle(fixture);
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

    it('says a clock time that does not exist on a clock-change day', async () => {
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'change-date').click();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-03-29');
      typeInto(fixture, 'time', '01:30');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateChanges).toEqual([]);
      expect(el(fixture, 'date-problem').textContent).toContain(
        'That time does not exist on this day — clocks go forward. Pick another time.',
      );
    });

    it('keeps the form open and says so when the answer is lost', async () => {
      api.shows = [GOLDEN_SHOW];
      api.failNext.setDate = NO_ANSWER;
      const { fixture } = setup();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-01-10');
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(el(fixture, 'date-error').textContent).toContain(
        'We could not tell whether the date was saved.',
      );
    });
  });

  it.each([
    [
      refusal(409, 'video_not_available'),
      'Paid video shows are not available yet.',
    ],
    [
      refusal(409, 'no_calendar_entry'),
      'It needs one before it can be published.',
    ],
    [refusal(409, 'start_passed'), 'Move it to a later time first.'],
    [refusal(409, 'invalid_state'), 'This show can no longer be published.'],
    [NO_ANSWER, 'We could not tell whether the show was published.'],
    [refusal(403, 'forbidden'), 'You are not on this show’s team for this.'],
    [refusal(404, 'show_not_found'), 'No such show.'],
  ])(
    'stays a plan and says why when Publish is refused: %#',
    async (err, words) => {
      api.failNext.publish = err;
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'publish').click();
      await settle(fixture);
      expect(el(fixture, 'error').textContent).toContain(words);
      expect(has(fixture, 'published')).toBe(false);
      expect(el(fixture, 'state').textContent).toContain('Planned');
    },
  );

  describe('Cancel (cancel_show, askstage#22)', () => {
    async function published() {
      const r = setup();
      await settle(r.fixture);
      el(r.fixture, 'publish').click();
      await settle(r.fixture);
      return r;
    }

    it('asks with the owner\'s wording, then shows "Cancelled"', async () => {
      const { fixture } = await published();
      el(fixture, 'cancel-show').click();
      await settle(fixture);
      expect(dialogs.confirms).toEqual([
        {
          header: 'Cancel this show?',
          message:
            'The show page will say Cancelled. Questions will no longer be shown. This cannot be undone.',
          confirmText: 'Cancel show',
          keepText: 'Keep the show',
        },
      ]);
      expect(api.cancels).toEqual([
        { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
      ]);
      expect(el(fixture, 'state').textContent).toContain('Cancelled');
      expect(has(fixture, 'cancelled')).toBe(true);
      expect(has(fixture, 'cancel-show')).toBe(false);
    });

    it('"Keep the show" sends nothing', async () => {
      const { fixture } = await published();
      dialogs.answer = false;
      el(fixture, 'cancel-show').click();
      await settle(fixture);
      expect(api.cancels).toEqual([]);
      expect(el(fixture, 'state').textContent).toContain('Published');
    });

    it.each([
      [
        refusal(409, 'invalid_state'),
        'it has started or ended, or it is not a free text show',
      ],
      [
        refusal(404, 'show_not_found'),
        'No such show, or you cannot manage it.',
      ],
      [NO_ANSWER, 'We could not tell whether the show was cancelled.'],
    ])('says why a Cancel is refused: %#', async (err, words) => {
      const { fixture } = await published();
      api.failNext.cancel = err;
      el(fixture, 'cancel-show').click();
      await settle(fixture);
      expect(el(fixture, 'error').textContent).toContain(words);
      expect(el(fixture, 'state').textContent).toContain('Published');
      expect(has(fixture, 'offer-delete')).toBe(false);
    });
  });

  describe('Go live in place, the visit that published (start_show)', () => {
    // DATED_SHOW starts 2026-11-22T20:30Z; Go live opens at 20:00Z.
    beforeEach(() => {
      vi.useFakeTimers({
        toFake: ['Date', 'setTimeout', 'clearTimeout'],
        shouldAdvanceTime: true,
      });
      vi.setSystemTime(new Date('2026-11-22T19:50:00Z'));
    });
    afterEach(() => vi.useRealTimers());

    async function published() {
      const r = setup();
      await settle(r.fixture);
      el(r.fixture, 'publish').click();
      await settle(r.fixture);
      return r;
    }
    const disabled = (e: HTMLElement) =>
      !!(e as unknown as { disabled?: boolean }).disabled;

    it('is off with "You can go live from HH:MM", turns on at that moment, and goes live with a host board link', async () => {
      const { fixture } = await published();
      expect(disabled(el(fixture, 'go-live'))).toBe(true);
      const opens = new Date('2026-11-22T20:00:00Z').toLocaleTimeString(
        undefined,
        { hour: '2-digit', minute: '2-digit' },
      );
      expect(el(fixture, 'go-live-from').textContent?.trim()).toBe(
        `You can go live from ${opens}`,
      );
      const html = (fixture.nativeElement as HTMLElement).innerHTML;
      const at = (t: string) => html.indexOf(t);
      expect(at('data-test="cancel-show"')).toBeLessThan(
        at('data-test="go-live-from"'),
      );
      expect(at('data-test="go-live-from"')).toBeLessThan(at('My shows'));
      vi.advanceTimersByTime(10 * 60_000);
      await settle(fixture);
      expect(disabled(el(fixture, 'go-live'))).toBe(false);
      expect(has(fixture, 'go-live-from')).toBe(false);
      el(fixture, 'go-live').click();
      await settle(fixture);
      expect(api.starts).toEqual([
        { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
      ]);
      expect(el(fixture, 'state').textContent).toContain('Live');
      expect(has(fixture, 'live')).toBe(true);
      expect(has(fixture, 'host-board')).toBe(true);
      expect(has(fixture, 'cancel-show')).toBe(false);
      expect(has(fixture, 'go-live')).toBe(false);
    });

    it('closes 24 h after the start: the button and the hint go without a reload, Cancel stays', async () => {
      // start 2026-11-22T20:30Z; closes 2026-11-23T20:30Z.
      vi.setSystemTime(new Date('2026-11-23T20:29:00Z'));
      const { fixture } = await published();
      expect(disabled(el(fixture, 'go-live'))).toBe(false);
      vi.advanceTimersByTime(59_000);
      await settle(fixture);
      expect(has(fixture, 'go-live')).toBe(true);
      vi.advanceTimersByTime(1_000);
      await settle(fixture);
      expect(has(fixture, 'go-live')).toBe(false);
      expect(has(fixture, 'go-live-from')).toBe(false);
      expect(has(fixture, 'cancel-show')).toBe(true);
    });

    it('stays closed when the page opens after the window', async () => {
      vi.setSystemTime(new Date('2026-11-23T20:30:00Z'));
      const { fixture } = await published();
      expect(has(fixture, 'go-live')).toBe(false);
      expect(has(fixture, 'go-live-from')).toBe(false);
    });

    it.each([
      ['invalid_state', 409],
      ['no_calendar_entry', 409],
      ['unavailable', 503],
      ['show_not_found', 404],
    ])('says why Go live is refused: %s', async (code, status) => {
      vi.setSystemTime(new Date('2026-11-22T20:10:00Z'));
      const { fixture } = await published();
      api.failNext.start = refusal(status, code);
      el(fixture, 'go-live').click();
      await settle(fixture);
      expect(el(fixture, 'error').textContent?.trim()).toBe(START_TEXT[code]);
      expect(el(fixture, 'state').textContent).toContain('Published');
    });

    it('says when the answer is lost', async () => {
      vi.setSystemTime(new Date('2026-11-22T20:10:00Z'));
      const { fixture } = await published();
      api.failNext.start = NO_ANSWER;
      el(fixture, 'go-live').click();
      await settle(fixture);
      expect(el(fixture, 'error').textContent).toContain(
        'We could not tell whether the show went live.',
      );
    });
  });

  it('asks before deleting, and "Keep it" keeps the plan', async () => {
    dialogs.answer = false;
    const { fixture } = setup();
    await settle(fixture);
    el(fixture, 'delete').click();
    await settle(fixture);
    expect(dialogs.confirms).toHaveLength(1);
    const [c] = dialogs.confirms;
    expect(c.message).toContain('This cannot be undone.');
    expect(
      `${c.header} ${c.message} ${c.confirmText} ${c.keepText}`,
    ).not.toMatch(/cancel/i);
    expect(api.deletes).toEqual([]);
    expect(el(fixture, 'state').textContent).toContain('Planned');
  });

  it('deletes a confirmed plan and goes back to the list', async () => {
    const { fixture, navigate } = setup();
    await settle(fixture);
    el(fixture, 'delete').click();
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
    expect(el(fixture, 'error').textContent).toContain(words);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('shows an empty agenda as "No agenda yet."', async () => {
    api.shows = [{ ...DATED_SHOW, description: '' }];
    const { fixture } = setup();
    await settle(fixture);
    expect(el(fixture, 'agenda').textContent).toContain('No agenda yet.');
  });
});
