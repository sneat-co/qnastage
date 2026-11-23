// The AMAStage app sends no analytics (review M6): the public show page at
// amastage.tv/show/{code} is opened by stream viewers, and the owner has not
// approved analytics for it; a consent design comes first. The standard
// Sneat providers would log a `$pageview` per navigation and start Firebase
// Analytics when the config has a measurement ID, so main.ts replaces the
// analytics service with this no-op (withoutAnalytics) and the config carries no ID.

import type { EnvironmentProviders, Provider } from '@angular/core';
import { AnalyticsService, type IAnalyticsService } from '@sneat/core';

export const noAnalytics: IAnalyticsService = {
  logEvent: () => undefined,
  identify: () => undefined,
  loggedOut: () => undefined,
  setCurrentScreen: () => undefined,
};

/** The app's providers with the no-op analytics service last, so it wins. */
export function withoutAnalytics(
  providers: readonly (Provider | EnvironmentProviders)[],
): (Provider | EnvironmentProviders)[] {
  return [...providers, { provide: AnalyticsService, useValue: noAnalytics }];
}
