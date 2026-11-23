// Pure pieces of the date controls (set_show_date / change_show_date; Sheet
// 1b, D1): the slot the server takes is a local date and time in an IANA
// time zone, that zone's UTC offset at that wall time, and a length of 1
// minute to a week (facade4amastage ShowSchedule.start). The start must be in
// the future.

import { InjectionToken } from '@angular/core';

/** The longest show the server takes: a week (facade4amastage dating.go). */
export const MAX_DURATION_MINUTES = 7 * 24 * 60;

/** The lengths offered; a show's own length is added when it is not one of them. */
export const DURATION_CHOICES: readonly number[] = [
  15, 30, 45, 60, 90, 120, 180, 240,
];

/** A date form's fields, as the inputs hold them. */
export interface DateDraft {
  /** YYYY-MM-DD */
  readonly date: string;
  /** HH:MM, 24-hour */
  readonly time: string;
  readonly durationMinutes: number;
}

/** The organiser's time zone, from the browser; UTC when it names none. */
export function browserTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}

/** The zone the date controls read and write in: the browser's. */
export const AMASTAGE_TIME_ZONE = new InjectionToken<string>(
  'AMASTAGE_TIME_ZONE',
  { providedIn: 'root', factory: browserTimeZone },
);

/** A zone in words: "Europe/London time", "America/New York time". */
export function zoneWords(zone: string): string {
  return `${zone.replace(/_/g, ' ')} time`;
}

/** "45 min", "1 h", "1 h 30 min". */
export function durationText(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (!h) return `${m} min`;
  return m ? `${h} h ${m} min` : `${h} h`;
}

/** The lengths to offer: the choices, plus `current` in order when it is not one. */
export function durationChoices(current?: number): number[] {
  const all = [...DURATION_CHOICES];
  if (current && !all.includes(current)) all.push(current);
  return all.sort((a, b) => a - b);
}

/** The wall date and time of an instant in a zone. */
function wallOf(t: Date, zone: string): { date: string; time: string } {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat('en-GB', {
      timeZone: zone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
      .formatToParts(t)
      .map((p) => [p.type, p.value]),
  );
  return {
    date: `${parts['year']}-${parts['month']}-${parts['day']}`,
    time: `${parts['hour']}:${parts['minute']}`,
  };
}

/** Minutes east of UTC of `zone` at the instant `t`. */
function offsetMinutesAt(t: number, zone: string): number {
  const w = wallOf(new Date(t), zone);
  const asUTC = Date.parse(`${w.date}T${w.time}:00Z`);
  return Math.round((asUTC - Math.floor(t / 60_000) * 60_000) / 60_000);
}

/** "+01:00", "-05:00", "+05:30". */
function offsetText(minutes: number): string {
  const sign = minutes < 0 ? '-' : '+';
  const a = Math.abs(minutes);
  const hh = String(Math.floor(a / 60)).padStart(2, '0');
  const mm = String(a % 60).padStart(2, '0');
  return `${sign}${hh}:${mm}`;
}

/**
 * The start instant of a wall date and time in `zone`, and the zone's offset
 * there, or undefined when the fields are not a date and a time.
 */
export function wallStart(
  date: string,
  time: string,
  zone: string,
): { readonly start: Date; readonly utcOffset: string } | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^\d{2}:\d{2}$/.test(time))
    return undefined;
  const guess = Date.parse(`${date}T${time}:00Z`);
  if (Number.isNaN(guess)) return undefined;
  // Two rounds settle the offset either side of a clock change.
  let off = offsetMinutesAt(guess, zone);
  off = offsetMinutesAt(guess - off * 60_000, zone);
  return {
    start: new Date(guess - off * 60_000),
    utcOffset: offsetText(off),
  };
}

/** A dated show's form, in `zone`; an undated one starts tomorrow at 19:00 for an hour. */
export function draftOf(
  show: { readonly start?: string; readonly durationMinutes?: number },
  zone: string,
  now: Date = new Date(),
): DateDraft {
  if (show.start) {
    const w = wallOf(new Date(show.start), zone);
    return { ...w, durationMinutes: show.durationMinutes || 60 };
  }
  const tomorrow = wallOf(new Date(now.getTime() + 86_400_000), zone);
  return { date: tomorrow.date, time: '19:00', durationMinutes: 60 };
}

/** Today in `zone`, YYYY-MM-DD: the date input's minimum. */
export function todayIn(zone: string, now: Date = new Date()): string {
  return wallOf(now, zone).date;
}

/** False for a wall time a clock change skips (01:30 on the spring-forward night). */
function existsOnWall(start: Date, d: DateDraft, zone: string): boolean {
  const w = wallOf(start, zone);
  return w.date === d.date && w.time === d.time;
}

/** What stops the draft from being sent, in the form's own words; empty when it can be sent. */
export function dateProblems(
  d: DateDraft,
  zone: string,
  now: Date = new Date(),
): string[] {
  const at = wallStart(d.date, d.time, zone);
  const problems: string[] = [];
  if (!at) problems.push('Pick a date and a start time.');
  else if (!existsOnWall(at.start, d, zone))
    problems.push(
      'That time does not exist on this day — clocks go forward. Pick another time.',
    );
  else if (at.start.getTime() <= now.getTime())
    problems.push('Pick a start in the future.');
  if (
    !Number.isInteger(d.durationMinutes) ||
    d.durationMinutes < 1 ||
    d.durationMinutes > MAX_DURATION_MINUTES
  )
    problems.push('Pick how long the show runs.');
  return problems;
}

/** The slot fields of set_show_date / change_show_date (ShowDateBody, without the IDs). */
export interface ShowSlot {
  readonly date: string;
  readonly time: string;
  readonly timeZone: string;
  readonly utcOffset: string;
  readonly durationMinutes: number;
}

/** The slot a valid draft sends (call `dateProblems` first). */
export function slotOf(d: DateDraft, zone: string): ShowSlot {
  const at = wallStart(d.date, d.time, zone);
  return {
    date: d.date,
    time: d.time,
    timeZone: zone,
    utcOffset: at?.utcOffset ?? '+00:00',
    durationMinutes: d.durationMinutes,
  };
}

/**
 * Whether a date form would move the show: an undated show, a draft that does
 * not read as a time (Save then explains why), or another instant or length.
 * The same instant in another zone is no change.
 */
export function dateDiffers(
  show: { readonly start?: string; readonly durationMinutes?: number },
  d: DateDraft,
  zone: string,
): boolean {
  if (!show.start) return true;
  const at = wallStart(d.date, d.time, zone);
  if (!at) return true;
  return (
    at.start.getTime() !== Date.parse(show.start) ||
    d.durationMinutes !== (show.durationMinutes || 60)
  );
}
