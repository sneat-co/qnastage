import { defineConfig } from 'vitest/config';

// Only the large fixed-seed property run (board-sync.property.big.spec.ts).
// It is pure TypeScript in Node: no Angular, Ionic or DOM.
export default defineConfig({
  test: {
    include: ['src/**/*.big.spec.ts'],
    environment: 'node',
    pool: 'forks',
  },
});
