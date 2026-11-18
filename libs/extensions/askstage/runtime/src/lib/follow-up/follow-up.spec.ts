import { HttpErrorResponse } from '@angular/common/http';
import { Injector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, UrlSegment } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { MeetingRoomComponent } from '@sneat/ext-meeting';
import { BehaviorSubject, of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { followUpCodeMatcher } from '../askstage-routing';
import {
  CallerFollowUpComponent,
  callerClosing,
} from './caller-follow-up.component';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpPageComponent } from './follow-up-page.component';
import { FollowUpBoardComponent } from './follow-up-board.component';
import {
  defaultThanks,
  FollowUpSource,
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
      'askstage/follow_up_status',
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
    await source.enter(code, 'one', 'device', 0, s);
    await source.leave(code, 'one', 1, s);
    await source.thanks(code, '', s);
    expect(post.mock.calls).toEqual([
      [
        'askstage/grant_staff_role',
        { code, contactID: 'alice', role: 'follow-upper' },
      ],
      [
        'askstage/follow_up_enter',
        { code, roomID: 'one', deviceID: 'device', placementVersion: 0 },
      ],
      [
        'askstage/follow_up_leave',
        { code, roomID: 'one', placementVersion: 1 },
      ],
      ['askstage/follow_up_thanks', { code, message: '' }],
    ]);
  });
  it('shows thanks only for a confirmed personal completion and prioritises a private invitation', () => {
    expect(callerClosing(board)).toBeUndefined();
    expect(callerClosing({ ...board, ownOnAir: true })).toBeUndefined();
    expect(callerClosing({ ...board, ownOnAir: false })).toEqual({
      message: board.thankYouMessage,
    });
    expect(
      callerClosing({ ...board, ownOnAir: false, thankYouMessage: ' ' }),
    ).toEqual({ message: defaultThanks });
    expect(
      callerClosing({
        ...board,
        ownOnAir: false,
        invitation: { roomID: 'one', name: 'Sponsors' },
      }),
    ).toEqual({ invitation: 'Sponsors', message: board.thankYouMessage });
  });
  it('recognizes exactly a complete show-scoped route', () => {
    const segments = (s: string) =>
      s.split('/').map((v) => new UrlSegment(v, {}));
    expect(
      followUpCodeMatcher(segments('follow-up/BCDF23'))?.posParams?.['code']
        .path,
    ).toBe(code);
    for (const path of [
      'follow-up',
      'follow-up/a',
      'follow-up/bcdf23/one',
      'other/bcdf23',
    ])
      expect(followUpCodeMatcher(segments(path))).toBeNull();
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

  it('restores the default message and shows a backend refusal on role assignment', async () => {
    const { ui, api } = await setup();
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

  it('tears down the real organizer board on Ionic leave and reauthorizes on return', async () => {
    vi.useFakeTimers();
    const uid = new BehaviorSubject<string | undefined>('organizer');
    const status = vi
      .fn<FollowUpSource['status']>()
      .mockResolvedValueOnce(board)
      .mockImplementation(() => new Promise(() => undefined));
    TestBed.configureTestingModule({
      imports: [FollowUpPageComponent],
      providers: [
        provideRouter([]),
        { provide: FollowUpSource, useValue: { status } },
        {
          provide: ASKSTAGE_AUDIENCE_VIEWER,
          useValue: { signedIn: of(true), userID: uid },
        },
      ],
    });
    const fixture = TestBed.createComponent(FollowUpPageComponent);
    fixture.componentRef.setInput('code', code);
    fixture.detectChanges();
    await Promise.resolve();
    await vi.advanceTimersByTimeAsync(8000);
    expect(status).toHaveBeenCalledTimes(2);
    fixture.changeDetectorRef.detach();
    fixture.componentInstance.ionViewWillLeave();
    expect(status.mock.calls[1][1].aborted).toBe(true);
    expect(
      fixture.debugElement.query(By.directive(FollowUpBoardComponent)),
    ).toBeNull();
    await vi.advanceTimersByTimeAsync(120000);
    expect(status).toHaveBeenCalledTimes(2);
    uid.next(undefined);
    fixture.changeDetectorRef.reattach();
    fixture.componentInstance.ionViewWillEnter();
    fixture.detectChanges();
    expect(status).toHaveBeenCalledTimes(2);
    uid.next('organizer');
    fixture.detectChanges();
    expect(status).toHaveBeenCalledTimes(3);
    fixture.destroy();
    expect(status.mock.calls[2][1].aborted).toBe(true);
  });

  it('backs off idle caller reads, clears the timer after personal completion, and stops on destroy', async () => {
    vi.useFakeTimers();
    const status = vi.fn<FollowUpSource['status']>().mockResolvedValue(board);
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
    for (const [delay, before] of [
      [8000, 1],
      [16000, 2],
      [32000, 3],
      [60000, 4],
      [60000, 5],
    ]) {
      await vi.advanceTimersByTimeAsync(delay - 1);
      expect(status).toHaveBeenCalledTimes(before);
      await vi.advanceTimersByTimeAsync(1);
      expect(status).toHaveBeenCalledTimes(before + 1);
    }
    status.mockResolvedValue({ ...board, ownOnAir: false });
    await vi.advanceTimersByTimeAsync(60000);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(board.thankYouMessage);
    await vi.advanceTimersByTimeAsync(120000);
    expect(status).toHaveBeenCalledTimes(7);
    fixture.destroy();
    await vi.advanceTimersByTimeAsync(120000);
    expect(status).toHaveBeenCalledTimes(7);
  });
});
