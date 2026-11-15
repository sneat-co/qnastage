// Runs one show's staff board for the host and moderator dashboard: reads the
// staff answer (role, controls, the waiting queue) every 5 s and sends the
// T3–T5 commands, one at a time per question. Route-scoped: one instance per
// open dashboard. It stores nothing; everything is in memory.

import { computed, inject, Injectable, OnDestroy, signal } from '@angular/core';
import type { StampAnswer, Submissions } from '../board/board-answers';
import { errorCode } from '../api-errors';
import { newRequestID } from '../audience/question-form';
import {
  commandErrorText,
  HOST_BOARD_POLL_MS,
  isOver,
  type ShowCommand,
} from './host-dashboard';
import {
  ASKSTAGE_HOST_SOURCE,
  type HostBoardAnswer,
  type QuestionCommandAnswer,
  type QuestionCommandBody,
  type ShowCommandAnswer,
  type WaitingQuestion,
} from './host-source';

export type QuestionCommand =
  'approve' | 'reject' | 'hide' | 'present' | 'finish';

/** Why the dashboard cannot open at all (first read refused). */
export type HostBoardProblem =
  'not-found' | 'forbidden' | 'signed-out' | 'unreachable';

/** The last refused or failed command, shown next to the list it came from. */
export interface CommandError {
  readonly id: string;
  readonly command: QuestionCommand | 'submissions' | 'show';
  readonly text: string;
}

const SHOW_FAILED_TEXT: Record<ShowCommand | 'setDate', string> = {
  setDate: 'The date was not set. Try again.',
  publish: 'The show was not published. Try again.',
  start: 'The show was not started. Try again.',
  cancel: 'The show was not cancelled. Try again.',
  delete: 'The show was not deleted. Try again.',
  end: 'The show was not ended. Try again.',
};

const SHOW_STATE_AFTER: Record<
  Exclude<ShowCommand, 'delete'> | 'setDate',
  ShowCommandAnswer['state']
> = {
  setDate: 'planning',
  publish: 'scheduled',
  start: 'live',
  cancel: 'cancelled',
  end: 'ending',
};

const FAILED_TEXT: Record<QuestionCommand | 'submissions', string> = {
  approve: 'The question was not approved. Try again.',
  reject: 'The question was not declined. Try again.',
  hide: 'The question was not hidden. Try again.',
  present: 'The question was not put on air. Try again.',
  finish: 'The question was not marked answered. Try again.',
  submissions: 'Questions were not changed. Try again.',
};

export interface HostBoardTimers {
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

const browserTimers: HostBoardTimers = {
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
};

@Injectable()
export class HostBoardService implements OnDestroy {
  private readonly source = inject(ASKSTAGE_HOST_SOURCE);
  private code?: string;
  private timers: HostBoardTimers = browserTimers;
  private timer?: unknown;
  private reading = false;
  /** A read asked for while one was in flight (a re-read after `stale`): it follows at once. */
  private readAgain = false;
  private generation = 0;
  /** Called with the public fields of every staff answer (they are the stamp's, S5). */
  private onFields?: (s: StampAnswer) => void;

  readonly $answer = signal<HostBoardAnswer | undefined>(undefined);
  readonly $problem = signal<HostBoardProblem | undefined>(undefined);
  /** False while the latest read failed after a good one: buttons wait. */
  readonly $connected = signal(true);
  readonly $busy = signal<ReadonlySet<string>>(new Set());
  readonly $error = signal<CommandError | undefined>(undefined);
  /** Questions decided here, kept out of the queue until the next read confirms it. */
  private readonly $decided = signal<ReadonlySet<string>>(new Set());

  readonly $loading = computed(() => !this.$answer() && !this.$problem());
  readonly $queue = computed<readonly WaitingQuestion[]>(() => {
    const decided = this.$decided();
    return (this.$answer()?.queue ?? []).filter((q) => !decided.has(q.id));
  });

  open(
    code: string,
    onFields?: (s: StampAnswer) => void,
    timers: HostBoardTimers = browserTimers,
  ): void {
    this.close();
    this.code = code;
    this.onFields = onFields;
    this.timers = timers;
    this.generation++;
    void this.read();
  }

  close(): void {
    this.generation++;
    if (this.timer !== undefined) this.timers.clearTimeout(this.timer);
    this.timer = undefined;
    this.code = undefined;
    this.reading = false;
    this.readAgain = false;
  }

  ngOnDestroy(): void {
    this.close();
  }

  /** Reads the staff board now (also the "Retry now" button). */
  async read(): Promise<void> {
    const code = this.code;
    if (!code) return;
    if (this.reading) {
      // The read in flight may have started before the change that made a
      // command stale: read again when it returns (review #8 m1).
      this.readAgain = true;
      return;
    }
    const gen = this.generation;
    this.reading = true;
    if (this.timer !== undefined) this.timers.clearTimeout(this.timer);
    this.timer = undefined;
    try {
      const a = await this.source.board(code);
      if (gen !== this.generation) return;
      this.$answer.set(a);
      this.$problem.set(undefined);
      this.$connected.set(true);
      // A question that left the queue on the server no longer needs hiding
      // here; one the server still lists (a read that started before the
      // command) stays hidden until a later read drops it.
      const waiting = new Set(a.queue.map((q) => q.id));
      this.$decided.update(
        (d) => new Set([...d].filter((id) => waiting.has(id))),
      );
      this.onFields?.({
        v: a.v,
        removedAt: a.removedAt,
        state: a.state,
        submissions: a.submissions,
        current: a.current ?? null,
        mode: a.mode,
      });
    } catch (err) {
      if (gen !== this.generation) return;
      if (this.$answer()) {
        this.$connected.set(false);
      } else {
        // By code (show_not_found, forbidden, unauthenticated); the status
        // is the fallback for an answer without an AskStage body.
        const code = errorCode(err);
        const status = (err as { status?: number })?.status;
        this.$problem.set(
          code === 'show_not_found' || (!code && status === 404)
            ? 'not-found'
            : code === 'forbidden' || (!code && status === 403)
              ? 'forbidden'
              : code === 'unauthenticated' || (!code && status === 401)
                ? 'signed-out'
                : 'unreachable',
        );
      }
    } finally {
      if (gen === this.generation) {
        this.reading = false;
        if (this.readAgain) {
          this.readAgain = false;
          void this.read();
        } else this.schedule();
      }
    }
  }

  /** Sends one question command (T3, T4, T4b, T5). Returns true when the server took it. */
  async command(
    command: QuestionCommand,
    questionID: string,
  ): Promise<boolean> {
    const code = this.code;
    if (!code || this.$busy().has(questionID)) return false;
    const gen = this.generation;
    this.setBusy(questionID, true);
    this.$error.set(undefined);
    const body: QuestionCommandBody = {
      code,
      questionID,
      requestID: newRequestID(),
    };
    try {
      const a: QuestionCommandAnswer = await this.source[command](body);
      if (gen !== this.generation) return false;
      if (command === 'approve' || command === 'reject') {
        // The question has left the queue whatever its status now is.
        this.$decided.update((d) => new Set([...d, questionID]));
      }
      return a.status === expectedStatus[command];
    } catch (err) {
      // Another show was opened, or the board closed: the answer is not shown (#12 review 9).
      if (gen !== this.generation) return false;
      this.$error.set({
        id: questionID,
        command,
        text: commandErrorText(err, FAILED_TEXT[command]),
      });
      return false;
    } finally {
      this.setBusy(questionID, false);
      if (gen === this.generation) void this.read();
    }
  }

  /** T5 pause or close, or reopening a pause. */
  /**
   * Sends the board's `rev`, as read: a change made from an older board is
   * refused 409 `stale`. Then the board is read again and the host chooses
   * again; nothing is repeated by itself, so a delayed click cannot undo a
   * later decision.
   */
  async setSubmissions(submissions: Submissions): Promise<boolean> {
    const code = this.code;
    const rev = this.$answer()?.rev;
    if (!code || rev === undefined || this.$busy().has('submissions'))
      return false;
    const gen = this.generation;
    this.setBusy('submissions', true);
    this.$error.set(undefined);
    try {
      const a = await this.source.setSubmissions({
        code,
        rev,
        submissions,
        requestID: newRequestID(),
      });
      return gen === this.generation && a.submissions === submissions;
    } catch (err) {
      if (gen !== this.generation) return false;
      this.$error.set({
        id: 'submissions',
        command: 'submissions',
        text: commandErrorText(err, FAILED_TEXT.submissions),
      });
      return false;
    } finally {
      this.setBusy('submissions', false);
      if (gen === this.generation) void this.read();
    }
  }

  /**
   * Sends one show command (publish, start, cancel, delete, end). Returns
   * true when the server took it. After a delete there is no show to read.
   */
  showCommand(command: ShowCommand): Promise<boolean> {
    return this.runShow(command, async (code, requestID) => {
      if (command === 'delete') {
        const a = await this.source.deleteShow({ code, requestID });
        return a.deleted === true;
      }
      const a = await this.source[command]({ code, requestID });
      return a.state === SHOW_STATE_AFTER[command];
    });
  }

  /** Planning: sets the planned start (RFC 3339). Does not publish. */
  setDate(start: string): Promise<boolean> {
    return this.runShow('setDate', async (code, requestID) => {
      const a = await this.source.setDate({ code, requestID, start });
      return a.state === SHOW_STATE_AFTER.setDate;
    });
  }

  private async runShow(
    command: ShowCommand | 'setDate',
    send: (code: string, requestID: string) => Promise<boolean>,
  ): Promise<boolean> {
    const code = this.code;
    if (!code || this.$busy().has('show')) return false;
    const gen = this.generation;
    this.setBusy('show', true);
    this.$error.set(undefined);
    let ok = false;
    try {
      ok = await send(code, newRequestID());
      return gen === this.generation && ok;
    } catch (err) {
      if (gen !== this.generation) return false;
      this.$error.set({
        id: 'show',
        command: 'show',
        text: commandErrorText(err, SHOW_FAILED_TEXT[command]),
      });
      return false;
    } finally {
      this.setBusy('show', false);
      if (gen !== this.generation) {
        // another show is open now: leave it alone
      } else if (command === 'delete' && ok) this.close();
      else void this.read();
    }
  }

  dismissError(): void {
    this.$error.set(undefined);
  }

  private setBusy(id: string, on: boolean): void {
    this.$busy.update((b) => {
      const n = new Set(b);
      if (on) n.add(id);
      else n.delete(id);
      return n;
    });
  }

  private schedule(): void {
    if (!this.code) return;
    // After End nothing on the staff board changes but the state; read slowly.
    const ms = isOver(this.$answer()?.state)
      ? HOST_BOARD_POLL_MS * 6
      : HOST_BOARD_POLL_MS;
    this.timer = this.timers.setTimeout(() => void this.read(), ms);
  }
}

const expectedStatus: Record<QuestionCommand, QuestionCommandAnswer['status']> =
  {
    approve: 'approved',
    reject: 'rejected',
    hide: 'hidden',
    present: 'presenting',
    finish: 'finished',
  };
