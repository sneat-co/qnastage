// Main entry point for the AskStage app (askstage.tv).
import { bootstrapApplication } from '@angular/platform-browser';
import { provideAppInfo, provideRolesByType } from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import {
  ASKSTAGE_SUPPORT_EMAIL,
  provideAskstage,
} from '@sneat/extension-askstage';
import { App } from './app/app';
import { provideAskstageRouter } from './app/app-router';
import { askstageAppProviders } from './app/askstage-providers';
import { withoutAnalytics } from './app/no-analytics';
import { demoProviders } from './app/demo/demo-gate';
import { demoPlanningProviders } from './app/demo/demo-planning-gate';
import { provideLocalTestCheckoutPlans } from './app/checkout/local-test-checkout';
import { askstageAppEnvironmentConfig } from './environments/environment';
import { registerIonicons } from './register-ionicons';

// Defined by build.options (false) and the local-test configuration (true).
declare const ASKSTAGE_LOCAL_TEST_CHECKOUT: unknown;

// The demo source (localhost with ?demo only) is loaded on demand, so a
// deployed build never downloads it.
Promise.all([
  demoProviders(globalThis.location),
  demoPlanningProviders(globalThis.location),
])
  .then(([audienceDemo, planningDemo]) =>
    bootstrapApplication(App, {
      // askstageAppProviders: the standard set without analytics or error
      // reporting libraries (review M6, #6 re-review minor 5). withoutAnalytics
      // still puts the no-op analytics service last, so nothing can override it.
      providers: withoutAnalytics([
        ...askstageAppProviders(askstageAppEnvironmentConfig),
        ...provideAskstage(),
        { provide: ASKSTAGE_SUPPORT_EMAIL, useValue: 'support@askstage.tv' },
        // Local preview only (localhost with ?demo): an in-memory show instead of
        // the board and host routes, which the HTTP slices add; on /host/{code}
        // the host demo also answers the public board.
        ...audienceDemo,
        // Local preview only (localhost with ?demo-plan): invented Spaces and
        // plans for the planning screens.
        ...planningDemo,
        // Local TEST buying only (the `local-test` build on localhost): opens
        // the checkout plans against sneat-go's local TEST host.
        // The inline check folds to false outside the local-test build, so
        // the provider is dropped from those bundles.
        ...(typeof ASKSTAGE_LOCAL_TEST_CHECKOUT !== 'undefined' &&
        ASKSTAGE_LOCAL_TEST_CHECKOUT === true
          ? provideLocalTestCheckoutPlans()
          : []),
        // `as SneatApp`: 'askstage' is not in @sneat/core's SneatApp union yet.
        provideAppInfo({
          appId: 'askstage' as SneatApp,
          appTitle: 'AskStage.tv',
        }),
        ...provideAskstageRouter(),
        provideRolesByType(undefined),
      ]),
    }),
  )
  .catch((err) => console.error(err));

registerIonicons();
