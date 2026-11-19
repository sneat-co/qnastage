import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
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
    await a.join({} as never);
    expect(a.joins()).toBe(1);
    expect(await a.rejoin()).toBe(true);
    expect(a.connection()).toEqual({
      status: 'failed',
      reason: 'entry-expired',
      retryable: true,
    });
    expect(inner.leave).toHaveBeenCalledOnce();
    await a.join({} as never); // the room's fresh entry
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
});
