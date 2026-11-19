// The live show's clock on the host dashboard: the time left to the granted
// limit, the warnings, and a demo's caps. Pure: the page feeds it `now`.
// Spec: backstage spec/features/askstage-demo-show (Demo limits): a demo is
// warned at 5 and 2 minutes left, a regular video show at 10 and 2.

import type { DemoCaps } from '../planning/planning-api';

/** What a demo may do: 2 video questions on air and 2 guests on air. */
export const DEMO_VIDEO_QUESTIONS = 2;
export const DEMO_GUESTS = 2;

/** Warnings, minutes left: [first, final]. */
export const WARN_MINUTES = { demo: [5, 2], show: [10, 2] } as const;

export interface ShowClock {
  /** RFC 3339: when the show went live. */
  readonly liveAt?: string;
  /** Minutes the show may run from `liveAt`. */
  readonly grantedMinutes?: number;
}

/** Milliseconds left to the limit; undefined without both fields. Never below 0. */
export function remainingMs(clock: ShowClock, now: number): number | undefined {
  const live = clock.liveAt ? Date.parse(clock.liveAt) : NaN;
  const minutes = clock.grantedMinutes;
  if (Number.isNaN(live) || !minutes || minutes <= 0) return undefined;
  return Math.max(0, live + minutes * 60_000 - now);
}

/** "9:05", or "1:02:03" from an hour up. Rounds up, so "0:01" shows until it is over. */
export function countdownText(ms: number): string {
  const total = Math.ceil(Math.max(0, ms) / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const ss = String(s).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

export type ClockWarning = 'first' | 'final' | 'over';

/** The warning in force: `final` at the last threshold, `first` at the first, `over` at zero. */
export function clockWarning(
  ms: number,
  demo: boolean,
): ClockWarning | undefined {
  const [first, final] = demo ? WARN_MINUTES.demo : WARN_MINUTES.show;
  if (ms <= 0) return 'over';
  if (ms <= final * 60_000) return 'final';
  if (ms <= first * 60_000) return 'first';
  return undefined;
}

export function warningText(
  warning: ClockWarning | undefined,
  demo: boolean,
): string | undefined {
  const [first, final] = demo ? WARN_MINUTES.demo : WARN_MINUTES.show;
  switch (warning) {
    case 'first':
      return `${first} minutes left. Start wrapping up.`;
    case 'final':
      return `${final} minutes left. Say goodbye now.`;
    case 'over':
      return demo
        ? 'Time is up. The show is ending.'
        : 'Time is up. End the show now.';
    default:
      return undefined;
  }
}

export interface CapLabels {
  readonly videoQuestions: string;
  readonly guests: string;
  /** The reason the control is off, or undefined while some are left. */
  readonly videoQuestionsReason?: string;
  readonly guestsReason?: string;
}

/** "Video questions: 1 of 2 left", "Guests on air: 0 of 2 left", with the reasons at 0. */
export function capLabels(caps: DemoCaps): CapLabels {
  return {
    videoQuestions: `Video questions: ${caps.videoQuestionsLeft} of ${DEMO_VIDEO_QUESTIONS} left`,
    guests: `Guests on air: ${caps.guestsLeft} of ${DEMO_GUESTS} left`,
    ...(caps.videoQuestionsLeft <= 0
      ? {
          videoQuestionsReason:
            'A demo can play 2 video questions. Both have been played.',
        }
      : {}),
    ...(caps.guestsLeft <= 0
      ? {
          guestsReason:
            'A demo can have 2 guests on air. Both have been on air.',
        }
      : {}),
  };
}
