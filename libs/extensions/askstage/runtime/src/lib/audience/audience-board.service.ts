// Runs one show's public board for the audience page: BoardSync (P0–P6),
// the counts schedule, the public note's listener and the browser's online
// event, exposed as signals. Route-scoped: one instance per open page.
// It stores nothing: everything is in memory and gone on reload.

import { computed, inject, Injectable, OnDestroy, signal } from '@angular/core';
import type { LiveAnswer, StampAnswer } from '../board/board-answers';
import {
  BoardSync,
  type BoardClock,
  type BoardView,
} from '../board/board-sync';
import { LivePoller } from '../board/live-poller';
import { ASKSTAGE_AUDIENCE_SOURCE } from './audience-source';

export const browserClock: BoardClock = {
  now: () => Date.now(),
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
};

/** Seconds of "updating" before the page says the list is paused (Appendix P). */
export const UPDATING_NOTICE_MS = 10_000;
/** A listener with no delivery from the database by then: the page behaves as in poll mode (Appendix P). */
export const LISTENER_FALLBACK_MS = 10_000;

@Injectable()
export class AudienceBoardService implements OnDestroy {
  private readonly source = inject(ASKSTAGE_AUDIENCE_SOURCE);
  private board?: BoardSync;
  private poller?: LivePoller;
  private clock: BoardClock = browserClock;
  private unwatch?: () => void;
  private watchedStampID?: string;
  private updatingSince?: number;
  private noticeTimer?: unknown;
  private fallbackTimer?: unknown;
  private readonly online = () => {
    this.board?.connectionRestored();
    this.poller?.connectionRestored();
  };

  readonly $view = signal<BoardView | undefined>(undefined);
  /** The latest `live` answer, for the header (title, start), which is outside the version. */
  readonly $live = signal<LiveAnswer | undefined>(undefined);
  /** True when the counts cannot be read (the first ask or later ones). */
  readonly $liveError = signal(false);
  readonly $finalCountPending = signal(false);
  /** True while the list has trailed the latest version for more than 10 s. */
  readonly $listPaused = signal(false);
  /** Listen mode: the listener serves from its own memory, or has not reached the database in 10 s. */
  readonly $listenerStale = signal(false);

  readonly $loading = computed(() => {
    const v = this.$view();
    return !v || v.listVersion < 0;
  });

  open(code: string, clock: BoardClock = browserClock): void {
    this.close();
    this.clock = clock;
    const transport = this.source.board(code);
    const board = new BoardSync({
      clock,
      transport,
      onChange: () => this.publish(),
    });
    this.board = board;
    this.poller = new LivePoller({
      clock,
      source: transport,
      onAnswer: (a) => {
        this.$liveError.set(false);
        this.$live.set(a);
        board.onLive(a);
        this.watch(a);
      },
      onError: () => this.$liveError.set(true),
      onFinalCountPending: () => this.$finalCountPending.set(true),
    });
    globalThis.addEventListener?.('online', this.online);
    board.start();
    this.poller.start();
    this.publish();
  }

  /** Resets everything, so another show opened next inherits nothing (review m7). */
  close(): void {
    this.board?.stop();
    this.poller?.stop();
    this.unwatch?.();
    this.unwatch = undefined;
    this.watchedStampID = undefined;
    this.board = undefined;
    this.poller = undefined;
    this.clearTimer('noticeTimer');
    this.clearTimer('fallbackTimer');
    this.updatingSince = undefined;
    this.$view.set(undefined);
    this.$live.set(undefined);
    this.$liveError.set(false);
    this.$finalCountPending.set(false);
    this.$listPaused.set(false);
    this.$listenerStale.set(false);
    globalThis.removeEventListener?.('online', this.online);
  }

  ngOnDestroy(): void {
    this.close();
  }

  /**
   * Public fields read by another answer from one read of `open` (S5), such
   * as the staff board: taken exactly like a delivery of the public note, so
   * the dashboard's list catches up at once after a staff command.
   */
  seen(fields: StampAnswer): void {
    this.board?.onStamp(fields);
  }

  /** A "Retry now" button: every outstanding list and counts request is sent again (P5). */
  reconnect(): void {
    this.board?.connectionRestored();
    this.poller?.connectionRestored();
  }

  private clearTimer(name: 'noticeTimer' | 'fallbackTimer'): void {
    if (this[name] !== undefined) this.clock.clearTimeout(this[name]);
    this[name] = undefined;
  }

  /** Listen mode: keep a realtime listener on the public note (decision 3). */
  private watch(a: LiveAnswer): void {
    if (a.mode !== 'listen' || !a.stampID || a.stampID === this.watchedStampID)
      return;
    if (!this.source.watchStamp) return;
    const board = this.board;
    this.unwatch?.();
    this.watchedStampID = a.stampID;
    // Until the listener delivers from the database, it is not connected.
    let connected = false;
    const armFallback = () => {
      this.clearTimer('fallbackTimer');
      this.fallbackTimer = this.clock.setTimeout(() => {
        this.fallbackTimer = undefined;
        if (!connected) {
          this.$listenerStale.set(true);
          this.publish();
        }
      }, LISTENER_FALLBACK_MS);
    };
    armFallback();
    this.unwatch = this.source.watchStamp(
      a.stampID,
      (s, d) => {
        if (!d.fromCache && !connected) {
          // The listener (re)connected: resend every outstanding request (P5).
          connected = true;
          this.clearTimer('fallbackTimer');
          board?.connectionRestored();
          this.poller?.connectionRestored();
        } else if (d.fromCache && connected) {
          connected = false;
          armFallback();
        }
        this.$listenerStale.set(d.fromCache);
        board?.onStamp(s);
      },
      () => {
        // A page whose listener cannot connect behaves as in poll mode: the
        // counts answers carry the stamp's fields.
        connected = false;
        this.$listenerStale.set(true);
        this.publish();
      },
    );
  }

  private publish(): void {
    const v = this.board?.view();
    this.$view.set(v);
    this.poller?.noteState(v?.state);
    const now = this.clock.now();
    if (v?.updating) {
      if (this.updatingSince === undefined) {
        this.updatingSince = now;
        this.clearTimer('noticeTimer');
        this.noticeTimer = this.clock.setTimeout(() => {
          this.noticeTimer = undefined;
          this.publish();
        }, UPDATING_NOTICE_MS);
      }
    } else {
      this.updatingSince = undefined;
    }
    const trailing =
      this.updatingSince !== undefined &&
      now - this.updatingSince >= UPDATING_NOTICE_MS;
    this.$listPaused.set(trailing || this.$listenerStale());
  }
}
