// Main entry point for the AskStage app (askstage.tv).
import { bootstrapApplication } from '@angular/platform-browser';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import {
  getStandardSneatProviders,
  provideAppInfo,
  provideRolesByType,
} from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import { authRoutes } from '@sneat/auth-ui';
import { provideAskstage } from '@sneat/extension-askstage';
import { App } from './app/app';
import { appRoutes } from './app/app.routes';
import { withoutAnalytics } from './app/no-analytics';
import { demoProviders } from './app/demo/demo-gate';
import { askstageAppEnvironmentConfig } from './environments/environment';
import { registerIonicons } from './register-ionicons';

// The demo source (localhost with ?demo only) is loaded on demand, so a
// deployed build never downloads it.
demoProviders(globalThis.location)
  .then((demo) =>
    bootstrapApplication(App, {
      // withoutAnalytics: the no-op analytics service goes last, so it wins over
      // the standard providers' (review M6).
      providers: withoutAnalytics([
        ...getStandardSneatProviders(askstageAppEnvironmentConfig),
        ...provideAskstage(),
        // Local preview only (localhost with ?demo): an in-memory show instead of
        // the board and host routes, which the HTTP slices add; on /host/{code}
        // the host demo also answers the public board.
        ...demo,
        // `as SneatApp`: 'askstage' is not in @sneat/core's SneatApp union yet.
        provideAppInfo({
          appId: 'askstage' as SneatApp,
          appTitle: 'AskStage.tv',
        }),
        provideRouter(
          [...appRoutes, ...authRoutes],
          withComponentInputBinding(),
        ),
        provideRolesByType(undefined),
      ]),
    }),
  )
  .catch((err) => console.error(err));

registerIonicons();
