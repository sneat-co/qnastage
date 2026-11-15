// Asks `live` for counts on the schedule of Appendix P ("By show state"),
// feeding each answer to BoardSync (P0 and P6 happen there).

import type { LiveAnswer } from './board-answers';
import type { BoardClock } from './board-sync';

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
  /** The last hour before the start is asked every 60 s. */
  lastHourMs: 60 * 60_000,
  /** After End the page stops asking anyway after 5 minutes. */
  endingGiveUpMs: 5 * 60_000,
} as const;

export class LivePoller {
  private timer?: unknown;
  private stopped = false;
  private endingSince?: number;

  constructor(private readonly o: LivePollerOptions) {}

  start(): void {
    this.ask();
  }

  stop(): void {
    this.stopped = true;
    if (this.timer !== undefined) this.o.clock.clearTimeout(this.timer);
    this.timer = undefined;
  }

  private ask(): void {
    if (this.stopped) return;
    this.o.source.live().then(
      (a) => {
        if (this.stopped) return;
        this.o.onAnswer(a);
        this.schedule(this.delayAfter(a));
      },
      (err) => {
        if (this.stopped) return;
        this.o.onError?.(err);
        this.schedule(LIVE_TIMING.retryMs);
      },
    );
  }

  /** The next ask in ms, or undefined to stop asking. */
  private delayAfter(a: LiveAnswer): number | undefined {
    const now = this.o.clock.now();
    if (a.state === 'ending') {
      this.endingSince ??= now;
      if (now - this.endingSince >= LIVE_TIMING.endingGiveUpMs) {
        this.o.onFinalCountPending?.();
        return undefined;
      }
    }
    if (a.pollSeconds <= 0 || a.state === 'ended') return undefined;
    let delay = a.pollSeconds * 1000;
    // The page switches to the last-hour rate by itself.
    const start = a.header?.start ? Date.parse(a.header.start) : NaN;
    if (a.state === 'scheduled' && !Number.isNaN(start)) {
      const toLastHour = start - LIVE_TIMING.lastHourMs - now;
      if (toLastHour > 0) delay = Math.min(delay, toLastHour);
    }
    return delay;
  }

  private schedule(delay: number | undefined): void {
    if (delay === undefined) {
      this.timer = undefined;
      return;
    }
    this.timer = this.o.clock.setTimeout(() => this.ask(), delay);
  }
}
