import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import type { MeetingMediaAdapter } from '@sneat/extension-meetingus-ui';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RejoinableAdapter, RoomCallHub } from '../captions/room-call';
import { AudienceBroadcastConsentService } from './audience-broadcast-consent.service';
import {
  AMASTAGE_BROADCAST_CONSENT_SOURCE,
  type BroadcastConsentSource,
} from './broadcast-consent-source';
import {
  AMASTAGE_CALL_IN_TURN_SOURCE,
  type CallInTurnAnswer,
  type CallInTurnSource,
} from './call-in-turn-source';
import { CallInTurnService } from './call-in-turn.service';

const scope = { code: 'k7f2xm', current: () => true };
type Device = 'camera' | 'mic';

/** A call object whose camera or microphone throws (a dead Daily call). */
function throwingRoom(hub: RoomCallHub, broken: Device) {
  const fail = () => {
    throw new Error('call object destroyed');
  };
  const inner = {
    connection: signal({ status: 'joined' }),
    participants: signal([]),
    cameraOn: signal(true),
    micOn: signal(true),
    devices: signal({ cameras: [], microphones: [], speakers: [] }),
    join: vi.fn(async () => undefined),
    leave: vi.fn(async () => undefined),
    destroy: vi.fn(),
    setCameraOn: vi.fn(broken === 'camera' ? fail : () => undefined),
    setMicOn: vi.fn(broken === 'mic' ? fail : () => undefined),
    selectDevice: vi.fn(),
  };
  hub.attach(new RejoinableAdapter(inner as unknown as MeetingMediaAdapter));
  return inner;
}

/** The device that did not throw was still turned off. */
function otherDeviceOff(
  inner: ReturnType<typeof throwingRoom>,
  broken: Device,
) {
  const other = broken === 'camera' ? inner.setMicOn : inner.setCameraOn;
  expect(other).toHaveBeenCalledWith(false);
}

beforeEach(() =>
  vi.spyOn(console, 'error').mockImplementation(() => undefined),
);
afterEach(() => {
  TestBed.resetTestingModule();
  vi.restoreAllMocks();
});

describe('a throwing call never blocks the request (L68)', () => {
  for (const broken of ['camera', 'mic'] as const) {
    it(`withdrawal: ${broken} throws, the other device goes off, the request is sent and the hold stays`, async () => {
      const read = vi
        .fn<BroadcastConsentSource['read']>()
        .mockResolvedValue({ consent: 'yes' });
      const withdraw = vi
        .fn<BroadcastConsentSource['withdraw']>()
        .mockRejectedValue({ status: 503 });
      TestBed.configureTestingModule({
        providers: [
          AudienceBroadcastConsentService,
          {
            provide: AMASTAGE_BROADCAST_CONSENT_SOURCE,
            useValue: { read, withdraw },
          },
        ],
      });
      const hub = TestBed.inject(RoomCallHub);
      const service = TestBed.inject(AudienceBroadcastConsentService);
      service.open(scope);
      await vi.waitFor(() => expect(service.$consent()).toBe('yes'));
      const inner = throwingRoom(hub, broken);
      await service.withdraw(scope, false, () => undefined);
      otherDeviceOff(inner, broken);
      expect(withdraw).toHaveBeenCalledOnce();
      expect(hub.mediaHeld()).toBe(true);
      expect(console.error).toHaveBeenCalled();
    });

    it(`leave: ${broken} throws, the other device goes off, the request is sent and the hold stays`, async () => {
      vi.useFakeTimers({
        toFake: [
          'setTimeout',
          'clearTimeout',
          'setInterval',
          'clearInterval',
          'performance',
        ],
      });
      vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
      const turn = {
        questionID: 'q_caller',
        promptID: 'invitation-test',
        endsAt: '2026-11-17T19:32:00Z',
        expired: false,
      };
      const answer: CallInTurnAnswer = {
        serverTime: '2026-11-17T19:30:00Z',
        stageRev: 2,
        turn,
      };
      const read = vi.fn<CallInTurnSource['read']>().mockResolvedValue(answer);
      const send = vi
        .fn<CallInTurnSource['send']>()
        .mockRejectedValue({ status: 0 });
      TestBed.configureTestingModule({
        providers: [
          CallInTurnService,
          { provide: AMASTAGE_CALL_IN_TURN_SOURCE, useValue: { read, send } },
        ],
      });
      const hub = TestBed.inject(RoomCallHub);
      const service = TestBed.inject(CallInTurnService);
      try {
        service.open(scope, 'caller', turn.questionID);
        await vi.advanceTimersByTimeAsync(0);
        const inner = throwingRoom(hub, broken);
        await service.end({
          code: scope.code,
          questionID: turn.questionID,
          promptID: turn.promptID,
          rev: 2,
        });
        otherDeviceOff(inner, broken);
        expect(send).toHaveBeenCalledOnce();
        expect(hub.mediaHeld()).toBe(true);
      } finally {
        service.close();
        vi.useRealTimers();
      }
    });
  }
});
