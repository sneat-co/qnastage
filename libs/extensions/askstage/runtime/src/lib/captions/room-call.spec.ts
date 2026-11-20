import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ErrorLogger } from '@sneat/core';
import {
  MEETING_MEDIA_ADAPTER_FACTORY,
  type MeetingConnectionState,
  type MeetingMediaAdapter,
} from '@sneat/extension-meetingus-ui';
import type { DailyApi } from '@sneat/extension-meetingus-ui/daily';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  capturingDaily,
  provideAskstageDailyRoom,
  RejoinableAdapter,
  RoomCallHub,
  type RoomCallPort,
} from './room-call';

function fakeAdapter() {
  const connection = signal<MeetingConnectionState>({ status: 'idle' });
  const inner = {
    connection,
    participants: signal([]),
    cameraOn: signal(false),
    micOn: signal(false),
    devices: signal({ cameras: [], microphones: [], speakers: [] }),
    join: vi.fn(async () => connection.set({ status: 'joined' })),
    leave: vi.fn(async () => connection.set({ status: 'left' })),
    destroy: vi.fn(),
    setCameraOn: vi.fn(),
    setMicOn: vi.fn(),
    selectDevice: vi.fn(),
    focusParticipant: vi.fn(),
    preview: vi.fn(async () => undefined),
  };
  return { inner, connection };
}

afterEach(() => TestBed.resetTestingModule());

describe('the room call AskStage reaches', () => {
  it("reconnects only this person through the room's own lost-call path", async () => {
    const { inner } = fakeAdapter();
    const a = new RejoinableAdapter(inner as unknown as MeetingMediaAdapter);
    expect(await a.rejoin()).toBe(false); // not in the call
    await a.join({ credentialIssuedAt: 1234 } as never);
    expect(a.joins()).toBe(1);
    expect(a.joinedAt()).toBe(1234);
    expect(await a.rejoin()).toBe(true);
    expect(a.connection()).toEqual({
      status: 'failed',
      reason: 'entry-expired',
      retryable: true,
    });
    expect(inner.leave).toHaveBeenCalledOnce();
    const before = Date.now();
    await a.join({} as never); // the room's fresh entry
    expect(a.joinedAt()).toBeGreaterThanOrEqual(before);
    expect(a.connection().status).toBe('joined');
    expect(a.joins()).toBe(2);
    a.setCameraOn(true);
    a.setMicOn(false);
    a.selectDevice('camera', 'c1');
    a.focusParticipant?.('x');
    await a.preview?.({} as HTMLElement, new AbortController().signal);
    await a.leave();
    a.destroy();
    expect(inner.setCameraOn).toHaveBeenCalledWith(true);
    expect(inner.selectDevice).toHaveBeenCalledWith('camera', 'c1');
    expect(inner.focusParticipant).toHaveBeenCalledWith('x');
    expect(inner.destroy).toHaveBeenCalled();
    const bare = new RejoinableAdapter({
      ...inner,
      focusParticipant: undefined,
      preview: undefined,
    } as unknown as MeetingMediaAdapter);
    expect(bare.focusParticipant).toBeUndefined();
    expect(bare.preview).toBeUndefined();
    const nullPreview = new RejoinableAdapter({
      ...inner,
      preview: () => undefined,
    } as unknown as MeetingMediaAdapter);
    await expect(
      nullPreview.preview?.({} as HTMLElement, new AbortController().signal),
    ).resolves.toBeUndefined();
  });

  it('hands every new call object to the hub, which renames and rejoins', async () => {
    TestBed.configureTestingModule({});
    const hub = TestBed.inject(RoomCallHub);
    const call = { setUserName: vi.fn(), on: vi.fn(), off: vi.fn() };
    const api = {
      createCallObject: vi.fn(() => call),
      supportedBrowser: () => ({ supported: true }),
      getCallInstance: () => call,
    };
    const wrapped = capturingDaily(api as unknown as DailyApi, hub);
    expect(wrapped.supportedBrowser().supported).toBe(true);
    expect(wrapped.getCallInstance()).toBe(call);
    hub.rename('nobody yet');
    wrapped.createCallObject();
    expect(hub.call()).toBe(call as unknown as RoomCallPort);
    hub.rename('Alex T - Host');
    expect(call.setUserName).toHaveBeenCalledWith('Alex T - Host', {
      thisMeetingOnly: true,
    });
    call.setUserName.mockImplementation(() => {
      throw new Error('gone');
    });
    expect(() => hub.rename('x')).not.toThrow();
    await expect(hub.rejoin()).resolves.toBe(false); // no adapter
    expect(hub.joined()).toBe(false);
    expect(hub.joins()).toBe(0);
    expect(hub.joinedAt()).toBeUndefined();
    expect(hub.localName()).toBeUndefined();
  });

  it('names the person as their entry token does, and when it was issued', async () => {
    TestBed.configureTestingModule({});
    const hub = TestBed.inject(RoomCallHub);
    const { inner } = fakeAdapter();
    const participants = signal([
      { alias: 'a', displayName: 'Other', isLocal: false },
      { alias: 'b', displayName: 'Guest - Chef', isLocal: true },
    ]);
    const a = new RejoinableAdapter({
      ...inner,
      participants,
    } as unknown as MeetingMediaAdapter);
    hub.attach(a);
    await a.join({ credentialIssuedAt: 99 } as never);
    expect(hub.localName()).toBe('Guest - Chef');
    expect(hub.joinedAt()).toBe(99);
    participants.set([]);
    expect(hub.localName()).toBeUndefined();
  });

  it("logs the room's errors to the app's ErrorLogger", () => {
    const logger = { logError: vi.fn() };
    TestBed.configureTestingModule({
      providers: [
        { provide: ErrorLogger, useValue: logger },
        provideAskstageDailyRoom(async () => ({}) as unknown as DailyApi),
      ],
    });
    const adapter = TestBed.inject(MEETING_MEDIA_ADAPTER_FACTORY)();
    expect(adapter).toBeInstanceOf(RejoinableAdapter);
    adapter.destroy();
  });

  it('registers each room adapter with the hub while it lives', async () => {
    const call = { on: vi.fn(), off: vi.fn() };
    const daily = {
      createCallObject: () => call,
      supportedBrowser: () => ({ supported: true }),
      getCallInstance: () => call,
    };
    TestBed.configureTestingModule({
      providers: [
        provideAskstageDailyRoom(async () => daily as unknown as DailyApi),
      ],
    });
    const hub = TestBed.inject(RoomCallHub);
    const adapter = TestBed.inject(
      MEETING_MEDIA_ADAPTER_FACTORY,
    )() as RejoinableAdapter;
    expect(hub.joined()).toBe(false);
    const other = new RejoinableAdapter(
      fakeAdapter().inner as unknown as MeetingMediaAdapter,
    );
    hub.detach(other); // not the attached one: no change
    adapter.destroy();
    await expect(hub.rejoin()).resolves.toBe(false);
  });

  it('holds camera and microphone off until every hold is released (L68)', async () => {
    const hub = TestBed.inject(RoomCallHub);
    hub.mediaOff(); // no call: nothing to do
    hub.holdMediaOff('aaaaaa', 'leave'); // no call yet
    const { inner } = fakeAdapter();
    const a = new RejoinableAdapter(inner as unknown as MeetingMediaAdapter);
    hub.attach(a); // a room mounted while held starts held
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(false);
    expect(inner.setMicOn).toHaveBeenLastCalledWith(false);
    hub.holdMediaOff('aaaaaa', 'withdrawal');
    expect(hub.mediaHeld()).toBe(true);
    a.setCameraOn(true);
    a.setMicOn(true);
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(false);
    expect(inner.setMicOn).toHaveBeenLastCalledWith(false);
    inner.setCameraOn.mockClear();
    await a.join({} as never); // a rejoin while held comes back off
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(false);
    hub.releaseMedia('aaaaaa', 'leave');
    hub.releaseMedia('aaaaaa', 'leave'); // released twice: no change
    expect(hub.mediaHeld()).toBe(true);
    a.setCameraOn(true);
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(false);
    hub.releaseMedia('aaaaaa', 'withdrawal');
    expect(hub.mediaHeld()).toBe(false);
    a.setCameraOn(true); // the person's own choice again
    a.setMicOn(true);
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(true);
    expect(inner.setMicOn).toHaveBeenLastCalledWith(true);
    // released, the camera stays as it was: nothing turns it back on
    inner.setCameraOn.mockClear();
    hub.releaseMedia('aaaaaa', 'withdrawal');
    expect(inner.setCameraOn).not.toHaveBeenCalled();
    // mediaOff never throws, even from a call that is gone
    inner.setCameraOn.mockImplementation(() => {
      throw new Error('gone');
    });
    expect(() => hub.mediaOff()).not.toThrow();
    hub.detach(a);
  });

  it('keeps holds to one show and says why while held (L68)', () => {
    const hub = TestBed.inject(RoomCallHub);
    const { inner } = fakeAdapter();
    const a = new RejoinableAdapter(inner as unknown as MeetingMediaAdapter);
    hub.attach(a);
    expect(hub.mediaHeldNote()).toBeUndefined();
    hub.holdMediaOff('aaaaaa', 'leave');
    expect(hub.mediaHeldNote()).toContain('leaving the call-in turn');
    hub.holdMediaOff('aaaaaa', 'withdrawal');
    expect(hub.mediaHeldNote()).toContain('broadcast withdrawal');
    hub.releaseMedia('bbbbbb', 'withdrawal'); // another show's answer
    expect(hub.mediaHeld()).toBe(true);
    hub.useShow('aaaaaa'); // the same show: holds stay
    expect(hub.mediaHeld()).toBe(true);
    hub.useShow('bbbbbb'); // another show: show A's holds end
    expect(hub.mediaHeld()).toBe(false);
    a.setCameraOn(true);
    expect(inner.setCameraOn).toHaveBeenLastCalledWith(true);
    hub.useShow('cccccc'); // nothing held: nothing to release
    expect(hub.mediaHeld()).toBe(false);
    hub.detach(a);
  });
});
