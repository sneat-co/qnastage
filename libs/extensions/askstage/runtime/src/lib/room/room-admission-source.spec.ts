import { HttpErrorResponse } from '@angular/common/http';
import { Injector } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Observable, of, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  type RoomAdmissionResponse,
  SneatRoomAdmissionSource,
} from './room-admission-source';

const request = { code: 'rc8zf4', requestID: 'rq-room-1' };

function setup(answer: unknown) {
  const post = vi.fn(() =>
    answer instanceof HttpErrorResponse ? throwError(() => answer) : of(answer),
  );
  const injector = Injector.create({
    providers: [
      { provide: SneatApiService, useValue: { post } },
      { provide: SneatRoomAdmissionSource, useClass: SneatRoomAdmissionSource },
    ],
  });
  return { source: injector.get(SneatRoomAdmissionSource), post };
}

describe('SneatRoomAdmissionSource', () => {
  it('does not send a cancelled request and unsubscribes an in-flight HTTP request on cancellation', async () => {
    const stop = vi.fn();
    const post = vi.fn(() => new Observable<RoomAdmissionResponse>(() => stop));
    const injector = Injector.create({
      providers: [
        { provide: SneatApiService, useValue: { post } },
        SneatRoomAdmissionSource,
      ],
    });
    const source = injector.get(SneatRoomAdmissionSource);
    const cancelled = new AbortController();
    cancelled.abort();
    await expect(source.enter(request, cancelled.signal)).rejects.toMatchObject(
      { name: 'AbortError' },
    );
    expect(post).not.toHaveBeenCalled();
    const active = new AbortController();
    const result = expect(
      source.enter(request, active.signal),
    ).rejects.toThrow();
    active.abort();
    await result;
    expect(stop).toHaveBeenCalledTimes(1);
  });
  it('does not request a pass on injection and sends only the public code and request ID', async () => {
    const admitted = {
      outcome: 'admitted',
      token: 'eyJ.room.sig',
      roomURL: 'https://fake.daily.test/grpt-x',
      expiresAt: '2026-11-20T18:01:00Z',
    } satisfies RoomAdmissionResponse;
    const { body: goldenBody }: { body: unknown } = JSON.parse(
      readFileSync(
        join(
          process.cwd(),
          'backend/api4askstage/testdata/contract/room_enter.json',
        ),
        'utf8',
      ),
    );
    expect(goldenBody).toStrictEqual(admitted);
    const { source, post } = setup(goldenBody);
    expect(post).not.toHaveBeenCalled();

    const callerBody = { ...request, spaceID: 'internal-space', role: 'host' };
    await expect(source.enter(callerBody)).resolves.toStrictEqual(admitted);
    expect(post.mock.calls).toEqual([['askstage/room_enter', request]]);
  });

  it.each([
    { outcome: 'refused', reason: 'not_found' },
    { outcome: 'pending', retryAfter: 2 },
    { outcome: 'pending' },
  ] satisfies RoomAdmissionResponse[])(
    'returns $outcome unchanged without automatically trying again',
    async (answer) => {
      const { source, post } = setup(answer);
      await expect(source.enter(request)).resolves.toEqual(answer);
      expect(post).toHaveBeenCalledTimes(1);
    },
  );

  it.each([
    { status: 401, code: 'unauthenticated' },
    { status: 404, code: 'show_not_found' },
    { status: 503, code: 'unavailable' },
  ])(
    'propagates HTTP $status without translating or retrying it',
    async (failure) => {
      const error = new HttpErrorResponse({
        status: failure.status,
        error: { code: failure.code },
      });
      const { source, post } = setup(error);
      await expect(source.enter(request)).rejects.toBe(error);
      expect(post).toHaveBeenCalledTimes(1);
    },
  );
});
