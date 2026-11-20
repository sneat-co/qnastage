// The date controls against the backend: the three dating routes' bodies and
// answers (contract goldens set_show_date.json, change_show_date.json,
// remove_show_date.json), and a plain sentence for every refusal the backend
// records for them (backend/api4askstage/dating_test.go, datingScenario). A
// new refusal, a renamed field or a changed answer fails here.

import { HttpErrorResponse } from '@angular/common/http';
import { AskstageDiscountLinks } from './discount-links';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { of } from 'rxjs';
import { describe, expect, it } from 'vitest';
import {
  dateProblems,
  draftOf,
  durationChoices,
  durationText,
  slotOf,
  todayIn,
  wallStart,
  zoneWords,
} from './plan-dates';
import { SneatPlanningApi, type ShowDateBody } from './planning-api';
import { DATE_TEXT, type DateStep, planningErrorText } from './planning-errors';
import { dateOf } from './planning-fakes.testing';

// Vitest runs from the workspace root.
const API = join(process.cwd(), 'backend/api4askstage');
const CONTRACT = join(API, 'testdata/contract');

interface Golden {
  status: number;
  body: { show?: Record<string, unknown>; error?: Record<string, string> };
}
const golden = (name: string): Golden =>
  JSON.parse(readFileSync(join(CONTRACT, `${name}.json`), 'utf8')) as Golden;

/** The discount links this device holds (discount-links.ts). */
const heldDiscounts: { code: string; at: string }[] = [];

function setup(answer: unknown) {
  const calls: { path: string; body: unknown }[] = [];
  const fake = {
    post: (path: string, body: unknown) => {
      calls.push({ path, body });
      return of(answer);
    },
  };
  const injector = Injector.create({
    providers: [
      { provide: SneatApiService, useValue: fake },
      { provide: SneatPlanningApi, useClass: SneatPlanningApi },
      {
        provide: AskstageDiscountLinks,
        useValue: { referralObservations: () => heldDiscounts },
      },
    ],
  });
  return { api: injector.get(SneatPlanningApi), calls };
}

/** The JSON names of a Go struct in plans.go. */
function goFields(struct: string): string[] {
  const src = readFileSync(join(API, 'plans.go'), 'utf8');
  const m = new RegExp(`type ${struct} struct \\{([^}]*)\\}`).exec(src);
  if (!m) throw new Error(`no ${struct} in plans.go`);
  return [...m[1].matchAll(/json:"([^",]+)/g)].map((x) => x[1]).sort();
}

// The backend's own request (dating_test.go friSlot, satSlot).
const SPACE = 'spacezulu7q';
const SHOW = 'sh_a4mlnqqvgmgoqyyefk25';
const FRI: ShowDateBody = {
  spaceID: SPACE,
  showID: SHOW,
  ...slotOf(
    { date: '2026-11-21', time: '18:00', durationMinutes: 60 },
    'Europe/Dublin',
  ),
};
const SAT: ShowDateBody = {
  spaceID: SPACE,
  showID: SHOW,
  ...slotOf(
    { date: '2026-11-22', time: '21:30', durationMinutes: 45 },
    'Europe/Paris',
  ),
};

describe('dating routes (contract goldens)', () => {
  it('sends the fields of ShowDateBody and ShowRefBody, by name', () => {
    expect(Object.keys(FRI).sort()).toEqual(goFields('ShowDateBody'));
    expect(['showID', 'spaceID']).toEqual(goFields('ShowRefBody'));
  });

  it('sends the slot the backend records: zone, offset at that wall time, length', () => {
    expect(FRI).toMatchObject({
      date: '2026-11-21',
      time: '18:00',
      timeZone: 'Europe/Dublin',
      utcOffset: '+00:00',
      durationMinutes: 60,
    });
    expect(SAT).toMatchObject({
      timeZone: 'Europe/Paris',
      utcOffset: '+01:00',
    });
  });

  it.each([
    ['set_show_date', 'setShowDate', FRI],
    ['change_show_date', 'changeShowDate', SAT],
  ] as const)(
    'POST askstage/%s: answers {show} with the start the slot names',
    async (route, method, body) => {
      const g = golden(route);
      expect(g.status).toBe(200);
      const { api, calls } = setup(g.body);
      const show = await api[method](body);
      expect(calls).toEqual([{ path: `askstage/${route}`, body }]);
      expect(show).toEqual(g.body.show);
      // The start the client computes from the slot is the server's.
      expect(dateOf(body)).toEqual({
        start: g.body.show?.['start'],
        durationMinutes: g.body.show?.['durationMinutes'],
      });
      expect(
        wallStart(body.date, body.time, body.timeZone)?.start.toISOString(),
      ).toBe(new Date(String(g.body.show?.['start'])).toISOString());
    },
  );

  it('POST askstage/remove_show_date {spaceID, showID}: answers {show} without a date', async () => {
    const g = golden('remove_show_date');
    const { api, calls } = setup(g.body);
    const body = { spaceID: SPACE, showID: SHOW };
    const show = await api.removeShowDate(body);
    expect(calls).toEqual([{ path: 'askstage/remove_show_date', body }]);
    expect(show).toEqual(g.body.show);
    expect(show.start).toBeUndefined();
    expect(show.durationMinutes).toBeUndefined();
  });
});

describe('dating refusals: a plain sentence for each', () => {
  const STEP: Record<string, DateStep> = {
    Set: 'set-date',
    Change: 'change-date',
    Remove: 'remove-date',
  };
  // Every refusal datingScenario records, with the route it came from.
  const scenario = readFileSync(join(API, 'dating_test.go'), 'utf8');
  const recorded = [
    ...scenario.matchAll(
      /rec\("(error_\w+)", e\.do\(http\.Method\w+, Path(Set|Change|Remove)ShowDate/g,
    ),
  ].map((m) => ({ name: m[1], step: STEP[m[2]] }));

  it('finds the recorded refusals', () => {
    expect(recorded.map((r) => r.name).sort()).toEqual([
      'error_already_dated',
      'error_bad_request_date',
      'error_calendar_unavailable',
      'error_date_frozen',
      'error_limit_moves',
      'error_no_calendar_entry',
    ]);
  });

  it('covers every 409 of the three routes', () => {
    const conflicts = recorded.filter((r) => golden(r.name).status === 409);
    expect(conflicts.length).toBe(4);
  });

  it.each(recorded.map((r) => [r.name, r.step] as const))(
    '%s (%s) has its own sentence, never the fallback',
    (name, step) => {
      const g = golden(name);
      const err = new HttpErrorResponse({ status: g.status, error: g.body });
      const text = planningErrorText(err, 'FALLBACK', step);
      expect(text).not.toBe('FALLBACK');
      expect(text).toBe(DATE_TEXT[step][String(g.body.error?.['code'])]);
      expect(text).not.toMatch(/space/i);
      expect(text).toMatch(/\.$/);
    },
  );

  it('a 409 any of the three steps may answer in another state also has a sentence', () => {
    // remove_show_date and set_show_date refuse a show past planning like change does.
    for (const step of ['set-date', 'remove-date'] as const) {
      const err = new HttpErrorResponse({
        status: 409,
        error: golden('error_date_frozen').body,
      });
      expect(planningErrorText(err, 'FALLBACK', step)).toBe(
        DATE_TEXT[step]['invalid_state'],
      );
    }
  });

  it('never says "Space" in any date sentence', () => {
    for (const texts of Object.values(DATE_TEXT))
      for (const t of Object.values(texts)) expect(t).not.toMatch(/space/i);
  });

  it('falls back for a lost answer, and keeps the shared text for other codes', () => {
    const lost = new HttpErrorResponse({ status: 0, error: null });
    expect(planningErrorText(lost, 'FALLBACK', 'set-date')).toBe('FALLBACK');
    const busy = new HttpErrorResponse({
      status: 429,
      error: { error: { code: 'too_fast', message: 'x' } },
    });
    expect(planningErrorText(busy, 'FALLBACK', 'change-date')).toContain(
      'One action a second',
    );
    const gone = new HttpErrorResponse({
      status: 404,
      error: { error: { code: 'show_not_found', message: 'x' } },
    });
    expect(planningErrorText(gone, 'FALLBACK', 'remove-date')).toContain(
      'No such show.',
    );
  });
});

describe('plan-dates', () => {
  const NOW = new Date('2026-11-20T18:00:00Z');

  it('names the zone in words', () => {
    expect(zoneWords('Europe/London')).toBe('Europe/London time');
    expect(zoneWords('America/New_York')).toBe('America/New York time');
  });

  it('reads lengths', () => {
    expect(durationText(45)).toBe('45 min');
    expect(durationText(60)).toBe('1 h');
    expect(durationText(90)).toBe('1 h 30 min');
    expect(durationChoices(60)).not.toContain(50);
    expect(durationChoices(50)).toContain(50);
    expect(durationChoices()).toEqual([15, 30, 45, 60, 90, 120, 180, 240]);
  });

  it('finds the offset either side of a clock change', () => {
    expect(wallStart('2026-03-29', '00:30', 'Europe/London')?.utcOffset).toBe(
      '+00:00',
    );
    expect(wallStart('2026-03-29', '03:00', 'Europe/London')?.utcOffset).toBe(
      '+01:00',
    );
    expect(
      wallStart('2026-07-01', '12:00', 'America/New_York')?.utcOffset,
    ).toBe('-04:00');
    expect(wallStart('2026-07-01', '12:00', 'Asia/Kolkata')?.utcOffset).toBe(
      '+05:30',
    );
    expect(wallStart('', '12:00', 'UTC')).toBeUndefined();
    expect(wallStart('2026-13-45', '12:00', 'UTC')).toBeUndefined();
    expect(
      slotOf({ date: '', time: '', durationMinutes: 60 }, 'UTC').utcOffset,
    ).toBe('+00:00');
  });

  it('fills the form from a dated show, or tomorrow at 19:00 for an hour', () => {
    expect(
      draftOf(
        { start: '2026-11-22T20:30:00Z', durationMinutes: 45 },
        'Europe/Paris',
      ),
    ).toEqual({ date: '2026-11-22', time: '21:30', durationMinutes: 45 });
    expect(
      draftOf({ start: '2026-11-22T20:30:00Z' }, 'UTC').durationMinutes,
    ).toBe(60);
    expect(draftOf({}, 'Europe/London', NOW)).toEqual({
      date: '2026-11-21',
      time: '19:00',
      durationMinutes: 60,
    });
    expect(todayIn('Pacific/Auckland', NOW)).toBe('2026-11-21');
  });

  it('asks for a future start and a length of up to a week', () => {
    const ok = { date: '2026-11-21', time: '18:00', durationMinutes: 60 };
    expect(dateProblems(ok, 'Europe/Dublin', NOW)).toEqual([]);
    expect(
      dateProblems({ ...ok, date: '2026-11-20' }, 'Europe/Dublin', NOW),
    ).toEqual(['Pick a start in the future.']);
    expect(dateProblems({ ...ok, time: '' }, 'UTC', NOW)).toEqual([
      'Pick a date and a start time.',
    ]);
    expect(
      dateProblems({ ...ok, durationMinutes: 7 * 24 * 60 + 1 }, 'UTC', NOW),
    ).toEqual(['Pick how long the show runs.']);
    expect(
      dateProblems({ ...ok, durationMinutes: 0 }, 'UTC', NOW),
    ).toHaveLength(1);
  });

  it('says a clock time skipped by a clock change does not exist, and accepts its neighbours', () => {
    const skipped = {
      date: '2027-03-28',
      time: '01:30',
      durationMinutes: 60,
    };
    const NIGHT = new Date('2027-03-01T12:00:00Z');
    expect(dateProblems(skipped, 'Europe/London', NIGHT)).toEqual([
      'That time does not exist on this day — clocks go forward. Pick another time.',
    ]);
    expect(
      dateProblems({ ...skipped, time: '00:30' }, 'Europe/London', NIGHT),
    ).toEqual([]);
    expect(
      dateProblems({ ...skipped, time: '02:30' }, 'Europe/London', NIGHT),
    ).toEqual([]);
    // The same wall time in a zone with no change that night is fine; so is the repeated hour in autumn.
    expect(dateProblems(skipped, 'UTC', NIGHT)).toEqual([]);
    expect(
      dateProblems(
        { date: '2027-10-31', time: '01:30', durationMinutes: 60 },
        'Europe/London',
        NIGHT,
      ),
    ).toEqual([]);
  });
});
