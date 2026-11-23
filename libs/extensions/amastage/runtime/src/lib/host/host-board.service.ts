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
  AMASTAGE_HOST_SOURCE,
  type HostBoardAnswer,
  type QuestionCommandAnswer,
  type ReviewedMediaTags,
  type ShowCommandAnswer,
  type WaitingQuestion,
} from './host-source';

export type QuestionCommand =
  'approve' | 'reject' | 'hide' | 'present' | 'finish';

/** Why the dashboard cannot open, including access revoked after a good read. */
export type HostBoardProblem =
  'not-found' | 'forbidden' | 'signed-out' | 'unreachable';

/** The last refused or failed command, shown next to the list it came from. */
export interface CommandError {
  readonly id: string;
  readonly command: QuestionCommand | 'submissions' | 'show';
  readonly text: string;
}

const SHOW_FAILED_TEXT: Record<ShowCommand, string> = {
  end: 'The show was not ended. Try again.',
};

const SHOW_STATE_AFTER: Record<ShowCommand, ShowCommandAnswer['state']> = {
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
  private readonly source = inject(AMASTAGE_HOST_SOURCE);
  private code?: string;
  private timers: HostBoardTimers = browserTimers;
  private timer?: unknown;
  private reading = false;
  /** A read asked for while one was in flight (a re-read after `stale`): it follows at once. */
  private readAgain = false;
  private generation = 0;
  private staffAuthorityGeneration = 0;
  private readonly $staffAccessGeneration = signal(0);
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

  /** Invalidates confirmations on a definitive loss of staff access or role change. */
  get authorityGeneration(): number {
    return this.staffAuthorityGeneration;
  }

  /** Changes when a confirmed staff read is definitively revoked. */
  readonly $accessGeneration = this.$staffAccessGeneration.asReadonly();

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
    this.onFields = undefined;
    this.reading = false;
    this.readAgain = false;
    this.$answer.set(undefined);
    this.$problem.set(undefined);
    this.$connected.set(true);
    this.$busy.set(new Set());
    this.$error.set(undefined);
    this.$decided.set(new Set());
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
      const role = this.$answer()?.role;
      if (role !== undefined && role !== a.role)
        this.staffAuthorityGeneration++;
      // A pending clip cannot become a text submission. If a later board
      // omits its media, keep approval closed until a complete card returns.
      const priorClips = new Set(
        this.$answer()
          ?.queue.filter((q) => q.video !== undefined)
          .map((q) => q.id),
      );
      const queue = a.queue.map((q) =>
        q.video === undefined && priorClips.has(q.id)
          ? { ...q, video: null }
          : q,
      );
      this.$answer.set({ ...a, queue });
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
      // A definitive refusal revokes the old staff answer even after a
      // successful read. An unknown body code must not hide HTTP 401/403/404.
      const code = errorCode(err);
      const status = (err as { status?: number })?.status;
      const problem: HostBoardProblem =
        code === 'show_not_found' || status === 404
          ? 'not-found'
          : code === 'forbidden' || status === 403
            ? 'forbidden'
            : code === 'unauthenticated' || status === 401
              ? 'signed-out'
              : 'unreachable';
      this.$connected.set(false);
      if (problem !== 'unreachable') {
        if (this.$answer() !== undefined) {
          this.staffAuthorityGeneration++;
          this.$staffAccessGeneration.update((generation) => generation + 1);
        }
        this.$answer.set(undefined);
        this.$problem.set(problem);
      } else if (!this.$answer() && !this.$problem()) {
        // A transient outage does not revoke a last successful read or
        // replace a denial. Only a successful staff read restores access.
        this.$problem.set('unreachable');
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
    reviewed?: ReviewedMediaTags,
    takeLive = false,
  ): Promise<boolean> {
    const code = this.code;
    if (!code || this.$busy().has(questionID)) return false;
    if (
      takeLive &&
      (command !== 'present' ||
        this.$answer()?.canTakeLive !== true ||
        this.$answer()?.state !== 'live' ||
        !this.source.takeLive)
    )
      return false;
    if (command === 'approve') {
      const q = this.$queue().find((item) => item.id === questionID);
      if (!q || !this.$connected()) return false;
      if (q.video !== undefined || reviewed !== undefined) {
        if (
          !q.video ||
          !reviewed ||
          !reviewed.clipTag ||
          !reviewed.stillTag ||
          q.video.clipTag !== reviewed.clipTag ||
          q.video.stillTag !== reviewed.stillTag
        )
          return false;
      }
    }
    const gen = this.generation;
    this.setBusy(questionID, true);
    this.$error.set(undefined);
    const body = {
      code,
      questionID,
      ...(command === 'approve' ? reviewed : undefined),
      requestID: newRequestID(),
    };
    try {
      const a: QuestionCommandAnswer | undefined = await (takeLive
        ? this.source.takeLive?.(body)
        : this.source[command](body));
      if (!a) return false;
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
      if (gen === this.generation) {
        this.setBusy(questionID, false);
        void this.read();
      }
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
      if (gen === this.generation) {
        this.setBusy('submissions', false);
        void this.read();
      }
    }
  }

  /**
   * Sends one show command (end). Returns true when the server took it.
   */
  showCommand(command: ShowCommand): Promise<boolean> {
    return this.runShow(command, async (code, requestID) => {
      const a = await this.source[command]({ code, requestID });
      return a.state === SHOW_STATE_AFTER[command];
    });
  }

  private async runShow(
    command: ShowCommand,
    send: (code: string, requestID: string) => Promise<boolean>,
  ): Promise<boolean> {
    const code = this.code;
    if (!code || this.$busy().has('show')) return false;
    const gen = this.generation;
    this.setBusy('show', true);
    this.$error.set(undefined);
    try {
      const ok = await send(code, newRequestID());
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
      if (gen === this.generation) {
        this.setBusy('show', false);
        void this.read();
      }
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
