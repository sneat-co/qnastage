// The audience page's version protocol: page rules P0–P6 of backstage
// docs/askstage/STORAGE_SHEETS.md, Appendix P ("The version protocol"),
// revision 13. Pure TypeScript: no Angular, no network, no timers of its own.
// The clock and the transport are injected, so the same code runs in the
// browser and in the property test that ports the reviewer's simulator.
//
// The page keeps three numbers (the sheet's names):
// - observed: the highest `v` it has seen;
// - removed:  the highest `removedAt` it has seen;
// - L:        the `v` of the list it shows (-1 before the first list).

import type {
  BoardEntry,
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  ShowState,
  StampAnswer,
  Submissions,
} from './board-answers';

/** Injectable time source. Milliseconds. */
export interface BoardClock {
  now(): number;
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

/** Injectable fetches of the cached public answers (Appendix P routes). */
export interface BoardTransport {
  /** `list/{V}`. Resolves with any answer, "not yet" included; rejects on failure. */
  list(version: number): Promise<ListAnswer>;
  /** `page/{k}/{V}`. Resolves with any answer, "not yet" and "not found" included. */
  page(k: number, version: number): Promise<PageAnswer>;
}

export const BOARD_TIMING = {
  /** P2: a newly seen version is asked for at most once per 3 s. */
  spacingMs: 3_000,
  /** P5: retries after 1, 2, 4, … s. */
  retryStartMs: 1_000,
  /** P5: … up to 30 s. */
  retryMaxMs: 30_000,
  /** A request with no answer after 15 s counts as failed (Appendix P, details). */
  requestTimeoutMs: 15_000,
} as const;

/** A question's text after its author asked for removal (dbo4askstage.RemovedText). */
export const REMOVED_TEXT = "removed at the author's request";

/** One question on screen. `text` and `name` are absent while text is withheld (P1). */
export interface BoardRow {
  readonly clip?: string;
  readonly sec?: number;
  readonly src?: 'ai' | 'viewer';
  readonly ai?: string;
  readonly id: string;
  readonly n: number;
  readonly text?: string;
  readonly name?: string;
  readonly at?: string;
  /** Closed page number, or undefined for the newest entries in `open`. */
  readonly page?: number;
  readonly status?: string;
  /** Present only for questions on screen (P6). */
  readonly votes?: number;
  readonly rankScore?: number;
}

export interface BoardView {
  readonly boostRank?: 'available' | 'unavailable';
  /** False while `removed` > `L` (P1) or before the first list: show no question text. */
  readonly textShown: boolean;
  /** True while `observed` > `L`: a newer list is being fetched. */
  readonly updating: boolean;
  readonly rows: readonly BoardRow[];
  /**
   * Questions the host hid: id, n and status 'h' only, never in `rows` (no
   * list shows them). Present only when there are any; the boost panel needs
   * them so a viewer can release credits reserved before the hide.
   */
  readonly hiddenRows?: readonly BoardRow[];
  /** Closed pages the shown list names that are blank or held (being fetched). */
  readonly pagesPending: readonly number[];
  readonly state?: ShowState;
  readonly submissions?: Submissions;
  readonly current?: string;
  readonly observed: number;
  readonly removed: number;
  readonly listVersion: number;
  /** When the counts on screen were read (ms since the epoch), from `live`'s `asOf`. */
  readonly countsAsOf?: number;
}

export interface BoardSyncOptions {
  readonly clock: BoardClock;
  readonly transport: BoardTransport;
  /** Called after every change to what `view()` returns. */
  readonly onChange?: () => void;
}

interface Timer {
  readonly handle: unknown;
  readonly when: number;
}

interface ShownPage {
  readonly label: number;
  readonly entries: readonly BoardEntry[];
}

export class BoardSync {
  private readonly clock: BoardClock;
  private readonly transport: BoardTransport;
  private readonly onChange?: () => void;

  private observed = 0;
  private removed = 0;
  private L = -1;
  private list?: ListAnswer;
  private readonly shown = new Map<number, ShownPage>();
  private readonly held = new Map<number, PageAnswer>();

  private lastListRequest = Number.NEGATIVE_INFINITY;
  private listTimer?: Timer;
  private listBackoff: number = BOARD_TIMING.retryStartMs;
  private readonly pageTimers = new Map<number, Timer>();
  private readonly pageBackoff = new Map<number, number>();

  // P6: public fields from the source with the highest v.
  private fieldsV = -1;
  private state?: ShowState;
  private submissions?: Submissions;
  private currentV = -1;
  private current?: string;

  private counts: Readonly<Record<string, number>> = {};
  private rank?: LiveAnswer['boostRanking'];
  private rankVersion = -1;
  // The ranking taken before `rank`, kept while it still matches the rows shown.
  private prevRank?: LiveAnswer['boostRanking'];
  private prevRankVersion = -1;
  private countsAsOf = Number.NEGATIVE_INFINITY;

  private stopped = false;
  /** Request deadlines in flight, cleared by stop(). */
  private readonly deadlines = new Set<unknown>();

  constructor(options: BoardSyncOptions) {
    this.clock = options.clock;
    this.transport = options.transport;
    this.onChange = options.onChange;
  }

  /** Asks for the first list (`observed` 0 > `L` −1). */
  start(): void {
    this.p2();
  }

  /** Stops every timer; later answers are ignored. */
  stop(): void {
    this.stopped = true;
    if (this.listTimer) {
      this.clock.clearTimeout(this.listTimer.handle);
      this.listTimer = undefined;
    }
    for (const t of this.pageTimers.values()) {
      this.clock.clearTimeout(t.handle);
    }
    this.pageTimers.clear();
    for (const h of this.deadlines) this.clock.clearTimeout(h);
    this.deadlines.clear();
  }

  /** A delivery of the public note (listen mode). */
  onStamp(stamp: StampAnswer): void {
    if (this.stopped) return;
    this.takeFields(stamp.v, stamp.state, stamp.submissions);
    this.takeCurrent(stamp.v, stamp.current ?? undefined);
    this.raise(stamp.v, stamp.removedAt);
    this.changed();
  }

  /** A `live` answer (counts and the stamp's fields; no question text). */
  onLive(live: LiveAnswer): void {
    if (this.stopped) return;
    this.takeFields(live.v, live.state, live.submissions);
    this.takeCurrent(live.v, live.current);
    this.raise(live.v, live.removedAt);
    // The page ignores counts older than the ones it shows.
    const asOf = Date.parse(live.asOf);
    if (!(asOf < this.countsAsOf)) {
      this.countsAsOf = Number.isNaN(asOf) ? this.countsAsOf : asOf;
      this.counts = live.counts ?? {};
      // Keep, as the previous ranking, one that still matches the rows shown.
      if (
        live.v !== this.rankVersion &&
        (this.rankVersion === this.L || this.prevRankVersion !== this.L)
      ) {
        this.prevRank = this.rank;
        this.prevRankVersion = this.rankVersion;
      }
      this.rank = Number.isFinite(asOf) ? live.boostRanking : undefined;
      this.rankVersion = live.v;
    }
    this.changed();
  }

  /** P5: the connection came back; every outstanding request is sent again at once. */
  connectionRestored(): void {
    if (this.stopped) return;
    if (this.observed > this.L) {
      if (this.listTimer) {
        this.clock.clearTimeout(this.listTimer.handle);
        this.listTimer = undefined;
      }
      this.sendList();
    }
    for (const k of this.closedPages()) {
      if (this.pageOutstanding(k)) this.askPage(k);
    }
  }

  view(): BoardView {
    // A cancelled show's page lists no questions (the owner, 2026-11-15):
    // whatever list, pages or counts the page still holds, none is shown.
    const cancelled = this.state === 'cancelled';
    const textShown = this.textShown();
    const rows: BoardRow[] = [];
    const hiddenRows: BoardRow[] = [];
    const statusOf = this.list?.statusOf ?? {};
    const add = (e: BoardEntry, page?: number) => {
      if (e.hidden) {
        hiddenRows.push({ id: e.id, n: e.n, status: 'h' });
        return;
      }
      // Two literals, not an object spread: the Angular test build lowers a
      // spread to slow descriptor-copying helpers, which made this loop most
      // of the property run's time. Same keys, same order.
      rows.push(
        textShown
          ? {
              id: e.id,
              n: e.n,
              text: e.text,
              clip: e.clip,
              sec: e.sec,
              src: e.src,
              ai: e.ai,
              name: e.name,
              at: e.at,
              page,
              status: statusOf[e.id],
              votes: this.counts[e.id],
            }
          : {
              id: e.id,
              n: e.n,
              at: e.at,
              page,
              status: statusOf[e.id],
              votes: this.counts[e.id],
            },
      );
    };
    if (this.list && !cancelled) {
      // Only the closed pages the shown list names (a page it no longer
      // names is not shown, whatever is kept for it).
      for (const k of this.closedPages()) {
        for (const e of this.shown.get(k)?.entries ?? []) add(e, k);
      }
      for (const e of this.list.entries ?? []) add(e);
    }
    const current = cancelled ? undefined : this.current;
    const scored = textShown ? this.consistentScores(rows, current) : undefined;
    return {
      textShown,
      ...(this.rank && {
        boostRank: scored ? ('available' as const) : ('unavailable' as const),
      }),
      updating: this.observed > this.L,
      // Either every ranked row carries a score from the rows' own version,
      // or none does: the page never mixes credit scores with plain votes.
      ...(hiddenRows.length > 0 && { hiddenRows }),
      rows: scored
        ? rows.map((row) =>
            scored[row.id] !== undefined
              ? { ...row, rankScore: scored[row.id] }
              : row,
          )
        : rows,
      pagesPending: cancelled
        ? []
        : this.closedPages().filter((k) => this.pageOutstanding(k)),
      state: this.state,
      submissions: this.submissions,
      current,
      observed: this.observed,
      removed: this.removed,
      listVersion: this.L,
      countsAsOf: Number.isFinite(this.countsAsOf)
        ? this.countsAsOf
        : undefined,
    };
  }

  /**
   * The credit scores for the rows shown, from a ranking of the rows' own list
   * version (the latest, else the one before it), and only when that ranking
   * scores every row the audience ranks (not on air, finished or hidden; the
   * backend scores a removed question by its votes, in the same snapshot).
   * Undefined, and the rows are shown by votes alone, when the latest answer
   * has no ranking (it stopped, e.g. at End) or no ranking matches the rows.
   */
  private consistentScores(
    rows: readonly BoardRow[],
    current: string | undefined,
  ): Readonly<Record<string, number>> | undefined {
    if (!this.rank) return undefined;
    const rank =
      this.rankVersion === this.L
        ? this.rank
        : this.prevRankVersion === this.L
          ? this.prevRank
          : undefined;
    if (!rank?.available) return undefined;
    const scores: Record<string, number> = {};
    for (const row of rows) {
      if (row.id === current || row.status === 'f' || row.status === 'h')
        continue;
      const score = rank.scores?.[row.id];
      if (score === undefined || !Number.isFinite(score) || score < 0)
        return undefined;
      scores[row.id] = score;
    }
    return scores;
  }

  /** The question texts on screen now, by question ID (for checks and tests). */
  shownTexts(): ReadonlyMap<string, string> {
    const out = new Map<string, string>();
    for (const r of this.view().rows) {
      if (r.text !== undefined) out.set(r.id, r.text);
    }
    return out;
  }

  // ---- P0: every answer raises both numbers, first; then P1 (in view) and P2.
  // A list answer passes ask=false: its own rule (P3, or P5's retry) decides
  // when to ask again, so a dropped answer keeps its backoff instead of P2
  // asking at once.
  private raise(v: number, removedAt: number, ask = true): void {
    if (v > this.observed) this.observed = v;
    if (removedAt > this.removed) this.removed = removedAt;
    if (ask) this.p2();
  }

  // ---- P1: whenever removed > L, no question text at all.
  private textShown(): boolean {
    return !!this.list && this.removed <= this.L;
  }

  // ---- P2: whenever observed > L, ask list/{observed}: at once if the
  // previous list request was at least 3 s ago, otherwise at the 3 s mark.
  private p2(): void {
    if (this.stopped || this.observed <= this.L) return;
    this.setListTimer(
      Math.max(this.clock.now(), this.lastListRequest + BOARD_TIMING.spacingMs),
    );
  }

  private setListTimer(when: number): void {
    if (this.listTimer && this.listTimer.when <= when) return;
    if (this.listTimer) this.clock.clearTimeout(this.listTimer.handle);
    const handle = this.clock.setTimeout(
      () => this.fireList(handle),
      Math.max(0, when - this.clock.now()),
    );
    this.listTimer = { handle, when };
  }

  private fireList(handle: unknown): void {
    if (this.stopped || this.listTimer?.handle !== handle) return;
    this.listTimer = undefined;
    if (this.observed <= this.L) return;
    this.sendList();
  }

  private sendList(): void {
    this.lastListRequest = this.clock.now();
    this.send(
      this.transport.list(this.observed),
      (a) => this.onList(a),
      () => this.listRetry(),
    );
  }

  // ---- P5 for the list: 1, 2, 4 … 30 s, without P2's spacing.
  private listRetry(): void {
    if (this.stopped || this.observed <= this.L) return;
    const b = this.listBackoff;
    this.listBackoff = Math.min(BOARD_TIMING.retryMaxMs, b * 2);
    this.setListTimer(this.clock.now() + b);
  }

  // ---- P3: take a list.
  private onList(a: ListAnswer): void {
    this.raise(a.v, a.removedAt, false);
    if (a.notYet) {
      this.listRetry();
      this.changed();
      return;
    }
    this.takeCurrent(a.v, a.current);
    // Shown if newer than what is shown and holding no text removed at any
    // version the page knows of, even if below observed.
    if (!(a.v > this.L && a.v >= this.removed)) {
      this.listRetry();
      this.changed();
      return;
    }
    this.listBackoff = BOARD_TIMING.retryStartMs;
    this.L = a.v;
    this.list = a;
    const pca = a.pageChangedAt ?? {};
    // A page the list no longer names is dropped with its timer and backoff
    // (a cancelled show's list names none: slice 8).
    for (const k of new Set([
      ...this.shown.keys(),
      ...this.held.keys(),
      ...this.pageTimers.keys(),
    ])) {
      if (String(k) in pca) continue;
      this.shown.delete(k);
      this.held.delete(k);
      this.pageBackoff.delete(k);
      const t = this.pageTimers.get(k);
      if (t) this.clock.clearTimeout(t.handle);
      this.pageTimers.delete(k);
    }
    for (const key of Object.keys(pca)) {
      const k = Number(key);
      const changedAt = pca[key];
      const sh = this.shown.get(k);
      if (!sh || sh.label < changedAt) {
        // Blanked at once; a held answer is checked again, else asked for.
        this.shown.delete(k);
        const h = this.held.get(k);
        this.held.delete(k);
        if (h && this.pageOk(k, h.v)) {
          this.showPage(k, h);
        } else {
          this.askPage(k);
        }
      }
    }
    // Every other held page is checked again: shown, or dropped (what is
    // shown for it is already at least as new as the list requires).
    for (const [k, h] of [...this.held]) {
      this.held.delete(k);
      if (this.pageOk(k, h.v)) this.showPage(k, h);
    }
    this.p2();
    this.changed();
  }

  // ---- P4: take a page.
  private pageOk(k: number, w: number): boolean {
    const changedAt = this.list?.pageChangedAt?.[String(k)];
    return changedAt !== undefined && w >= changedAt && this.L >= this.removed;
  }

  private showPage(k: number, a: PageAnswer): void {
    const sh = this.shown.get(k);
    if (sh && sh.label > a.v) return;
    this.shown.set(k, { label: a.v, entries: a.entries ?? [] });
    this.pageBackoff.delete(k);
  }

  private askPage(k: number): void {
    const changedAt = this.list?.pageChangedAt?.[String(k)];
    if (changedAt === undefined) return;
    const t = this.pageTimers.get(k);
    if (t) {
      this.clock.clearTimeout(t.handle);
      this.pageTimers.delete(k);
    }
    this.send(
      this.transport.page(k, changedAt),
      (a) => this.onPage(k, a),
      () => this.pageRetry(k),
    );
  }

  private onPage(k: number, a: PageAnswer): void {
    this.raise(a.v, a.removedAt);
    if (a.notYet || a.notFound) {
      this.pageRetry(k);
    } else if (this.pageOk(k, a.v)) {
      this.showPage(k, a);
      this.held.delete(k);
    } else {
      this.held.set(k, a);
      this.pageRetry(k);
    }
    this.changed();
  }

  private closedPages(): number[] {
    return Object.keys(this.list?.pageChangedAt ?? {})
      .map(Number)
      .sort((a, b) => a - b);
  }

  private pageOutstanding(k: number): boolean {
    const changedAt = this.list?.pageChangedAt?.[String(k)];
    return changedAt !== undefined && (!this.shown.has(k) || this.held.has(k));
  }

  // ---- P5 for a page: each on its own.
  private pageRetry(k: number): void {
    if (this.stopped || !this.pageOutstanding(k) || this.pageTimers.has(k)) {
      return;
    }
    const b = this.pageBackoff.get(k) ?? BOARD_TIMING.retryStartMs;
    this.pageBackoff.set(k, Math.min(BOARD_TIMING.retryMaxMs, b * 2));
    const handle = this.clock.setTimeout(() => {
      if (this.stopped || this.pageTimers.get(k)?.handle !== handle) return;
      this.pageTimers.delete(k);
      if (this.pageOutstanding(k)) this.askPage(k);
    }, b);
    this.pageTimers.set(k, { handle, when: this.clock.now() + b });
  }

  // ---- P6: public fields from the highest v seen.
  private takeFields(v: number, state: ShowState, submissions: Submissions) {
    if (v < this.fieldsV) return;
    this.fieldsV = v;
    this.state = state;
    this.submissions = submissions;
  }

  private takeCurrent(v: number, current: string | undefined) {
    if (v < this.currentV) return;
    this.currentV = v;
    this.current = current || undefined;
  }

  /**
   * Sends one request. A request with no answer after 15 s counts as failed
   * and is retried; an answer that still arrives later is taken like any
   * other (P0 first), because every rule decides from the answer's labels.
   */
  private send<T>(
    request: Promise<T>,
    onAnswer: (a: T) => void,
    onFail: () => void,
  ): void {
    let failed = false;
    const fail = () => {
      if (failed || this.stopped) return;
      failed = true;
      onFail();
    };
    const timeout = this.clock.setTimeout(() => {
      this.deadlines.delete(timeout);
      fail();
    }, BOARD_TIMING.requestTimeoutMs);
    this.deadlines.add(timeout);
    const settle = () => {
      this.clock.clearTimeout(timeout);
      this.deadlines.delete(timeout);
    };
    request.then(
      (a) => {
        settle();
        if (!this.stopped) onAnswer(a);
      },
      () => {
        settle();
        fail();
      },
    );
  }

  private changed(): void {
    this.onChange?.();
  }
}
