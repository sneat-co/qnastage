// The planning screens' pure pieces: form bounds, request IDs, the Spaces a
// user may plan in, the refusal texts and the Publish stand-in.

import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom, of } from 'rxjs';
import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import {
  AGENDA_MAX_BYTES,
  newPlanRequestID,
  planProblems,
  TITLE_MAX_BYTES,
  utf8Bytes,
} from './plan-form';
import { MockPlanPublishing, videoNotAvailable } from './plan-publishing';
import { ASKSTAGE_PLANNER, planningSpaces } from './planner';
import { isNoSuchShow, planningErrorText } from './planning-errors';
import { NO_ANSWER, refusal } from './planning-fakes.testing';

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

  it('draws 20-character request IDs (the server takes 16–64)', () => {
    expect(newPlanRequestID()).toMatch(/^[a-z0-9]{20}$/);
    expect(newPlanRequestID()).not.toBe(newPlanRequestID());
    expect(newPlanRequestID((n) => new Uint8Array(n))).toBe('a'.repeat(20));
  });
});

describe('planningSpaces (owner or admin only, Sheet 1a R5)', () => {
  it('keeps owner and admin Spaces, by title', () => {
    expect(
      planningSpaces({
        s3: { title: 'Zulu', roles: ['owner'] },
        s1: { title: 'Alpha', roles: ['admin', 'contributor'] },
        s2: { title: 'Member only', roles: ['contributor'] },
        s4: { roles: ['owner'] },
        s5: { title: 'No roles' },
      }),
    ).toEqual([
      { id: 's1', title: 'Alpha' },
      { id: 's4', title: 's4' },
      { id: 's3', title: 'Zulu' },
    ]);
    expect(planningSpaces(undefined)).toEqual([]);
  });

  it("reads sign-in and the user record's Spaces", async () => {
    const states = [
      { record: undefined },
      { record: null },
      { record: undefined, userRecordStatus: 'failed' },
      { record: { spaces: { s1: { title: 'A', roles: ['owner'] } } } },
    ];
    for (const [i, expected] of [
      undefined,
      [],
      [],
      [{ id: 's1', title: 'A' }],
    ].entries()) {
      TestBed.configureTestingModule({
        providers: [
          {
            provide: SneatAuthStateService,
            useValue: { authStatus: of('authenticating') },
          },
          { provide: SneatUserService, useValue: { userState: of(states[i]) } },
        ],
      });
      const planner = TestBed.inject(ASKSTAGE_PLANNER);
      expect(await firstValueFrom(planner.spaces)).toEqual(expected);
      expect(await firstValueFrom(planner.signedIn)).toBeUndefined();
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
            useValue: { authStatus: of(status) },
          },
          { provide: SneatUserService, useValue: { userState: of({}) } },
        ],
      });
      expect(
        await firstValueFrom(TestBed.inject(ASKSTAGE_PLANNER).signedIn),
      ).toBe(signedIn);
      TestBed.resetTestingModule();
    }
  });
});

describe('planningErrorText', () => {
  it('says "no such show" for the planning routes\' 404 and names the video refusal', () => {
    expect(planningErrorText(refusal(404, 'show_not_found'), 'F')).toBe(
      'No such show. It may have been deleted or published.',
    );
    expect(planningErrorText(videoNotAvailable(), 'F')).toBe(
      'Paid video shows are not available yet.',
    );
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

describe('MockPlanPublishing (PENDING ROUTES stand-in, Sheet 1c)', () => {
  it('a new plan is text; the level changes while planning', async () => {
    const m = new MockPlanPublishing();
    expect(await m.levelOf('s', 'a')).toBe('text');
    await m.setLevel('s', 'a', 'video');
    expect(await m.levelOf('s', 'a')).toBe('video');
    expect(await m.levelOf('s', 'b')).toBe('text');
    expect(await m.levelOf('t', 'a')).toBe('text');
  });

  it('publishes a text plan with no payment and refuses a video plan with 409 video_not_available', async () => {
    const m = new MockPlanPublishing();
    expect(await m.publish('s', 'a')).toEqual({ state: 'scheduled' });
    await m.setLevel('s', 'a', 'video');
    const err = await m.publish('s', 'a').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(HttpErrorResponse);
    expect((err as HttpErrorResponse).status).toBe(409);
    expect((err as HttpErrorResponse).error.error.code).toBe(
      'video_not_available',
    );
  });
});
