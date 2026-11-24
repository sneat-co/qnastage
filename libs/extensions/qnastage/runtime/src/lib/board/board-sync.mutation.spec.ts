// @vitest-environment node
//
// Review M2: isolated mutations of the ACTUAL board-sync.ts. Each mutant is
// the real source with one rule broken, transpiled in memory. Every mutant
// must be caught: by the simulator's independent oracle, or, for the two
// checks that P1 masks on screen, by a rule-level scenario.

import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import ts from 'typescript';
import { describe, expect, it } from 'vitest';
import {
  FakeClock,
  FakeTransport,
  entry,
  flush,
  stamp,
} from './board-fakes.testing';
import { type Family, type Mode, ProtocolSim } from './board-sim.testing';
import type {
  BoardSync as RealBoardSync,
  BoardSyncOptions,
} from './board-sync';

type BoardSyncClass = new (o: BoardSyncOptions) => RealBoardSync;

// The test runner may bundle this file elsewhere, so the source is found
// from the working directory (the workspace or the project root).
function sourcePath(): string {
  const rel = 'libs/extensions/qnastage/runtime/src/lib/board/board-sync.ts';
  for (let dir = process.cwd(); ; dir = dirname(dir)) {
    for (const p of [join(dir, rel), join(dir, 'src/lib/board/board-sync.ts')])
      if (existsSync(p)) return p;
    if (dirname(dir) === dir)
      throw new Error(`board-sync.ts not found from ${process.cwd()}`);
  }
}
const SOURCE = readFileSync(sourcePath(), 'utf8');

function mutant(find: string, replace: string): BoardSyncClass {
  expect(SOURCE.split(find)).toHaveLength(2); // the mutated text is there, once
  const js = ts.transpileModule(SOURCE.replace(find, replace), {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
    },
  }).outputText;
  const exports: Record<string, unknown> = {};
  new Function('exports', 'require', js)(exports, () => ({}));
  return exports['BoardSync'] as BoardSyncClass;
}

const COMBOS: [Mode, Family, boolean][] = [];
for (const mode of ['listen', 'poll'] as Mode[]) {
  for (const family of ['continuous', 'sparse'] as Family[]) {
    for (const postEnd of [false, true]) COMBOS.push([mode, family, postEnd]);
  }
}

/** Seeds per combination until the first violation; returns how many schedules failed. */
async function caught(Cls: BoardSyncClass, seeds = 25): Promise<number> {
  for (const [mode, family, postEnd] of COMBOS) {
    for (let seed = 1; seed <= seeds; seed++) {
      const r = await new ProtocolSim(
        seed,
        mode,
        family,
        postEnd,
        (clock, transport) => new Cls({ clock, transport }),
      ).play();
      if (r.kind === 'I1' || r.kind === 'I3') return 1;
    }
  }
  return 0;
}

describe('the unmutated source passes the same harness', () => {
  it('transpiles and runs clean', async () => {
    expect(
      await caught(
        mutant('export class BoardSync', 'export class BoardSync'),
        3,
      ),
    ).toBe(0);
  }, 120_000);
});

describe('privacy mutants are caught by the simulator', () => {
  const cases: [string, string, string][] = [
    [
      'P0: no answer raises either number',
      'if (v > this.observed) this.observed = v;\n    if (removedAt > this.removed) this.removed = removedAt;',
      '',
    ],
    [
      'P0: page answers do not raise removedAt',
      'private onPage(k: number, a: PageAnswer): void {\n    this.raise(a.v, a.removedAt);',
      'private onPage(k: number, a: PageAnswer): void {\n    this.raise(a.v, 0);',
    ],
    [
      'P0: page answers raise neither number',
      'private onPage(k: number, a: PageAnswer): void {\n    this.raise(a.v, a.removedAt);',
      'private onPage(k: number, a: PageAnswer): void {',
    ],
    [
      'P1: no text gate',
      'return !!this.list && this.removed <= this.L;',
      'return !!this.list;',
    ],
    // Claude review: the display name rendered while text is withheld.
    [
      'P1-name-leaks: the name shown while text is withheld',
      '          : {\n              id: e.id,\n              n: e.n,\n              at: e.at,',
      '          : {\n              id: e.id,\n              n: e.n,\n              name: e.name,\n              at: e.at,',
    ],
    [
      'P3: no blanking of a changed closed page',
      '        this.shown.delete(k);\n        const h',
      '        const h',
    ],
    [
      'P4: no page-version check',
      'return changedAt !== undefined && w >= changedAt && this.L >= this.removed;',
      'return changedAt !== undefined && this.L >= this.removed;',
    ],
  ];
  it.each(cases)(
    '%s',
    async (_name, find, replace) => {
      expect(await caught(mutant(find, replace))).toBe(1);
    },
    300_000,
  );
});

// P1 hides all text while removed > L, so these two checks cannot change
// what is on screen in any schedule; they still change the page's state,
// which the next list or page then relies on.
describe('mutants that P1 masks on screen are caught by their rule', () => {
  it('P3 without "W >= removed" takes a list older than a seen removal (race 1)', async () => {
    const Cls = mutant(
      'if (!(a.v > this.L && a.v >= this.removed)) {',
      'if (!(a.v > this.L)) {',
    );
    const run = async (C: BoardSyncClass) => {
      const clock = new FakeClock();
      const tr = new FakeTransport();
      const b = new C({ clock, transport: tr });
      b.start();
      await clock.advance(0);
      tr.lastList().resolve({ v: 40, removedAt: 0, entries: [entry(1)] });
      await flush();
      clock.t = 10_000;
      b.onStamp(stamp(42, 42));
      await clock.advance(0);
      tr.lastList().resolve({
        v: 41,
        removedAt: 0,
        entries: [entry(1), entry(2)],
      });
      await flush();
      return b.view().listVersion;
    };
    expect(
      await run(mutant('export class BoardSync', 'export class BoardSync')),
    ).toBe(40);
    expect(await run(Cls)).toBe(41);
  });

  it('P3-drop-newer-half: an older list never replaces a newer one (Claude review)', async () => {
    const Cls = mutant(
      'if (!(a.v > this.L && a.v >= this.removed)) {',
      'if (!(a.v >= this.removed)) {',
    );
    const run = async (C: BoardSyncClass) => {
      const clock = new FakeClock();
      const tr = new FakeTransport();
      const b = new C({ clock, transport: tr });
      b.start();
      await clock.advance(0);
      tr.lastList().resolve({
        v: 5,
        removedAt: 0,
        entries: [entry(1), entry(2)],
      });
      await flush();
      clock.t = 10_000;
      b.onStamp(stamp(6, 0));
      await clock.advance(0);
      // A delayed copy of an older list arrives.
      tr.lastList().resolve({ v: 3, removedAt: 0, entries: [entry(1)] });
      await flush();
      return b.view().listVersion;
    };
    expect(
      await run(mutant('export class BoardSync', 'export class BoardSync')),
    ).toBe(5);
    expect(await run(Cls)).toBe(3);
  });

  it('P4 without "L >= removed" shows (instead of holding) a page while text is withheld (race 3)', async () => {
    const Cls = mutant(
      'return changedAt !== undefined && w >= changedAt && this.L >= this.removed;',
      'return changedAt !== undefined && w >= changedAt;',
    );
    const run = async (C: BoardSyncClass) => {
      const clock = new FakeClock();
      const tr = new FakeTransport();
      const b = new C({ clock, transport: tr });
      b.start();
      await clock.advance(0);
      tr.lastList().resolve({
        v: 12,
        removedAt: 0,
        entries: [entry(5)],
        pageChangedAt: { '0': 10 },
      });
      await flush();
      b.onStamp(stamp(13, 13));
      tr.lastPage(0).resolve({ v: 11, removedAt: 9, entries: [entry(1)] });
      await flush();
      return b.view().pagesPending;
    };
    expect(
      await run(mutant('export class BoardSync', 'export class BoardSync')),
    ).toEqual([0]);
    expect(await run(Cls)).toEqual([]);
  });
});
