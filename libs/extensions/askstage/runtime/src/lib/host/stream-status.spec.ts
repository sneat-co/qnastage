import { TestBed } from '@angular/core/testing';
import { MEETING_MEDIA_ADAPTER_FACTORY } from '@sneat/extension-meetingus-ui';
import type {
  DailyApi,
  DailyCallPort,
} from '@sneat/extension-meetingus-ui/daily';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  LIVE_STREAMING_EVENTS,
  LiveStreamStatus,
  STREAM_STATUS_TEXT,
  observedDailyLoad,
  provideObservedDailyRoomAdapter,
  streamStatusOf,
} from './stream-status';

afterEach(() => TestBed.resetTestingModule());

describe('streamStatusOf', () => {
  it('maps each live-streaming event to a fixed status', () => {
    expect(streamStatusOf('live-streaming-started', {})).toBe('live');
    expect(
      streamStatusOf('live-streaming-updated', { state: 'connected' }),
    ).toBe('live');
    expect(
      streamStatusOf('live-streaming-updated', { state: 'interrupted' }),
    ).toBe('interrupted');
    expect(streamStatusOf('live-streaming-updated', undefined)).toBe('live');
    expect(
      streamStatusOf('nonfatal-error', {
        type: 'live-streaming-warning',
        errorMsg: 'rtmp://x',
      }),
    ).toBe('warning');
    expect(
      streamStatusOf('nonfatal-error', { type: 'screen-share-error' }),
    ).toBeUndefined();
    expect(streamStatusOf('live-streaming-error', { errorMsg: 'x' })).toBe(
      'error',
    );
    expect(streamStatusOf('live-streaming-stopped', {})).toBe('stopped');
    expect(streamStatusOf('joined-meeting', {})).toBeUndefined();
  });

  it('never shows a provider message (it may name a destination)', () => {
    for (const text of Object.values(STREAM_STATUS_TEXT))
      expect(text).not.toMatch(/rtmp|key/i);
  });
});

function fakeCall() {
  const handlers = new Map<string, (e: unknown) => void>();
  const call = {
    on: vi.fn((event: string, h: (e: unknown) => void) => {
      handlers.set(event, h);
      return call;
    }),
  };
  return { call, handlers };
}

describe('LiveStreamStatus', () => {
  it('follows the call it observes', () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const { call, handlers } = fakeCall();
    status.observe(call as unknown as DailyCallPort);
    expect([...handlers.keys()]).toEqual([...LIVE_STREAMING_EVENTS]);
    handlers.get('live-streaming-started')?.({});
    expect(status.$status()?.kind).toBe('live');
    handlers.get('live-streaming-error')?.({ errorMsg: 'boom' });
    expect(status.$status()?.kind).toBe('error');
    expect(typeof status.$status()?.at).toBe('number');
  });

  it('summarises instances worst first, and starts empty after reset', () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const { call, handlers } = fakeCall();
    status.observe(call as unknown as DailyCallPort);
    handlers.get('live-streaming-started')?.({ instanceId: 'landscape' });
    handlers.get('live-streaming-started')?.({ instanceId: 'portrait' });
    // The 9:16 feed stops; landscape is still live.
    handlers.get('live-streaming-stopped')?.({ instanceId: 'portrait' });
    expect(status.$status()?.kind).toBe('live');
    // An error on one instance is not hidden by another's update.
    handlers.get('live-streaming-error')?.({ instanceId: 'portrait' });
    handlers.get('live-streaming-updated')?.({
      instanceId: 'landscape',
      state: 'connected',
    });
    expect(status.$status()?.kind).toBe('error');
    status.reset();
    expect(status.$status()).toBeUndefined();
  });

  it('keeps one destination interrupted while its sibling reports connected', () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const { call, handlers } = fakeCall();
    status.observe(call as unknown as DailyCallPort);
    handlers.get('live-streaming-started')?.({ instanceId: 'a' });
    handlers.get('live-streaming-updated')?.({
      instanceId: 'a',
      endpoint: { endpoint: 'yt' },
      state: 'interrupted',
    });
    handlers.get('live-streaming-updated')?.({
      instanceId: 'a',
      endpoint: { endpoint: 'tw' },
      state: 'connected',
    });
    expect(status.$status()?.kind).toBe('interrupted');
    // The instance restarting replaces its destinations.
    handlers.get('live-streaming-started')?.({ instanceId: 'a' });
    expect(status.$status()?.kind).toBe('live');
  });

  it('forgets a failed instance when a retry starts under a new ID, and starts empty for a new call', () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const first = fakeCall();
    status.observe(first.call as unknown as DailyCallPort);
    first.handlers.get('live-streaming-error')?.({ instanceId: 'old' });
    expect(status.$status()?.kind).toBe('error');
    first.handlers.get('live-streaming-started')?.({ instanceId: 'new' });
    expect(status.$status()?.kind).toBe('live');
    first.handlers.get('live-streaming-error')?.({ instanceId: 'new' });
    const second = fakeCall();
    status.observe(second.call as unknown as DailyCallPort);
    expect(status.$status()).toBeUndefined();
  });

  it('clears a warning sent without an instance when the stream stops or restarts', () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const { call, handlers } = fakeCall();
    status.observe(call as unknown as DailyCallPort);
    handlers.get('live-streaming-started')?.({ instanceId: 'landscape' });
    handlers.get('nonfatal-error')?.({ type: 'live-streaming-warning' });
    expect(status.$status()?.kind).toBe('warning');
    handlers.get('live-streaming-stopped')?.({ instanceId: 'landscape' });
    expect(status.$status()?.kind).toBe('stopped');
    handlers.get('nonfatal-error')?.({
      type: 'live-streaming-warning',
      instanceId: 'landscape',
    });
    handlers.get('live-streaming-started')?.({ instanceId: 'landscape-2' });
    expect(status.$status()?.kind).toBe('live');
  });

  it('observes every call the wrapped daily-js creates', async () => {
    TestBed.configureTestingModule({ providers: [LiveStreamStatus] });
    const status = TestBed.inject(LiveStreamStatus);
    const { call, handlers } = fakeCall();
    const daily = {
      createCallObject: vi.fn(() => call),
      supportedBrowser: () => ({ supported: true }),
      getCallInstance: () => 'instance',
    } as unknown as DailyApi;
    const api = await observedDailyLoad(status, async () => daily)();
    expect(api.supportedBrowser()).toEqual({ supported: true });
    expect(api.getCallInstance()).toBe('instance');
    expect(api.createCallObject({})).toBe(call);
    handlers.get('nonfatal-error')?.({ type: 'live-streaming-warning' });
    expect(status.$status()?.kind).toBe('warning');
  });

  it('provides the room adapter factory, observing only where a Studio page provides the status', () => {
    TestBed.configureTestingModule({
      providers: [provideObservedDailyRoomAdapter()],
    });
    expect(TestBed.inject(LiveStreamStatus, null)).toBeNull();
    const factory = TestBed.inject(
      MEETING_MEDIA_ADAPTER_FACTORY,
    ) as unknown as () => unknown;
    expect(typeof factory).toBe('function');
    expect(factory()).toBeTruthy();
  });
});
