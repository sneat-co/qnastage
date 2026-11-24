import { DestroyRef, Injectable } from '@angular/core';

/** How often captions are read again (the realtime show state). */
export const CAPTION_POLL_MS = 15000;

/**
 * The page's one caption tick: every CAPTION_POLL_MS, while the page is
 * visible, each listener reads its captions again (the joined person's
 * rejoin check, the Studio list, "your caption"). One timer for all of them,
 * running only while someone listens; a hidden tab reads nothing.
 */
@Injectable({ providedIn: 'root' })
export class CaptionTick {
  private readonly listeners = new Set<() => void>();
  private timer?: ReturnType<typeof setInterval>;

  /** Calls fn on every visible tick until destroyRef is destroyed. */
  every(fn: () => void, destroyRef: DestroyRef): void {
    this.listeners.add(fn);
    this.timer ??= setInterval(() => this.fire(), CAPTION_POLL_MS);
    destroyRef.onDestroy(() => {
      this.listeners.delete(fn);
      if (!this.listeners.size && this.timer !== undefined) {
        clearInterval(this.timer);
        this.timer = undefined;
      }
    });
  }

  private fire(): void {
    if (
      typeof document !== 'undefined' &&
      document.visibilityState === 'hidden'
    )
      return;
    for (const fn of [...this.listeners]) fn();
  }
}
