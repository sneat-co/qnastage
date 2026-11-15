// A TypeScript port of the reviewer's protocol simulator (sim11.py,
// revisions 11–12, with page answers carrying removedAt as rule S5 now
// says), used by the property test. The server, Cloudflare and the network
// are modelled here; the page is the real BoardSync, driven through its
// injected clock and transport.
//
// Server: v, removedAt, open entries (CAP per page, rollover in the same
// step), closed pages with changedAt / pageChangedAt, hide or remove anywhere,
// present, pause, End (bump) and the count 60 s after End (bump); optional
// author removals after End.
// Cloudflare: per data centre, list/page answers kept 60 s by address, one
// request per address at a time (cache lock), Worker deadline 10 s; "not yet"
// is not kept. `live`: Cloudflare 5 s + instance 5 s copies.
// Checks (review M2: the oracle is the simulator's own record of what it
// delivered to each page, never the page's numbers, and it reads what the
// page renders: every row of the audience sections, text AND name):
//   I1  once any answer delivered to the page carried removedAt >= R (R = the
//       version that stripped q), q's text and name are never on screen;
//   I3  after each stamp delivery and each counts answer with version W, no
//       text stripped at a version <= W is on screen;
//   I2  after the last change (and every offline period) every page reaches
//       L = v, removed = removedAt, no closed page pending, screen text = the
//       server's public text. Exempt, as the sheet accepts (decision 2c):
//       poll-mode pages that stopped at "ended" before an author removal made
//       after End.

import type {
  BoardEntry,
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  ShowState,
  StampAnswer,
  Submissions,
} from './board-answers';
import type { BoardClock, BoardTransport, BoardView } from './board-sync';
import { renderedRows } from '../audience/audience-sections';
import { LivePoller } from './live-poller';

export interface SimPage {
  start(): void;
  onStamp(s: StampAnswer): void;
  onLive(l: LiveAnswer): void;
  connectionRestored(): void;
  view(): BoardView;
  shownTexts(): ReadonlyMap<string, string>;
}

export type SimPageFactory = (
  clock: BoardClock,
  transport: BoardTransport,
) => SimPage;

export type Mode = 'listen' | 'poll';
export type Family = 'continuous' | 'sparse';

export interface SimResult {
  readonly kind: 'ok' | 'I1' | 'I3' | 'I2';
  readonly detail?: string;
  /** Seconds from the last change to convergence. */
  readonly convergedAfter?: number;
  readonly versions: number;
  readonly exemptI2: number;
}

const CAP = 3;
const TTL = 60;
const DEADLINE = 10;
const QUIET = 300;
const N_PAGES = 3;
const N_DC = 2;

/** mulberry32: small, seedable, good enough for schedules. */
function rng(seed: number) {
  let a = seed >>> 0;
  const next = () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  return {
    random: next,
    uniform: (lo: number, hi: number) => lo + (hi - lo) * next(),
    int: (lo: number, hi: number) => lo + Math.floor(next() * (hi - lo + 1)),
    choice: <T>(xs: readonly T[]): T => xs[Math.floor(next() * xs.length)],
  };
}

type Addr =
  { kind: 'list'; v: number } | { kind: 'page'; k: number; v: number };
type Ans =
  | { kind: 'list'; a: ListAnswer }
  | { kind: 'page'; a: PageAnswer }
  | { kind: 'err' };

interface Ev {
  t: number;
  seq: number;
  fn: () => void;
}

interface Page {
  id: number;
  dc: number;
  board: SimPage;
  online: boolean;
  stopped: boolean;
  stampLast: number;
  timers: Map<number, Ev>;
  /** Oracle: the highest v and removedAt the simulator has handed this page. */
  deliveredV: number;
  deliveredRemoved: number;
  poller?: LivePoller;
}

const addrKey = (a: Addr) =>
  a.kind === 'list' ? `list/${a.v}` : `page/${a.k}/${a.v}`;

export class ProtocolSim {
  private readonly r;
  private t = 0;
  private seq = 0;
  private readonly heap: Ev[] = [];

  // server
  private v = 0;
  private removedAt = 0;
  private entries: number[] = [];
  private readonly pages = new Map<
    number,
    { q: number[]; changedAt: number }
  >();
  private readonly pca = new Map<number, number>();
  private readonly stripped = new Map<number, number>();
  private readonly approved: number[] = [];
  private readonly qloc = new Map<number, number | undefined>();
  private qn = 0;
  private state: ShowState = 'live';
  private subs: Submissions = 'open';
  private current: string | undefined;
  private ended = false;
  lastChange = 0;
  offlineUntil = 0;

  // network
  private readonly dcs: Map<string, { ans: Ans; until: number }>[] = [];
  private readonly locks: Map<string, ((a: Ans) => void)[]>[] = [];
  private readonly liveCf: ({ ans: LiveAnswer; until: number } | undefined)[] =
    [];
  private readonly inst: ({ ans: LiveAnswer; until: number } | undefined)[] = [
    undefined,
    undefined,
  ];

  private readonly P: Page[] = [];
  violation?: { kind: 'I1' | 'I3'; detail: string };

  constructor(
    seed: number,
    private readonly mode: Mode,
    private readonly family: Family,
    private readonly postEnd: boolean,
    factory: SimPageFactory,
    private readonly offline = true,
  ) {
    this.r = rng(seed);
    for (let i = 0; i < N_DC; i++) {
      this.dcs.push(new Map());
      this.locks.push(new Map());
      this.liveCf.push(undefined);
    }
    for (let i = 0; i < N_PAGES; i++) {
      const p: Page = {
        id: i,
        dc: i % N_DC,
        online: true,
        stopped: false,
        stampLast: 0,
        timers: new Map(),
        deliveredV: 0,
        deliveredRemoved: 0,
        board: undefined as unknown as SimPage,
      };
      p.board = factory(this.clockFor(p), this.transportFor(p));
      this.P.push(p);
    }
  }

  // ---------------- scheduler
  private at(dt: number, fn: () => void): Ev {
    const ev = { t: this.t + Math.max(0, dt), seq: ++this.seq, fn };
    this.push(ev);
    return ev;
  }

  private push(ev: Ev): void {
    const h = this.heap;
    h.push(ev);
    let i = h.length - 1;
    while (i > 0) {
      const p = (i - 1) >> 1;
      if (less(h[p], h[i])) break;
      [h[p], h[i]] = [h[i], h[p]];
      i = p;
    }
  }

  private pop(): Ev | undefined {
    const h = this.heap;
    if (!h.length) return undefined;
    const top = h[0];
    const last = h.pop() as Ev;
    if (h.length) {
      h[0] = last;
      let i = 0;
      for (;;) {
        const l = 2 * i + 1;
        const rr = l + 1;
        let m = i;
        if (l < h.length && less(h[l], h[m])) m = l;
        if (rr < h.length && less(h[rr], h[m])) m = rr;
        if (m === i) break;
        [h[m], h[i]] = [h[i], h[m]];
        i = m;
      }
    }
    return top;
  }

  async run(until: number): Promise<void> {
    while (this.heap.length && this.heap[0].t <= until && !this.violation) {
      const ev = this.pop() as Ev;
      this.t = ev.t;
      ev.fn();
      // Let the page's promise reactions run before the next event.
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
      if (!this.violation) for (const p of this.P) this.checkI1(p);
    }
  }

  private clockFor(p: Page): BoardClock {
    return {
      now: () => this.t * 1000,
      setTimeout: (fn, ms) => {
        const ev = this.at(ms / 1000, () => {
          p.timers.delete(ev.seq);
          fn();
        });
        p.timers.set(ev.seq, ev);
        return ev.seq;
      },
      clearTimeout: (handle) => {
        const ev = p.timers.get(handle as number);
        if (ev) {
          ev.fn = () => undefined;
          p.timers.delete(handle as number);
        }
      },
    };
  }

  // ---------------- server steps
  private bump(strip = false): void {
    this.v += 1;
    this.lastChange = this.t;
    if (strip) this.removedAt = this.v;
    if (this.mode === 'listen') {
      const stamp: StampAnswer = {
        v: this.v,
        removedAt: this.removedAt,
        state: this.state,
        submissions: this.subs,
        current: this.current ?? null,
        mode: 'listen',
      };
      for (const p of this.P) {
        if (!p.online) continue;
        const d = this.r.choice([0.1, 0.3, 0.8, 1.5, 3.0]);
        const td = Math.max(this.t + d, p.stampLast);
        p.stampLast = td;
        this.at(td - this.t, () => this.onStamp(p, stamp));
      }
    }
  }

  private approve(): void {
    if (this.ended) return;
    const q = ++this.qn;
    this.approved.push(q);
    this.entries.push(q);
    this.qloc.set(q, undefined);
    this.bump();
    if (this.entries.length >= CAP) {
      const k = this.pages.size;
      this.pages.set(k, { q: [...this.entries], changedAt: this.v });
      this.pca.set(k, this.v);
      for (const x of this.entries) this.qloc.set(x, k);
      this.entries = [];
    }
  }

  private strip(author: boolean): void {
    if (this.ended && !(author && this.postEnd)) return;
    const c = this.approved.filter((q) => !this.stripped.has(q));
    if (!c.length) return;
    const cl = c.filter((q) => this.qloc.get(q) !== undefined);
    const q =
      cl.length && this.r.random() < 0.5 ? this.r.choice(cl) : this.r.choice(c);
    this.bump(true);
    this.stripped.set(q, this.v);
    const k = this.qloc.get(q);
    if (k !== undefined) {
      (this.pages.get(k) as { changedAt: number }).changedAt = this.v;
      this.pca.set(k, this.v);
    }
  }

  private present(): void {
    if (this.ended) return;
    const c = this.approved.filter((q) => !this.stripped.has(q));
    this.current = c.length ? `q${this.r.choice(c)}` : undefined;
    this.bump();
  }

  private pause(): void {
    if (this.ended) return;
    this.subs = this.subs === 'open' ? 'paused' : 'open';
    this.bump();
  }

  private end(): void {
    if (this.ended) return;
    this.ended = true;
    this.state = 'ending';
    this.subs = 'closed';
    this.bump();
    this.at(60, () => this.count());
  }

  private count(): void {
    this.state = 'ended';
    this.current = undefined;
    this.bump();
  }

  private entry(q: number): BoardEntry {
    return { id: `q${q}`, n: q, text: `text of q${q}`, name: `author ${q}` };
  }

  private read(addr: Addr): Ans {
    const labels = { v: this.v, removedAt: this.removedAt };
    if (addr.kind === 'list') {
      if (this.v < addr.v)
        return { kind: 'list', a: { ...labels, notYet: true } };
      const pageChangedAt: Record<string, number> = {};
      for (const [k, ch] of this.pca) pageChangedAt[String(k)] = ch;
      return {
        kind: 'list',
        a: {
          ...labels,
          current: this.current,
          entries: this.entries
            .filter((q) => !this.stripped.has(q))
            .map((q) => this.entry(q)),
          pageChangedAt,
        },
      };
    }
    if (this.v < addr.v)
      return { kind: 'page', a: { ...labels, notYet: true } };
    const pg = this.pages.get(addr.k);
    if (!pg) return { kind: 'page', a: { ...labels, notFound: true } };
    return {
      kind: 'page',
      a: {
        ...labels,
        changedAt: pg.changedAt,
        entries: pg.q
          .filter((q) => !this.stripped.has(q))
          .map((q) => this.entry(q)),
      },
    };
  }

  // ---------------- network
  private leg(): number {
    return this.r.uniform(0.1, 2.0);
  }

  private transportFor(p: Page): BoardTransport {
    const req = <T>(addr: Addr) =>
      new Promise<T>((resolve, reject) => {
        const cb = (a: Ans | undefined) => {
          if (!a || a.kind === 'err') reject(new Error('failed'));
          else {
            this.delivered(p, a.a.v, a.a.removedAt);
            resolve(a.a as T);
          }
        };
        this.request(p, addr, cb);
      });
    return {
      list: (v) => req<ListAnswer>({ kind: 'list', v }),
      page: (k, v) => req<PageAnswer>({ kind: 'page', k, v }),
    };
  }

  private request(p: Page, addr: Addr, cb: (a: Ans | undefined) => void): void {
    if (!p.online) {
      this.at(0.05, () => cb(undefined));
      return;
    }
    // Lost on the way: never answered; the page's own 15 s timeout fires.
    if (this.r.random() < 0.04) return;
    this.at(this.leg(), () => this.atCf(p, addr, cb));
  }

  private atCf(p: Page, addr: Addr, cb: (a: Ans | undefined) => void): void {
    const key = addrKey(addr);
    const c = this.dcs[p.dc].get(key);
    const deliver = (a: Ans) => this.reply(p, a, cb);
    if (c && c.until > this.t) return deliver(c.ans);
    const waiting = this.locks[p.dc].get(key);
    if (waiting) {
      waiting.push(deliver);
      return;
    }
    this.locks[p.dc].set(key, [deliver]);
    const d = this.r.random() < 0.02 ? 12.0 : this.leg();
    this.at(d, () => this.atServer(p.dc, addr, d));
  }

  private atServer(dc: number, addr: Addr, spent: number): void {
    const ans: Ans = this.r.random() < 0.03 ? { kind: 'err' } : this.read(addr);
    const d = this.leg();
    this.at(d, () => this.backCf(dc, addr, ans, spent + d));
  }

  private backCf(dc: number, addr: Addr, ans: Ans, spent: number): void {
    const key = addrKey(addr);
    const w = this.locks[dc].get(key) ?? [];
    this.locks[dc].delete(key);
    let out = ans;
    if (spent > DEADLINE) out = { kind: 'err' };
    else if (ans.kind !== 'err' && !ans.a.notYet) {
      this.dcs[dc].set(key, { ans, until: this.t + TTL });
    }
    for (const f of w) f(out);
  }

  private reply(p: Page, a: Ans, cb: (a: Ans | undefined) => void): void {
    if (this.r.random() < 0.04) return; // lost on the way back
    this.at(this.leg(), () => cb(p.online ? a : undefined));
  }

  // ---------------- stamp and live
  private delivered(p: Page, v: number, removedAt: number): void {
    p.deliveredV = Math.max(p.deliveredV, v);
    p.deliveredRemoved = Math.max(p.deliveredRemoved, removedAt);
  }

  private onStamp(p: Page, s: StampAnswer): void {
    if (!p.online) return;
    this.delivered(p, s.v, s.removedAt);
    p.board.onStamp(s);
    this.checkI3(p, s.v);
  }

  /**
   * One `live` request as the network delivers it: lost (never answers, 4%),
   * rejected while offline, or answered from the Cloudflare / instance copies.
   */
  private liveRequest(p: Page): Promise<LiveAnswer> {
    return new Promise((resolve, reject) => {
      if (!p.online) {
        this.at(0.05, () => reject(new Error('offline')));
        return;
      }
      if (this.r.random() < 0.04) return; // lost: the poller's own timeout must fire
      const c = this.liveCf[p.dc];
      let ans: LiveAnswer;
      if (c && c.until > this.t) ans = c.ans;
      else {
        const i = this.r.int(0, 1);
        const ic = this.inst[i];
        if (ic && ic.until > this.t) ans = ic.ans;
        else {
          ans = {
            v: this.v,
            removedAt: this.removedAt,
            header: { code: 'k7f2xm' },
            state: this.state,
            submissions: this.subs,
            current: this.current,
            mode: this.mode,
            stampID: 'st1',
            counts: {},
            asOf: new Date(this.t * 1000).toISOString(),
            pollSeconds:
              this.state === 'ended' ? 0 : this.mode === 'listen' ? 5 : 10,
          };
          this.inst[i] = { ans, until: this.t + 5 };
        }
        this.liveCf[p.dc] = { ans, until: this.t + 5 };
      }
      this.at(this.r.uniform(0.1, 2.0), () => {
        if (!p.online) return reject(new Error('offline'));
        this.delivered(p, ans.v, ans.removedAt);
        resolve(ans);
      });
    });
  }

  /** The counts schedule is the real LivePoller (Claude review M4), with its 15 s timeout. */
  private startLive(p: Page): void {
    const poller = new LivePoller({
      clock: this.clockFor(p),
      source: { live: () => this.liveRequest(p) },
      onAnswer: (ans) => {
        p.board.onLive(ans);
        this.checkI3(p, ans.v);
        if (this.mode === 'poll' && ans.state === 'ended') p.stopped = true; // P6
      },
    });
    p.poller = poller;
    poller.start();
  }

  // ---------------- offline
  private goOff(p: Page, dur: number): void {
    if (!p.online) return;
    p.online = false;
    this.offlineUntil = Math.max(this.offlineUntil, this.t + dur);
    this.at(dur, () => this.goOn(p));
  }

  private goOn(p: Page): void {
    p.online = true;
    if (this.mode === 'listen') {
      // The listener reconnects and delivers the current note.
      this.at(this.r.choice([0.2, 1.0, 3.0]), () =>
        this.onStamp(p, {
          v: this.v,
          removedAt: this.removedAt,
          state: this.state,
          submissions: this.subs,
          current: this.current ?? null,
          mode: 'listen',
        }),
      );
    }
    p.board.connectionRestored();
    p.poller?.connectionRestored();
  }

  // ---------------- checks
  /** What is on screen: the ids whose text or name the page renders. */
  private onScreen(p: Page): Map<string, { text?: string; name?: string }> {
    const out = new Map<string, { text?: string; name?: string }>();
    for (const [id, text] of p.board.shownTexts()) out.set(id, { text });
    for (const r of renderedRows(p.board.view())) {
      if (r.text !== undefined || r.name !== undefined)
        out.set(r.id, { text: r.text, name: r.name });
    }
    return out;
  }

  private checkI1(p: Page): void {
    const removed = p.deliveredRemoved;
    for (const id of this.onScreen(p).keys()) {
      const R = this.stripped.get(Number(id.slice(1)));
      if (R !== undefined && removed >= R) {
        this.violation = {
          kind: 'I1',
          detail: `t=${this.t.toFixed(2)} page ${p.id} shows ${id} stripped at ${R}; delivered removedAt=${removed}`,
        };
        return;
      }
    }
  }

  private checkI3(p: Page, w: number): void {
    for (const id of this.onScreen(p).keys()) {
      const R = this.stripped.get(Number(id.slice(1)));
      if (R !== undefined && R <= w) {
        this.violation = {
          kind: 'I3',
          detail: `t=${this.t.toFixed(2)} page ${p.id} shows ${id} stripped at ${R} after an answer at ${w}`,
        };
        return;
      }
    }
  }

  private converged(): { ok: boolean; exempt: number } {
    const want = new Set(
      this.approved.filter((q) => !this.stripped.has(q)).map((q) => `q${q}`),
    );
    let exempt = 0;
    for (const p of this.P) {
      const vw = p.board.view();
      const ok =
        vw.listVersion === this.v &&
        vw.removed === this.removedAt &&
        vw.pagesPending.length === 0 &&
        sameSet(new Set(p.board.shownTexts().keys()), want) &&
        this.rendersTruth(p, want);
      if (ok) continue;
      if (this.mode === 'poll' && p.stopped && vw.observed < this.v) {
        exempt++;
        continue;
      }
      return { ok: false, exempt };
    }
    return { ok: true, exempt };
  }

  /** Rendered rows carry the server's text and name for each public question. */
  private rendersTruth(p: Page, want: Set<string>): boolean {
    const rows = renderedRows(p.board.view());
    // A page that reports no rows (the positive controls) is judged by
    // shownTexts alone; for BoardSync, shownTexts is built from its rows.
    if (p.board.view().rows.length === 0) return true;
    if (rows.length !== want.size) return false;
    return rows.every(
      (r) =>
        want.has(r.id) &&
        r.text === `text of ${r.id}` &&
        r.name === `author ${r.id.slice(1)}`,
    );
  }

  // ---------------- schedules
  private schedule(): void {
    const r = this.r;
    let times: number[];
    let weights: [number, number, number, number];
    let T: number;
    if (this.family === 'continuous') {
      T = r.uniform(60, 300);
      times = [];
      let t = 0;
      while (t < T) {
        t += r.uniform(1, 3);
        times.push(t);
      }
      weights = [0.45, 0.3, 0.15, 0.1];
    } else {
      T = r.uniform(30, 150);
      const n = r.int(5, 30);
      times = Array.from({ length: n }, () => r.uniform(0, T)).sort(
        (a, b) => a - b,
      );
      weights = [0.5, 0.35, 0.1, 0.05];
    }
    for (const t of times) {
      const x = r.random();
      let fn: () => void;
      if (x < weights[0]) fn = () => this.approve();
      else if (x < weights[0] + weights[1]) {
        const author = r.random() < 0.5;
        fn = () => this.strip(author);
      } else if (x < 1 - weights[3]) fn = () => this.present();
      else fn = () => this.pause();
      this.at(t, fn);
    }
    if (r.random() < 0.6) {
      const e = Math.max(1, Math.max(...times) + r.uniform(-30, 20));
      this.at(e, () => this.end());
      const n = r.int(0, 3);
      for (let i = 0; i < n; i++)
        this.at(e + r.uniform(1, 120), () => this.strip(true));
    }
    for (const p of this.P) {
      this.at(r.uniform(0, 3), () => this.startLive(p));
      this.at(r.uniform(0, 2), () => p.board.start());
      const n = this.offline ? r.int(0, 2) : 0;
      for (let i = 0; i < n; i++) {
        const dur = r.choice([2, 10, 45, 120]);
        this.at(r.uniform(0, T + 60), () => this.goOff(p, dur));
      }
    }
  }

  async play(): Promise<SimResult> {
    this.schedule();
    let t = 0;
    let first: number | undefined;
    let t0seen: number | undefined;
    let exempt = 0;
    while (t <= 800) {
      await this.run(t);
      if (this.violation) {
        return {
          kind: this.violation.kind,
          detail: this.violation.detail,
          versions: this.v,
          exemptI2: 0,
        };
      }
      const t0 = Math.max(this.lastChange, this.offlineUntil);
      if (t0 !== t0seen) {
        t0seen = t0;
        first = undefined;
      }
      if (t >= t0 && first === undefined) {
        const c = this.converged();
        if (c.ok) {
          first = t;
          exempt = c.exempt;
        }
      }
      if (t >= t0 + QUIET) break;
      t += 1;
    }
    const end = this.converged();
    if (first === undefined || !end.ok) {
      const pages = this.P.map((p) => {
        const vw = p.board.view();
        return `[page ${p.id} L=${vw.listVersion} removed=${vw.removed} pending=${vw.pagesPending.join(',')} stopped=${p.stopped}]`;
      }).join(' ');
      return {
        kind: 'I2',
        detail: `server v=${this.v} removedAt=${this.removedAt} ${pages}`,
        versions: this.v,
        exemptI2: 0,
      };
    }
    return {
      kind: 'ok',
      convergedAfter: first - (t0seen ?? 0),
      versions: this.v,
      exemptI2: exempt,
    };
  }
}

function less(a: Ev, b: Ev): boolean {
  return a.t < b.t || (a.t === b.t && a.seq < b.seq);
}

function sameSet(a: Set<string>, b: Set<string>): boolean {
  if (a.size !== b.size) return false;
  for (const x of a) if (!b.has(x)) return false;
  return true;
}
