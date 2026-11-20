import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ASKSTAGE_CALL_IN_TURN_SOURCE,
  type CallInTurnAnswer,
  type CallInTurnSource,
} from './call-in-turn-source';
import { CallInTurnService } from './call-in-turn.service';
import { RoomCallHub } from '../captions/room-call';

const serverTime = '2026-11-17T19:30:00Z';
const activeTurn = {
  questionID: 'q_caller',
  promptID: 'invitation-test',
  endsAt: '2026-11-17T19:32:00Z',
  expired: false,
};
const activeScope = { code: 'k7f2xm', current: () => true };
const identity = {
  code: activeScope.code,
  questionID: activeTurn.questionID,
  promptID: activeTurn.promptID,
};
const answer = (
  stageRev: number,
  turn: CallInTurnAnswer['turn'] = null,
): CallInTurnAnswer => ({ serverTime, stageRev, turn });
const refusal = (status: number, code: string) => ({
  status,
  error: { error: { code, message: 'Private backend detail' } },
});

function controller(initial: CallInTurnAnswer) {
  const read = vi.fn<CallInTurnSource['read']>().mockResolvedValue(initial);
  const send = vi.fn<CallInTurnSource['send']>();
  const media = {
    mediaOff: vi.fn(),
    holdMediaOff: vi.fn(),
    releaseMedia: vi.fn(),
    useShow: vi.fn(),
  };
  TestBed.configureTestingModule({
    providers: [
      CallInTurnService,
      { provide: ASKSTAGE_CALL_IN_TURN_SOURCE, useValue: { read, send } },
      { provide: RoomCallHub, useValue: media },
    ],
  });
  return { service: TestBed.inject(CallInTurnService), read, send, media };
}

const settle = () => vi.advanceTimersByTimeAsync(0);

describe('private caller turn', () => {
  beforeEach(() => {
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
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('requires current own revision for Accept and reconciles a lost response without resending', async () => {
    const { service, read, send } = controller(answer(2));
    const body = { ...identity, rev: 2 };
    const currentPrompt = () => body;
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    expect(await service.accept({ ...body, rev: 1 }, currentPrompt)).toBe(
      false,
    );
    send.mockRejectedValueOnce({ status: 0 });
    await service.accept(body, currentPrompt);
    expect(service.$acceptPending()).toBe(true);
    expect(service.entryAllowed(body.questionID, body.promptID)).toBe(false);
    read.mockResolvedValueOnce(answer(3, activeTurn));
    await vi.advanceTimersByTimeAsync(5000);
    expect(service.$acceptPending()).toBe(false);
    expect(service.entryAllowed(body.questionID, body.promptID)).toBe(true);
    expect(send).toHaveBeenCalledExactlyOnceWith(
      'accept',
      body,
      expect.any(AbortSignal),
    );
  });

  it.each([
    ['a lost response', { status: 0 }],
    ['structured 503 unavailable', refusal(503, 'unavailable')],
  ])(
    'requires explicit retry with the original Accept body after %s',
    async (_failure, error) => {
      const { service, read, send } = controller(answer(2));
      const body = { ...identity, rev: 2 };
      service.open(activeScope, 'caller', activeTurn.questionID);
      await settle();
      send.mockRejectedValueOnce(error);
      await service.accept(body, () => body);
      await service.refresh();
      expect(service.$acceptPending()).toBe(true);
      expect(send).toHaveBeenCalledTimes(1);
      expect(
        await service.accept(body, () => ({
          ...body,
          promptID: 'replaced-invite',
        })),
      ).toBe(false);
      expect(send).toHaveBeenCalledTimes(1);
      send.mockResolvedValueOnce(answer(3, activeTurn));
      await service.accept(body, () => body);
      expect(
        read.mock.invocationCallOrder[read.mock.calls.length - 1],
      ).toBeLessThan(send.mock.invocationCallOrder[1]);
      expect(send.mock.calls[1][1]).toStrictEqual(send.mock.calls[0][1]);
    },
  );

  it('does not turn prior-caller cleanup into a new acceptance or infer an eligible turn', async () => {
    const { service, send } = controller(answer(2));
    const body = { ...identity, rev: 2 };
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    send.mockResolvedValueOnce({ ...answer(3), rolesCleanupPending: true });
    await service.accept(body, () => body);
    expect(service.$notice()).toContain('previous turn ended');
    expect(service.$turn()).toBeNull();
    expect(service.$endRequest()).toBeUndefined();
    expect(service.$cleanupPending()).toBe(false);
    expect(service.entryAllowed(body.questionID, body.promptID)).toBe(false);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('ends local entry at equality and only accepts a confirmed current snapshot', async () => {
    const { service, read, send } = controller({
      ...answer(5, { ...activeTurn, endsAt: '2026-11-17T19:30:01Z' }),
    });
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    expect(
      service.entryAllowed(activeTurn.questionID, activeTurn.promptID),
    ).toBe(true);
    await vi.advanceTimersByTimeAsync(1000);
    expect(service.$activeTurn()).toBeUndefined();
    expect(
      service.entryAllowed(activeTurn.questionID, activeTurn.promptID),
    ).toBe(false);
    expect(service.$endRequest()?.rev).toBe(5);
    read.mockResolvedValueOnce(
      answer(6, { ...activeTurn, questionID: 'foreign' }),
    );
    await service.refresh();
    expect(service.$endRequest()).toBeUndefined();
    expect(service.$turn()).toBeUndefined();
    expect(send).not.toHaveBeenCalled();
  });

  it('does not infer pending roles after a lost Stop and refuses stale rendered Stop identity', async () => {
    const { service, read, send } = controller(answer(2, activeTurn));
    service.open(activeScope, 'host');
    await settle();
    const old = { ...identity, rev: 2 };
    read.mockResolvedValueOnce(
      answer(3, { ...activeTurn, promptID: 'new-turn' }),
    );
    await service.refresh();
    expect(await service.end(old)).toBe(false);
    expect(send).not.toHaveBeenCalled();
    send.mockRejectedValueOnce({ status: 0 });
    await service.end({ ...old, promptID: 'new-turn', rev: 3 });
    read.mockResolvedValueOnce(answer(4));
    await vi.advanceTimersByTimeAsync(5000);
    expect(service.$cleanupPending()).toBe(false);
    expect(service.$endRequest()).toBeUndefined();
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('retains explicit cleanup evidence during a failed read and blocks retry after a new stage', async () => {
    const { service, read, send } = controller(answer(2, activeTurn));
    service.open(activeScope, 'host');
    await settle();
    send.mockResolvedValueOnce({ ...answer(3), rolesCleanupPending: true });
    await service.end({ ...identity, rev: 2 });
    read.mockRejectedValueOnce(refusal(503, 'unavailable'));
    expect(await service.end({ ...identity, rev: 3 })).toBe(false);
    expect(service.$cleanupPending()).toBe(true);
    expect(service.$turn()).toBeUndefined();
    read.mockResolvedValueOnce(answer(4));
    await service.refresh();
    expect(service.$cleanupPending()).toBe(false);
    expect(service.$notice()).toContain('could be confirmed');
    expect(await service.end({ ...identity, rev: 3 })).toBe(false);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('retains confirmed cleanup identity after a structured 503 and waits for explicit retry', async () => {
    const { service, read, send } = controller(answer(2, activeTurn));
    const cleanup = { ...identity, rev: 3 };
    service.open(activeScope, 'host');
    await settle();
    send.mockResolvedValueOnce({ ...answer(3), rolesCleanupPending: true });
    expect(await service.end({ ...identity, rev: 2 })).toBe(true);

    read.mockResolvedValue(answer(3));
    send.mockRejectedValueOnce(refusal(503, 'unavailable'));
    expect(await service.end(cleanup)).toBe(false);
    await service.refresh();
    expect(send).toHaveBeenCalledTimes(2);
    expect(service.$cleanupPending()).toBe(true);
    expect(service.$endRequest()).toStrictEqual(cleanup);

    send.mockResolvedValueOnce(answer(3));
    expect(await service.end(cleanup)).toBe(true);
    expect(send.mock.calls[2]).toEqual([
      'stop',
      cleanup,
      expect.any(AbortSignal),
    ]);
    expect(service.$cleanupPending()).toBe(false);
  });

  it('does not retain a late Accept across a hidden tab or a new question scope', async () => {
    const { service, send } = controller(answer(2));
    const body = { ...identity, rev: 2 };
    let resolve!: (value: CallInTurnAnswer) => void;
    send.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    const accepting = service.accept(body, () => body);
    const signal = send.mock.lastCall?.[2];
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));
    expect(signal?.aborted).toBe(true);
    service.open({ ...activeScope, code: 'new123' }, 'caller', 'new-question');
    resolve(answer(3, activeTurn));
    expect(await accepting).toBe(false);
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(service.$turn()).toBeNull();
    expect(service.$acceptPending()).toBe(false);
    expect(service.entryAllowed(body.questionID, body.promptID)).toBe(false);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('turns camera and microphone off before a Leave request and keeps them off when it fails (L68)', async () => {
    const { service, send, media } = controller(answer(2, activeTurn));
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    expect(await service.end({ ...identity, rev: 2 })).toBe(false);
    expect(media.holdMediaOff).toHaveBeenCalledWith('k7f2xm', 'leave');
    expect(media.holdMediaOff.mock.invocationCallOrder[0]).toBeLessThan(
      send.mock.invocationCallOrder[0],
    );
    expect(media.releaseMedia).not.toHaveBeenCalled();
    expect(service.$error()).toContain('Your camera and microphone stay off');
    await service.refresh();
    send.mockResolvedValueOnce(answer(3));
    expect(await service.end({ ...identity, rev: 2 })).toBe(true);
    expect(media.releaseMedia).toHaveBeenCalledWith('k7f2xm', 'leave');
  });

  it('a host Stop holds nothing: only a caller leaving holds camera and microphone off', async () => {
    const { service, send, media } = controller(answer(2, activeTurn));
    service.open(activeScope, 'host');
    await settle();
    send.mockResolvedValueOnce(answer(3));
    expect(await service.end({ ...identity, rev: 2 })).toBe(true);
    expect(media.holdMediaOff).not.toHaveBeenCalled();
    expect(media.mediaOff).not.toHaveBeenCalled();
  });

  it('turns camera and microphone off when the host ends the caller turn (L68)', async () => {
    const { service, read, media } = controller(answer(2, activeTurn));
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    expect(media.mediaOff).not.toHaveBeenCalled();
    read.mockResolvedValueOnce(answer(3));
    await service.refresh();
    expect(media.mediaOff).toHaveBeenCalledOnce();
    expect(media.releaseMedia).toHaveBeenCalledWith('k7f2xm', 'leave');
    read.mockResolvedValueOnce(answer(3));
    await service.refresh();
    expect(media.mediaOff).toHaveBeenCalledOnce(); // no turn before either
  });

  it('still turns camera and microphone off when a failed read came between (L68)', async () => {
    const { service, read, media } = controller(answer(2, activeTurn));
    service.open(activeScope, 'caller', activeTurn.questionID);
    await settle();
    read.mockRejectedValueOnce({ status: 0 });
    await service.refresh();
    read.mockResolvedValueOnce(answer(3));
    await service.refresh();
    expect(media.mediaOff).toHaveBeenCalledOnce();
  });
});
