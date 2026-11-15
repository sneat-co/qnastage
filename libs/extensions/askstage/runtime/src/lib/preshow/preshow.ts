// Pure pieces of the pre-show page: the countdown, the start time in the
// visitor's time zone, the calendar file, the public subscriber-count rule
// and the question draft that survives the sign-in round trip.

/** The public page shows the count only at 10 or more, unless the host hides it (owner, 06:18Z). */
export const PUBLIC_SUBSCRIBER_MIN = 10;

export function publicSubscriberCount(
  count: number | undefined,
  hidden: boolean,
): number | undefined {
  return !hidden && count !== undefined && count >= PUBLIC_SUBSCRIBER_MIN
    ? count
    : undefined;
}

export interface Countdown {
  readonly days: number;
  readonly hours: number;
  readonly minutes: number;
  readonly seconds: number;
}

/** Time left to the start, or undefined once the start time has passed. */
export function countdown(
  startMs: number,
  nowMs: number,
): Countdown | undefined {
  const left = Math.floor((startMs - nowMs) / 1000);
  if (!(left > 0)) return undefined;
  return {
    days: Math.floor(left / 86_400),
    hours: Math.floor((left % 86_400) / 3600),
    minutes: Math.floor((left % 3600) / 60),
    seconds: left % 60,
  };
}

export function countdownText(c: Countdown): string {
  const two = (n: number) => String(n).padStart(2, '0');
  const hms = `${two(c.hours)}:${two(c.minutes)}:${two(c.seconds)}`;
  return c.days ? `${c.days} day${c.days === 1 ? '' : 's'} ${hms}` : hms;
}

/** "Wed, 18 Nov 2026, 19:00 GMT+1" in the visitor's own time zone and language. */
export function startText(
  startMs: number,
  locale?: string,
  timeZone?: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZoneName: 'short',
    ...(timeZone ? { timeZone } : {}),
  }).format(new Date(startMs));
}

/** The visitor's time zone name, for the line under the time. */
export function visitorTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/** Assumed length of a show in the calendar file; the show has no planned end yet. */
export const ICS_DURATION_MIN = 60;

function icsTime(ms: number): string {
  return new Date(ms)
    .toISOString()
    .replace(/[-:]/g, '')
    .replace(/\.\d{3}/, '');
}

function icsEscape(s: string): string {
  return s
    .replace(/\\/g, '\\\\')
    .replace(/\r?\n/g, '\\n')
    .replace(/[,;]/g, (m) => `\\${m}`);
}

/** RFC 5545 lines are at most 75 octets; longer ones continue after CRLF + space. */
function fold(line: string): string {
  const out: string[] = [];
  let cur = '';
  let bytes = 0;
  for (const ch of line) {
    const b = new TextEncoder().encode(ch).length;
    if (bytes + b > 75) {
      out.push(cur);
      cur = ' ';
      bytes = 1;
    }
    cur += ch;
    bytes += b;
  }
  out.push(cur);
  return out.join('\r\n');
}

export interface IcsShow {
  readonly code: string;
  readonly title: string;
  readonly startMs: number;
  readonly description?: string;
  readonly url: string;
}

/** A calendar file for the show, built in the browser: works without sign-in. */
export function buildIcs(show: IcsShow, nowMs: number): string {
  const lines = [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//AskStage.tv//Show//EN',
    'CALSCALE:GREGORIAN',
    'METHOD:PUBLISH',
    'BEGIN:VEVENT',
    `UID:${show.code}@askstage.tv`,
    `DTSTAMP:${icsTime(nowMs)}`,
    `DTSTART:${icsTime(show.startMs)}`,
    `DTEND:${icsTime(show.startMs + ICS_DURATION_MIN * 60_000)}`,
    `SUMMARY:${icsEscape(show.title)}`,
    `DESCRIPTION:${icsEscape([show.description ?? '', `Ask and vote: ${show.url}`].filter(Boolean).join('\n\n'))}`,
    `URL:${show.url}`,
    'END:VEVENT',
    'END:VCALENDAR',
  ];
  return lines.map(fold).join('\r\n') + '\r\n';
}

export function icsDataURL(ics: string): string {
  return `data:text/calendar;charset=utf-8,${encodeURIComponent(ics)}`;
}

/** Initials for a person without a picture. */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  return parts
    .slice(0, 2)
    .map((p) => [...p][0]?.toUpperCase() ?? '')
    .join('');
}

// ---- The draft that survives sign-in (owner, 06:09Z): memory + this tab's
// sessionStorage, cleared after a successful submit. The submit continues
// with the SAME request ID.

export interface QuestionDraft {
  readonly text: string;
  readonly name: string;
  /** Set when Submit was pressed: the request ID the continued submit must reuse. */
  readonly requestID?: string;
  /**
   * Who typed it, when signed in (#12 review round 2, B2). A draft typed
   * while signed out has no owner: it continues for whoever signs in next
   * (sign-in at Submit). A draft with an owner is read only by that viewer,
   * also after a reload or a sign-out the page did not see.
   */
  readonly uid?: string;
  /** Send was pressed signed out: after the sign-in, the page says one tap posts it. */
  readonly pressedSend?: boolean;
}

/** A signed-out Subscribe tap, continued after sign-in. */
export interface SubscribeIntent {
  readonly requestID: string;
}

type Store = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> &
  Partial<Pick<Storage, 'key' | 'length'>>;

const KEY_PREFIXES = ['askstage.draft.', 'askstage.subscribe.'];

function storage(): Store | undefined {
  try {
    return globalThis.sessionStorage ?? undefined;
  } catch {
    return undefined; // blocked storage: memory only
  }
}

export class TabDraftStore {
  private readonly memory = new Map<string, string>();

  constructor(private readonly store: Store | undefined = storage()) {}

  private key(kind: 'draft' | 'subscribe', code: string): string {
    return `askstage.${kind}.${code}`;
  }

  private read<T>(key: string): T | undefined {
    let raw = this.memory.get(key);
    if (raw === undefined) {
      try {
        raw = this.store?.getItem(key) ?? undefined;
      } catch {
        raw = undefined;
      }
    }
    if (raw === undefined) return undefined;
    try {
      return JSON.parse(raw) as T;
    } catch {
      return undefined;
    }
  }

  /** Returns whether the value is kept beyond this page (in the tab's storage). */
  private write(key: string, value: unknown | undefined): boolean {
    if (value === undefined) {
      this.memory.delete(key);
      try {
        this.store?.removeItem(key);
      } catch {
        // memory is cleared; storage may be blocked
      }
      return true;
    }
    const raw = JSON.stringify(value);
    this.memory.set(key, raw);
    if (!this.store) return false;
    try {
      this.store.setItem(key, raw);
      return true;
    } catch {
      // full or blocked: the value lives in memory for this page only
      return false;
    }
  }

  /**
   * Forgets every draft and Subscribe tap of every show in this tab: on a
   * sign-out or a switch of account (#12 review 1), so nothing passes to the
   * next viewer.
   */
  clearAll(): void {
    const keys = new Set(this.memory.keys());
    try {
      const n = this.store?.length ?? 0;
      for (let i = 0; i < n; i++) {
        const k = this.store?.key?.(i);
        if (k && KEY_PREFIXES.some((p) => k.startsWith(p))) keys.add(k);
      }
    } catch {
      // blocked storage: nothing kept there
    }
    for (const k of keys) this.write(k, undefined);
  }

  /** The draft kept for this show, if `viewer` may read it (see QuestionDraft.uid). */
  draft(code: string, viewer?: string): QuestionDraft | undefined {
    const d = this.read<QuestionDraft>(this.key('draft', code));
    if (!d || typeof d.text !== 'string' || typeof d.name !== 'string')
      return undefined;
    // Another viewer's draft is never shown. It is deleted when the viewer
    // is known to be someone else (round 3, item 5), and left alone while the
    // viewer is not known yet (signed out, or still loading).
    if (d.uid !== undefined && d.uid !== viewer) {
      if (viewer) this.saveDraft(code, undefined);
      return undefined;
    }
    return d;
  }

  /** Returns false when the draft could not be kept beyond this page. */
  saveDraft(code: string, d: QuestionDraft | undefined): boolean {
    return this.write(
      this.key('draft', code),
      d && (d.text || d.name || d.requestID) ? d : undefined,
    );
  }

  subscribeIntent(code: string): SubscribeIntent | undefined {
    const s = this.read<SubscribeIntent>(this.key('subscribe', code));
    return s && typeof s.requestID === 'string' ? s : undefined;
  }

  /** Returns false when the tap could not be kept for a sign-in round trip. */
  saveSubscribeIntent(code: string, s: SubscribeIntent | undefined): boolean {
    return this.write(this.key('subscribe', code), s);
  }
}
