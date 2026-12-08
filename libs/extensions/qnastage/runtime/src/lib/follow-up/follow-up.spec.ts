import { HttpErrorResponse } from '@angular/common/http';
import { Injector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { MeetingRoomComponent } from '@sneat/extension-meetingus-ui';
import { BehaviorSubject, of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { askShowMatcher } from '../qnastage-routing';
import { UrlSegment } from '@angular/router';
import {
  CallerFollowUpComponent,
  callerClosing,
} from './caller-follow-up.component';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpLinkComponent } from './follow-up-link.component';
import { FollowUpBoardComponent } from './follow-up-board.component';
import {
  defaultThanks,
  FollowUpSource,
  withFollowUpDeadline,
  type FollowUpStatus,
} from './follow-up-source';

const code = 'bcdf23';
const board: FollowUpStatus = {
  stageVersion: 4,
  placementVersion: 0,
  canTransfer: true,
  canEditThanks: true,
  canFollowUp: false,
  onAir: [
    { id: 'a', name: 'Ali' },
    { id: 'b', name: 'Bea' },
  ],
  rooms: [{ id: 'one', name: 'Sponsors', invitedCount: 1 }],
  thankYouMessage: 'See you next week!',
};
afterEach(() => TestBed.resetTestingModule());

describe('private follow-up transport and completion', () => {
  it('uses one signed, scoped status read; cancellation unsubscribes and rejects', async () => {
    const response = new Subject<FollowUpStatus>();
    const get = vi.fn(() => response);
    const post = vi.fn(() => of({ ok: true }));
    const source = Injector.create({
      providers: [
        FollowUpSource,
        { provide: SneatApiService, useValue: { get, post } },
      ],
    }).get(FollowUpSource);
    const abort = new AbortController();
    const pending = source.status(code, abort.signal);
    expect(get.mock.calls[0]).toEqual([
      'qnastage/follow_up_status',
      expect.objectContaining({}),
    ]);
    expect(response.observed).toBe(true);
    abort.abort();
    await expect(pending).rejects.toThrow();
    expect(response.observed).toBe(false);
    const pending2 = source.status(code, new AbortController().signal);
    response.next({ ...board, ownOnAir: 'false' as unknown as boolean });
    await expect(pending2).rejects.toThrow('Invalid');
    const s = new AbortController().signal;
    await source.grant(code, 'alice', s);
    await source.grant(code, 'bob', s, 'viewer');
    await source.enter(code, 'one', 'device', 0, s);
    await source.leave(code, 'one', 1, s);
    await source.thanks(code, '', s);
    expect(post.mock.calls).toEqual([
      [
        'qnastage/grant_staff_role',
        { code, contactID: 'alice', role: 'follow-upper' },
      ],
      ['qnastage/grant_staff_role', { code, contactID: 'bob', role: 'viewer' }],
      [
        'qnastage/follow_up_enter',
        { code, roomID: 'one', deviceID: 'device', placementVersion: 0 },
      ],
      [
        'qnastage/follow_up_leave',
        { code, roomID: 'one', placementVersion: 1 },
      ],
      ['qnastage/follow_up_thanks', { code, message: '' }],
    ]);
  });
  it('shows thanks only for a confirmed personal completion and prioritises a private invitation', () => {
    expect(callerClosing(board)).toBeUndefined();
    expect(callerClosing({ ...board, ownOnAir: true })).toBeUndefined();
    expect(callerClosing({ ...board, ownOnAir: false })).toBeUndefined();
    expect(
      callerClosing({ ...board, ownOnAir: false, callerTurnEnded: true }),
    ).toEqual({
      message: board.thankYouMessage,
    });
    expect(
      callerClosing({
        ...board,
        ownOnAir: false,
        callerTurnEnded: true,
        thankYouMessage: ' ',
      }),
    ).toEqual({ message: defaultThanks });
    expect(
      callerClosing({
        ...board,
        ownOnAir: false,
        invitation: { roomID: 'one', name: 'Sponsors' },
      }),
    ).toEqual({ invitation: 'Sponsors', message: board.thankYouMessage });
  });
  it('has no route of its own: the room lives on the show page (A2)', () => {
    const segments = (v: string) =>
      v.split('/').map((p) => new UrlSegment(p, {}));
    expect(askShowMatcher(segments('follow-up/bcdf23'))).toBeNull();
    expect(askShowMatcher(segments('show/bcdf23'))).toBeNull();
    expect(askShowMatcher(segments('ask/alex/2026-12-20'))).not.toBeNull();
  });
});
async function setup(data = board) {
  const api = {
    status: vi.fn(async () => data),
    transfer: vi.fn(async () => ({ roomID: 'one' })),
    enter: vi.fn<FollowUpSource['enter']>(async () => ({
      outcome: 'admitted',
      token: 'private-pass',
      roomURL: 'https://example.invalid/room',
      expiresAt: new Date(Date.now() + 60000).toISOString(),
    })),
    leave: vi.fn(async () => ({ ok: true })),
    thanks: vi.fn(async () => ({ ok: true })),
    grant: vi.fn(async () => ({ role: 'follow-upper', contactID: 'c' })),
  };
  TestBed.configureTestingModule({
    imports: [FollowUpBoardComponent],
    providers: [provideRouter([]), { provide: FollowUpSource, useValue: api }],
  });
  const fixture = TestBed.createComponent(FollowUpBoardComponent);
  fixture.componentRef.setInput('code', code);
  fixture.componentRef.setInput('sameActor', () => true);
  fixture.detectChanges();
  await Promise.resolve();
  fixture.detectChanges();
  return { fixture, ui: fixture.componentInstance, api };
}
describe('follow-up permissions, retries and private media', () => {
  it('retains the transfer key after uncertainty; refusing a changed stage clears previous choices', async () => {
    const { api, ui } = await setup();
    ui.toggle('b');
    ui.toggle('a');
    ui['name'].set('First room');
    api.transfer.mockRejectedValueOnce(new Error('timeout'));
    await ui.transfer();
    await ui.transfer();
    const calls = vi.mocked(api.transfer).mock.calls as unknown as [
      Record<string, unknown>,
      AbortSignal,
    ][];
    expect(calls[0][0]).toEqual({
      code,
      stageVersion: 4,
      participantIDs: ['a', 'b'],
      newRoomName: 'First room',
      requestID: expect.any(String),
    });
    expect(calls[1][0]).toEqual(calls[0][0]);
    ui.toggle('a');
    api.status.mockResolvedValue({ ...board, stageVersion: 5 });
    await ui.refresh();
    await ui.transfer();
    expect(api.transfer).toHaveBeenCalledTimes(2);
    ui.toggle('b');
    ui['destination'].set('one');
    await ui.transfer();
    expect(calls[2][0]).toMatchObject({
      stageVersion: 5,
      roomID: 'one',
      participantIDs: ['b'],
    });
    expect(calls[2][0]).not.toHaveProperty('newRoomName');
  });
  it('keeps invitation, private devices and grant distinct from stage transfer permission', async () => {
    const { ui, api, fixture } = await setup();
    ui.open('one', 'Sponsors');
    expect(ui['session']()).toBeUndefined();
    api.status.mockResolvedValue({
      ...board,
      canTransfer: false,
      canEditThanks: false,
      invitation: { roomID: 'one', name: 'Sponsors' },
    });
    await ui.refresh();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'stays out of the broadcast and its recording',
    );
    ui.open('two', 'Other room');
    expect(ui['session']()).toBeUndefined();
    ui.open('one', 'Sponsors');
    fixture.detectChanges();
    const widget = fixture.debugElement.query(
      By.directive(MeetingRoomComponent),
    ).componentInstance as MeetingRoomComponent;
    expect(widget.startCameraOn()).toBe(false);
    expect(widget.startMicOn()).toBe(false);
    expect(api.enter).not.toHaveBeenCalled();
    const session = ui['session']();
    if (!session) throw new Error('expected a private room');
    const enter = session.enter;
    await expect(enter(new AbortController().signal)).resolves.toMatchObject({
      credential: 'private-pass',
    });
    await ui.leave('one', 0);
    expect(api.leave).toHaveBeenCalledTimes(1);
    await expect(enter(new AbortController().signal)).rejects.toThrow();
    expect(api.enter).toHaveBeenCalledTimes(1);
    ui['contact'].set('c');
    await ui.grant();
    expect(api.grant).not.toHaveBeenCalled();
  });
  it.each([401, 403, 404])(
    'keeps an admitted call through temporary failures and disconnects on %s',
    async (status) => {
      const { ui, api, fixture } = await setup({
        ...board,
        invitation: { roomID: 'one', name: 'Sponsors' },
      });
      ui.open('one', 'Sponsors');
      const room = ui['session']();
      if (!room) throw Error('room missing');
      await room.enter(new AbortController().signal);
      for (const temporary of [503, 0]) {
        api.status.mockRejectedValueOnce(
          new HttpErrorResponse({ status: temporary }),
        );
        await ui.refresh();
        expect(ui['session']()).toBe(room);
        expect(ui['pendingLeave']()).toBeUndefined();
      }
      await ui.refresh();
      expect(ui['error']()).toBe('');
      expect(ui['session']()).toBe(room);
      api.status.mockRejectedValueOnce(new HttpErrorResponse({ status }));
      await ui.refresh();
      fixture.detectChanges();
      expect(ui['session']()).toBeUndefined();
      expect(ui['data']()).toBeUndefined();
      expect(ui['pendingLeave']()).toBeUndefined();
      fixture.destroy();
      expect(api.leave).not.toHaveBeenCalled();
    },
  );
  it('keeps the confirmed invitation available after this device leaves the page', async () => {
    const state = { ...board, invitation: { roomID: 'one', name: 'Sponsors' } };
    const { ui, api, fixture } = await setup(state);
    ui.open('one', 'Sponsors');
    const room = ui['session']();
    if (!room) throw Error('room missing');
    await room.enter(new AbortController().signal);
    fixture.destroy();
    expect(api.leave).not.toHaveBeenCalled();
    await expect(room.enter(new AbortController().signal)).rejects.toThrow();
  });
  it('pins staff entry to the old version and leaves only the confirmed visit', async () => {
    const { ui, api } = await setup({ ...board, canFollowUp: true });
    ui.open('one', 'Sponsors');
    const room = ui['session']();
    if (!room) throw Error('room missing');
    api.status.mockResolvedValue({
      ...board,
      canFollowUp: true,
      placementVersion: 1,
      invitation: { roomID: 'one', name: 'Sponsors' },
    });
    await room.enter(new AbortController().signal);
    expect(api.enter).toHaveBeenCalledWith(
      code,
      'one',
      expect.any(String),
      0,
      expect.any(AbortSignal),
    );
    api.status.mockResolvedValue({
      ...board,
      canFollowUp: true,
      placementVersion: 3,
      invitation: { roomID: 'one', name: 'Sponsors' },
    });
    await ui.refresh();
    expect(ui['session']()).toBeUndefined();
    ui.closeRoom(room);
    await ui.leave('one', 1);
    expect(api.leave).not.toHaveBeenCalled();
    await expect(room.enter(new AbortController().signal)).rejects.toThrow();
  });
  it('releases the committed staff visit on navigation even when admission never answers', async () => {
    const { ui, api, fixture } = await setup({ ...board, canFollowUp: true });
    api.enter.mockImplementationOnce((_code, id, deviceID) => {
      api.status.mockResolvedValue({
        ...board,
        canFollowUp: true,
        placementVersion: 1,
        invitation: { roomID: id, name: 'Sponsors', entryRequestID: deviceID },
      });
      return new Promise(() => undefined);
    });
    ui.open('one', 'Sponsors');
    const room = ui['session']();
    if (!room) throw Error('no staff room');
    const result = room
      .enter(new AbortController().signal)
      .catch(() => undefined);
    await vi.waitFor(() => expect(api.enter).toHaveBeenCalledOnce());
    fixture.destroy();
    await vi.waitFor(() =>
      expect(api.leave).toHaveBeenCalledWith(
        code,
        'one',
        1,
        expect.any(AbortSignal),
      ),
    );
    await result;
    expect(api.leave).toHaveBeenCalledTimes(1);
  });
  it.each(['pending', 'error', 'in-flight'] as const)(
    'releases exactly its first staff claim when closing on %s',
    async (mode) => {
      const { ui, api } = await setup({ ...board, canFollowUp: true });
      let finish = () => Promise.resolve();
      api.enter.mockImplementationOnce(async (_code, id, deviceID) => {
        api.status.mockResolvedValue({
          ...board,
          canFollowUp: true,
          placementVersion: 1,
          invitation: {
            roomID: id,
            name: 'Sponsors',
            entryRequestID: deviceID,
          },
        });
        if (mode === 'in-flight')
          await new Promise<void>((resolve) => {
            finish = async () => {
              resolve();
            };
          });
        if (mode === 'error') throw Error('reply lost');
        return { outcome: 'pending', retryAfter: 1 };
      });
      ui.open('one', 'Sponsors');
      const room = ui['session']();
      if (!room) throw Error('no staff room');
      const request = room
        .enter(new AbortController().signal)
        .catch(() => undefined);
      if (mode !== 'in-flight') await request;
      const closed = ui.closeRoom(room);
      if (mode === 'in-flight') {
        expect(ui['session']()).toBeUndefined();
        await finish();
      }
      await closed;
      await request;
      await vi.waitFor(() => expect(api.leave).toHaveBeenCalledTimes(1));
      expect(api.leave).toHaveBeenCalledWith(
        code,
        'one',
        1,
        expect.any(AbortSignal),
      );
    },
  );
  it.each(['forbidden', 'invalid_state'])(
    'opens another room after an authoritative %s without a placement',
    async (code) => {
      const state = {
        ...board,
        canFollowUp: true,
        rooms: [...board.rooms, { id: 'two', name: 'News', invitedCount: 1 }],
      };
      const { ui, api } = await setup(state);
      ui.open('one', 'Sponsors');
      const room = ui['session']();
      if (!room) throw Error('no room');
      api.enter.mockRejectedValueOnce({ error: { error: { code } } });
      await expect(room.enter(new AbortController().signal)).rejects.toThrow();
      await ui.closeRoom(room);
      expect(ui['closingClaim']()).toBeUndefined();
      ui.open('two', 'News');
      expect(ui['session']()?.id).toBe('two');
      expect(api.leave).not.toHaveBeenCalled();
    },
  );
  it('keeps an ambiguous late claim under observation after returning to the queue', async () => {
    const { ui, api } = await setup({ ...board, canFollowUp: true });
    ui.open('one', 'Sponsors');
    const room = ui['session']();
    if (!room) throw Error('no room');
    api.enter.mockRejectedValueOnce(Error('network'));
    await expect(room.enter(new AbortController().signal)).rejects.toThrow();
    await ui.closeRoom(room);
    expect(ui['closingClaim']()).toBe(room);
    ui['backToQueue']();
    expect(ui['closingClaim']()).toBeUndefined();
    api.status.mockResolvedValue({
      ...board,
      canFollowUp: true,
      placementVersion: 1,
      invitation: {
        roomID: 'one',
        name: 'Sponsors',
        entryRequestID: room.device,
      },
    });
    await ui.refresh();
    await vi.waitFor(() =>
      expect(api.leave).toHaveBeenCalledWith(
        code,
        'one',
        1,
        expect.any(AbortSignal),
      ),
    );
  });
  it('keeps a contemporaneous claim by another device untouched on an unknown staff reply', async () => {
    const { ui, api } = await setup({ ...board, canFollowUp: true });
    ui.open('one', 'Sponsors');
    const room = ui['session']();
    if (!room) throw Error('no staff room');
    api.enter.mockRejectedValueOnce(Error('lost'));
    await expect(room.enter(new AbortController().signal)).rejects.toThrow();
    api.status.mockResolvedValue({
      ...board,
      canFollowUp: true,
      placementVersion: 1,
      invitation: {
        roomID: 'one',
        name: 'Sponsors',
        entryRequestID: 'different-device',
      },
    });
    await ui.closeRoom(room);
    expect(api.leave).not.toHaveBeenCalled();
    expect(ui['closingClaim']()).toBeUndefined();
  });
  it('recovers an unfinished departure after refresh even after a role or invitation is gone', async () => {
    const { ui, api, fixture } = await setup({
      ...board,
      canTransfer: false,
      canFollowUp: false,
      canEditThanks: false,
      leavingRoomID: 'one',
    });
    expect(fixture.nativeElement.textContent).toContain(
      'Finishing your departure',
    );
    expect(
      callerClosing({ ...board, ownOnAir: false, leavingRoomID: 'one' }),
    ).toEqual({ leaving: true });
    ui.open('one', 'Sponsors');
    expect(ui['session']()).toBeUndefined();
    api.status.mockResolvedValue({ ...board, invitation: null });
    await ui.leave('one', 0);
    expect(api.leave).toHaveBeenCalledWith(
      code,
      'one',
      0,
      expect.any(AbortSignal),
    );
    expect(ui['pendingLeave']()).toBeUndefined();
  });

  it('separates assigning a team member from editing the message across role changes', async () => {
    const { ui, api, fixture } = await setup(board);
    expect(fixture.nativeElement.textContent).toContain('Caller thank-you');
    expect(fixture.nativeElement.textContent).not.toContain('Assign a role');
    ui['contact'].set('member');
    await ui.grant();
    expect(api.grant).not.toHaveBeenCalled();
    api.status.mockResolvedValue({
      ...board,
      canTransfer: false,
      canEditThanks: false,
      canGrantFollowUpper: true,
    });
    await ui.refresh();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Caller thank-you');
    expect(fixture.nativeElement.textContent).toContain('Assign a role');
    await ui.grant();
    expect(api.grant).toHaveBeenCalledWith(
      code,
      'member',
      expect.any(AbortSignal),
      'follow-upper',
    );
  });

  it('grants the viewer role through the same grant path and says so', async () => {
    const { ui, api, fixture } = await setup({
      ...board,
      canGrantFollowUpper: true,
    });
    api.grant.mockResolvedValueOnce({ role: 'viewer', contactID: 'guest' });
    ui['contact'].set('guest');
    ui['setGrantRole']('viewer');
    await ui.grant();
    expect(api.grant).toHaveBeenCalledWith(
      code,
      'guest',
      expect.any(AbortSignal),
      'viewer',
    );
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Viewer role assigned');
  });

  it('shows "A show can have up to 20 viewers" when the 21st viewer is refused', async () => {
    const { ui, api, fixture } = await setup({
      ...board,
      canGrantFollowUpper: true,
    });
    api.grant.mockRejectedValueOnce({
      status: 409,
      error: { error: { code: 'viewer_limit' } },
    });
    ui['contact'].set('twentyfirst');
    ui['setGrantRole']('viewer');
    await ui.grant();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'A show can have up to 20 viewers.',
    );
  });

  it('says a demo can have up to 2 viewers', async () => {
    const { ui, api, fixture } = await setup({
      ...board,
      demo: true,
      canGrantFollowUpper: true,
    });
    api.grant.mockRejectedValueOnce({
      status: 409,
      error: { error: { code: 'viewer_limit' } },
    });
    ui['contact'].set('third');
    ui['setGrantRole']('viewer');
    await ui.grant();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'A demo can have up to 2 viewers.',
    );
  });

  it('restores the default message and shows a backend refusal on role assignment', async () => {
    const { ui, api } = await setup({ ...board, canGrantFollowUpper: true });
    ui['thanks'].set(' ');
    await ui.saveThanks();
    expect(api.thanks).toHaveBeenCalledWith(code, '', expect.any(AbortSignal));
    ui['contact'].set('c');
    api.grant.mockRejectedValueOnce({
      error: { error: { code: 'forbidden' } },
    });
    await ui.grant();
    expect(ui['error']()).toMatch(/team/);
    expect(ui['contact']()).toBe('c');
  });
});

describe('follow-up page visibility', () => {
  afterEach(() => vi.useRealTimers());

  it('hides the private follow-up link in a demo', async () => {
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue({
      ...board,
      demo: true,
      canTransfer: true,
      canFollowUp: true,
    });
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: {
            signedIn: new BehaviorSubject(true),
            userID: new BehaviorSubject<string | undefined>('u'),
          },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.detectChanges();
    TestBed.tick();
    await Promise.resolve();
    await Promise.resolve();
    fixture.detectChanges();
    expect(status).toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('a')).toBeNull();
  });

  it('retries a temporary status failure for the same actor and show, then forgets denied access', async () => {
    vi.useFakeTimers();
    const uid = new BehaviorSubject<string | undefined>('first');
    const signed = new BehaviorSubject(true);
    const status = vi.fn<FollowUpSource['status']>();
    const departure = { ...board, leavingRoomID: 'one' };
    const fail = (n: number) => new HttpErrorResponse({ status: n });
    status.mockRejectedValueOnce(fail(503)).mockResolvedValueOnce(departure);
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: signed, userID: uid },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    const render = async () => {
      fixture.detectChanges();
      TestBed.tick();
      await Promise.resolve();
      fixture.detectChanges();
    };
    const link = () =>
      fixture.nativeElement.querySelector('a')?.textContent.trim();
    await render();
    expect(link()).toBeUndefined();
    await vi.advanceTimersByTimeAsync(2000);
    await render();
    expect(link()).toBe('Check private room departure');
    status
      .mockRejectedValueOnce(fail(0))
      .mockRejectedValueOnce(fail(429))
      .mockRejectedValueOnce(fail(403));
    fixture.componentRef.setInput('phase', 'ended');
    await render();
    expect(link()).toBe('Check private room departure');
    await vi.advanceTimersByTimeAsync(2000);
    await render();
    expect(link()).toBe('Check private room departure');
    await vi.advanceTimersByTimeAsync(3999);
    expect(status).toHaveBeenCalledTimes(4);
    await vi.advanceTimersByTimeAsync(1);
    await render();
    expect(link()).toBeUndefined();
    await vi.advanceTimersByTimeAsync(60000);
    expect(status).toHaveBeenCalledTimes(5);

    status.mockResolvedValueOnce(departure);
    fixture.componentRef.setInput('phase', 'live');
    await render();
    expect(link()).toBe('Check private room departure');
    status.mockRejectedValueOnce(fail(503));
    fixture.componentRef.setInput('code', 'bbbbbb');
    await render();
    expect(link()).toBeUndefined();
    status.mockResolvedValueOnce(departure);
    uid.next('second');
    await render();
    expect(link()).toBe('Check private room departure');
    status.mockRejectedValueOnce(fail(503));
    fixture.componentRef.setInput('phase', 'ended');
    await render();
    signed.next(false);
    await render();
    expect(link()).toBeUndefined();
    const count = status.mock.calls.length;
    await vi.advanceTimersByTimeAsync(60000);
    await render();
    expect(status).toHaveBeenCalledTimes(count);
    fixture.destroy();
  });

  it('clears a non-retryable board error only after a fresh explicit check', async () => {
    vi.useFakeTimers();
    const { ui, api, fixture } = await setup();
    api.status.mockRejectedValueOnce(new HttpErrorResponse({ status: 409 }));
    await ui.refresh();
    expect(ui['error']()).toMatch(/Check again/);
    const count = api.status.mock.calls.length;
    await vi.advanceTimersByTimeAsync(16000);
    expect(api.status).toHaveBeenCalledTimes(count);
    api.status.mockResolvedValueOnce(board);
    await ui.refresh();
    expect(ui['error']()).toBe('');
    fixture.destroy();
  });

  it('cancels private admission at its deadline or on teardown and clears finished timers', async () => {
    vi.useFakeTimers();
    const parent = new AbortController();
    const ignoresAbort = vi.fn(() => new Promise<void>(() => undefined));
    const timed = expect(
      withFollowUpDeadline(100, parent.signal, ignoresAbort),
    ).rejects.toMatchObject({ name: 'AbortError' });
    await vi.advanceTimersByTimeAsync(100);
    await timed;
    const onTeardown = expect(
      withFollowUpDeadline(65000, parent.signal, ignoresAbort),
    ).rejects.toMatchObject({ name: 'AbortError' });
    parent.abort();
    await onTeardown;
    const never = vi.fn();
    await expect(
      withFollowUpDeadline(1, parent.signal, never),
    ).rejects.toThrow();
    expect(never).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it('links only after current personal or staff authority and cancels obsolete identity reads', async () => {
    const user = new BehaviorSubject<string | undefined>(undefined);
    const status = vi.fn<FollowUpSource['status']>();
    const denied = { ...board, canTransfer: false, canEditThanks: false };
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: user },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    const link = () => fixture.nativeElement.querySelector('a');
    const render = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    await render();
    expect(status).not.toHaveBeenCalled();
    let resolveOld!: (s: FollowUpStatus) => void;
    const pending = new Promise<FollowUpStatus>((r) => {
      resolveOld = r;
    });
    status.mockImplementationOnce(() => pending);
    user.next('old-viewer');
    fixture.detectChanges();
    TestBed.tick();
    await Promise.resolve();
    expect(status).toHaveBeenCalledTimes(1);
    status.mockResolvedValueOnce(denied);
    user.next('new-viewer');
    await render();
    expect(status.mock.calls[0][1].aborted).toBe(true);
    resolveOld(board);
    await render();
    expect(link()).toBeNull();
    status.mockResolvedValueOnce({
      ...denied,
      invitation: { roomID: 'own', name: 'Private room' },
    });
    fixture.componentRef.setInput('publicPath', ['/ask', 'alex', '2026-12-20']);
    fixture.componentRef.setInput('phase', 'ended');
    await render();
    expect(link()?.getAttribute('href')).toBe('/ask/alex/2026-12-20');
    expect(link()?.textContent).toContain('your private follow-up invitation');
    user.next(undefined);
    await render();
    expect(link()).toBeNull();
    status.mockResolvedValueOnce({ ...denied, canGrantFollowUpper: true });
    user.next('account-with-grant-authority');
    await render();
    expect(link()).not.toBeNull();
    status.mockRejectedValueOnce(new Error('role read unavailable'));
    fixture.componentRef.setInput('code', 'other');
    await render();
    expect(link()).toBeNull();
  });

  it('opens the embedded room when an invitation arrives mid-show, without a reload', async () => {
    vi.useFakeTimers();
    const denied = { ...board, canTransfer: false, canEditThanks: false };
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue(denied);
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: of('caller') },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.componentRef.setInput('embed', true);
    fixture.componentRef.setInput('eager', true);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(0);
    fixture.detectChanges();
    const embedded = () =>
      fixture.debugElement.query(By.directive(FollowUpBoardComponent));
    expect(embedded()).toBeNull();
    expect(status).toHaveBeenCalledTimes(1);
    status.mockResolvedValue({
      ...denied,
      invitation: { roomID: 'one', name: 'Sponsors' },
    });
    await vi.advanceTimersByTimeAsync(8000);
    fixture.detectChanges();
    // The re-read found the invitation; the board then reads on its own.
    expect(status.mock.calls.length).toBeGreaterThanOrEqual(2);
    expect(embedded()).not.toBeNull();
    fixture.destroy();
    vi.useRealTimers();
  });

  it('starts asking again when the viewer becomes a confirmed caller later', async () => {
    vi.useFakeTimers();
    const denied = { ...board, canTransfer: false, canEditThanks: false };
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue(denied);
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: of('viewer') },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.componentRef.setInput('embed', true);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(20000);
    expect(status).toHaveBeenCalledTimes(1);
    fixture.componentRef.setInput('eager', true);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(0);
    expect(status).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(8000);
    expect(status).toHaveBeenCalledTimes(3);
    fixture.destroy();
    vi.useRealTimers();
  });

  it('asks again when the tab becomes visible', async () => {
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue({
      ...board,
      canTransfer: false,
      canEditThanks: false,
    });
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: of('viewer') },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.componentRef.setInput('embed', true);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(status).toHaveBeenCalledTimes(1);
    document.dispatchEvent(new Event('visibilitychange'));
    await fixture.whenStable();
    expect(status).toHaveBeenCalledTimes(2);
    fixture.destroy();
  });

  it('does not keep asking for a viewer who is not a caller', async () => {
    vi.useFakeTimers();
    const denied = { ...board, canTransfer: false, canEditThanks: false };
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue(denied);
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: of('viewer') },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.componentRef.setInput('embed', true);
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(120000);
    expect(status).toHaveBeenCalledTimes(1);
    fixture.destroy();
    vi.useRealTimers();
  });

  it('embeds the room in the show page, keeps it open between states and closes it for another viewer', async () => {
    const uid = new BehaviorSubject<string | undefined>('organizer');
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue(board);
    TestBed.configureTestingModule({
      imports: [FollowUpLinkComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: uid },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpLinkComponent);
    fixture.componentRef.setInput('code', code);
    fixture.componentRef.setInput('phase', 'live');
    fixture.componentRef.setInput('embed', true);
    const render = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    const embedded = () =>
      fixture.debugElement.query(By.directive(FollowUpBoardComponent));
    await render();
    expect(embedded()).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a')).toBeNull(); // no link out
    const sameActor = embedded().componentInstance.sameActor();
    expect(sameActor()).toBe(true);
    // A status between states (no controls for a moment) keeps the room open.
    status.mockResolvedValue({
      ...board,
      canTransfer: false,
      canEditThanks: false,
    });
    fixture.componentRef.setInput('phase', 'ended');
    await render();
    expect(embedded()).not.toBeNull();
    // Another viewer: the room closes and the old board stops acting.
    status.mockResolvedValue({
      ...board,
      canTransfer: false,
      canEditThanks: false,
    });
    uid.next('someone-else');
    await render();
    expect(embedded()).toBeNull();
    expect(sameActor()).toBe(false);
    fixture.destroy();
  });

  it('keeps following a live caller after confirmed completion until a later invitation or the end of the show', async () => {
    vi.useFakeTimers();
    const status = vi
      .fn<FollowUpSource['status']>()
      .mockResolvedValue({ ...board, liveFollowUp: true, ownOnAir: true });
    TestBed.configureTestingModule({
      imports: [CallerFollowUpComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
      ],
    });
    const fixture = TestBed.createComponent(CallerFollowUpComponent);
    fixture.componentRef.setInput('code', code);
    fixture.detectChanges();
    await Promise.resolve();
    expect(status).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(8000);
    expect(status).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.textContent).not.toContain(
      board.thankYouMessage,
    );
    status.mockResolvedValue({
      ...board,
      liveFollowUp: true,
      ownOnAir: false,
      callerTurnEnded: true,
    });
    await vi.advanceTimersByTimeAsync(8000);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(board.thankYouMessage);
    status.mockResolvedValue({
      ...board,
      liveFollowUp: true,
      invitation: { roomID: 'one', name: 'Sponsors' },
    });
    await vi.advanceTimersByTimeAsync(8000);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Your follow-up invitation',
    );
    status.mockResolvedValue({
      ...board,
      ownOnAir: false,
      callerTurnEnded: true,
    });
    await vi.advanceTimersByTimeAsync(8000);
    await vi.advanceTimersByTimeAsync(120000);
    expect(status).toHaveBeenCalledTimes(5);
    fixture.destroy();
  });
});
