// The AskStage app's root providers: Sneat's standard set (getStandardSneatProviders
// in @sneat/app 0.27.51) WITHOUT analytics and error reporting (review M6 and
// minor 5 of the #6 re-review).
//
// getStandardSneatProviders installs provideSneatAnalytics (PostHog, gtag,
// Firebase Analytics), Firebase Analytics itself and, when configured, Sentry.
// Overriding AnalyticsService (no-analytics.ts) stopped them from running, but
// their library code still shipped in `main`. Composing the same providers
// here, minus those, keeps the code out of the bundle:
//   - AnalyticsService is the no-op service, provided directly;
//   - Firebase: App, Auth and Firestore only (no getAnalytics);
//   - ErrorLogger logs to the console only (the standard one imports Sentry).
// Everything else is the standard list, in the standard order. Keep it in step
// with getStandardSneatProviders / provideSneatAuthenticatedProviders when
// @sneat/app is upgraded.

import { isPlatformBrowser } from '@angular/common';
import {
  type EnvironmentProviders,
  inject,
  makeEnvironmentProviders,
  PLATFORM_ID,
  provideEnvironmentInitializer,
  provideZonelessChangeDetection,
  type Provider,
} from '@angular/core';
import { provideFirebaseSneatApiAuth } from '@sneat/api-firebase-auth';
import { AppComponentService, standardSneatApiBaseUrl } from '@sneat/app';
import {
  provideSneatFirebaseAuth,
  provideSneatFirestore,
  SneatAuthenticatedLifecycle,
} from '@sneat/app-auth';
import { provideSneatIonicShell } from '@sneat/app-ionic';
import {
  provideSneatPublicBootstrap,
  SNEAT_AUTHENTICATED_LIFECYCLE,
} from '@sneat/app-public';
import {
  LoginRequiredServiceService,
  SneatAuthGuard,
  SneatAuthStateService,
  SneatUserService,
  TelegramAuthService,
} from '@sneat/auth-core';
import {
  AnalyticsService,
  EnvConfigToken,
  ErrorLogger,
  type IEnvironmentConfig,
  type IErrorLogger,
  LOGGER_FACTORY,
  loggerFactory,
  TopMenuService,
} from '@sneat/core';
import { AUTH_PANEL_UI_CONFIG, type AuthPanelUiConfig } from '@sneat/auth-ui';
import { provideChunkLoadErrorRecovery } from '@sneat/logging';
import { RANDOM_ID_OPTIONS } from '@sneat/random';
import type { AskstageReferralConfig } from '@sneat/extension-askstage';
import { provideReferralCapture } from './referral-capture';
import { noAnalytics } from './no-analytics';

/**
 * AskStage offers exactly three sign-in options: email, Google and Microsoft.
 * No Telegram, GitHub, Apple or Facebook, and no company SSO.
 * showCompanySso exists from @sneat/auth-ui 0.27.53 (sneat-libs#208, off by
 * default); older versions ignore it and still show the SSO button, so bump
 * @sneat/* before deploying. It is set explicitly so the intent is visible.
 */
export const askstageAuthPanelUiConfig: AuthPanelUiConfig & {
  readonly showCompanySso: false;
} = {
  quickLoginProviders: ['google.com', 'microsoft.com'],
  showCompanySso: false,
};

/** Errors go to the browser console only: no error-reporting service is approved for this app. */
export const consoleErrorLogger: IErrorLogger = {
  logError: (e, message) =>
    message ? console.error(message, e) : console.error(e),
  logErrorHandler: (message) => (e) =>
    message ? console.error(message, e) : console.error(e),
};

function askstageAuthenticatedProviders(
  config: IEnvironmentConfig,
): EnvironmentProviders {
  return makeEnvironmentProviders([
    { provide: ErrorLogger, useValue: consoleErrorLogger },
    provideChunkLoadErrorRecovery(),
    { provide: EnvConfigToken, useValue: config },
    { provide: LOGGER_FACTORY, useValue: loggerFactory },
    provideSneatFirebaseAuth(config.firebaseConfig),
    provideSneatFirestore(config.firebaseConfig),
    provideFirebaseSneatApiAuth(),
    { provide: AnalyticsService, useValue: noAnalytics },
    { provide: AUTH_PANEL_UI_CONFIG, useValue: askstageAuthPanelUiConfig },
    SneatAuthStateService,
    SneatAuthGuard,
    SneatUserService,
    TelegramAuthService,
    LoginRequiredServiceService,
    TopMenuService,
    SneatAuthenticatedLifecycle,
    {
      provide: SNEAT_AUTHENTICATED_LIFECYCLE,
      useExisting: SneatAuthenticatedLifecycle,
    },
    provideEnvironmentInitializer(() => {
      if (isPlatformBrowser(inject(PLATFORM_ID))) {
        inject(SneatAuthenticatedLifecycle).start();
      }
    }),
  ]);
}

/** getStandardSneatProviders, minus analytics and error reporting (see the header). */
export function askstageAppProviders(
  config: IEnvironmentConfig,
  referrals?: Omit<AskstageReferralConfig, 'store'>,
): (Provider | EnvironmentProviders)[] {
  return [
    provideZonelessChangeDetection(),
    provideSneatPublicBootstrap({
      apiBaseUrl: standardSneatApiBaseUrl(config),
    }),
    ...(referrals ? [provideReferralCapture(referrals)] : []),
    askstageAuthenticatedProviders(config),
    provideSneatIonicShell(),
    { provide: EnvConfigToken, useValue: config },
    { provide: RANDOM_ID_OPTIONS, useValue: { len: 9 } },
    AppComponentService,
    TopMenuService,
  ];
}
