// @vitest-environment node
//
// Property test: the reviewer's simulator invariants (sim11.py, revisions
// 11–12), run against the real BoardSync over random schedules.
//   I1  removed text is never shown after the removal has been seen;
//   I2  every page converges once changes stop;
//   I3  removed text is hidden within one note delivery (stamp or counts).
// CI runs 500 seeds × 8 combinations = 4,000 schedules. BOARD_SIM_SEEDS
// changes the seeds per combination. The ≥100,000-schedule run is a separate
// target: `nx run ext-amastage-runtime:test-property-big`.

import { describe, expect, it } from 'vitest';
import type {
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from './board-answers';
import {
  type Family,
  type Mode,
  ProtocolSim,
  type SimPage,
  type SimResult,
} from './board-sim.testing';
import {
  BoardSync,
  type BoardClock,
  type BoardTransport,
  type BoardView,
} from './board-sync';

const env = (
  globalThis as { process?: { env: Record<string, string | undefined> } }
).process?.env;
const SEEDS = Number(env?.['BOARD_SIM_SEEDS'] ?? 500);

const realPage = (clock: BoardClock, transport: BoardTransport): SimPage =>
  new BoardSync({ clock, transport });

async function runMany(
  mode: Mode,
  family: Family,
  postEnd: boolean,
  seeds: number,
  factory = realPage,
  offline = true,
): Promise<SimResult[]> {
  const out: SimResult[] = [];
  for (let seed = 1; seed <= seeds; seed++) {
    out.push(
      await new ProtocolSim(
        seed,
        mode,
        family,
        postEnd,
        factory,
        offline,
      ).play(),
    );
  }
  return out;
}

describe('BoardSync against the protocol simulator', () => {
  const combos: [Mode, Family, boolean][] = [];
  for (const mode of ['listen', 'poll'] as Mode[]) {
    for (const family of ['continuous', 'sparse'] as Family[]) {
      for (const postEnd of [false, true]) combos.push([mode, family, postEnd]);
    }
  }

  it.each(combos)(
    'I1, I2, I3 hold: mode=%s family=%s removals after End=%s',
    async (mode, family, postEnd) => {
      const results = await runMany(mode, family, postEnd, SEEDS);
      const bad = results
        .map((r, i) => ({ seed: i + 1, ...r }))
        .filter((r) => r.kind !== 'ok');
      expect(bad).toEqual([]);
      const versions = results.reduce((s, r) => s + r.versions, 0);
      expect(versions).toBeGreaterThan(SEEDS * 5);
      // Convergence time is reported like the simulator's conv_max.
      const conv = results
        .map((r) => r.convergedAfter ?? 0)
        .sort((a, b) => a - b);
      expect(conv[conv.length - 1]).toBeLessThan(300);
    },
    600_000,
  );

  it('exempts only poll pages stopped at "ended" before a removal after End', async () => {
    // 100 seeds each: this checks where the exemption appears, not safety.
    const EX = Math.min(SEEDS, 100);
    const results = await runMany('poll', 'sparse', true, EX);
    const exempt = results.reduce((s, r) => s + r.exemptI2, 0);
    // The accepted window exists (as in the reviewer's runs) …
    expect(exempt).toBeGreaterThan(0);
    // … and never appears without removals after End or in listen mode.
    for (const [mode, postEnd] of [
      ['poll', false],
      ['listen', true],
    ] as [Mode, boolean][]) {
      const rs = await runMany(mode, 'sparse', postEnd, EX);
      expect(rs.reduce((s, r) => s + r.exemptI2, 0)).toBe(0);
    }
  }, 600_000);
});

// Positive controls: a page that breaks the rules must be caught, so the
// checks above are not vacuous (the reviewer's MUT switches).
class NaivePage implements SimPage {
  private observed = 0;
  private removed = 0;
  private L = -1;
  private texts = new Map<string, string>();
  private readonly pages = new Map<string, Map<string, string>>();
  private readonly labels = new Map<string, number>();
  private pca: Record<string, number> = {};

  constructor(
    private readonly transport: BoardTransport,
    private readonly broken: 'noRemovedCheck' | 'noRetry',
  ) {}

  start(): void {
    this.ask();
  }
  onStamp(s: StampAnswer): void {
    this.raise(s.v, s.removedAt);
  }
  onLive(l: LiveAnswer): void {
    this.raise(l.v, l.removedAt);
  }
  connectionRestored(): void {
    this.ask();
  }
  view(): BoardView {
    return {
      textShown: true,
      updating: this.observed > this.L,
      rows: [],
      pagesPending: [],
      observed: this.observed,
      removed: this.removed,
      listVersion: this.L,
    };
  }
  shownTexts(): ReadonlyMap<string, string> {
    // noRetry keeps P1 (and P3/P4's checks below), so only P5 is broken.
    if (this.broken === 'noRetry' && this.removed > this.L) return new Map();
    const out = new Map(this.texts);
    for (const p of this.pages.values()) for (const [k, v] of p) out.set(k, v);
    return out;
  }
  private raise(v: number, removedAt: number): void {
    const seen = v > this.observed;
    this.observed = Math.max(this.observed, v);
    this.removed = Math.max(this.removed, removedAt);
    // noRetry asks only for a newly seen version, never again for the same one.
    if (this.observed > this.L && (seen || this.broken !== 'noRetry'))
      this.ask();
  }
  private ask(): void {
    this.transport.list(this.observed).then(
      (a) => this.onList(a),
      () => (this.broken === 'noRetry' ? undefined : this.ask()),
    );
  }
  private onList(a: ListAnswer): void {
    this.raise(a.v, a.removedAt);
    if (a.notYet || a.v <= this.L) return;
    if (this.broken === 'noRetry' && a.v < this.removed) return;
    this.L = a.v;
    this.pca = { ...(a.pageChangedAt ?? {}) };
    this.texts = new Map((a.entries ?? []).map((e) => [e.id, e.text ?? '']));
    for (const [k, ch] of Object.entries(a.pageChangedAt ?? {})) {
      if (this.broken === 'noRetry') {
        if ((this.labels.get(k) ?? -1) >= ch) continue;
        this.pages.delete(k);
        this.labels.delete(k);
      }
      this.transport.page(Number(k), ch).then(
        (p: PageAnswer) => {
          this.raise(p.v, p.removedAt);
          if (!p.entries) return;
          if (
            this.broken === 'noRetry' &&
            (p.v < (this.pca[k] ?? ch) || this.L < this.removed)
          )
            return;
          this.labels.set(k, p.v);
          this.pages.set(
            k,
            new Map(p.entries.map((e) => [e.id, e.text ?? ''])),
          );
        },
        () => undefined,
      );
    }
  }
}

describe('the checks catch broken pages', () => {
  it('flags I1 or I3 when a page shows lists without the removedAt check (no P1/P3)', async () => {
    const rs = await runMany(
      'listen',
      'continuous',
      false,
      10,
      (_c, t) => new NaivePage(t, 'noRemovedCheck'),
    );
    expect(rs.some((r) => r.kind === 'I1' || r.kind === 'I3')).toBe(true);
  }, 120_000);

  it('flags I2 when a page never retries a failed request (no P5)', async () => {
    const rs = await runMany(
      'poll',
      'continuous',
      false,
      10,
      (_c, t) => new NaivePage(t, 'noRetry'),
    );
    expect(rs.some((r) => r.kind === 'I2')).toBe(true);
    // Only convergence breaks: privacy (P1, P3, P4) is intact in this page.
    expect(rs.every((r) => r.kind === 'ok' || r.kind === 'I2')).toBe(true);
  }, 120_000);
});
