// "Find a co-host": a freelance job post made from the show, in the browser.
// No list of co-hosts, no backend, nothing stored: the organiser copies the
// text to any freelance site they choose.

import { durationText } from './plan-dates';
import type { PlannedShow } from './planning-api';

export interface CohostPostContext {
  /** The viewer's IANA time zone. */
  readonly zone: string;
  /** The viewer's locale, e.g. "en-GB". */
  readonly locale?: string;
  /** The show's language in words, e.g. "English". */
  readonly language: string;
  /** The public address root, e.g. "https://askstage.tv". */
  readonly origin: string;
}

type CohostShow = Pick<
  PlannedShow,
  'title' | 'description' | 'state' | 'code' | 'start' | 'durationMinutes'
>;

/** The viewer's own language in words ("English"), from the browser's locale. */
export function languageWords(locale: string | undefined): string {
  const tag = (locale || 'en').split('-')[0];
  try {
    return (
      new Intl.DisplayNames(['en'], { type: 'language' }).of(tag) ?? 'English'
    );
  } catch {
    return 'English';
  }
}

/** The start in the viewer's zone: "Sun, 22 Nov 2026, 20:30 GMT (Europe/London)". */
export function whenText(
  start: string,
  zone: string,
  locale?: string,
): string | undefined {
  const t = new Date(start);
  if (Number.isNaN(t.getTime())) return undefined;
  const when = t.toLocaleString(locale, {
    timeZone: zone,
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZoneName: 'short',
  });
  return `${when} (${zone})`;
}

/** Published shows have a public page; a plan does not yet. */
export function isPublished(show: Pick<PlannedShow, 'state'>): boolean {
  return show.state === 'scheduled' || show.state === 'live';
}

/** The job post, plain text, ready to paste. */
export function cohostPostText(
  show: CohostShow,
  ctx: CohostPostContext,
): string {
  const lines: string[] = [`Co-host wanted for a live Q&A: ${show.title}`, ''];
  lines.push('About the show', show.description.trim() || show.title, '');
  const when = show.start
    ? whenText(show.start, ctx.zone, ctx.locale)
    : undefined;
  lines.push(`When: ${when ?? 'date to be confirmed'}`);
  if (show.durationMinutes) {
    lines.push(`Length: ${durationText(show.durationMinutes)}`);
  }
  lines.push(`Language: ${ctx.language}`, '');
  lines.push(
    'What a co-host does',
    '- Reads the audience questions as they come in',
    '- Picks the best ones for the host',
    '- Keeps the pace of the show',
  );
  if (isPublished(show)) {
    lines.push('', `Show page: ${ctx.origin}/${show.code}`);
  }
  return lines.join('\n');
}
