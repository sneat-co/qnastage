import { configDefaults, defineConfig } from 'vitest/config';

// A service spec imports @sneat/api, which transitively pulls @ionic/angular.
// @ionic/angular does a bare directory import of '@ionic/core/components' that
// Node's ESM resolver rejects; redirect it to the package's index.js. Inlining
// the @ionic/@sneat packages keeps the rest of the chain bundled by Vitest.
export default defineConfig({
  resolve: {
    alias: [
      {
        find: /^@ionic\/core\/components$/,
        replacement: '@ionic/core/components/index.js',
      },
    ],
  },
  test: {
    // The large fixed-seed property run has its own target (test-property-big).
    exclude: [...configDefaults.exclude, '**/*.big.spec.ts'],
    pool: 'forks',
    isolate: true,
    environment: 'jsdom',
    environmentOptions: { jsdom: { url: 'http://localhost/' } },
    // Fails any test that tries the network (vitest.setup.ts).
    setupFiles: ['libs/extensions/amastage/runtime/vitest.setup.ts'],
    dangerouslyIgnoreUnhandledErrors: true,
    server: { deps: { inline: [/@ionic/, /ionicons/, /@sneat/] } },
    deps: {
      optimizer: {
        web: { include: ['@ionic/angular', '@ionic/core', 'ionicons'] },
      },
    },
  },
});
