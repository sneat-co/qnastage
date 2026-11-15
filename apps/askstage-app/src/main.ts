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
import { provideDemoAudienceSourceIfAsked } from './app/demo/demo-audience-source';
import { provideDemoHostSourceIfAsked } from './app/demo/demo-host-source';
import { askstageAppEnvironmentConfig } from './environments/environment';
import { registerIonicons } from './register-ionicons';

bootstrapApplication(App, {
  providers: [
    ...getStandardSneatProviders(askstageAppEnvironmentConfig),
    ...provideAskstage(),
    // Local preview only (localhost with ?demo): an in-memory show instead of
    // the board routes, which slice 2 adds.
    ...provideDemoAudienceSourceIfAsked(globalThis.location),
    // Local preview of the host dashboard (localhost, /host/{code}?demo).
    ...provideDemoHostSourceIfAsked(globalThis.location),
    // `as SneatApp`: 'askstage' is not in @sneat/core's SneatApp union yet.
    provideAppInfo({ appId: 'askstage' as SneatApp, appTitle: 'AskStage.tv' }),
    provideRouter([...appRoutes, ...authRoutes], withComponentInputBinding()),
    provideRolesByType(undefined),
  ],
}).catch((err) => console.error(err));

registerIonicons();
