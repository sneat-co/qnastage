// The public answers the audience page reads, in ONE file so they can be
// aligned with the backend's read side in a single edit.
//
// Source: backstage docs/qnastage/STORAGE_SHEETS.md, Appendix P (rules S1–S5,
// "What live contains", "What list/{V} contains"), and the JSON tags of the
// slice-2 read side on qnastage main (1e62c387): facade4qnastage
// LiveByCode → LiveAnswer (T6), ListByCode → ListAnswer (T6b), PageByCode →
// PageAnswer (T6c), all embedding Labels {v, removedAt}; dbo4qnastage StampDbo,
// Entry and the Stamp*/Submissions*/StatusOf* constants. Matched field for
// field. EndShow (T7) leaves the stamp at "ending", then "ended" after
// CountUsage, with `current` null. The HTTP routes come with the VM's HTTP
// slice; their paths are stubbed in audience-source.ts.

/** S5: every answer of any kind carries both labels, from one read of `open`. */
export interface BoardLabels {
  /** The list version the answer was built from. */
  readonly v: number;
  /** The version of the latest hide or removal, from the same read. */
  readonly removedAt: number;
}

/**
 * Stamp `state` values (dbo4qnastage Stamp*). Owner, 2026-11-15: planning →
 * scheduled → live → ended; cancelled only from scheduled; no way back.
 * 'planning' is NEW and has no backend value yet: its stored value and where
 * a planning show lives are pending the owner's layout (VM 06:55Z), so the
 * string may change when the backend adds it.
 */
export type ShowState =
  'planning' | 'scheduled' | 'live' | 'ending' | 'ended' | 'cancelled';

/** Submissions (dbo4qnastage Submissions*). Paused and closed stop submissions only. */
export type Submissions = 'open' | 'paused' | 'closed';

/** Stamp `mode` (decision 3): fixed when the show is created. */
export type BoardMode = 'listen' | 'poll';

/**
 * The public note at `ext/qnastage/showStamps/{stampID}` (decision 2a/2b),
 * read directly from the database by a listening page (dbo4qnastage.StampDbo).
 */
export interface StampAnswer extends BoardLabels {
  readonly at?: string;
  readonly state: ShowState;
  readonly submissions: Submissions;
  readonly current?: string | null;
  readonly mode: BoardMode;
}

/** T6 `live` header (facade4qnastage.LiveHeader). */
export interface LiveHeader {
  readonly title?: string;
  /** The show's agenda (Sheet 1c, T-7); absent when the show has none. */
  readonly description?: string;
  /** RFC 3339; absent (Go omitzero) when the happening is not found. */
  readonly start?: string;
  readonly code: string;
}

/** T6 `GET /v0/qnastage/board/{code}/live` (facade4qnastage.LiveAnswer). No question text. */
export interface LiveAnswer extends BoardLabels {
  readonly header: LiveHeader;
  readonly state: ShowState;
  readonly submissions: Submissions;
  readonly current?: string;
  readonly mode: BoardMode;
  readonly stampID: string;
  /** Vote count by question ID, approved and not hidden. */
  readonly counts: Readonly<Record<string, number>>;
  readonly boostRanking?: {
    readonly available: boolean;
    readonly scores?: Readonly<Record<string, number>>;
  };
  /** RFC 3339: when the counts were read. */
  readonly asOf: string;
  /** Once live: `none` is a show with nothing streamed out, for invited viewers. */
  readonly streamMode?: 'rtmp' | 'none';
  /** True while someone with broadcast consent is on stage; false shows viewers "Starting soon". */
  readonly onAir?: boolean;
  /** When to ask again; 0 means never (ended, cancelled). */
  readonly pollSeconds: number;
  /** The host's public watch links (stream.watch), in the host's order. */
  readonly watch?: readonly StreamWatch[];
}

/** One of stream.watch (dbo4qnastage.StreamWatch): a YouTube video or a Twitch channel. */
export interface StreamWatch {
  readonly platform: 'youtube' | 'twitch';
  readonly videoID?: string;
  readonly channel?: string;
  readonly interval?: number;
  readonly offsetSec?: number;
  readonly source?: 'host';
}

/** One approved question in `open.entries` or a closed page (dbo4qnastage.Entry). T6b/T6c leave hidden entries out. */
export interface BoardEntry {
  readonly clip?: string;
  readonly sec?: number;
  readonly src?: 'ai' | 'viewer';
  readonly ai?: string;
  readonly id: string;
  /** The approval number, from 1. */
  readonly n: number;
  readonly text?: string;
  readonly name?: string;
  /** RFC 3339: when it was approved. */
  readonly at?: string;
  /** Hidden entries carry no text; the server leaves them out of answers. */
  readonly hidden?: boolean;
}

/** Short statuses in `open.statusOf` (dbo4qnastage StatusOf*). */
export type ShortStatus = 'p' | 'f' | 'h';

/** T6b `GET /v0/qnastage/board/{code}/list/{V}` (facade4qnastage.ListAnswer). */
export interface ListAnswer extends BoardLabels {
  /** S2: `open` was below the asked version; only the labels are set. */
  readonly notYet?: boolean;
  readonly current?: string;
  readonly entries?: readonly BoardEntry[];
  readonly statusOf?: Readonly<Record<string, ShortStatus | string>>;
  /** Closed page k (as a decimal string) → the list version of its last change. */
  readonly pageChangedAt?: Readonly<Record<string, number>>;
}

/** T6c `GET /v0/qnastage/board/{code}/page/{k}/{V}` (facade4qnastage.PageAnswer). */
export interface PageAnswer extends BoardLabels {
  readonly notYet?: boolean;
  /** k is not a closed page (S3's 404, carried as a field with the labels). */
  readonly notFound?: boolean;
  readonly changedAt?: number;
  readonly entries?: readonly BoardEntry[];
}

/** Limits from Appendix A (decision 4, approved 2026-11-14); const4qnastage. */
export const QUESTION_TEXT_MAX_CHARS = 300;
export const DISPLAY_NAME_MAX_CHARS = 40;
export const WAITING_QUESTIONS_PER_PERSON = 3;
/** Video question length (owner, 2026-11-14); clips are not built yet. */
export const VIDEO_QUESTION_MAX_SECONDS = 30;
