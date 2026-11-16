// The planning screens' pure pieces: form bounds, request IDs, the Spaces a
// user may plan in, the refusal texts and the Publish stand-in.

import { firstValueFrom, of } from 'rxjs';
import { describe, expect, it } from 'vitest';
import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import {
  AGENDA_MAX_BYTES,
  leftText,
  newPlanRequestID,
  planProblems,
  TITLE_MAX_BYTES,
  utf8Bytes,
} from './plan-form';
import {
  accountState,
  ASKSTAGE_PLANNER,
  memberOnlySpaces,
  planningSpaces,
} from './planner';
import { startText } from './plan-labels';
import { cancelErrorText } from './planning-actions';
import { isNoSuchShow, planningErrorText, START_TEXT } from './planning-errors';
import {
  canGoLive,
  goLiveClosed,
  goLiveFrom,
  goLiveFromText,
  goLiveUntil,
} from './go-live';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { GOLDEN_SHOW, NO_ANSWER, refusal } from './planning-fakes.testing';

describe('plan form bounds (slice 5: title 1–100 bytes, agenda ≤ 5,000 bytes)', () => {
  it('counts UTF-8 bytes, not characters', () => {
    expect(utf8Bytes('é')).toBe(2);
    expect(
      planProblems({ title: 'a'.repeat(TITLE_MAX_BYTES), description: '' }),
    ).toEqual([]);
    expect(
      planProblems({ title: 'é'.repeat(51), description: '' }),
    ).toHaveLength(1);
  });

  it('needs a title and caps the agenda', () => {
    expect(planProblems({ title: '  ', description: '' })).toEqual([
      'Give the show a title.',
    ]);
    expect(
      planProblems({ title: 'T', description: 'a'.repeat(AGENDA_MAX_BYTES) }),
    ).toEqual([]);
    expect(
      planProblems({
        title: 'T',
        description: 'a'.repeat(AGENDA_MAX_BYTES + 1),
      }),
    ).toHaveLength(1);
  });

  it('counts what is left in bytes, says characters', () => {
    expect(leftText('', TITLE_MAX_BYTES)).toBe('100 characters left');
    expect(leftText(' ab ', 3)).toBe('1 character left');
    expect(leftText('é', 2)).toBe('0 characters left');
    expect(leftText('éé', 3)).toBe('1 character too many');
    expect(leftText('ééé', 3)).toBe('3 characters too many');
    expect(planProblems({ title: 'é'.repeat(51), description: '' })).toEqual([
      'The title is too long. Shorten it a little.',
    ]);
  });

  it('draws 20-character request IDs (the server takes 16–64)', () => {
    expect(newPlanRequestID()).toMatch(/^[a-z0-9]{20}$/);
    expect(newPlanRequestID()).not.toBe(newPlanRequestID());
    expect(newPlanRequestID((n) => new Uint8Array(n))).toBe('a'.repeat(20));
  });
});

describe('planningSpaces (owner or admin only, Sheet 1a R5)', () => {
  it('keeps group Spaces with an owner or admin role, by title; family and personal are ignored', () => {
    expect(
      planningSpaces({
        s3: { title: 'Zulu', type: 'group', roles: ['owner'] },
        s1: { title: 'Alpha', type: 'group', roles: ['admin', 'contributor'] },
        s2: { title: 'Member only', type: 'group', roles: ['contributor'] },
        s4: { type: 'group', roles: ['owner'] },
        s5: { title: 'No roles', type: 'group' },
        f: { title: 'Family', type: 'family', roles: ['owner'] },
        p: { title: 'Personal', type: 'personal', roles: ['owner'] },
        c: { title: 'Company', type: 'company', roles: ['owner'] },
      }),
    ).toEqual([
      { id: 's1', title: 'Alpha' },
      { id: 's4', title: 's4' },
      { id: 's3', title: 'Zulu' },
    ]);
    expect(planningSpaces(undefined)).toEqual([]);
  });

  it('counts only group memberships without owner or admin as "ask the owner"', () => {
    expect(
      memberOnlySpaces({
        g: { type: 'group', roles: ['member'] },
        f: { type: 'family', roles: ['member'] },
        p: { type: 'personal', roles: ['member'] },
        o: { type: 'group', roles: ['owner'] },
      }),
    ).toBe(1);
  });

  it('reads the account state: ready only for a read record (review finding 2)', () => {
    expect(accountState({ userRecordStatus: 'ready', record: {} })).toBe(
      'ready',
    );
    expect(accountState({ userRecordStatus: 'ready', record: null })).toBe(
      'failed',
    );
    expect(accountState({ userRecordStatus: 'failed', record: {} })).toBe(
      'failed',
    );
    expect(accountState({ userRecordStatus: 'failed' })).toBe('failed');
    expect(accountState({ record: null })).toBe('failed');
    expect(accountState({ userRecordStatus: 'loading', record: null })).toBe(
      'loading',
    );
    expect(accountState({ userRecordStatus: 'loading' })).toBe('loading');
    expect(accountState({ record: {} })).toBe('loading');
    expect(accountState({})).toBe('loading');
  });

  it('the real planner gives Spaces only for a ready record, and reads sign-in and the user ID', async () => {
    const cases: [object, unknown][] = [
      [{ record: undefined }, undefined],
      [{ record: null }, undefined],
      [{ userRecordStatus: 'failed' }, undefined],
      [
        {
          userRecordStatus: 'ready',
          record: {
            spaces: { s1: { title: 'A', type: 'group', roles: ['owner'] } },
          },
        },
        [{ id: 's1', title: 'A' }],
      ],
    ];
    for (const [state, expected] of cases) {
      TestBed.configureTestingModule({
        providers: [
          {
            provide: SneatAuthStateService,
            useValue: {
              authStatus: of('authenticating'),
              authUser: of({ uid: 'u1' }),
            },
          },
          { provide: SneatUserService, useValue: { userState: of(state) } },
        ],
      });
      const planner = TestBed.inject(ASKSTAGE_PLANNER);
      expect(await firstValueFrom(planner.spaces)).toEqual(expected);
      expect(await firstValueFrom(planner.signedIn)).toBeUndefined();
      expect(await firstValueFrom(planner.userID)).toBe('u1');
      TestBed.resetTestingModule();
    }
    for (const [status, signedIn] of [
      ['authenticated', true],
      ['notAuthenticated', false],
    ] as const) {
      TestBed.configureTestingModule({
        providers: [
          {
            provide: SneatAuthStateService,
            useValue: { authStatus: of(status), authUser: of(null) },
          },
          { provide: SneatUserService, useValue: { userState: of({}) } },
        ],
      });
      const planner = TestBed.inject(ASKSTAGE_PLANNER);
      expect(await firstValueFrom(planner.signedIn)).toBe(signedIn);
      expect(await firstValueFrom(planner.userID)).toBeUndefined();
      TestBed.resetTestingModule();
    }
  });
});

describe('planningErrorText', () => {
  it('says "no such show" for the planning routes\' 404 and names the video refusal', () => {
    expect(planningErrorText(refusal(404, 'show_not_found'), 'F')).toBe(
      'No such show. It may have been deleted or published.',
    );
    expect(
      planningErrorText(refusal(409, 'video_not_available'), 'F', 'publish'),
    ).toBe('Paid video shows are not available yet.');
  });

  it('words a 404 on change-date by its real causes', () => {
    expect(
      planningErrorText(refusal(404, 'show_not_found'), 'F', 'change-date'),
    ).toBe('This show no longer exists, or you can no longer manage it.');
  });

  it('words invalid_state and a 404 by the step that was refused', () => {
    const conflict = refusal(409, 'invalid_state');
    expect(planningErrorText(conflict, 'F', 'publish')).toContain(
      'can no longer be published',
    );
    expect(planningErrorText(conflict, 'F', 'cancel')).toContain(
      'Only a published free text show',
    );
    expect(planningErrorText(conflict, 'F')).toContain(
      'This is not possible right now.',
    );
    expect(
      planningErrorText(refusal(404, 'show_not_found'), 'F', 'cancel'),
    ).toBe('No such show, or you cannot manage it.');
    expect(
      planningErrorText(refusal(404, 'show_not_found'), 'F', 'publish'),
    ).toContain('No such show.');
  });

  it('never says "space" for a limit', () => {
    for (const limit of ['notStarted', 'perDay', 'other'])
      expect(
        planningErrorText(refusal(409, 'limit_reached', { limit }), 'F'),
      ).not.toMatch(/space/i);
  });

  it('uses the shared table for the other codes and the fallback for none', () => {
    expect(planningErrorText(refusal(401, 'unauthenticated'), 'F')).toBe(
      'Sign in to do this.',
    );
    expect(planningErrorText(refusal(409, 'never_heard_of'), 'F')).toBe('F');
    expect(planningErrorText(NO_ANSWER, 'F')).toBe('F');
    expect(planningErrorText(undefined, 'F')).toBe('F');
  });

  it('tells a 404 apart', () => {
    expect(isNoSuchShow(refusal(404, 'show_not_found'))).toBe(true);
    expect(isNoSuchShow(refusal(404, 'not_found'))).toBe(false);
    expect(isNoSuchShow(NO_ANSWER)).toBe(false);
  });
});

describe('cancelErrorText (cancel_show refusals)', () => {
  it('offers Delete only for a plan', () => {
    const conflict = refusal(409, 'invalid_state');
    expect(cancelErrorText(conflict, GOLDEN_SHOW)).toEqual({
      text: 'This show is not published yet, so it is deleted rather than cancelled.',
      offerDelete: true,
    });
    expect(
      cancelErrorText(conflict, { ...GOLDEN_SHOW, state: 'scheduled' })
        .offerDelete,
    ).toBe(false);
  });
});

describe('startText', () => {
  it('reads a start and its length; none without a start', () => {
    expect(startText({})).toBeUndefined();
    expect(startText({ start: 'not a time' })).toBeUndefined();
    expect(startText({ start: '2026-11-22T20:30:00Z' })).not.toContain('min');
    expect(
      startText({ start: '2026-11-22T20:30:00Z', durationMinutes: 45 }),
    ).toContain('45 min');
  });
});

// Vitest runs from the workspace root.
const CONTRACT = join(process.cwd(), 'backend/api4askstage/testdata/contract');

describe('planningErrorText for Go live (start step, error_start_*.json)', () => {
  const goldens = readdirSync(CONTRACT).filter((f) =>
    f.startsWith('error_start_'),
  );

  it('has a sentence for every code start_show answers, never the server text or "space"', () => {
    expect(goldens.length).toBeGreaterThanOrEqual(8);
    const codes = new Set<string>();
    for (const f of goldens) {
      const g = JSON.parse(readFileSync(join(CONTRACT, f), 'utf8')) as {
        status: number;
        body: { error: { code: string; message: string } };
      };
      // error_start_passed.json is Publish's (start_passed), not Go live's.
      if (g.body.error.code === 'start_passed') continue;
      codes.add(g.body.error.code);
      const text = planningErrorText(
        new HttpErrorResponse({ status: g.status, error: g.body }),
        'F',
        'start',
      );
      expect(text, f).toBe(START_TEXT[g.body.error.code]);
      expect(text).not.toContain(g.body.error.message);
      expect(text).not.toMatch(/space/i);
    }
    expect([...codes].sort()).toEqual([
      'invalid_state',
      'no_calendar_entry',
      'show_not_found',
      'unavailable',
    ]);
  });

  it('falls back when the answer is lost', () => {
    expect(planningErrorText(NO_ANSWER, 'F', 'start')).toBe('F');
  });
});

describe('Go live window (Sheet 1d G1, C-5)', () => {
  const show = {
    ...GOLDEN_SHOW,
    state: 'scheduled' as const,
    start: '2026-11-22T18:00:00Z',
  };
  const at = (iso: string) => Date.parse(iso);

  it('opens 30 minutes before the start', () => {
    expect(goLiveFrom(show)).toBe(at('2026-11-22T17:30:00Z'));
    expect(canGoLive(show, at('2026-11-22T17:29:59Z'))).toBe(false);
    expect(canGoLive(show, at('2026-11-22T17:30:00Z'))).toBe(true);
    expect(canGoLive(show, at('2026-11-23T10:00:00Z'))).toBe(true);
  });

  it('closes 24 hours after the start', () => {
    expect(goLiveUntil(show)).toBe(at('2026-11-23T18:00:00Z'));
    expect(canGoLive(show, at('2026-11-23T17:59:59Z'))).toBe(true);
    expect(goLiveClosed(show, at('2026-11-23T17:59:59Z'))).toBe(false);
    expect(canGoLive(show, at('2026-11-23T18:00:00Z'))).toBe(false);
    expect(goLiveClosed(show, at('2026-11-23T18:00:00Z'))).toBe(true);
    expect(goLiveUntil({})).toBeUndefined();
    expect(goLiveClosed({ start: 'x' }, 0)).toBe(false);
  });

  it('is never open for a plan, a live show or one without a start', () => {
    const late = at('2026-11-23T00:00:00Z');
    expect(canGoLive({ ...show, state: 'planning' }, late)).toBe(false);
    expect(canGoLive({ ...show, state: 'live' }, late)).toBe(false);
    expect(canGoLive({ ...show, start: undefined }, late)).toBe(false);
    expect(goLiveFrom({ start: 'not a time' })).toBeUndefined();
    expect(goLiveFromText({})).toBe('');
  });

  it('says when it opens, as HH:MM', () => {
    const hhmm = new Date('2026-11-22T17:30:00Z').toLocaleTimeString(
      undefined,
      { hour: '2-digit', minute: '2-digit' },
    );
    expect(goLiveFromText(show, at('2026-11-22T17:00:00Z'))).toBe(
      `You can go live from ${hhmm}`,
    );
  });

  it('adds the weekday when it opens on another day', () => {
    const wd = new Date('2026-11-22T17:30:00Z').toLocaleDateString(undefined, {
      weekday: 'short',
    });
    expect(goLiveFromText(show, at('2026-11-19T09:00:00Z'))).toMatch(
      new RegExp(`^You can go live from ${wd} `),
    );
  });
});
