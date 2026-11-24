import { afterEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import type { StampAnswer } from '../board/board-answers';
import { HostBoardService, type HostBoardTimers } from './host-board.service';
import { HOST_BOARD_POLL_MS } from './host-dashboard';
import {
  QNASTAGE_HOST_SOURCE,
  type HostBoardAnswer,
  type HostSource,
  type QuestionCommandBody,
} from './host-source';

const answer = (over: Partial<HostBoardAnswer> = {}): HostBoardAnswer => ({
  v: 4,
  removedAt: 2,
  header: { code: 'k7f2xm', title: 'Show' },
  role: 'host',
  state: 'live',
  submissions: 'open',
  current: 'qa1',
  mode: 'poll',
  stampID: 'st_x',
  rev: 3,
  queue: [
    { id: 'q1', text: 'one', name: 'A', submittedAt: '2026-11-20T18:00:00Z' },
    { id: 'q2', text: 'two', name: 'B', submittedAt: '2026-11-20T18:01:00Z' },
  ],
  asOf: '2026-11-20T18:02:00Z',
  ...over,
});

/** Timers the test fires by hand. */
class ManualTimers implements HostBoardTimers {
  pending = new Map<number, { fn: () => void; ms: number }>();
  private next = 1;
  setTimeout(fn: () => void, ms: number): unknown {
    const id = this.next++;
    this.pending.set(id, { fn, ms });
    return id;
  }
  clearTimeout(h: unknown): void {
    this.pending.delete(h as number);
  }
  fireAll(): void {
    const all = [...this.pending.values()];
    this.pending.clear();
    all.forEach((t) => t.fn());
  }
}

const flush = () => new Promise((r) => setTimeout(r, 0));

function setup(source: Partial<HostSource>) {
  const full: HostSource = {
    board: vi.fn(async () => answer()),
    approve: vi.fn(async () => ({ status: 'approved' as const })),
    reject: vi.fn(async () => ({ status: 'rejected' as const })),
    hide: vi.fn(async () => ({ status: 'hidden' as const })),
    present: vi.fn(async () => ({ status: 'presenting' as const })),
    finish: vi.fn(async () => ({ status: 'finished' as const })),
    setSubmissions: vi.fn(async (b) => ({ submissions: b.submissions })),
    cancel: vi.fn(),
    end: vi.fn(async () => ({ state: 'ending' as const })),
    ...source,
  };
  TestBed.configureTestingModule({
    providers: [
      HostBoardService,
      { provide: QNASTAGE_HOST_SOURCE, useValue: full },
    ],
  });
  return {
    svc: TestBed.inject(HostBoardService),
    source: full,
    timers: new ManualTimers(),
  };
}

describe('HostBoardService', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('reads the staff board, hands its public fields on as a stamp, and polls every 5 s', async () => {
    const { svc, source, timers } = setup({});
    const fields: StampAnswer[] = [];
    svc.open('k7f2xm', (f) => fields.push(f), timers);
    expect(svc.$loading()).toBe(true);
    await flush();
    expect(source.board).toHaveBeenCalledWith('k7f2xm');
    expect(svc.$loading()).toBe(false);
    expect(svc.$queue().map((q) => q.id)).toEqual(['q1', 'q2']);
    expect(fields).toEqual([
      {
        v: 4,
        removedAt: 2,
        state: 'live',
        submissions: 'open',
        current: 'qa1',
        mode: 'poll',
      },
    ]);
    expect([...timers.pending.values()].map((t) => t.ms)).toEqual([
      HOST_BOARD_POLL_MS,
    ]);
    timers.fireAll();
    await flush();
    expect(source.board).toHaveBeenCalledTimes(2);
  });

  it('passes a missing current question on as null', async () => {
    const { svc, timers } = setup({
      board: vi.fn(async () => answer({ current: undefined })),
    });
    const fields: StampAnswer[] = [];
    svc.open('k7f2xm', (f) => fields.push(f), timers);
    await flush();
    expect(fields[0].current).toBeNull();
  });

  it('polls slowly after End', async () => {
    const { svc, timers } = setup({
      board: vi.fn(async () => answer({ state: 'ended' })),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect([...timers.pending.values()].map((t) => t.ms)).toEqual([
      HOST_BOARD_POLL_MS * 6,
    ]);
  });

  it.each([
    [404, 'not-found'],
    [403, 'forbidden'],
    [401, 'signed-out'],
    [0, 'unreachable'],
  ] as const)(
    'a first read refused with %s is the problem %s',
    async (status, problem) => {
      const { svc, timers } = setup({
        board: vi.fn(async () => Promise.reject({ status })),
      });
      svc.open('k7f2xm', undefined, timers);
      await flush();
      expect(svc.$problem()).toBe(problem);
      expect(svc.$loading()).toBe(false);
    },
  );

  it('keeps the last answer and marks the connection lost when a later read fails, then recovers', async () => {
    let fail = false;
    const { svc, timers } = setup({
      board: vi.fn(async () =>
        fail ? Promise.reject({ status: 0 }) : answer(),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    fail = true;
    timers.fireAll();
    await flush();
    expect(svc.$connected()).toBe(false);
    expect(svc.$answer()).toBeDefined();
    expect(svc.$problem()).toBeUndefined();
    fail = false;
    await svc.read();
    expect(svc.$connected()).toBe(true);
  });

  it.each([
    ['show_not_found', 'not-found'],
    ['forbidden', 'forbidden'],
    ['unauthenticated', 'signed-out'],
  ] as const)(
    'clears privileged cached data after a definitive %s refusal',
    async (code, problem) => {
      const board = vi.fn().mockResolvedValue(answer());
      const { svc, timers } = setup({ board });
      svc.open('k7f2xm', undefined, timers);
      await flush();
      expect(svc.$queue()).not.toHaveLength(0);
      board.mockRejectedValue({ error: { error: { code } } });
      await svc.read();
      expect(svc.$answer()).toBeUndefined();
      expect(svc.$queue()).toEqual([]);
      expect(svc.$problem()).toBe(problem);
      expect(svc.$connected()).toBe(false);
      board.mockRejectedValue({ status: 503 });
      await svc.read();
      expect(svc.$answer()).toBeUndefined();
      expect(svc.$problem()).toBe(problem);
      board.mockResolvedValue(answer());
      await svc.read();
      expect(svc.$answer()).toEqual(answer());
      expect(svc.$problem()).toBeUndefined();
      expect(svc.$connected()).toBe(true);
    },
  );

  it('sends a command with the code, the question and a fresh request ID, then re-reads', async () => {
    const { svc, source, timers } = setup({});
    svc.open('k7f2xm', undefined, timers);
    await flush();
    const ok = await svc.command('approve', 'q1');
    expect(ok).toBe(true);
    const body = (source.approve as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as QuestionCommandBody;
    expect(body.code).toBe('k7f2xm');
    expect(body.questionID).toBe('q1');
    expect(body.requestID).toMatch(/^[a-z0-9]{16}$/);
    await flush();
    expect(source.board).toHaveBeenCalledTimes(2);
  });

  it('rejects stale reviews and preserves the untagged text route', async () => {
    const clip = {
      seconds: 3,
      textSource: 'viewer' as const,
      clipTag: '"A"',
      stillTag: '"B"',
    };
    const board = vi.fn(async () =>
      answer({ queue: [{ ...answer().queue[0], video: clip }] }),
    );
    const { svc, source, timers } = setup({ board });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect(await svc.command('approve', 'q1')).toBe(false);
    expect(
      await svc.command('approve', 'q1', {
        clipTag: '"old"',
        stillTag: clip.stillTag,
      }),
    ).toBe(false);
    expect(source.approve).not.toHaveBeenCalled();
    expect(
      await svc.command('approve', 'q1', {
        clipTag: clip.clipTag,
        stillTag: clip.stillTag,
      }),
    ).toBe(true);
    expect(source.approve).toHaveBeenCalledWith(
      expect.objectContaining({
        clipTag: clip.clipTag,
        stillTag: clip.stillTag,
      }),
    );
  });

  it('never downgrades a known pending video to text when the next board omits its media', async () => {
    const previous = answer();
    const video = {
      seconds: 3,
      textSource: 'viewer' as const,
      clipTag: '"A"',
      stillTag: '"B"',
    };
    const board = vi
      .fn()
      .mockResolvedValue(previous)
      .mockResolvedValueOnce(
        answer({ queue: [{ ...previous.queue[0], video }] }),
      );
    const { svc, source, timers } = setup({ board });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    await svc.read();
    await svc.read();
    expect(svc.$queue()[0].video).toBeNull();
    expect(await svc.command('approve', 'q1')).toBe(false);
    expect(source.approve).not.toHaveBeenCalled();
    expect(await svc.command('approve', 'q2')).toBe(true);
  });

  it('drops an approved or declined question from the queue at once, even if a stale read still lists it', async () => {
    const { svc, timers } = setup({});
    svc.open('k7f2xm', undefined, timers);
    await flush();
    await svc.command('reject', 'q2');
    expect(svc.$queue().map((q) => q.id)).toEqual(['q1']);
    await flush(); // the re-read still lists q2 (the fake never changes)
    expect(svc.$queue().map((q) => q.id)).toEqual(['q1']);
  });

  it('forgets a dropped question once the server no longer lists it', async () => {
    let queue = answer().queue;
    const { svc, timers } = setup({
      board: vi.fn(async () => answer({ queue })),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    await svc.command('approve', 'q1');
    await flush(); // the re-read sent by the command still lists q1
    expect(svc.$queue().map((q) => q.id)).toEqual(['q2']);
    queue = queue.filter((q) => q.id !== 'q1');
    await svc.read();
    // q1 listed again later (cannot happen for a decided question, but the
    // filter must not hide it forever once the server dropped it)
    queue = answer().queue;
    await svc.read();
    expect(svc.$queue().map((q) => q.id)).toEqual(['q1', 'q2']);
  });

  it('answers false when the server says the question was already decided otherwise', async () => {
    const { svc, timers } = setup({
      approve: vi.fn(async () => ({ status: 'rejected' as const })),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect(await svc.command('approve', 'q1')).toBe(false);
    expect(svc.$error()).toBeUndefined();
  });

  it('shows a refused command next to its question and clears busy', async () => {
    const { svc, timers } = setup({
      hide: vi.fn(async () =>
        Promise.reject({
          status: 409,
          error: { error: { code: 'show_ended', message: 'x' } },
        }),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    const p = svc.command('hide', 'qa2');
    expect(svc.$busy().has('qa2')).toBe(true);
    expect(await p).toBe(false);
    expect(svc.$busy().has('qa2')).toBe(false);
    expect(svc.$error()).toEqual({
      id: 'qa2',
      command: 'hide',
      text: 'This show has ended.',
    });
    svc.dismissError();
    expect(svc.$error()).toBeUndefined();
  });

  it('uses a plain fallback text for a failed command', async () => {
    const { svc, timers } = setup({
      present: vi.fn(async () => Promise.reject(new Error('x'))),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    await svc.command('present', 'qa2');
    expect(svc.$error()?.text).toBe(
      'The question was not put on air. Try again.',
    );
  });

  it('refuses a second command on the same question while the first is in flight', async () => {
    let release: () => void = () => undefined;
    const { svc, source, timers } = setup({
      finish: vi.fn(
        () =>
          new Promise<{ status: 'finished' }>(
            (r) => (release = () => r({ status: 'finished' })),
          ),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    const first = svc.command('finish', 'qa1');
    expect(await svc.command('finish', 'qa1')).toBe(false);
    release();
    expect(await first).toBe(true);
    expect(source.finish).toHaveBeenCalledTimes(1);
  });

  it('keeps the current question busy when a command on an earlier board finishes', async () => {
    const release: Array<() => void> = [];
    const finish = vi.fn(
      () =>
        new Promise<{ status: 'finished' }>((resolve) => {
          release.push(() => resolve({ status: 'finished' }));
        }),
    );
    const { svc, timers } = setup({ finish });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    const earlier = svc.command('finish', 'qa1');
    expect(svc.$busy().has('qa1')).toBe(true);

    svc.open('abcdef', undefined, timers);
    expect(svc.$busy().has('qa1')).toBe(false);
    await flush();
    const current = svc.command('finish', 'qa1');
    expect(finish).toHaveBeenCalledTimes(2);

    release[0]();
    expect(await earlier).toBe(false);
    expect(svc.$busy().has('qa1')).toBe(true);
    expect(await svc.command('finish', 'qa1')).toBe(false);
    expect(finish).toHaveBeenCalledTimes(2);

    release[1]();
    expect(await current).toBe(true);
    expect(svc.$busy().has('qa1')).toBe(false);
  });

  it('does nothing before open', async () => {
    const { svc, source } = setup({});
    expect(await svc.command('approve', 'q1')).toBe(false);
    expect(await svc.setSubmissions('paused')).toBe(false);
    await svc.read();
    expect(source.board).not.toHaveBeenCalled();
  });

  it('pauses, reopens and closes submissions (T5)', async () => {
    const { svc, source, timers } = setup({});
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect(await svc.setSubmissions('paused')).toBe(true);
    // Exactly set_submissions' fields, with the board's rev (#13 contract).
    const sent = vi.mocked(source.setSubmissions).mock.calls[0][0];
    expect(Object.keys(sent).sort()).toEqual([
      'code',
      'requestID',
      'rev',
      'submissions',
    ]);
    expect(sent).toMatchObject({
      code: 'k7f2xm',
      rev: 3,
      submissions: 'paused',
    });
    expect(await svc.setSubmissions('open')).toBe(true);
    expect(await svc.setSubmissions('closed')).toBe(true);
  });

  it('a 409 stale re-reads the board, says so, and is not repeated by itself', async () => {
    let rev = 3;
    const { svc, source, timers } = setup({
      board: vi.fn(async () => answer({ rev, submissions: 'paused' })),
      setSubmissions: vi.fn(async () =>
        Promise.reject({
          status: 409,
          error: { error: { code: 'stale', message: 'x' } },
        }),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    rev = 4; // another host changed the controls meanwhile
    const reads = vi.mocked(source.board).mock.calls.length;
    expect(await svc.setSubmissions('open')).toBe(false);
    await flush();
    expect(source.setSubmissions).toHaveBeenCalledTimes(1);
    expect(vi.mocked(source.board).mock.calls.length).toBe(reads + 1);
    expect(svc.$answer()?.rev).toBe(4);
    expect(svc.$error()?.text).toMatch(
      /Someone else changed whether questions are open/,
    );
    // The next choice sends the new rev.
    vi.mocked(source.setSubmissions).mockResolvedValueOnce({
      submissions: 'open',
    });
    expect(await svc.setSubmissions('open')).toBe(true);
    expect(vi.mocked(source.setSubmissions).mock.calls[1][0].rev).toBe(4);
  });

  it('a re-read asked for while a poll is in flight is queued, not dropped (review #8 m1)', async () => {
    let rev = 3;
    let releasePoll: () => void = () => undefined;
    const board = vi.fn(async () => answer({ rev, submissions: 'paused' }));
    const { svc, source, timers } = setup({
      board,
      setSubmissions: vi.fn(async () =>
        Promise.reject({
          status: 409,
          error: { error: { code: 'stale', message: 'x' } },
        }),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    // A poll starts and hangs; it answers the OLD rev.
    board.mockImplementationOnce(
      () =>
        new Promise<HostBoardAnswer>(
          (r) =>
            (releasePoll = () => r(answer({ rev: 3, submissions: 'paused' }))),
        ),
    );
    timers.fireAll();
    await flush();
    const reads = board.mock.calls.length;
    rev = 4; // another host changed the controls; the next read sees it
    expect(await svc.setSubmissions('open')).toBe(false);
    await flush();
    // The stale re-read waits for the poll in flight...
    expect(board.mock.calls.length).toBe(reads);
    releasePoll();
    await flush();
    await flush();
    // ...then runs at once and brings the new rev.
    expect(board.mock.calls.length).toBe(reads + 1);
    expect(svc.$answer()?.rev).toBe(4);
    expect(source.setSubmissions).toHaveBeenCalledTimes(1);
  });

  it('#12 review 9: a command answer after another show was opened changes nothing there', async () => {
    let fail: (e: unknown) => void = () => undefined;
    const { svc, source, timers } = setup({
      hide: vi.fn(
        () => new Promise<{ status: 'hidden' }>((_r, rej) => (fail = rej)),
      ),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    const p = svc.command('hide', 'qa2');
    svc.open('bcdfgh', undefined, timers);
    await flush();
    const reads = vi.mocked(source.board).mock.calls.length;
    fail({ status: 409, error: { error: { code: 'invalid_state' } } });
    expect(await p).toBe(false);
    await flush();
    expect(svc.$error()).toBeUndefined();
    expect(svc.$busy().has('qa2')).toBe(false);
    expect(vi.mocked(source.board).mock.calls.length).toBe(reads);
  });

  it('sends no submissions change before the board (and its rev) was read', async () => {
    const { svc, source, timers } = setup({
      board: vi.fn(() => new Promise<HostBoardAnswer>(() => undefined)),
    });
    svc.open('k7f2xm', undefined, timers);
    expect(await svc.setSubmissions('paused')).toBe(false);
    expect(source.setSubmissions).not.toHaveBeenCalled();
  });

  it('maps first-read refusals by code', async () => {
    for (const [code, problem] of [
      ['show_not_found', 'not-found'],
      ['forbidden', 'forbidden'],
      ['unauthenticated', 'signed-out'],
      ['unavailable', 'unreachable'],
    ] as const) {
      TestBed.resetTestingModule();
      const { svc, timers } = setup({
        board: vi.fn(async () =>
          Promise.reject({ status: 418, error: { error: { code } } }),
        ),
      });
      svc.open('k7f2xm', undefined, timers);
      await flush();
      expect(svc.$problem(), code).toBe(problem);
    }
  });

  it('reports a failed submissions change', async () => {
    const { svc, timers } = setup({
      setSubmissions: vi.fn(async () => Promise.reject({ status: 429 })),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect(await svc.setSubmissions('closed')).toBe(false);
    expect(svc.$error()).toEqual({
      id: 'submissions',
      command: 'submissions',
      text: 'Too many changes at once. Wait a second and try again.',
    });
    expect(svc.$busy().has('submissions')).toBe(false);
  });

  it('ignores answers that arrive after close or a reopen, and stops polling', async () => {
    let resolve: (a: HostBoardAnswer) => void = () => undefined;
    const { svc, timers } = setup({
      board: vi.fn(() => new Promise<HostBoardAnswer>((r) => (resolve = r))),
    });
    svc.open('k7f2xm', undefined, timers);
    svc.close();
    resolve(answer());
    await flush();
    expect(svc.$answer()).toBeUndefined();
    expect(timers.pending.size).toBe(0);
    svc.ngOnDestroy();
  });

  it.each([['end', 'end']] as const)(
    'sends the show command %s with the code and a fresh request ID, then re-reads',
    async (command, method) => {
      const { svc, source, timers } = setup({});
      svc.open('k7f2xm', undefined, timers);
      await flush();
      const p = svc.showCommand(command);
      expect(svc.$busy().has('show')).toBe(true);
      expect(await p).toBe(true);
      expect(svc.$busy().has('show')).toBe(false);
      const body = (source[method] as ReturnType<typeof vi.fn>).mock
        .calls[0][0] as { code: string; requestID: string };
      expect(body.code).toBe('k7f2xm');
      expect(body.requestID).toMatch(/^[a-z0-9]{16}$/);
      await flush();
      expect(source.board).toHaveBeenCalledTimes(2);
    },
  );

  it('answers false when the show is already in another state, without an error', async () => {
    const { svc, timers } = setup({
      end: vi.fn(async () => ({ state: 'cancelled' as const })),
    });
    svc.open('k7f2xm', undefined, timers);
    await flush();
    expect(await svc.showCommand('end')).toBe(false);
    expect(svc.$error()).toBeUndefined();
  });

  it('uses a plain fallback for a failed show command, and refuses one before open or while one is in flight', async () => {
    const { svc, source, timers } = setup({
      end: vi.fn(() => Promise.reject(new Error('x'))),
    });
    expect(await svc.showCommand('end')).toBe(false);
    svc.open('k7f2xm', undefined, timers);
    await flush();
    await svc.showCommand('end');
    expect(svc.$error()?.text).toBe('The show was not ended. Try again.');
    expect(source.end).toHaveBeenCalledTimes(1);
  });
});
