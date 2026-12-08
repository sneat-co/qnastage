import { of } from 'rxjs';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpSource } from '../follow-up/follow-up-source';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { QNASTAGE_DEMO_SLOTS_API, type DemoSlots } from './demo-slots';
import { QNASTAGE_TIME_ZONE } from './plan-dates';
import { DATE_TEXT } from './planning-errors';
import { PlannedShowPageComponent } from './planned-show-page.component';
import { TimeZonePickerComponent } from './time-zone-picker.component';
import { QNASTAGE_PLANNING_API } from './planning-api';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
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
import {
  QNASTAGE_SINGLE_SHOW_CHECKOUT_API,
  QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE,
  QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
} from './single-show-checkout-api';
import { QNASTAGE_STUDIO_DISCOUNTS_API } from './studio-discounts.component';

let api: FakePlanningApi;
let dialogs: FakeDialogs;
let slots: DemoSlots | undefined;
let signedOut = false;

function setup(code = 'rc8zf4', held?: typeof GOLDEN_SHOW) {
  TestBed.configureTestingModule({
    imports: [PlannedShowPageComponent],
    providers: [
      provideRouter([]),
      {
        provide: QNASTAGE_STUDIO_DISCOUNTS_API,
        useValue: {
          list: async () => ({
            voucher: { month: '2026-11', state: 'used', id: 'V7K2QX9MPA' },
            codes: [],
          }),
        },
      },
      {
        provide: QNASTAGE_AUDIENCE_VIEWER,
        useValue: {
          userID: of(signedOut ? undefined : 'planner'),
          signedIn: of(!signedOut),
        },
      },
      {
        provide: FollowUpSource,
        useValue: {
          status: async () => ({
            canEditThanks: false,
            canGrantFollowUpper: false,
          }),
        },
      },
      { provide: QNASTAGE_PLANNING_API, useValue: api },
      {
        provide: QNASTAGE_DEMO_SLOTS_API,
        useValue: {
          demoSlots: () =>
            slots ? Promise.resolve(slots) : Promise.reject(new Error('no')),
        },
      },
      { provide: QNASTAGE_PLANNING_DIALOGS, useValue: dialogs },
      { provide: QNASTAGE_TIME_ZONE, useValue: 'Europe/London' },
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
  slots = undefined;
  signedOut = false;
});

afterEach(() => TestBed.resetTestingModule());

describe('PlannedShowPageComponent', () => {
  it('invalidates a pending TEST checkout when Ionic caches this page after leaving', async () => {
    const show = { ...DATED_SHOW, level: { kind: 'video' as const } };
    api.shows = [show];
    const quote = {
      spaceID: show.spaceID,
      showID: show.id,
      tier: '2',
      priceCents: 3900,
      currency: 'EUR',
      scheduledStart: show.start,
      channel: { platform: 'youtube', handle: '@studio' },
      quoteRevision: 'a'.repeat(64),
      terms: {
        version: 'test-terms-1',
        refundTerms: 'test-refunds-1',
        text: 'Local TEST show.',
        refundText: 'Full original charge.',
      },
    };
    let release!: (value: unknown) => void;
    const open = vi.fn().mockReturnValue(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    const navigate = vi.fn();
    TestBed.overrideProvider(QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED, {
      useValue: true,
    });
    TestBed.overrideProvider(QNASTAGE_SINGLE_SHOW_CHECKOUT_API, {
      useValue: { quote: async () => quote, open },
    });
    TestBed.overrideProvider(QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE, {
      useValue: navigate,
    });
    const { fixture } = setup();
    fixture.componentRef.setInput('singleTier', '2');
    fixture.componentRef.setInput('space', show.spaceID);
    fixture.componentRef.setInput('show', show.id);
    await settle(fixture);
    // Both required lines: the terms and the withdrawal right.
    for (const box of [
      '[data-test=single-show-consent]',
      '[data-test=withdrawal-consent]',
    ])
      find(fixture, box).dispatchEvent(
        new CustomEvent('ionChange', { detail: { checked: true } }),
      );
    fixture.detectChanges();
    find(fixture, '[data-test=open-single-show-checkout]').click();
    await settle(fixture);
    expect(open).toHaveBeenCalledTimes(1);
    fixture.componentInstance.ionViewWillLeave();
    release({
      spaceID: show.spaceID,
      showID: show.id,
      chargeID: 'charge-a',
      state: 'awaiting_payment',
      terms: quote.terms,
      url: 'https://checkout.stripe.com/c/pay/cs_test_a',
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(navigate).not.toHaveBeenCalled();
    fixture.componentInstance.ionViewWillEnter();
    await settle(fixture);
    for (const box of [
      '[data-test=single-show-consent]',
      '[data-test=withdrawal-consent]',
    ])
      expect(
        (find(fixture, box) as HTMLElement & { checked: boolean }).checked,
      ).toBe(false);
  });
  it('shows the plan from show_by_code: title, agenda, "Planned", its link, its date and who can see it', async () => {
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    const { fixture } = setup();
    fixture.componentRef.setInput('handle', 'alex');
    const text = await settle(fixture);
    expect(api.byCodeCalls).toEqual(['rc8zf4']);
    expect(el(fixture, 'title').textContent).toContain('AMA: home studios');
    expect(el(fixture, 'agenda').textContent).toContain(
      'We talk about home studios.',
    );
    expect(el(fixture, 'state').textContent).toContain('Planned');
    expect(has(fixture, 'start')).toBe(true);
    expect(el(fixture, 'start').textContent).toContain('45 min');
    expect(text).toContain('askstage.tv/ask/alex/2026-11-20-2');
    expect(text).toContain('Everyone else sees "no such show"');
    expect(text).toContain('Publish for free');
  });

  it("shows Studio's discounts section on the plan", async () => {
    const { fixture } = setup();
    await settle(fixture);
    expect(has(fixture, 'studio-discounts')).toBe(true);
    expect(el(fixture, 'voucher-state').textContent?.trim()).toBe('Used');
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
    expect(
      (el(fixture, 'show-type') as unknown as { value: string }).value,
    ).toBe('video');
    expect(text).not.toContain('Publish for free');
  });

  it('changes the level with edit_show {level} and keeps what it answers (B1)', async () => {
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'show-type', 'video');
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

  it('offers Not listed (the default) and Public, and sends set_show_visibility, keeping its answer', async () => {
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(find(fixture, '[data-test="visibility-card"] h2').textContent).toBe(
      'Visibility',
    );
    expect(text).toContain('Not listed');
    expect(text).toContain('Anyone with the link.');
    expect(text).not.toContain('Private');
    const group = el(fixture, 'visibility') as unknown as { value: string };
    expect(group.value).toBe('unlisted');
    choose(fixture, 'visibility', 'public');
    await settle(fixture);
    expect(api.visibilities).toEqual([
      {
        spaceID: 'spacezulu7q',
        showID: 'sh_w2rh6vxyqudu7ui7ptux',
        visibility: 'public',
      },
    ]);
    expect(api.shows[0].visibility).toBe('public');
    expect(group.value).toBe('public');
  });

  it('a refused visibility change puts the choice back and says so', async () => {
    const { fixture } = setup();
    await settle(fixture);
    api.failNext.visibility = NO_ANSWER;
    choose(fixture, 'visibility', 'public');
    await settle(fixture);
    expect(
      (el(fixture, 'visibility') as unknown as { value: string }).value,
    ).toBe('unlisted');
    expect(el(fixture, 'error').textContent).toBeTruthy();
  });

  it('switches to the free demo level with {kind: video, demo: true} and offers Publish', async () => {
    slots = {
      free: { used: 1, limit: 12 },
      account: { eligible: true },
      slots: [],
    };
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'show-type', 'demo');
    const text = await settle(fixture);
    expect(api.edits[0].level).toEqual({ kind: 'video', demo: true });
    expect(text).toContain('Video demo — free, 10 min');
    expect(text).toContain('Free demos: 1 of 12 used in the last 24 hours.');
    expect(has(fixture, 'publish')).toBe(true);
    expect(has(fixture, 'demo-checkout')).toBe(false);
  });

  it('asks a signed-out person to sign in instead of checking forever', async () => {
    signedOut = true;
    api.shows = [
      { ...DATED_SHOW, level: { kind: 'video', demo: true }, demo: true },
    ];
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(text).toContain('Sign in to check demo availability');
    expect(text).not.toContain('Checking demo availability');
    expect(has(fixture, 'sign-in')).toBe(true);
    expect(has(fixture, 'publish')).toBe(false);
  });

  it('does not publish a demo as free while the slots are unknown, and can retry', async () => {
    slots = undefined;
    api.shows = [
      { ...DATED_SHOW, level: { kind: 'video', demo: true }, demo: true },
    ];
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(text).toContain('Checking demo availability');
    expect(has(fixture, 'publish')).toBe(false);
    slots = {
      free: { used: 1, limit: 12 },
      account: { eligible: true },
      slots: [],
    };
    el(fixture, 'retry-slots').click();
    await settle(fixture);
    expect(has(fixture, 'publish')).toBe(true);
  });

  it('sends a demo through the EUR 5 checkout when no free demo is available', async () => {
    slots = {
      free: { used: 12, limit: 12, nextFreeAt: '2026-11-19T16:20:00Z' },
      account: { eligible: true },
      slots: [],
    };
    api.shows = [
      { ...DATED_SHOW, level: { kind: 'video', demo: true }, demo: true },
    ];
    const { fixture } = setup();
    const text = await settle(fixture);
    expect(text).toContain('Video demo — €5, 10 min');
    expect(has(fixture, 'demo-checkout')).toBe(true);
    expect(has(fixture, 'publish')).toBe(false);
  });

  it('puts the level back and says so when the change fails', async () => {
    api.failNext.edit = refusal(409, 'invalid_state');
    const { fixture } = setup();
    await settle(fixture);
    choose(fixture, 'show-type', 'video');
    const text = await settle(fixture);
    expect(el(fixture, 'error').textContent).toContain(
      'This is not possible right now.',
    );
    expect(text).toContain('Publish for free');
    // The radio is back on the saved type, so Video can be tried again.
    expect(
      (el(fixture, 'show-type') as unknown as { value: string }).value,
    ).toBe('text');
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
      expect(el(fixture, 'zone').textContent).toContain('Europe / London');
      expect(el(fixture, 'save-date').textContent).toContain('Save date');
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
      await settle(fixture);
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
      await settle(fixture);
      el(fixture, 'save-date').click();
      await settle(fixture);
      expect(api.dateSets).toEqual([]);
      expect(el(fixture, 'date-problem').textContent).toContain(
        'Pick a start in the future.',
      );
    });

    it('offers "Save date" on an undated plan, and on a dated one only once the date or zone changed', async () => {
      api.shows = [GOLDEN_SHOW];
      const first = setup();
      await settle(first.fixture);
      expect(el(first.fixture, 'save-date').textContent).toContain('Save date');
      TestBed.resetTestingModule();
      api.shows = [DATED_SHOW];
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'change-date').click();
      await settle(fixture);
      expect(has(fixture, 'save-date')).toBe(false);
      choose(fixture, 'duration', '90');
      await settle(fixture);
      expect(el(fixture, 'save-date').textContent).toContain('Save date');
    });

    it('Cancel puts the zone back; the same moment in another zone is no change', async () => {
      api.shows = [DATED_SHOW];
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'change-date').click();
      await settle(fixture);
      const picker = fixture.debugElement.query(
        By.directive(TimeZonePickerComponent),
      ).componentInstance as TimeZonePickerComponent;
      // London is UTC in November: 20:30 in UTC is the same moment.
      picker.zoneChange.emit('UTC');
      await settle(fixture);
      expect(has(fixture, 'save-date')).toBe(false);
      picker.zoneChange.emit('Europe/Paris');
      await settle(fixture);
      expect(has(fixture, 'save-date')).toBe(true);
      el(fixture, 'cancel-date').click();
      await settle(fixture);
      expect(el(fixture, 'zone').textContent).toContain('Europe/London');
    });

    it('changes a date: change_show_date, Cancel closes the form unchanged', async () => {
      const { fixture } = setup();
      await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(false);
      el(fixture, 'change-date').click();
      await settle(fixture);
      // Save appears only once the date changed (founder, 2026-11-20).
      expect(has(fixture, 'save-date')).toBe(false);
      el(fixture, 'cancel-date').click();
      await settle(fixture);
      expect(has(fixture, 'date-form')).toBe(false);
      el(fixture, 'change-date').click();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-01-10');
      await settle(fixture);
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
        await settle(fixture);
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
        await settle(fixture);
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

    it('says a clock time that does not exist on a clock-change day', async () => {
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'change-date').click();
      await settle(fixture);
      typeInto(fixture, 'date', '2099-03-29');
      typeInto(fixture, 'time', '01:30');
      await settle(fixture);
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
      await settle(fixture);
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

  it.each([
    [409, 'redemption_audience_exceeds_band', false],
    [409, 'redemption_audience_unverified', true],
    [503, 'redemption_audience_unavailable', true],
  ] as const)(
    'preserves the balance on a definitive %s %s redemption refusal',
    async (status, code, manual) => {
      api.shows = [{ ...DATED_SHOW, level: { kind: 'video' } }];
      api.failNext.publish = refusal(status, code);
      const { fixture } = setup();
      await settle(fixture);
      el(fixture, 'publish').click();
      await settle(fixture);
      expect(el(fixture, 'error').textContent).toContain(
        'credit balance is unchanged',
      );
      expect(
        fixture.nativeElement.querySelector(
          'a[href="/purchases?space=' + DATED_SHOW.spaceID + '"]',
        ),
      ).toBeTruthy();
      expect(!!fixture.nativeElement.querySelector('a[href^="mailto:"]')).toBe(
        manual,
      );
      expect(has(fixture, 'published')).toBe(false);
    },
  );
  describe('Cancel (cancel_show, qnastage#22)', () => {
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
    api.askPages.set('spacezulu7q', {
      handle: 'alex',
      publishedAt: '2026-11-20T00:00:00Z',
    });
    const { fixture, navigate } = setup();
    fixture.componentRef.setInput('handle', 'alex');
    await settle(fixture);
    el(fixture, 'delete').click();
    await settle(fixture);
    expect(api.deletes).toEqual([
      { spaceID: 'spacezulu7q', showID: 'sh_w2rh6vxyqudu7ui7ptux' },
    ]);
    expect(navigate).toHaveBeenCalledWith(['/studio/p/alex'], {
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

describe('direct single-show handoff', () => {
  it.each([true, false])(
    'binds the current server-authorized show and keeps ordinary publish separate (match %s)',
    async (match) => {
      const { fixture } = setup(DATED_SHOW.code, {
        ...DATED_SHOW,
        level: { kind: 'video' },
      });
      fixture.componentRef.setInput('singleTier', '2');
      fixture.componentRef.setInput('show', match ? DATED_SHOW.id : 'another');
      fixture.componentRef.setInput('space', DATED_SHOW.spaceID);
      const text = await settle(fixture);
      expect(has(fixture, 'publish')).toBe(false);
      if (match) {
        expect(text).toContain('Your draft is saved');
        expect(
          el(fixture, 'single-show-handoff')
            .querySelector('a')
            ?.getAttribute('href'),
        ).toBe(
          '/checkout?tier=2&plan=single&space=' +
            DATED_SHOW.spaceID +
            '&show=' +
            DATED_SHOW.id,
        );
      } else {
        expect(text).toContain('does not match this show');
      }
    },
  );
});
