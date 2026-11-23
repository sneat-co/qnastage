// @vitest-environment node
//
// The large fixed-seed run (VM, 2026-11-15 04:43Z): at least 100,000
// schedules, NOT part of the default test target or CI. Run it with
//   nx run ext-amastage-runtime:test-property-big
// BOARD_SIM_BIG_SEEDS sets the seeds per combination (default 12,500 × 8
// combinations = 100,000 schedules); seeds are 1..N, so a run is replayable.
// Same simulator and independent oracle as the default property test.

import { describe, expect, it } from 'vitest';
import { type Family, type Mode, ProtocolSim } from './board-sim.testing';
import { BoardSync } from './board-sync';

const env = (
  globalThis as { process?: { env: Record<string, string | undefined> } }
).process?.env;
const SEEDS = Number(env?.['BOARD_SIM_BIG_SEEDS'] ?? 12_500);

describe('BoardSync against the protocol simulator, large fixed-seed run', () => {
  const combos: [Mode, Family, boolean][] = [];
  for (const mode of ['listen', 'poll'] as Mode[]) {
    for (const family of ['continuous', 'sparse'] as Family[]) {
      for (const postEnd of [false, true]) combos.push([mode, family, postEnd]);
    }
  }

  it.each(combos)(
    'I1, I2, I3 hold: mode=%s family=%s removals after End=%s',
    async (mode, family, postEnd) => {
      const bad: { seed: number; kind: string; detail?: string }[] = [];
      let versions = 0;
      let convMax = 0;
      let exempt = 0;
      for (let seed = 1; seed <= SEEDS; seed++) {
        const r = await new ProtocolSim(
          seed,
          mode,
          family,
          postEnd,
          (clock, transport) => new BoardSync({ clock, transport }),
        ).play();
        versions += r.versions;
        exempt += r.exemptI2;
        convMax = Math.max(convMax, r.convergedAfter ?? 0);
        if (r.kind !== 'ok') bad.push({ seed, kind: r.kind, detail: r.detail });
      }
      console.log(
        `big run mode=${mode} family=${family} postEnd=${postEnd}: schedules=${SEEDS} violations=${bad.length} versions=${versions} exemptI2=${exempt} convMax=${convMax}s`,
      );
      expect(bad).toEqual([]);
    },
    24 * 3_600_000,
  );
});
