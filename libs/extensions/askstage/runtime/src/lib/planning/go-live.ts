// Go live (Sheet 1d, G1 and C-5): the button of a published show opens 30
// minutes before its start. The server checks the window itself (start_show
// answers `invalid_state` outside it); the client only keeps the button off
// until it opens, says when it opens, and turns it on at that moment without
// a reload.

import { DestroyRef, effect, inject, signal, type Signal } from '@angular/core';
import type { PlannedShow } from './planning-api';

/** Go live opens this long before the planned start. */
export const GO_LIVE_EARLY_MS = 30 * 60_000;

/** Go live closes this long after the planned start. */
export const GO_LIVE_LATE_MS = 24 * 60 * 60_000;

/** When Go live closes for a show (ms since the epoch), or undefined without a valid start. */
export function goLiveUntil(show: {
  readonly start?: string;
}): number | undefined {
  if (!show.start) return undefined;
  const t = Date.parse(show.start);
  return Number.isNaN(t) ? undefined : t + GO_LIVE_LATE_MS;
}

/** True once the Go live window has closed for a show at `now`. */
export function goLiveClosed(
  show: { readonly start?: string },
  now: number,
): boolean {
  const until = goLiveUntil(show);
  return until !== undefined && now >= until;
}

/** When Go live opens for a show (ms since the epoch), or undefined without a valid start. */
export function goLiveFrom(show: {
  readonly start?: string;
}): number | undefined {
  if (!show.start) return undefined;
  const t = Date.parse(show.start);
  return Number.isNaN(t) ? undefined : t - GO_LIVE_EARLY_MS;
}

/** True once Go live is open for a published show at `now`. */
export function canGoLive(show: PlannedShow, now: number): boolean {
  const from = goLiveFrom(show);
  return (
    show.state === 'scheduled' &&
    from !== undefined &&
    now >= from &&
    !goLiveClosed(show, now)
  );
}

/**
 * "You can go live from HH:MM" in the organiser's own time zone, with the
 * weekday when that is not today at `now`.
 */
export function goLiveFromText(
  show: { readonly start?: string },
  now: number = Date.now(),
): string {
  const from = goLiveFrom(show);
  if (from === undefined) return '';
  const at = new Date(from);
  const hhmm = at.toLocaleTimeString(undefined, {
    hour: '2-digit',
    minute: '2-digit',
  });
  // HH:MM alone reads as today; another day gets its weekday ("Thu 17:30").
  const today = new Date(now).toDateString() === at.toDateString();
  const day = today
    ? ''
    : `${at.toLocaleDateString(undefined, { weekday: 'short' })} `;
  return `You can go live from ${day}${hhmm}`;
}

// setTimeout takes at most 2^31 − 1 ms; a later opening waits in steps.
const MAX_WAIT_MS = 2 ** 31 - 1;

/**
 * The clock the Go live buttons read: a signal of now that moves when the
 * next of the given shows' buttons opens or closes (and no more often). Call in an
 * injection context.
 */
export function goLiveClock(
  shows: () => readonly PlannedShow[],
): Signal<number> {
  const now = signal(Date.now());
  let timer: ReturnType<typeof setTimeout> | undefined;
  const stop = () => {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
  };
  inject(DestroyRef).onDestroy(stop);
  effect(() => {
    const at = now();
    stop();
    let next: number | undefined;
    for (const s of shows()) {
      if (s.state !== 'scheduled') continue;
      for (const edge of [goLiveFrom(s), goLiveUntil(s)]) {
        if (
          edge !== undefined &&
          edge > at &&
          (next === undefined || edge < next)
        )
          next = edge;
      }
    }
    if (next === undefined) return;
    timer = setTimeout(
      () => now.set(Date.now()),
      Math.min(next - at, MAX_WAIT_MS),
    );
  });
  return now.asReadonly();
}
