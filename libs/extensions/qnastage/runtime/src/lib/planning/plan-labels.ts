// The planning screens' names for the level and the audience choice.

import type { AudienceSize, ShowLevelKind, ShowState } from './planning-api';

/** Sheet 1c P1: "Text · free / Video · paid". */
export const LEVEL_TEXT: Record<ShowLevelKind, string> = {
  text: 'Text · free',
  video: 'Video · paid',
};

/** Sheet 1c P3 and its "what the page shows" (revision 14, Sheet A). */
export const AUDIENCE_TEXT: Record<
  AudienceSize,
  { readonly label: string; readonly hint: string }
> = {
  small: {
    label: 'Small',
    hint: 'A newly approved question appears for viewers in about 2 seconds.',
  },
  large: {
    label: 'Large',
    hint: 'For very large audiences: a newly approved question appears in about 15–20 seconds.',
  },
};

/** A show's state as the planning screens name it, with its badge colour. */
export const STATE_TEXT: Record<
  ShowState,
  { readonly label: string; readonly color: string }
> = {
  planning: { label: 'Planned', color: 'medium' },
  scheduled: { label: 'Published', color: 'success' },
  live: { label: 'Live', color: 'danger' },
  ended: { label: 'Ended', color: 'medium' },
  cancelled: { label: 'Cancelled', color: 'warning' },
};

/** The start as the organiser reads it, in their own time zone. */
export function startText(
  show: {
    readonly start?: string;
    readonly durationMinutes?: number;
  },
  /** The zone to show it in; the browser's when left out. */
  timeZone?: string,
): string | undefined {
  if (!show.start) return undefined;
  const t = new Date(show.start);
  if (Number.isNaN(t.getTime())) return undefined;
  const options: Intl.DateTimeFormatOptions = {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  };
  let when: string;
  try {
    when = t.toLocaleString(undefined, { ...options, timeZone });
  } catch {
    // A zone the browser does not know: its own zone instead.
    when = t.toLocaleString(undefined, options);
  }
  return show.durationMinutes ? `${when} · ${show.durationMinutes} min` : when;
}

/** A public pricing tier can guide navigation only; the host verifies its own offer. */
export function singleShowTier(value: unknown): string | undefined {
  return typeof value === 'string' &&
    value.length === 1 &&
    '012345'.includes(value)
    ? value
    : undefined;
}

/**
 * The Visibility card's choices (founder, 2026-11-20: "Let's do then 2
 * options - Public and Not Listed for now"). Private, the third YouTube
 * level, waits for an audience-side gate.
 */
export const VISIBILITY_OPTIONS: readonly {
  readonly value: 'unlisted' | 'public';
  readonly title: string;
  readonly hint: string;
}[] = [
  {
    value: 'unlisted',
    title: 'Not listed',
    hint: 'Anyone with the link.',
  },
  {
    value: 'public',
    title: 'Public',
    hint: 'Anyone. It can appear in search and on your channel page.',
  },
];
