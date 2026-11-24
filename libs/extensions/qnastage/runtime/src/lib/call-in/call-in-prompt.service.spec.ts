import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  QNASTAGE_CALL_IN_PROMPT_SOURCE,
  type CallInPromptAnswer,
  type CallInPromptSource,
} from './call-in-prompt-source';
import { CallInPromptService } from './call-in-prompt.service';

const serverTime = '2026-11-17T18:00:00Z';
const deadline = '2026-11-17T18:00:30Z';
const myPrompt = {
  questionID: 'q_caller',
  promptID: 'invitation-test',
  expiresAt: deadline,
  extended: false,
  expired: false,
};
const answer = (
  stageRev: number,
  prompt: CallInPromptAnswer['prompt'] = null,
): CallInPromptAnswer => ({ serverTime, stageRev, prompt });
const activeScope = { code: 'k7f2xm', current: () => true };
const eligible = () => true;
const refusal = (status: number, code: string) => ({
  status,
  error: { error: { code, message: 'Backend diagnostic never shown' } },
});

function controller(initial: CallInPromptAnswer = answer(0)) {
  const read = vi.fn<CallInPromptSource['read']>().mockResolvedValue(initial);
  const send = vi.fn<CallInPromptSource['send']>();
  TestBed.configureTestingModule({
    providers: [
      CallInPromptService,
      { provide: QNASTAGE_CALL_IN_PROMPT_SOURCE, useValue: { read, send } },
    ],
  });
  const service = TestBed.inject(CallInPromptService);
  return { service, read, send };
}

async function settle() {
  await vi.advanceTimersByTimeAsync(0);
}

describe('call-in invitation lifecycle', () => {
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

  it('allows an explicit zero revision only after a valid read and respects a safe-null conflict', async () => {
    const { service, read, send } = controller();
    read.mockRejectedValueOnce(refusal(503, 'unavailable'));
    service.open(activeScope, 'host');
    await settle();
    expect(service.$problem()).toContain('not available');
    await service.invite(myPrompt.questionID, eligible);
    expect(send).not.toHaveBeenCalled();

    await service.refresh();
    expect(service.$prompt()).toBeNull();
    send.mockRejectedValueOnce(refusal(409, 'invalid_state'));
    await service.invite(myPrompt.questionID, eligible);
    expect(send).toHaveBeenCalledExactlyOnceWith(
      'host',
      {
        code: activeScope.code,
        questionID: myPrompt.questionID,
        promptID: expect.any(String),
        rev: 0,
      },
      expect.any(AbortSignal),
    );
    expect(service.$problem()).toContain('not possible right now');
    expect(service.$retry()).toBeUndefined();

    read.mockResolvedValue(answer(2));
    await vi.advanceTimersByTimeAsync(5000);
    expect(send).toHaveBeenCalledTimes(1);
    send.mockImplementationOnce(async (_audience, body) =>
      answer(3, { ...myPrompt, promptID: body.promptID }),
    );
    await service.invite(myPrompt.questionID, eligible);
    expect(send.mock.calls[1][1]).toMatchObject({ rev: 2 });
    expect(send.mock.calls[1][1].promptID).not.toBe(
      send.mock.calls[0][1].promptID,
    );
    expect(service.$prompt()?.promptID).toBe(send.mock.calls[1][1].promptID);
  });

  it('reuses the original full request only after an explicit retry and fresh read at the same revision', async () => {
    const { service, read, send } = controller(answer(4));
    service.open(activeScope, 'host');
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.invite(myPrompt.questionID, eligible);
    expect(service.$retry()?.rev).toBe(4);
    await vi.advanceTimersByTimeAsync(5000);
    expect(send).toHaveBeenCalledTimes(1);
    send.mockImplementationOnce(async (_audience, body) =>
      answer(5, { ...myPrompt, promptID: body.promptID }),
    );
    await service.invite(myPrompt.questionID, eligible);
    expect(read).toHaveBeenCalledTimes(3);
    expect(send.mock.calls[1][1]).toStrictEqual(send.mock.calls[0][1]);
    expect(read.mock.invocationCallOrder[2]).toBeLessThan(
      send.mock.invocationCallOrder[1],
    );
  });

  it('does not promote an old retry when authoritative safe-null revision advances', async () => {
    const { service, read, send } = controller(answer(4));
    service.open(activeScope, 'host');
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.invite(myPrompt.questionID, eligible);
    await service.refresh();
    read.mockResolvedValueOnce(answer(5));
    await service.invite(myPrompt.questionID, eligible);
    expect(send).toHaveBeenCalledTimes(1);
    expect(service.$retry()).toBeUndefined();
    send.mockImplementationOnce(async (_audience, body) =>
      answer(6, { ...myPrompt, promptID: body.promptID }),
    );
    await service.invite(myPrompt.questionID, eligible);
    expect(send.mock.calls[1][1]).toMatchObject({ rev: 5 });
    expect(send.mock.calls[1][1].promptID).not.toBe(
      send.mock.calls[0][1].promptID,
    );
  });

  it('reconciles an authoritative matching host invitation without replaying a lost answer', async () => {
    const { service, read, send } = controller(answer(2));
    service.open(activeScope, 'host');
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.invite(myPrompt.questionID, eligible);
    read.mockResolvedValueOnce(
      answer(3, { ...myPrompt, promptID: send.mock.calls[0][1].promptID }),
    );
    await service.refresh();
    expect(service.$retry()).toBeUndefined();
    await service.invite(myPrompt.questionID, eligible);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('preserves an already committed invitation when the host discards a retry', async () => {
    const { service, read, send } = controller(answer(2));
    service.open(activeScope, 'host');
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.invite(myPrompt.questionID, eligible);
    const committed = { ...myPrompt, promptID: send.mock.calls[0][1].promptID };
    read.mockResolvedValueOnce(answer(3, committed));
    await service.discardHostRetry();
    expect(service.$retry()).toBeUndefined();
    expect(service.$prompt()).toStrictEqual(committed);
    expect(service.canInvite('other-question')).toBe(false);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('does not discard when visibility changes before its readback', async () => {
    const { service, read, send } = controller(answer(2));
    service.open(activeScope, 'host');
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.invite(myPrompt.questionID, eligible);
    let resolve!: (value: CallInPromptAnswer) => void;
    read.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    const discarded = service.discardHostRetry();
    const privateRead = read.mock.lastCall?.[2];
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));
    expect(privateRead?.aborted).toBe(true);
    resolve(answer(2));
    await discarded;
    expect(service.$retry()?.promptID).toBe(send.mock.calls[0][1].promptID);
    expect(service.canInvite('other-question')).toBe(false);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('keeps equality open for one extension and uses the exact returned new deadline', async () => {
    const initial = { ...answer(3, myPrompt), serverTime: deadline };
    const { service, send } = controller(initial);
    service.open(activeScope, 'caller', myPrompt.questionID);
    await settle();
    expect(service.$remaining()).toBe(0);
    expect(service.$canExtend()).toBe(true);
    send.mockResolvedValueOnce({
      ...answer(4, {
        ...myPrompt,
        expiresAt: '2026-11-17T18:01:00Z',
        extended: true,
      }),
      serverTime: deadline,
    });
    await service.extend();
    expect(service.$remaining()).toBe(30);
    expect(service.$canExtend()).toBe(false);
    await service.extend();
    expect(send).toHaveBeenCalledExactlyOnceWith(
      'caller',
      {
        code: activeScope.code,
        promptID: myPrompt.promptID,
        questionID: myPrompt.questionID,
        rev: 3,
      },
      expect.any(AbortSignal),
    );
  });

  it('prevents extension after the deadline even before the display tick', async () => {
    const { service, send } = controller({
      ...answer(3, myPrompt),
      serverTime: deadline,
    });
    service.open(activeScope, 'caller', myPrompt.questionID);
    await settle();
    await vi.advanceTimersByTimeAsync(1);
    await service.extend();
    expect(send).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(250);
    expect(service.$expired()).toBe(true);
  });

  it('reconciles a lost extension and removes controls after the later caller refusal', async () => {
    const { service, read, send } = controller(answer(4, myPrompt));
    service.open(activeScope, 'caller', myPrompt.questionID);
    await settle();
    send.mockRejectedValueOnce({ status: 0 });
    await service.extend();
    read.mockResolvedValueOnce(answer(5, { ...myPrompt, extended: true }));
    await service.refresh();
    expect(service.$retry()).toBeUndefined();
    expect(service.$canExtend()).toBe(false);
    read.mockRejectedValueOnce(refusal(403, 'forbidden'));
    await service.refresh();
    expect(service.$prompt()).toBeUndefined();
    expect(service.$problem()).toBe(
      'This call-in invitation is no longer available to you.',
    );
    expect(send).toHaveBeenCalledTimes(1);
  });

  it('rejects an unsafe revision and a caller response for a different question', async () => {
    const { service, read, send } = controller(
      answer(Number.MAX_SAFE_INTEGER + 1),
    );
    service.open(activeScope, 'host');
    await settle();
    expect(service.canInvite(myPrompt.questionID)).toBe(false);
    read.mockResolvedValueOnce(
      answer(2, { ...myPrompt, questionID: 'different-question' }),
    );
    service.open(activeScope, 'caller', myPrompt.questionID);
    await settle();
    expect(service.$prompt()).toBeUndefined();
    expect(service.$canExtend()).toBe(false);
    expect(send).not.toHaveBeenCalled();
  });

  it('pauses private polling while hidden and ignores a positive read after rekey', async () => {
    const { service, read, send } = controller();
    let resolve!: (value: CallInPromptAnswer) => void;
    read.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    service.open(activeScope, 'caller', myPrompt.questionID);
    const oldSignal = read.mock.calls[0][2];
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));
    expect(oldSignal.aborted).toBe(true);
    await vi.advanceTimersByTimeAsync(15000);
    expect(read).toHaveBeenCalledTimes(1);
    const secondScope = { ...activeScope, code: 'new123' };
    service.open(secondScope, 'caller', 'new-question');
    resolve(answer(1, myPrompt));
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(read).toHaveBeenLastCalledWith(
      'caller',
      secondScope.code,
      expect.any(AbortSignal),
    );
    expect(service.$prompt()).toBeNull();
    expect(send).not.toHaveBeenCalled();
  });
});
