// Asks `live` for counts on the schedule of Appendix P ("By show state"),
// feeding each answer to BoardSync (P0 and P6 happen there).
//
// Every ask is bounded: with no answer after 15 s it counts as failed and
// the next ask is scheduled, so one lost request cannot stop discovery. An
// answer that still arrives later is handed on like any other (its labels
// decide, P0), but does not schedule a second next ask.

import type { LiveAnswer, ShowState } from './board-answers';
import { BOARD_TIMING, type BoardClock } from './board-sync';

export interface LiveSource {
  /** `GET …/board/{code}/live`. Rejects on failure. */
  live(): Promise<LiveAnswer>;
}

export interface LivePollerOptions {
  readonly clock: BoardClock;
  readonly source: LiveSource;
  readonly onAnswer: (a: LiveAnswer) => void;
  /** Called on every failed ask (the page shows the counts' age meanwhile). */
  readonly onError?: (err: unknown) => void;
  /** Called once when the page gives up waiting for the count after End. */
  readonly onFinalCountPending?: () => void;
}

export const LIVE_TIMING = {
  /** Asks again after a failed ask. */
  retryMs: 5_000,
  /** An ask with no answer after this counts as failed (as list and page requests). */
  requestTimeoutMs: BOARD_TIMING.requestTimeoutMs,
  /** The last hour before the start is asked every 60 s. */
  lastHourMs: 60 * 60_000,
  lastHourRateMs: 60_000,
  /** After End the page stops asking anyway after 5 minutes. */
  endingGiveUpMs: 5 * 60_000,
} as const;

export class LivePoller {
  private timer?: unknown;
  private stopped = false;
  private gaveUp = false;
  private endingSince?: number;
  /** The ask in flight; a newer ask or a timeout replaces it. */
  private attempt = 0;
  private inFlight = false;
  private lastState?: ShowState;
  private deadline?: unknown;
  private start_?: number;

  constructor(private readonly o: LivePollerOptions) {}

  start(): void {
    this.ask();
  }

  stop(): void {
    this.stopped = true;
    this.clearTimer();
    if (this.deadline !== undefined) this.o.clock.clearTimeout(this.deadline);
    this.deadline = undefined;
  }

  /**
   * The connection came back (the browser's online event, or the stamp's
   * listener reconnecting): ask at once, unless an ask is in flight.
   */
  connectionRestored(): void {
    if (this.stopped || this.gaveUp || this.inFlight) return;
    if (this.lastState === 'ended' || this.lastState === 'cancelled') return;
    this.clearTimer();
    this.ask();
  }

  /**
   * The show's state as the page knows it from any source (the stamp
   * included). A change to live asks at once, so the counts switch to the
   * live rate without waiting out a 5-minute or 60-second wait; the first
   * "ending" starts the 5-minute limit.
   */
  noteState(state: ShowState | undefined): void {
    if (this.stopped || !state) return;
    if (state === 'ending') this.endingSince ??= this.o.clock.now();
    const was = this.lastState;
    this.lastState = state;
    if (state === 'live' && was !== undefined && was !== 'live') {
      this.connectionRestored();
    }
  }

  private clearTimer(): void {
    if (this.timer !== undefined) this.o.clock.clearTimeout(this.timer);
    this.timer = undefined;
  }

  private ask(): void {
    if (this.stopped || this.gaveUp) return;
    const n = ++this.attempt;
    this.inFlight = true;
    let settled = false;
    if (this.deadline !== undefined) this.o.clock.clearTimeout(this.deadline);
    const deadline = this.o.clock.setTimeout(() => {
      this.deadline = undefined;
      if (settled || this.stopped || n !== this.attempt) return;
      settled = true;
      this.inFlight = false;
      this.failed(new Error('no answer in 15 s'));
    }, LIVE_TIMING.requestTimeoutMs);
    this.deadline = deadline;
    this.o.source.live().then(
      (a) => {
        this.o.clock.clearTimeout(deadline);
        if (this.stopped) return;
        this.o.onAnswer(a);
        this.noteState(a.state);
        if (settled || n !== this.attempt) return; // late: a next ask is already set
        settled = true;
        this.inFlight = false;
        this.schedule(this.delayAfter(a));
      },
      (err) => {
        this.o.clock.clearTimeout(deadline);
        if (this.stopped || settled || n !== this.attempt) return;
        settled = true;
        this.inFlight = false;
        this.failed(err);
      },
    );
  }

  private failed(err: unknown): void {
    this.o.onError?.(err);
    if (this.givingUp()) return;
    this.schedule(LIVE_TIMING.retryMs);
  }

  /** At 5 minutes after the first "ending" the page stops and says "final count pending". */
  private givingUp(): boolean {
    if (this.endingSince === undefined || this.lastState !== 'ending')
      return false;
    if (this.o.clock.now() - this.endingSince < LIVE_TIMING.endingGiveUpMs)
      return false;
    if (!this.gaveUp) {
      this.gaveUp = true;
      this.o.onFinalCountPending?.();
    }
    return true;
  }

  /** The next ask in ms, or undefined to stop asking. */
  private delayAfter(a: LiveAnswer): number | undefined {
    if (a.state === 'ending' && this.givingUp()) return undefined;
    if (a.pollSeconds <= 0 || a.state === 'ended') return undefined;
    const now = this.o.clock.now();
    let delay = a.pollSeconds * 1000;
    // The page switches to the last-hour rate by itself.
    const start = a.header?.start ? Date.parse(a.header.start) : NaN;
    if (!Number.isNaN(start)) this.start_ = start;
    if (a.state === 'scheduled' && this.start_ !== undefined) {
      const toLastHour = this.start_ - LIVE_TIMING.lastHourMs - now;
      if (toLastHour > 0) delay = Math.min(delay, toLastHour);
      // Inside the last hour, at most 60 s, even if a cached answer still says 300.
      else delay = Math.min(delay, LIVE_TIMING.lastHourRateMs);
    }
    if (a.state === 'ending' && this.endingSince !== undefined) {
      const left = this.endingSince + LIVE_TIMING.endingGiveUpMs - now;
      delay = Math.min(delay, Math.max(0, left));
    }
    return delay;
  }

  private schedule(delay: number | undefined): void {
    this.clearTimer();
    if (delay === undefined) return;
    this.timer = this.o.clock.setTimeout(() => {
      this.timer = undefined;
      this.ask();
    }, delay);
  }
}
